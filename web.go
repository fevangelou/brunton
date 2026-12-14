package main

// Brunton web GUI — "brunton gui" serves an embedded single-page PWA on
// 127.0.0.1 (default port 9999, token + cookie authenticated) and opens the
// browser. Installable as a standalone-window app via Chrome/Edge/Brave.
// Like the TUI, it is a thin client over the CLI's --json mode: every
// action is a subprocess call to this same binary. Stdlib only.

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

//go:embed web/index.html
var webIndex string

//go:embed web/manifest.json
var webManifest string

//go:embed web/sw.js
var webSW string

// The font licenses (OFL) ship inside the binary along with the fonts.
//
//go:embed web/fonts docs/images/logo/favicon
var guiFiles embed.FS

const guiCookie = "brunton_gui"

// guiToken persists across runs so an installed PWA keeps working after
// restarts (stored 0600, loopback-only server, same-user trust domain).
func guiToken() string {
	dir := filepath.Join(homeDir(), ".config", "brunton")
	path := filepath.Join(dir, "gui.token")
	if data, err := os.ReadFile(path); err == nil {
		if t := strings.TrimSpace(string(data)); t != "" {
			return t
		}
	}
	tb := make([]byte, 16)
	if _, err := rand.Read(tb); err != nil {
		die("cannot generate session token: %v", err)
	}
	token := hex.EncodeToString(tb)
	_ = os.MkdirAll(dir, 0o700)
	if err := os.WriteFile(path, []byte(token+"\n"), 0o600); err != nil {
		die("cannot persist GUI token: %v", err)
	}
	return token
}

// guiAssets are the static files, by URL path.
var guiAssets = []struct{ path, file, typ string }{
	{"/icon-192.png", "docs/images/logo/favicon/icon-192.png", "image/png"},
	{"/icon-512.png", "docs/images/logo/favicon/icon-512.png", "image/png"},
	{"/favicon.svg", "docs/images/logo/favicon/favicon.svg", "image/svg+xml"},
	{"/fonts/archivo.woff2", "web/fonts/archivo.woff2", "font/woff2"},
	{"/fonts/ibm-plex-mono.woff2", "web/fonts/ibm-plex-mono.woff2", "font/woff2"},
}

// installedIcon picks an installed app's icon for display at up to ~96 CSS
// px: the smallest raster of at least 128px, else an svg, else the largest.
// Browsers cannot show xpm. Returns "" if there is nothing usable.
func installedIcon(id string) string {
	a := findInstalled(id)
	if a == nil {
		return ""
	}
	best, bestScore := "", -1
	for _, rel := range a.meta.Icons {
		p := filepath.Join(iconsDir(), rel)
		if !filepath.IsLocal(rel) || !fileExists(p) {
			continue
		}
		score := -1
		switch strings.ToLower(filepath.Ext(rel)) {
		case ".svg":
			score = 5000
		case ".png":
			size, _ := strconv.Atoi(strings.SplitN(rel, "x", 2)[0])
			if score = size; size >= 128 {
				score = 10000 - size
			}
		}
		if score > bestScore {
			best, bestScore = p, score
		}
	}
	return best
}

// guiArgs translates an API request into CLI arguments.
func guiArgs(r *http.Request) ([]string, bool) {
	switch {
	case r.Method == "GET" && r.URL.Path == "/api/ls":
		return []string{"ls"}, true
	case r.Method == "GET" && r.URL.Path == "/api/version":
		return []string{"--version"}, true
	case r.Method == "GET" && r.URL.Path == "/api/search":
		q := r.URL.Query().Get("q")
		if q == "" || strings.HasPrefix(q, "-") {
			return nil, false
		}
		args := []string{"search", q}
		if hub := r.URL.Query().Get("hub"); hub != "" {
			if !isValidHub(hub) {
				return nil, false
			}
			args = append(args, "--source="+hub)
		}
		return args, true
	case r.Method == "GET" && r.URL.Path == "/api/info":
		app := r.URL.Query().Get("app")
		if app == "" || strings.HasPrefix(app, "-") {
			return nil, false
		}
		return []string{"info", app}, true
	case r.Method == "POST" && (r.URL.Path == "/api/add" || r.URL.Path == "/api/update" || r.URL.Path == "/api/rm"):
		var body struct {
			Target string `json:"target"`
			All    bool   `json:"all"`
		}
		if json.NewDecoder(r.Body).Decode(&body) != nil {
			return nil, false
		}
		switch r.URL.Path {
		case "/api/add":
			if body.Target == "" || strings.HasPrefix(body.Target, "-") {
				return nil, false
			}
			return []string{"add", body.Target, "--yes"}, true
		case "/api/update":
			if body.All {
				return []string{"update", "--all"}, true
			}
			if body.Target == "" || strings.HasPrefix(body.Target, "-") {
				return nil, false
			}
			return []string{"update", body.Target}, true
		case "/api/rm":
			if body.Target == "" || strings.HasPrefix(body.Target, "-") {
				return nil, false
			}
			return []string{"rm", body.Target}, true
		}
	case r.Method == "POST" && r.URL.Path == "/api/refresh":
		return []string{"refresh"}, true
	}
	return nil, false
}

// guiService lets the web GUI set up autostart and pass its port on.
type guiService struct {
	state    func() serviceState
	install  func() error // enable the systemd unit, without starting it
	handOver func()       // called once the response is out of the way
	restart  func()       // the binary was replaced: start the new version
}

// waitForPort reports whether something accepts connections on addr in time.
func waitForPort(addr string, timeout time.Duration) bool {
	for deadline := time.Now().Add(timeout); time.Now().Before(deadline); time.Sleep(100 * time.Millisecond) {
		if c, err := net.DialTimeout("tcp", addr, time.Second); err == nil {
			c.Close()
			return true
		}
	}
	return false
}

// guiHandler builds the GUI server: app shell, PWA assets and JSON API.
func guiHandler(token string, svc *guiService) http.Handler {
	authed := func(r *http.Request) bool {
		if r.URL.Query().Get("token") == token || r.Header.Get("X-Token") == token {
			return true
		}
		c, err := r.Cookie(guiCookie)
		return err == nil && c.Value == token
	}

	mux := http.NewServeMux()
	// Static files are revalidated by ETag, and the shell refers to them by
	// content-versioned URL, so a changed icon is never served from a cache
	// (browsers also re-check an installed app's icon only if its URL changes).
	var versioned []string
	for _, as := range guiAssets {
		data, err := guiFiles.ReadFile(as.file)
		if err != nil {
			die("missing embedded asset: %v", err)
		}
		sum := sha256.Sum256(data)
		hash := hex.EncodeToString(sum[:4])
		if !strings.HasPrefix(as.path, "/fonts/") { // the css and preload URLs must stay identical
			versioned = append(versioned, `"`+as.path+`"`, `"`+as.path+"?v="+hash+`"`)
		}
		mux.HandleFunc(as.path, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", as.typ)
			w.Header().Set("Cache-Control", "no-cache")
			w.Header().Set("ETag", `"`+hash+`"`)
			http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(data))
		})
	}
	version := strings.NewReplacer(versioned...)
	index, manifest := version.Replace(webIndex), version.Replace(webManifest)
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		// Persistent and renewed on every visit, so an installed PWA stays
		// signed in across browser restarts (browsers cap this at ~400 days).
		if authed(r) {
			http.SetCookie(w, &http.Cookie{
				Name: guiCookie, Value: token, Path: "/",
				MaxAge: 365 * 24 * 3600, HttpOnly: true, SameSite: http.SameSiteStrictMode,
			})
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache")
		fmt.Fprint(w, index)
	})
	mux.HandleFunc("/manifest.json", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/manifest+json")
		w.Header().Set("Cache-Control", "no-cache")
		fmt.Fprint(w, manifest)
	})
	mux.HandleFunc("/sw.js", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/javascript")
		w.Header().Set("Cache-Control", "no-cache")
		w.Header().Set("Service-Worker-Allowed", "/")
		fmt.Fprint(w, webSW)
	})
	mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		// Hardening (independent of the token):
		// - DNS rebinding: only loopback Host headers are served.
		host := r.Host
		if h, _, err := net.SplitHostPort(host); err == nil {
			host = h
		}
		if host != "127.0.0.1" && host != "localhost" && host != "::1" {
			w.WriteHeader(http.StatusForbidden)
			fmt.Fprint(w, `{"error":"invalid host"}`)
			return
		}
		// - Drive-by CSRF: browsers label cross-site fetches; reject them.
		if r.Header.Get("Sec-Fetch-Site") == "cross-site" {
			w.WriteHeader(http.StatusForbidden)
			fmt.Fprint(w, `{"error":"cross-site request rejected"}`)
			return
		}
		// - Force CORS preflight on writes: JSON content type only, so a
		//   malicious page cannot fire a "simple request" install/remove.
		if r.Method == "POST" && !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
			w.WriteHeader(http.StatusUnsupportedMediaType)
			fmt.Fprint(w, `{"error":"POST requires Content-Type: application/json"}`)
			return
		}
		if !authed(r) {
			w.WriteHeader(http.StatusForbidden)
			fmt.Fprint(w, `{"error":"invalid session token"}`)
			return
		}
		if r.Method == "GET" && r.URL.Path == "/api/icon" {
			p := installedIcon(r.URL.Query().Get("app"))
			data, err := os.ReadFile(p)
			if p == "" || err != nil {
				w.WriteHeader(http.StatusNotFound)
				fmt.Fprint(w, `{"error":"no icon"}`)
				return
			}
			// Icons come from third-party apps and an svg can carry scripts:
			// never let one run on this origin, even if opened directly.
			w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; sandbox")
			w.Header().Set("X-Content-Type-Options", "nosniff")
			w.Header().Set("Cache-Control", "no-cache")
			w.Header().Set("Content-Type", "image/png")
			if strings.EqualFold(filepath.Ext(p), ".svg") {
				w.Header().Set("Content-Type", "image/svg+xml")
			}
			w.Write(data)
			return
		}
		switch r.URL.Path {
		case "/api/ping": // the page polls this to notice Brunton is back
			fmt.Fprint(w, `{"ok":true}`)
			return
		case "/api/open-store":
			if r.Method != "POST" {
				break
			}
			name, err := openStore()
			if err != nil {
				w.WriteHeader(http.StatusBadRequest)
				_ = json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]string{"opened": name})
			return
		case "/api/service":
			st := svc.state()
			if r.Method == "POST" && !st.Active {
				if err := svc.install(); err != nil {
					w.WriteHeader(http.StatusBadRequest)
					_ = json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
					return
				}
				svc.handOver()
			}
			_ = json.NewEncoder(w).Encode(st)
			return
		}
		if r.URL.Path == "/api/self-update" {
			if r.Method != "POST" {
				_ = json.NewEncoder(w).Encode(updateStatus(true))
				return
			}
			data, err := runBruntonJSON("self-update", "--no-restart")
			var res struct{ Status string }
			_ = json.Unmarshal(data, &res)
			if err != nil {
				w.WriteHeader(http.StatusBadRequest)
				if len(data) == 0 {
					data, _ = json.Marshal(map[string]string{"error": err.Error()})
				}
			} else if res.Status == "updated" {
				svc.restart()
			}
			w.Write(data)
			return
		}
		args, ok := guiArgs(r)
		if !ok {
			w.WriteHeader(http.StatusBadRequest)
			fmt.Fprint(w, `{"error":"bad request"}`)
			return
		}
		data, err := runBruntonJSON(args...)
		if err != nil {
			w.WriteHeader(http.StatusBadRequest)
			if len(data) == 0 {
				fmt.Fprintf(w, `{"error":%q}`, err.Error())
				return
			}
		}
		w.Write(data)
	})
	return mux
}

func cmdGUI(port int, noOpen bool) {
	token := guiToken()
	addr := fmt.Sprintf("127.0.0.1:%d", port)
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		die("cannot bind %s (in use?): %v — choose another port with --port N (0 = random)", addr, err)
	}
	url := fmt.Sprintf("http://%s/?token=%s", ln.Addr().String(), token)

	info("Brunton GUI: %s", url)
	info("Bound to 127.0.0.1. Installable as a standalone app from Chrome/Edge/Brave.")
	info("Press Ctrl+C to stop, or: brunton service install")
	if !noOpen {
		if _, err := exec.LookPath("xdg-open"); err == nil {
			_ = exec.Command("xdg-open", url).Start()
		}
	}
	// Autostart can be switched on from the page. The service needs this
	// process's port, so stop serving, start it, and step aside once it
	// answers; if it does not, undo that and carry on here.
	addr = ln.Addr().String()
	handOver, restart := make(chan struct{}, 1), make(chan struct{}, 1)
	signal := func(c chan struct{}) func() {
		return func() {
			select {
			case c <- struct{}{}:
			default:
			}
		}
	}
	// resolved now: after an update /proc/self/exe names the replaced file
	exe, exeErr := ownExecutable()
	handler := guiHandler(token, &guiService{
		state:    getServiceState,
		install:  func() error { return enableGUIService(ln.Addr().(*net.TCPAddr).Port) },
		handOver: signal(handOver),
		restart:  signal(restart),
	})
	for {
		restarting := false
		srv := &http.Server{Handler: handler}
		failed := make(chan error, 1)
		go func() { failed <- srv.Serve(ln) }()
		select {
		case err := <-failed:
			die("GUI server failed: %v", err)
		case <-handOver:
		case <-restart:
			restarting = true
		}
		// Shutdown lets running requests finish (the page allows one job at a time)
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		_ = srv.Shutdown(ctx)
		cancel()
		if restarting && exeErr == nil {
			// same process, new program: works in a terminal and as a service
			info("Brunton was updated; restarting …")
			err := syscall.Exec(exe, []string{exe, "gui", "--port", strconv.Itoa(ln.Addr().(*net.TCPAddr).Port), "--no-open"}, os.Environ())
			die("cannot start the updated version: %v", err)
		}
		if err := systemctlUser("start", guiUnitName); err == nil && waitForPort(addr, 8*time.Second) {
			info("Brunton now runs in the background and starts when you log in.")
			info("To undo that: brunton service uninstall")
			return
		}
		_ = systemctlUser("disable", "--now", guiUnitName)
		info("  warning: the background service did not start (see: journalctl --user -u %s); continuing here", guiUnitName)
		if ln, err = net.Listen("tcp", addr); err != nil {
			die("cannot resume on %s: %v", addr, err)
		}
	}
}
