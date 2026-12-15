package main

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"fmt"
	"image"
	"image/png"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// --- helpers ---

// sandbox points every user-level path at a temp dir.
func sandbox(t *testing.T) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_DATA_HOME", filepath.Join(home, "data"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(home, "cache"))
	t.Setenv("GITHUB_TOKEN", "")
	t.Setenv("GH_TOKEN", "")
}

type roundTripper func(*http.Request) (*http.Response, error)

func (f roundTripper) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// fakeHTTP serves canned bodies by exact URL; anything else gets `other`.
func fakeHTTP(t *testing.T, pages map[string]string, other int) {
	t.Helper()
	old := http.DefaultClient.Transport
	t.Cleanup(func() { http.DefaultClient.Transport = old })
	http.DefaultClient.Transport = roundTripper(func(r *http.Request) (*http.Response, error) {
		status, body := other, "{}"
		if b, ok := pages[r.URL.String()]; ok {
			status, body = http.StatusOK, b
		}
		return &http.Response{
			StatusCode: status, Status: fmt.Sprint(status), Header: http.Header{},
			Body: io.NopCloser(strings.NewReader(body)), ContentLength: int64(len(body)), Request: r,
		}, nil
	})
}

// seedCatalogs fills the (fresh) catalog caches.
func seedCatalogs(t *testing.T, official, am string) {
	t.Helper()
	if err := os.MkdirAll(cacheDir(), 0o755); err != nil {
		t.Fatal(err)
	}
	for name, body := range map[string]string{"feed.json": official, "am-appimages-" + archSuffix(): am} {
		if err := os.WriteFile(filepath.Join(cacheDir(), name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func seedInstalled(t *testing.T, id, body string) {
	t.Helper()
	dir := filepath.Join(appsRoot(), id)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, metaFile), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func useJSON(t *testing.T) {
	t.Helper()
	jsonMode, jsonResult = true, nil
	t.Cleanup(func() { jsonMode, jsonResult = false, nil })
}

type entry struct{ name, link, body string } // link set = symlink

func buildArchive(t *testing.T, kind string, entries []entry) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "x."+kind)
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if kind == "zip" {
		zw := zip.NewWriter(f)
		for _, e := range entries {
			h := &zip.FileHeader{Name: e.name}
			h.SetMode(0o644)
			body := e.body
			if e.link != "" {
				h.SetMode(os.ModeSymlink | 0o777)
				body = e.link
			}
			w, err := zw.CreateHeader(h)
			if err != nil {
				t.Fatal(err)
			}
			io.WriteString(w, body)
		}
		zw.Close()
		return path
	}
	gz := gzip.NewWriter(f)
	tw := tar.NewWriter(gz)
	for _, e := range entries {
		h := &tar.Header{Name: e.name, Typeflag: tar.TypeReg, Mode: 0o644, Size: int64(len(e.body))}
		if e.link != "" {
			h = &tar.Header{Name: e.name, Typeflag: tar.TypeSymlink, Linkname: e.link}
		}
		if err := tw.WriteHeader(h); err != nil {
			t.Fatal(err)
		}
		io.WriteString(tw, e.body)
	}
	tw.Close()
	gz.Close()
	return path
}

// --- archive extraction ---

func TestExtractionCannotEscapeThroughSymlinks(t *testing.T) {
	cases := map[string][]entry{
		// y is lexically a/b, but really <root>/../..
		"chained directory link": {
			{name: "a/b/c/x", link: "../../.."},
			{name: "y", link: "a/b/c/x/../.."},
			{name: "y/ESCAPED", body: "hi"},
		},
		// the final component is itself a (dangling) link to an outside file
		"dangling file link": {
			{name: "a/b/c/x", link: "../../.."},
			{name: "y", link: "a/b/c/x/../../ESCAPED"},
			{name: "y", body: "hi"},
		},
		// harmless when created, escaping once a/q appears
		"link retargeted later": {
			{name: "y", link: "a/b/q/../.."},
			{name: "a/b/q", link: "../.."},
			{name: "y/ESCAPED", body: "hi"},
		},
	}
	extractors := map[string]func(string, string) string{"tar.gz": extractTarGz, "zip": extractZip}
	for kind, extract := range extractors {
		for name, entries := range cases {
			t.Run(kind+"/"+name, func(t *testing.T) {
				base := t.TempDir()
				work := filepath.Join(base, "work")
				if err := os.MkdirAll(work, 0o755); err != nil {
					t.Fatal(err)
				}
				root := extract(buildArchive(t, kind, entries), work)
				filepath.WalkDir(base, func(p string, d os.DirEntry, _ error) error {
					if d.Name() == "ESCAPED" && !strings.HasPrefix(p, root+"/") {
						t.Errorf("wrote outside the extraction root: %s", p)
					}
					return nil
				})
				// nothing left in the tree may point out of it either
				filepath.WalkDir(root, func(p string, d os.DirEntry, _ error) error {
					if real, err := filepath.EvalSymlinks(p); err == nil && real != root && !strings.HasPrefix(real, root+"/") {
						t.Errorf("%s resolves outside the root: %s", p, real)
					}
					return nil
				})
			})
		}
	}
}

func TestExtractionKeepsContainedSymlinks(t *testing.T) {
	entries := []entry{
		{name: "./app/lib/libx.so.1", body: "lib"},
		{name: "./app/lib/libx.so", link: "libx.so.1"},
		{name: "./app/bin/tool", link: "../lib/libx.so"},
	}
	for kind, extract := range map[string]func(string, string) string{"tar.gz": extractTarGz, "zip": extractZip} {
		root := extract(buildArchive(t, kind, entries), t.TempDir())
		data, err := os.ReadFile(filepath.Join(root, "app/bin/tool"))
		if err != nil || string(data) != "lib" {
			t.Errorf("%s: contained symlink broken: %q %v", kind, data, err)
		}
	}
}

// --- hubs ---

const twoHubFeed = `{"items":[{"name":"dup","links":[{"type":"GitHub","url":"https://github.com/off/dup"}]}]}`

func release(repo, tag, asset string) (string, string) {
	return "https://api.github.com/repos/" + repo + "/releases/latest",
		fmt.Sprintf(`{"tag_name":%q,"assets":[{"name":%q,"browser_download_url":"https://github.com/%s/releases/download/%s/%s"}]}`,
			tag, asset, repo, tag, asset)
}

func TestUpdateStaysOnRecordedHub(t *testing.T) {
	sandbox(t)
	seedCatalogs(t, twoHubFeed, "◆ dup : community build\n")
	offURL, offBody := release("off/dup", "v2", "dup.AppImage")
	amURL, amBody := release("com/dup", "v2", "dup.AppImage")
	fakeHTTP(t, map[string]string{
		offURL: offBody, amURL: amBody,
		amBaseURL + archSuffix() + "/dup": `SITE="com/dup"`,
	}, 404)
	src, err := resolveLatestSource(&metadata{Name: "dup", Catalog: "am", CatalogID: "dup", SourceURL: "https://x.test/dup.AppImage"})
	if err != nil || !strings.Contains(src.url, "com/dup") {
		t.Fatalf("am install resolved to %q (err %v), want the am build", src.url, err)
	}
}

func TestInfoWithExplicitHubIgnoresInstallFromOtherHub(t *testing.T) {
	sandbox(t)
	useJSON(t)
	seedCatalogs(t, twoHubFeed, "◆ dup : community build\n")
	seedInstalled(t, "dup", `{"id":"dup","name":"dup","catalog":"official"}`)
	fakeHTTP(t, nil, 404)
	cmdInfo("am:dup", "")
	r := jsonResult.(map[string]any)
	if r["installed"] != false || r["catalog"] != "am" {
		t.Errorf("info am:dup = %v, want the am catalog entry", r)
	}
	cmdInfo("official:dup", "")
	if r := jsonResult.(map[string]any); r["installed"] != true {
		t.Errorf("info official:dup = %v, want the installed app", r)
	}
}

// --- info JSON consumed by the front-ends ---

func TestInfoJSONNamesInstalledApp(t *testing.T) {
	sandbox(t)
	useJSON(t)
	seedInstalled(t, "dup", `{"id":"dup","name":"Dup App"}`)
	cmdInfo("dup", "")
	if got := jsonResult.(map[string]any)["name"]; got != "Dup App" {
		t.Errorf("name = %v, want Dup App", got)
	}
}

func TestInfoJSONReportsTheAssetThatWillBeInstalled(t *testing.T) {
	sandbox(t)
	useJSON(t)
	seedCatalogs(t, twoHubFeed, "")
	fakeHTTP(t, map[string]string{"https://api.github.com/repos/off/dup/releases/latest": `{"tag_name":"v1","assets":[
		{"name":"helper.AppImage","browser_download_url":"https://x.test/helper.AppImage"},
		{"name":"dup.AppImage","browser_download_url":"https://x.test/dup.AppImage"}]}`}, 404)
	cmdInfo("dup", "")
	if got := jsonResult.(map[string]any)["installUrl"]; got != "https://x.test/dup.AppImage" {
		t.Errorf("installUrl = %v, want the dup asset", got)
	}
}

// --- update checks ---

const pinned = "https://github.com/o/app/releases/download/v1/app.AppImage"

func TestUpdateReportsFailedCheckInsteadOfCurrent(t *testing.T) {
	sandbox(t)
	seedInstalled(t, "app", `{"id":"app","name":"app","source_url":"`+pinned+`","sha256":"abc"}`)
	fakeHTTP(t, nil, 403)
	status, msg := updateOneSafe(*findInstalled("app"))
	if status != "error" || !strings.Contains(msg, "rate limit") {
		t.Errorf("got %q %q, want an error naming the rate limit", status, msg)
	}
}

func TestUpdateReportsNewReleaseWithoutUsableAsset(t *testing.T) {
	u, body := release("o/app", "v2", "app.deb")
	fakeHTTP(t, map[string]string{u: body}, 404)
	if got, err := resolveLatestSource(&metadata{Name: "app", SourceURL: pinned}); err == nil {
		t.Errorf("resolved to %q with no error; v2 exists but cannot be installed", got)
	}
}

func TestUpdateRefetchesPinnedURLWhenItIsTheLatestRelease(t *testing.T) {
	u, body := release("o/app", "v1", "app.tar.gz")
	fakeHTTP(t, map[string]string{u: body}, 404)
	got, err := resolveLatestSource(&metadata{Name: "app",
		SourceURL: "https://github.com/o/app/releases/download/v1/app.tar.gz"})
	if got.url != "https://github.com/o/app/releases/download/v1/app.tar.gz" || err != nil {
		t.Errorf("got %+v, %v; want the same file again", got, err)
	}
}

func TestUpdateAllowsMissingGenericFeed(t *testing.T) {
	fakeHTTP(t, nil, 404)
	got, err := resolveLatestSource(&metadata{Name: "app", SourceURL: "https://x.test/latest.AppImage",
		Update: &updateInfo{Method: "self", Provider: "generic", FeedURL: "https://x.test/feed"}})
	if got.url != "" || err != nil {
		t.Errorf("got %q, %v; want the plain re-fetch path", got, err)
	}
}

// --- icons ---

func writePNG(t *testing.T, path string, size int) {
	t.Helper()
	os.MkdirAll(filepath.Dir(path), 0o755)
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, image.NewGray(image.Rect(0, 0, size, size))); err != nil {
		t.Fatal(err)
	}
}

// Desktops only search the folders hicolor's index.theme lists; an icon in
// 1024x1024/ or 0x0/ exists but is never shown.
func TestIconsLandInFoldersTheDesktopSearches(t *testing.T) {
	for _, tc := range []struct {
		name string
		src  map[string]int // folder in the AppImage → real pixel size
		want string
	}{
		{"only oversized", map[string]int{"1024x1024": 1024}, "512x512/apps/app.png"},
		{"electron-builder 0x0", map[string]int{"0x0": 256}, "256x256/apps/app.png"},
		{"between sizes", map[string]int{"300x300": 300}, "256x256/apps/app.png"},
		{"tiny", map[string]int{"8x8": 8}, "16x16/apps/app.png"},
		{"exact size beats oversized", map[string]int{"1024x1024": 1024, "512x512": 512}, "512x512/apps/app.png"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			sandbox(t)
			root := t.TempDir()
			for dir, size := range tc.src {
				writePNG(t, filepath.Join(root, "usr/share/icons/hicolor", dir, "apps/app.png"), size)
			}
			_, got := installIcons(root, "app", "app")
			if len(got) != 1 || got[0] != tc.want {
				t.Fatalf("installed %v, want [%s]", got, tc.want)
			}
			if tc.src["512x512"] != 0 {
				if w, _, _ := pngSize(filepath.Join(iconsDir(), got[0])); w != 512 {
					t.Errorf("512x512 slot holds a %dpx icon", w)
				}
			}
		})
	}
}

func TestBundleIconLandsInFolderTheDesktopSearches(t *testing.T) {
	sandbox(t)
	src := filepath.Join(t.TempDir(), "icon.png")
	writePNG(t, src, 1024)
	if _, got := installIconFile(src, "app"); len(got) != 1 || got[0] != "512x512/apps/app.png" {
		t.Errorf("installed %v, want [512x512/apps/app.png]", got)
	}
}

// The front-ends must be able to show everything "brunton info" prints.
func TestInfoJSONIncludesWhereThingsAre(t *testing.T) {
	sandbox(t)
	useJSON(t)
	seedInstalled(t, "app", `{"id":"app","name":"App","appimage_filename":"App.AppImage","icons":["512x512/apps/app.png"]}`)
	os.WriteFile(filepath.Join(appsRoot(), "app", "App.AppImage"), []byte("12345"), 0o755)
	os.MkdirAll(applicationsDir(), 0o755)
	os.WriteFile(filepath.Join(applicationsDir(), "app.desktop"),
		[]byte("[Desktop Entry]\nType=Application\nName=App\nComment=Does things\nMimeType=x-scheme-handler/app;\n"), 0o644)
	cmdInfo("app", "")
	d, ok := jsonResult.(map[string]any)["details"].(appDetails)
	if !ok {
		t.Fatalf("no details in %v", jsonResult)
	}
	if d.App != filepath.Join(appsRoot(), "app", "App.AppImage") || d.Size != 5 || d.Missing {
		t.Errorf("app = %q size %d missing %v", d.App, d.Size, d.Missing)
	}
	if d.MenuEntry != filepath.Join(applicationsDir(), "app.desktop") || d.Comment != "Does things" || d.MimeTypes != "x-scheme-handler/app" {
		t.Errorf("menu entry = %q, %q, %q", d.MenuEntry, d.Comment, d.MimeTypes)
	}
	if len(d.Launchers) != 1 || d.Launchers[0] != filepath.Join(binDir(), "app") {
		t.Errorf("launchers = %v", d.Launchers)
	}
	if len(d.Icons) != 1 || d.Icons[0] != filepath.Join(iconsDir(), "512x512/apps/app.png") {
		t.Errorf("icons = %v", d.Icons)
	}
}

func TestDetailsOfCLIToolsHaveNoMenuEntry(t *testing.T) {
	sandbox(t)
	d := detailsOf(installedApp{dir: filepath.Join(appsRoot(), "tools"), meta: &metadata{ID: "tools", Format: "zip", Bins: []string{"adb", "fastboot"}}})
	if d.MenuEntry != "" || len(d.Launchers) != 2 || d.Launchers[0] != filepath.Join(binDir(), "adb") {
		t.Errorf("details = %+v", d)
	}
	if d.App != filepath.Join(appsRoot(), "tools", "app") || !d.Missing {
		t.Errorf("app = %q missing %v, want the (missing) app folder", d.App, d.Missing)
	}
}

// "…/latest" links redirect to the real file; that name is the useful one.
func TestDownloadIsNamedAfterTheRealFile(t *testing.T) {
	old := http.DefaultClient.Transport
	t.Cleanup(func() { http.DefaultClient.Transport = old })
	http.DefaultClient.Transport = roundTripper(func(r *http.Request) (*http.Response, error) {
		h, status := http.Header{}, 200
		if r.URL.Path == "/cursor/latest" {
			h.Set("Location", "https://cdn.test/linux/Cursor-3.34.14-x86_64.AppImage?sig=1")
			status = 302
		}
		if r.URL.Path == "/mirror/App-1.0.AppImage" {
			h.Set("Location", "https://cdn.test/blob/8f3a2c")
			status = 302
		}
		return &http.Response{StatusCode: status, Status: fmt.Sprint(status), Header: h, Body: io.NopCloser(strings.NewReader("x")), Request: r}, nil
	})
	for url, want := range map[string]string{
		"https://x.test/cursor/latest":           "Cursor-3.34.14-x86_64.AppImage",
		"https://x.test/mirror/App-1.0.AppImage": "App-1.0.AppImage", // the target's name is worse
		"https://x.test/App-2.0.AppImage":        "App-2.0.AppImage",
	} {
		if got := filepath.Base(downloadFile(url, t.TempDir())); got != want {
			t.Errorf("%s saved as %s, want %s", url, got, want)
		}
	}
}

func TestBuiltinAppsHaveProperNames(t *testing.T) {
	for _, e := range builtinEntries {
		if e.cli {
			continue
		}
		if e.title == "" || slugify(e.title) != e.name {
			t.Errorf("%s: title %q must be a proper name that keeps the id", e.name, e.title)
		}
	}
}

func TestDetailsListIconsLargestFirst(t *testing.T) {
	sandbox(t)
	d := detailsOf(installedApp{dir: "/x", meta: &metadata{ID: "a", Icons: []string{"1024x1024/apps/a.png", "16x16/apps/a.png", "256x256/apps/a.png", "64x64/apps/a.png", "scalable/apps/a.svg"}}})
	var got []string
	for _, p := range d.Icons {
		got = append(got, filepath.Base(filepath.Dir(filepath.Dir(p))))
	}
	if s := strings.Join(got, " "); s != "scalable 1024x1024 256x256 64x64 16x16" {
		t.Errorf("order = %s", s)
	}
}

// Android Studio ships bin/format.sh, bin/inspect.sh, … next to its launcher.
func TestLauncherOfIntelliJPlatformApps(t *testing.T) {
	build := func(t *testing.T, info string, files ...string) tarAppInfo {
		root := filepath.Join(t.TempDir(), "android-studio")
		os.MkdirAll(filepath.Join(root, "bin"), 0o755)
		os.WriteFile(filepath.Join(root, "product-info.json"), []byte(info), 0o644)
		for _, f := range files {
			os.WriteFile(filepath.Join(root, "bin", f), []byte("#!/bin/sh\n"), 0o755)
		}
		return analyzeTarApp(filepath.Dir(root), "x.tar.gz")
	}
	files := []string{"format.sh", "game-tools.sh", "inspect.sh", "studio", "studio.sh"}
	t.Run("declared", func(t *testing.T) {
		ti := build(t, `{"name":"Android Studio","launch":[{"os":"Windows","launcherPath":"bin/studio64.exe"},{"os":"Linux","launcherPath":"bin/studio","startupWmClass":"jetbrains-studio"}]}`, files...)
		if filepath.Base(ti.binary) != "studio" || ti.wmClass != "jetbrains-studio" {
			t.Errorf("launcher %s, class %q", ti.binary, ti.wmClass)
		}
	})
	t.Run("guessed", func(t *testing.T) {
		if ti := build(t, `{"name":"Android Studio"}`, files...); !strings.HasPrefix(filepath.Base(ti.binary), "studio") {
			t.Errorf("launcher %s", ti.binary)
		}
	})
	t.Run("declared path must stay inside", func(t *testing.T) {
		if ti := build(t, `{"name":"Android Studio","launch":[{"os":"Linux","launcherPath":"../../../../bin/sh"}]}`, files...); !strings.HasPrefix(filepath.Base(ti.binary), "studio") {
			t.Errorf("launcher %s", ti.binary)
		}
	})
}
