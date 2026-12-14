package main

// Brunton web GUI — "brunton gui" serves an embedded single-page PWA on
// 127.0.0.1 (default port 9999, token + cookie authenticated) and opens the
// browser. Installable as a standalone-window app via Chrome/Edge/Brave.
// Like the TUI, it is a thin client over the CLI's --json mode: every
// action is a subprocess call to this same binary. Stdlib only.

import (
	"bytes"
	"crypto/rand"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

//go:embed web/index.html
var webIndex string

//go:embed web/manifest.json
var webManifest string

//go:embed web/sw.js
var webSW string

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

// guiIcon renders the Brunton pixel-"B" mark (matches the ASCII-banner
// identity) as a PNG at the requested size. Pure stdlib.
func guiIcon(size int) []byte {
	glyph := []string{
		"11110",
		"10001",
		"10001",
		"11110",
		"10001",
		"10001",
		"11110",
	}
	img := image.NewRGBA(image.Rect(0, 0, size, size))
	bg := color.RGBA{0x14, 0x16, 0x1a, 0xff}
	fg := color.RGBA{0x4d, 0xd0, 0xe1, 0xff}
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			img.Set(x, y, bg)
		}
	}
	cell := size * 62 / 100 / 7 // glyph occupies ~62% of the icon
	ox := (size - cell*5) / 2
	oy := (size - cell*7) / 2
	for gy, row := range glyph {
		for gx, c := range row {
			if c != '1' {
				continue
			}
			for y := oy + gy*cell; y < oy+(gy+1)*cell; y++ {
				for x := ox + gx*cell; x < ox+(gx+1)*cell; x++ {
					img.Set(x, y, fg)
				}
			}
		}
	}
	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	return buf.Bytes()
}

// guiArgs translates an API request into CLI arguments.
func guiArgs(r *http.Request) ([]string, bool) {
	switch {
	case r.Method == "GET" && r.URL.Path == "/api/ls":
		return []string{"ls"}, true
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

// guiHandler builds the GUI server: app shell, PWA assets and JSON API.
func guiHandler(token string) http.Handler {
	authed := func(r *http.Request) bool {
		if r.URL.Query().Get("token") == token || r.Header.Get("X-Token") == token {
			return true
		}
		c, err := r.Cookie(guiCookie)
		return err == nil && c.Value == token
	}

	mux := http.NewServeMux()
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
		fmt.Fprint(w, webIndex)
	})
	mux.HandleFunc("/manifest.json", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/manifest+json")
		fmt.Fprint(w, webManifest)
	})
	mux.HandleFunc("/sw.js", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/javascript")
		w.Header().Set("Cache-Control", "no-cache")
		w.Header().Set("Service-Worker-Allowed", "/")
		fmt.Fprint(w, webSW)
	})
	iconHandler := func(size int) http.HandlerFunc {
		data := guiIcon(size)
		return func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "image/png")
			w.Header().Set("Cache-Control", "public, max-age=86400")
			w.Write(data)
		}
	}
	mux.HandleFunc("/icon-192.png", iconHandler(192))
	mux.HandleFunc("/icon-512.png", iconHandler(512))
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
	handler := guiHandler(token)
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
	srv := &http.Server{Handler: handler}
	if err := srv.Serve(ln); err != nil && err != http.ErrServerClosed {
		die("GUI server failed: %v", err)
	}
}
