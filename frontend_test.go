package main

import (
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

// --- web GUI ---

func guiGet(path string, cookie *http.Cookie) *http.Response {
	r := httptest.NewRequest("GET", "http://127.0.0.1:9999"+path, nil)
	if cookie != nil {
		r.AddCookie(cookie)
	}
	w := httptest.NewRecorder()
	guiHandler("secret", &guiService{}).ServeHTTP(w, r)
	return w.Result()
}

func TestGUICookieOutlivesTheBrowserSession(t *testing.T) {
	for name, res := range map[string]*http.Response{
		"token link":       guiGet("/?token=secret", nil),
		"returning cookie": guiGet("/", &http.Cookie{Name: guiCookie, Value: "secret"}),
	} {
		c := res.Cookies()
		if len(c) != 1 || c[0].MaxAge < 30*24*3600 || !c[0].HttpOnly {
			t.Errorf("%s: cookies = %v, want one persistent HttpOnly cookie", name, c)
		}
	}
}

func TestGUICookieRequiresAuth(t *testing.T) {
	for _, path := range []string{"/", "/?token=wrong"} {
		if c := guiGet(path, nil).Cookies(); len(c) != 0 {
			t.Errorf("%s handed out cookies: %v", path, c)
		}
	}
}

func TestGUIShellIsRevalidated(t *testing.T) {
	for _, path := range []string{"/", "/sw.js"} {
		if cc := guiGet(path, nil).Header.Get("Cache-Control"); cc != "no-cache" {
			t.Errorf("%s Cache-Control = %q, want no-cache", path, cc)
		}
	}
}

// HTML-escaping does not protect a JS string inside an inline handler: the
// browser decodes &#39; before the script runs.
func TestGUINeverInterpolatesIntoInlineHandlers(t *testing.T) {
	if m := regexp.MustCompile(`\son\w+="[^"]*\$\{[^"]*"`).FindAllString(webIndex, -1); len(m) > 0 {
		t.Errorf("data interpolated into inline JS:\n%s", strings.Join(m, "\n"))
	}
}

// The service worker must prefer the live server (new UI after an upgrade,
// token links reaching the server) and only use its cache when offline.
func TestServiceWorkerIsNetworkFirst(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not available")
	}
	script := `
const h = {}, stored = [];
const cached = { from: 'cache' };
globalThis.self = { addEventListener: (n, f) => h[n] = f, location: { origin: 'http://x' } };
globalThis.caches = { match: async () => cached, open: async () => ({ put: async (k) => { stored.push(String(k.url || k)); } }) };
const visit = async () => {
  let p;
  h.fetch({ request: { url: 'http://x/?token=s', method: 'GET' }, respondWith: (r) => p = r, waitUntil() {} });
  return (await p).from;
};
` + webSW + `
(async () => {
  globalThis.fetch = async () => ({ ok: true, from: 'network', clone() { return this; } });
  const online = await visit();
  globalThis.fetch = async () => { throw new Error('offline'); };
  const offline = await visit();
  await new Promise(r => setTimeout(r, 10));
  console.log(online, offline, stored.some(u => u.includes('token')) ? 'token-stored' : 'token-clean');
})();`
	out, err := exec.Command(node, "-e", script).CombinedOutput()
	if got := strings.TrimSpace(string(out)); err != nil || got != "network cache token-clean" {
		t.Errorf("got %q (%v), want \"network cache token-clean\"", got, err)
	}
}

func TestGUIServesInstalledAppIcon(t *testing.T) {
	sandbox(t)
	seedInstalled(t, "app", `{"id":"app","name":"App","icons":["16x16/apps/app.png","256x256/apps/app.png","1024x1024/apps/app.png","scalable/apps/app.svg"]}`)
	seedInstalled(t, "odd", `{"id":"odd","name":"Odd","icons":["../../../secret.png"]}`)
	for _, rel := range []string{"16x16/apps/app.png", "256x256/apps/app.png", "1024x1024/apps/app.png", "../../../secret.png"} {
		p := filepath.Join(iconsDir(), rel)
		os.MkdirAll(filepath.Dir(p), 0o755)
		os.WriteFile(p, []byte(rel), 0o644)
	}
	auth := &http.Cookie{Name: guiCookie, Value: "secret"}

	res := guiGet("/api/icon?app=app", auth)
	body, _ := io.ReadAll(res.Body)
	if res.StatusCode != 200 || string(body) != "256x256/apps/app.png" || res.Header.Get("Content-Type") != "image/png" {
		t.Errorf("got %d %q %q, want the 256px png", res.StatusCode, body, res.Header.Get("Content-Type"))
	}
	if !strings.Contains(res.Header.Get("Content-Security-Policy"), "sandbox") {
		t.Error("app-supplied icons must be sandboxed: an svg can carry scripts")
	}
	for path, want := range map[string]int{"/api/icon?app=odd": 404, "/api/icon?app=nope": 404} {
		if got := guiGet(path, auth).StatusCode; got != want {
			t.Errorf("%s = %d, want %d", path, got, want)
		}
	}
	if got := guiGet("/api/icon?app=app", nil).StatusCode; got != 403 {
		t.Errorf("unauthenticated icon = %d, want 403", got)
	}
}

func TestGUIServesBrandAssets(t *testing.T) {
	for path, typ := range map[string]string{
		"/icon-192.png": "image/png", "/icon-512.png": "image/png", "/favicon.svg": "image/svg+xml",
		"/fonts/archivo.woff2": "font/woff2", "/fonts/ibm-plex-mono.woff2": "font/woff2",
	} {
		res := guiGet(path, nil)
		if res.StatusCode != 200 || res.Header.Get("Content-Type") != typ {
			t.Errorf("%s = %d %q, want 200 %q", path, res.StatusCode, res.Header.Get("Content-Type"), typ)
		}
	}
	got, _ := io.ReadAll(guiGet("/icon-512.png", nil).Body)
	want, _ := os.ReadFile("docs/images/logo/favicon/icon-512.png")
	if string(got) != string(want) {
		t.Error("/icon-512.png is not the logo icon")
	}
}

// A browser that cached an old icon must pick up the new one: icon URLs
// change with their content, and everything is revalidated.
func TestGUIAssetURLsChangeWithTheirContent(t *testing.T) {
	versioned := regexp.MustCompile(`/(?:icon-192\.png|icon-512\.png|favicon\.svg)(\?v=[0-9a-f]{8})?"`)
	for _, page := range []string{"/", "/manifest.json"} {
		res := guiGet(page, nil)
		body, _ := io.ReadAll(res.Body)
		refs := versioned.FindAllStringSubmatch(string(body), -1)
		if len(refs) < 2 {
			t.Errorf("%s: found %d icon references", page, len(refs))
		}
		for _, r := range refs {
			if r[1] == "" {
				t.Errorf("%s: unversioned %s", page, r[0])
			}
		}
		if cc := res.Header.Get("Cache-Control"); cc != "no-cache" {
			t.Errorf("%s Cache-Control = %q", page, cc)
		}
	}
	res := guiGet("/icon-192.png", nil)
	if res.Header.Get("Cache-Control") != "no-cache" || res.Header.Get("ETag") == "" {
		t.Errorf("icon headers = %v, want no-cache with an ETag", res.Header)
	}
}

func postService(svc *guiService, mutate func(*http.Request)) (*http.Response, string) {
	r := httptest.NewRequest("POST", "http://127.0.0.1:9999/api/service", strings.NewReader("{}"))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("X-Token", "secret")
	if mutate != nil {
		mutate(r)
	}
	w := httptest.NewRecorder()
	guiHandler("secret", svc).ServeHTTP(w, r)
	return w.Result(), w.Body.String()
}

func TestGUIServiceInstallHandsOver(t *testing.T) {
	var calls []string
	svc := &guiService{
		state:    func() serviceState { return serviceState{Supported: true} },
		install:  func() error { calls = append(calls, "install"); return nil },
		handOver: func() { calls = append(calls, "handover") },
	}
	if res, body := postService(svc, nil); res.StatusCode != 200 || strings.Join(calls, ",") != "install,handover" {
		t.Errorf("%d %s, calls %v; want install then handover", res.StatusCode, body, calls)
	}

	calls = nil
	svc.install = func() error { return errors.New("no systemd here") }
	if res, body := postService(svc, nil); res.StatusCode != 400 || !strings.Contains(body, "no systemd here") || len(calls) != 0 {
		t.Errorf("%d %s, calls %v; a failed install must be reported and keep this server running", res.StatusCode, body, calls)
	}

	svc.install = func() error { calls = append(calls, "install"); return nil }
	svc.state = func() serviceState { return serviceState{Supported: true, Enabled: true, Active: true} }
	if res, _ := postService(svc, nil); res.StatusCode != 200 || len(calls) != 0 {
		t.Errorf("%d, calls %v; an active service needs nothing", res.StatusCode, calls)
	}
}

func TestGUIServiceInstallIsProtected(t *testing.T) {
	svc := &guiService{
		state:    func() serviceState { return serviceState{Supported: true} },
		install:  func() error { t.Error("install ran"); return nil },
		handOver: func() { t.Error("handover ran") },
	}
	for want, mutate := range map[int]func(*http.Request){
		403: func(r *http.Request) { r.Header.Del("X-Token") },
		415: func(r *http.Request) { r.Header.Set("Content-Type", "text/plain") },
	} {
		if res, _ := postService(svc, mutate); res.StatusCode != want {
			t.Errorf("got %d, want %d", res.StatusCode, want)
		}
	}
}

func TestGUIUnitQuotesTheExecutablePath(t *testing.T) {
	unit := guiUnit(`/home/a b/100%/brunton`, 9999)
	if want := `ExecStart="/home/a b/100%%/brunton" gui --port 9999 --no-open` + "\n"; !strings.Contains(unit, want) {
		t.Errorf("unit lacks %q:\n%s", want, unit)
	}
}

func TestWaitForPort(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	if !waitForPort(addr, time.Second) {
		t.Error("did not see a listening server")
	}
	ln.Close()
	if waitForPort(addr, 200*time.Millisecond) {
		t.Error("reported a closed port as served")
	}
}

func TestGUIExposesVersion(t *testing.T) {
	args, ok := guiArgs(httptest.NewRequest("GET", "/api/version", nil))
	if !ok || strings.Join(args, " ") != "--version" {
		t.Errorf("args = %v %v", args, ok)
	}
}

// Every app gets the same bar; apps Brunton cannot update say so on the button.
func TestGUIUpdateButtonFitsTheApp(t *testing.T) {
	if strings.Contains(webIndex, "hollow'") || strings.Contains(webIndex, "'hollow") {
		t.Error("installed apps still get a different bar")
	}
	if !strings.Contains(webIndex, ">How to update</button>") {
		t.Error("no How to update button")
	}
}

// --- TUI ---

func press(m tuiModel, keys ...string) tuiModel {
	for _, k := range keys {
		msg := tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(k)}
		if k == "esc" {
			msg = tea.KeyMsg{Type: tea.KeyEsc}
		}
		next, _ := m.Update(msg)
		m = next.(tuiModel)
	}
	return m
}

func catalogDetail() *tuiDetail {
	d := &tuiDetail{Name: "dup", Catalog: "am", InstallURL: "https://x.test/dup.AppImage"}
	d.Release = &catalogRelease{Version: "v1", Assets: []catalogAsset{
		{Name: "helper.AppImage", URL: "https://x.test/helper.AppImage"},
		{Name: "dup.AppImage", URL: "https://x.test/dup.AppImage"},
	}}
	return d
}

func TestTUIInstallConfirmsTheRealSourceAndHub(t *testing.T) {
	m := press(tuiModel{mode: "detail", backTo: "search", detail: catalogDetail()}, "i")
	if m.confirm.source != "https://x.test/dup.AppImage" {
		t.Errorf("confirm shows %q, not the asset that gets installed", m.confirm.source)
	}
	if m.confirm.target != "am:dup" {
		t.Errorf("installs %q, want am:dup", m.confirm.target)
	}
}

func TestTUIEscLeavesDetailAfterCancelledConfirm(t *testing.T) {
	m := press(tuiModel{mode: "detail", backTo: "search", detail: catalogDetail()}, "i", "n", "esc")
	if m.mode != "search" {
		t.Errorf("stuck in mode %q, want search", m.mode)
	}
}

func TestTUISearchHitKeepsItsHub(t *testing.T) {
	if got := (tuiHit{Name: "dup", Catalog: "am"}).ref(); got != "am:dup" {
		t.Errorf("ref = %q, want am:dup", got)
	}
}

func TestTUIUpdateAllReportsFailures(t *testing.T) {
	next, _ := tuiModel{mode: "busy"}.Update(tuiDoneMsg{label: "Update ALL", raw: []byte(
		`[{"id":"a","status":"updated"},{"id":"b","name":"B","status":"error","error":"rate limit"}]`)})
	m := next.(tuiModel)
	if !m.statusErr || !strings.Contains(m.status, "B: rate limit") {
		t.Errorf("status = %q (error %v), want B's failure shown", m.status, m.statusErr)
	}
}

func TestTUIDetailShowsWhereThingsAre(t *testing.T) {
	d := &tuiDetail{Name: "App", Installed: true, App: &tuiApp{ID: "app", Name: "App"}, Details: &appDetails{
		App: "/x/App.AppImage", MenuEntry: "/x/app.desktop", Launchers: []string{"/x/bin/app"}, Icons: []string{"/x/app.png"}}}
	view := tuiModel{mode: "detail", detail: d}.View()
	for _, want := range []string{d.Details.App, d.Details.MenuEntry, d.Details.Launchers[0], d.Details.Icons[0]} {
		if !strings.Contains(view, want) {
			t.Errorf("detail view lacks %s", want)
		}
	}
}

func TestServicePortComesFromTheInstalledUnit(t *testing.T) {
	sandbox(t)
	if _, ok := installedServicePort(); ok {
		t.Error("found a port without an installed unit")
	}
	os.MkdirAll(filepath.Dir(guiUnitPath()), 0o755)
	os.WriteFile(guiUnitPath(), []byte(guiUnit("/x/--port 1/brunton", 8080)), 0o644)
	if port, ok := installedServicePort(); !ok || port != 8080 {
		t.Errorf("port = %d %v, want 8080", port, ok)
	}
}

func TestTUIOffersBruntonUpdate(t *testing.T) {
	next, _ := tuiModel{mode: "installed"}.Update(updateState{Available: true, Latest: "9.0"})
	m := next.(tuiModel)
	if !strings.Contains(m.View(), "Brunton 9.0 is available") {
		t.Error("no update notice")
	}
	if m = press(m, "b"); m.confirm.kind != "self-update" {
		t.Errorf("b asks for %q, want self-update", m.confirm.kind)
	}
	if m = press(tuiModel{mode: "installed"}, "b"); m.mode != "installed" {
		t.Error("b must do nothing without an update")
	}
}

func TestTUIListsScrollWithTheCursor(t *testing.T) {
	m := tuiModel{mode: "installed", width: 100, height: 24, cursor: 39}
	for i := 0; i < 40; i++ {
		m.apps = append(m.apps, tuiApp{ID: fmt.Sprintf("app%02d", i), Name: fmt.Sprintf("App %02d", i)})
	}
	view := m.View()
	if !strings.Contains(view, "App 39") || strings.Contains(view, "App 00") {
		t.Error("the selected app is not visible")
	}
	if n := strings.Count(view, "\n") + 1; n > 24 {
		t.Errorf("view is %d lines high in a 24-line terminal", n)
	}
	m = tuiModel{mode: "search", width: 100, height: 24, hitCursor: 49}
	for i := 0; i < 50; i++ {
		m.hits = append(m.hits, tuiHit{Name: fmt.Sprintf("hit%02d", i), Catalog: "am"})
	}
	if view := m.View(); !strings.Contains(view, "hit49") || strings.Count(view, "\n")+1 > 24 {
		t.Error("the selected result is not visible")
	}
}

func TestTUITruncatesByCharacter(t *testing.T) {
	if got := tuiTrunc("ααααα", 4); got != "ααα…" {
		t.Errorf("got %q", got)
	}
}
