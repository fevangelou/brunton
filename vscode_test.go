package main

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// an extracted VS Code-based app, with the bundled JS that names
// github.com/microsoft/vscode and electron's autoUpdater
func vscodeApp(t *testing.T, product string) string {
	t.Helper()
	root := t.TempDir()
	app := filepath.Join(root, "resources", "app")
	os.MkdirAll(filepath.Join(app, "out"), 0o755)
	os.WriteFile(filepath.Join(app, "product.json"), []byte(product), 0o644)
	os.WriteFile(filepath.Join(app, "package.json"), []byte(`{"name":"code-oss-dev","main":"./out/main.js","repository":{"url":"https://github.com/microsoft/vscode.git"}}`), 0o644)
	os.WriteFile(filepath.Join(app, "out", "main.js"), []byte(`autoUpdater.setFeedURL("https://github.com/microsoft/vscode/releases/latest/download")`), 0o644)
	return root
}

func TestVSCodeBasedAppsAreNotSelfUpdating(t *testing.T) {
	arch := map[string]string{"amd64": "x64", "arm64": "arm64"}[runtime.GOARCH]
	for name, tc := range map[string]struct{ product, feed string }{
		"own update service": {`{"quality":"stable","updateUrl":"https://windsurf-stable.codeium.com"}`, "https://windsurf-stable.codeium.com/api/update/linux-" + arch + "/stable/latest"},
		"placeholder":        {`{"quality":"stable","updateUrl":"https://example.com"}`, ""},
		"GitHub releases":    {`{"quality":"stable","updateUrl":"https://github.com/rokartur/rscode/releases"}`, ""},
		"none":               {`{"nameShort":"Code - OSS"}`, ""},
	} {
		u := detectUpdate(vscodeApp(t, tc.product), "")
		if u.Method != "manual" || u.FeedURL != tc.feed {
			t.Errorf("%s: %+v, want manual with feed %q", name, u, tc.feed)
		}
	}
}

// what the VS Code update service, GitHub and downloads answer
func updateServer(t *testing.T, pages map[string]string, downloads *int) {
	old := http.DefaultClient.Transport
	t.Cleanup(func() { http.DefaultClient.Transport = old })
	http.DefaultClient.Transport = roundTripper(func(r *http.Request) (*http.Response, error) {
		body, ok := pages[r.URL.String()]
		status := 200
		switch {
		case !ok:
			status = 404
		case body == "204":
			status, body = 204, ""
		case strings.HasSuffix(r.URL.Path, ".tar.gz"):
			*downloads++
		}
		return &http.Response{StatusCode: status, Status: fmt.Sprint(status), Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body)), Request: r}, nil
	})
}

const feed = "https://svc.test/api/update/linux-x64/stable/latest"

func TestVSCodeUpdateService(t *testing.T) {
	m := &metadata{Name: "Devin", Update: &updateInfo{Method: "manual", Provider: "vscode", FeedURL: feed}}
	updateServer(t, map[string]string{feed: `{"url":"https://cdn.test/Devin-linux-x64-3.17.21.tar.gz","sha256hash":"ABC123","productVersion":"1.141.3"}`}, new(int))
	src, err := resolveLatestSource(m)
	if err != nil || src.url != "https://cdn.test/Devin-linux-x64-3.17.21.tar.gz" || src.sha256 != "abc123" {
		t.Errorf("got %+v, %v", src, err)
	}
	updateServer(t, map[string]string{feed: "{}"}, new(int))
	if _, err := resolveLatestSource(m); err == nil {
		t.Error("an answer without a download must be an error")
	}
	updateServer(t, nil, new(int))
	if _, err := resolveLatestSource(m); err == nil {
		t.Error("an unreachable service must be an error, not 'current'")
	}
}

func TestGitHubReleaseFilesCarryTheirChecksum(t *testing.T) {
	rel := ghRelease{TagName: "v1"}
	rel.Assets = append(rel.Assets, struct {
		Name   string `json:"name"`
		URL    string `json:"browser_download_url"`
		Size   int64  `json:"size"`
		Digest string `json:"digest"`
	}{Name: "app-x86_64.AppImage", URL: "https://x.test/a", Size: 1, Digest: "sha256:ABCDEF"})
	if a := assetsFromRelease(rel).Assets; len(a) != 1 || a[0].SHA256 != "abcdef" {
		t.Errorf("assets = %+v", a)
	}
}

func TestUpdateSkipsTheDownloadWhenTheChecksumMatches(t *testing.T) {
	sandbox(t)
	seedInstalled(t, "devin", `{"id":"devin","name":"Devin","format":"tar","sha256":"abc123","update":{"method":"manual","provider":"vscode","feed_url":"`+feed+`"}}`)
	downloads := 0
	updateServer(t, map[string]string{feed: `{"url":"https://cdn.test/Devin.tar.gz","sha256hash":"ABC123"}`, "https://cdn.test/Devin.tar.gz": "x"}, &downloads)
	if status := updateOne(*findInstalled("devin")); status != "current" || downloads != 0 {
		t.Errorf("status %s after %d downloads", status, downloads)
	}
}

func TestDownloadsAreCheckedAgainstThePublishedChecksum(t *testing.T) {
	sandbox(t)
	body := "\x1f\x8b" + strings.Repeat("x", 100)
	sum := sha256.Sum256([]byte(body))
	good := hex.EncodeToString(sum[:])
	downloads := 0
	updateServer(t, map[string]string{"https://cdn.test/App.tar.gz": body}, &downloads)
	if f := caught(func() { downloadFileChecked("https://cdn.test/App.tar.gz", t.TempDir(), strings.Repeat("0", 64)) }); !strings.Contains(f.msg, "SHA-256") {
		t.Errorf("a wrong checksum got through: %q", f.msg)
	}
	if p := downloadFileChecked("https://cdn.test/App.tar.gz", t.TempDir(), strings.ToUpper(good)); filepath.Base(p) != "App.tar.gz" {
		t.Errorf("saved %q", p)
	}
}

// RSCode ships an AppImage and a tar.gz in every release.
func TestUpdatesKeepTheInstalledFormat(t *testing.T) {
	release := `{"tag_name":"v1.151.0.0","assets":[
		{"name":"RSCode-1.151.0.0-linux-arm64.tar.gz","browser_download_url":"https://x.test/v1.151.0.0/RSCode-1.151.0.0-linux-arm64.tar.gz"},
		{"name":"RSCode-1.151.0.0-linux-x64.AppImage","browser_download_url":"https://x.test/v1.151.0.0/RSCode-1.151.0.0-linux-x64.AppImage"},
		{"name":"RSCode-1.151.0.0-linux-x64.tar.gz","browser_download_url":"https://x.test/v1.151.0.0/RSCode-1.151.0.0-linux-x64.tar.gz","digest":"sha256:AA"}]}`
	updateServer(t, map[string]string{"https://api.github.com/repos/rokartur/rscode/releases/latest": release}, new(int))
	for installed, want := range map[string]string{
		"RSCode-1.150.0.1-linux-x64.tar.gz":   "https://x.test/v1.151.0.0/RSCode-1.151.0.0-linux-x64.tar.gz",
		"RSCode-1.150.0.1-linux-x64.AppImage": "https://x.test/v1.151.0.0/RSCode-1.151.0.0-linux-x64.AppImage",
	} {
		src, err := resolveLatestSource(&metadata{Name: "RSCode", SourceURL: "https://github.com/rokartur/rscode/releases/download/v1.150.0.1/" + installed})
		if err != nil || src.url != want {
			t.Errorf("%s updates to %q (%v), want %s", installed, src.url, err, want)
		}
	}
}

func TestSwitchingFormatRemovesTheOldCopy(t *testing.T) {
	sandbox(t)
	dir := filepath.Join(appsRoot(), "app")
	os.MkdirAll(filepath.Join(dir, "app", "bin"), 0o755)
	os.WriteFile(filepath.Join(dir, "Old.AppImage"), []byte("x"), 0o755)
	removeOtherFormat(dir, &metadata{AppImageFilename: "Old.AppImage", Format: "tar"}, "appimage", "New.AppImage")
	if _, err := os.Stat(filepath.Join(dir, "app")); err == nil {
		t.Error("the extracted folder of the archive install is still there")
	}
	os.MkdirAll(filepath.Join(dir, "app"), 0o755)
	removeOtherFormat(dir, &metadata{AppImageFilename: "Old.AppImage"}, "tar", "")
	if _, err := os.Stat(filepath.Join(dir, "Old.AppImage")); err == nil {
		t.Error("the AppImage is still there after installing the archive")
	}
	if _, err := os.Stat(filepath.Join(dir, "app")); err != nil {
		t.Error("removed the new archive's folder")
	}
}

// Kiro answers the standard address with 403 and publishes a metadata file.
func TestKiroStyleUpdateMetadata(t *testing.T) {
	const kiro = "https://kiro.test/api/update/linux-x64/stable/latest"
	meta := `{"currentRelease":"1.7.25","releases":[
		{"version":"1.7.25","updateTo":{"url":"https://kiro.test/releases/stable/linux-x64/signed/1.7.25/tar/certificate.pem"}},
		{"version":"1.7.25","updateTo":{"url":"https://kiro.test/releases/stable/linux-x64/signed/1.7.25/tar/kiro-ide-1.7.25-stable-linux-x64.tar.gz"}}]}`
	updateServer(t, map[string]string{"https://kiro.test/stable/metadata-linux-x64-stable.json": meta}, new(int))
	src, err := resolveLatestSource(&metadata{Name: "Kiro", Update: &updateInfo{Method: "manual", Provider: "vscode", FeedURL: kiro}})
	if err != nil || !strings.HasSuffix(src.url, "/kiro-ide-1.7.25-stable-linux-x64.tar.gz") {
		t.Errorf("got %+v, %v", src, err)
	}
}

// Z Code ships an app-update.yml that points at its developers' own machine.
func TestUpdateFeedsThatCannotWorkAreIgnored(t *testing.T) {
	for _, yml := range []string{"provider: generic\nurl: http://localhost:8081\n", "provider: generic\nurl: https://127.0.0.1/x\n",
		"provider: generic\nurl: http://updates.example.org/\n", "provider: generic\nurl: https://10.0.0.5/feed\n"} {
		if u := parseAppUpdateYML([]byte(yml)); u.Method == "self" || u.FeedURL != "" {
			t.Errorf("%q gave %+v", yml, u)
		}
	}
	if u := parseAppUpdateYML([]byte("provider: generic\nurl: https://cdn.example.org/app\n")); u.Method != "self" {
		t.Errorf("a real feed lost: %+v", u)
	}
}

func TestVersionFromTheReleaseLink(t *testing.T) {
	if v := versionFromURL("https://github.com/unslothai/unsloth/releases/download/v0.1.934-beta/Unsloth-Desktop-Linux.AppImage"); v != "0.1.934" {
		t.Errorf("version = %q", v)
	}
}
