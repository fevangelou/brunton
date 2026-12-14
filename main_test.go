package main

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"fmt"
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
	u, _, err := resolveLatestSource(&metadata{Name: "dup", Catalog: "am", CatalogID: "dup", SourceURL: "https://x.test/dup.AppImage"})
	if err != nil || !strings.Contains(u, "com/dup") {
		t.Fatalf("am install resolved to %q (err %v), want the am build", u, err)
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
	if got, _, err := resolveLatestSource(&metadata{Name: "app", SourceURL: pinned}); err == nil {
		t.Errorf("resolved to %q with no error; v2 exists but cannot be installed", got)
	}
}

func TestUpdateRefetchesPinnedURLWhenItIsTheLatestRelease(t *testing.T) {
	u, body := release("o/app", "v1", "app.tar.gz")
	fakeHTTP(t, map[string]string{u: body}, 404)
	got, _, err := resolveLatestSource(&metadata{Name: "app",
		SourceURL: "https://github.com/o/app/releases/download/v1/app.tar.gz"})
	if got != "" || err != nil {
		t.Errorf("got %q, %v; want the plain re-fetch path", got, err)
	}
}

func TestUpdateAllowsMissingGenericFeed(t *testing.T) {
	fakeHTTP(t, nil, 404)
	got, _, err := resolveLatestSource(&metadata{Name: "app", SourceURL: "https://x.test/latest.AppImage",
		Update: &updateInfo{Method: "self", Provider: "generic", FeedURL: "https://x.test/feed"}})
	if got != "" || err != nil {
		t.Errorf("got %q, %v; want the plain re-fetch path", got, err)
	}
}
