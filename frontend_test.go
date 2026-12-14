package main

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

// --- web GUI ---

func guiGet(path string, cookie *http.Cookie) *http.Response {
	r := httptest.NewRequest("GET", "http://127.0.0.1:9999"+path, nil)
	if cookie != nil {
		r.AddCookie(cookie)
	}
	w := httptest.NewRecorder()
	guiHandler("secret").ServeHTTP(w, r)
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

func TestGUIExposesVersion(t *testing.T) {
	args, ok := guiArgs(httptest.NewRequest("GET", "/api/version", nil))
	if !ok || strings.Join(args, " ") != "--version" {
		t.Errorf("args = %v %v", args, ok)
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
