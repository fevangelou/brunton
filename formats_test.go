package main

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestUnsupportedFilesAreRecognisedByName(t *testing.T) {
	for name, want := range map[string]string{
		"app_1.2_amd64.deb": "deb", "App.RPM": "rpm", "app.flatpakref": "flatpak", "app.flatpak": "flatpak", "app.snap": "snap",
		"app-1-x86_64.pkg.tar.zst": "arch", "app-1-x86_64.pkg.tar.xz": "arch", "Setup.exe": "windows", "app.msi": "windows",
		"App.dmg": "mac", "app.apk": "android", "app.jar": "java", "install.sh": "script", "app.run": "script",
		"app.tar.bz2": "archive", "app.7z": "archive", "app.tar.zst": "archive", "disk.iso": "disk",
		// supported, or unknown: never refused by name
		"App.AppImage": "", "app.tar.gz": "", "app.tgz": "", "app.tar.xz": "", "app.zip": "", "latest": "", "app-1.2": "", "deb": "",
	} {
		got := ""
		if f := foreignByName(name); f != nil {
			got = f.kind
		}
		if got != want {
			t.Errorf("%s = %q, want %q", name, got, want)
		}
	}
}

func TestUnsupportedFilesAreRecognisedByContent(t *testing.T) {
	for want, content := range map[string]string{
		"deb": "!<arch>\ndebian-binary   ", "rpm": "\xed\xab\xee\xdb\x03\x00\x00", "snap": "hsqs\x00\x00\x00\x00",
		"windows": "MZ\x90\x00\x03\x00\x00", "web": "\n <!DOCTYPE html><html>", "script": "#!/bin/sh\necho hi\n", "": "something else",
	} {
		p := filepath.Join(t.TempDir(), "download")
		os.WriteFile(p, []byte(content), 0o644)
		got := ""
		if f := foreignByContent(p); f != nil {
			got = f.kind
		}
		if got != want {
			t.Errorf("%q = %q, want %q", content, got, want)
		}
	}
}

// caught runs fn and returns what it died with.
func caught(fn func()) (f fatal) {
	defer func() { f, _ = recover().(fatal) }()
	fn()
	return
}

type noBody struct{ t *testing.T }

func (b noBody) Read([]byte) (int, error) {
	b.t.Error("the file was downloaded")
	return 0, io.EOF
}
func (noBody) Close() error { return nil }

func TestUnsupportedLinksAreNotDownloaded(t *testing.T) {
	sandbox(t)
	old := http.DefaultClient.Transport
	t.Cleanup(func() { http.DefaultClient.Transport = old })
	requests := 0
	http.DefaultClient.Transport = roundTripper(func(r *http.Request) (*http.Response, error) {
		requests++
		h, status := http.Header{}, 200
		var body io.ReadCloser = noBody{t}
		switch r.URL.Path {
		case "/latest":
			status, body = 302, http.NoBody
			h.Set("Location", "https://cdn.test/app_1.2_amd64.deb")
		case "/get":
			h.Set("Content-Disposition", `attachment; filename="app.rpm"`)
		case "/downloads":
			h.Set("Content-Type", "text/html; charset=utf-8")
			body = io.NopCloser(strings.NewReader("<!DOCTYPE html><html>"))
		}
		return &http.Response{StatusCode: status, Status: fmt.Sprint(status), Header: h, Body: body, Request: r}, nil
	})
	for url, want := range map[string]string{
		"https://x.test/app_1.2_amd64.deb":     "deb",
		"https://sf.test/p/app/a.exe/download": "windows", // SourceForge style
		"https://x.test/latest":                "deb",
		"https://x.test/get":                   "rpm",
		"https://x.test/downloads":             "web",
	} {
		f := caught(func() { cmdInstallTarget(url, false, true, "", "", "", "") })
		if f.foreign == nil || f.foreign.Type != want {
			t.Errorf("%s: died with %q (%+v), want %s", url, f.msg, f.foreign, want)
		}
	}
	if requests != 4 { // /latest makes two; a telling name makes none
		t.Errorf("%d requests, want 4", requests)
	}
}

// Servers mislabel files, and download links redirect: what arrives decides.
func TestDownloadsAreJudgedByWhatArrives(t *testing.T) {
	sandbox(t)
	old := http.DefaultClient.Transport
	t.Cleanup(func() { http.DefaultClient.Transport = old })
	appimage := "\x7fELF\x02\x01\x01\x00AI\x02" + strings.Repeat("x", 600)
	page := "<!DOCTYPE html><html>please log in</html>"
	for name, tc := range map[string]struct{ contentType, disposition, body, saved string }{
		"AppImage labelled as html":    {"text/html", `attachment; filename="bb-0.52.0-x86_64.AppImage"`, appimage, "bb-0.52.0-x86_64.AppImage"},
		"AppImage without any name":    {"application/octet-stream", "", appimage, "linux"},
		"login page instead of a file": {"application/octet-stream", `attachment; filename="bb.AppImage"`, page, ""},
	} {
		t.Run(name, func(t *testing.T) {
			http.DefaultClient.Transport = roundTripper(func(r *http.Request) (*http.Response, error) {
				h := http.Header{"Content-Type": {tc.contentType}}
				if tc.disposition != "" {
					h.Set("Content-Disposition", tc.disposition)
				}
				return &http.Response{StatusCode: 200, Status: "200", Header: h, Body: io.NopCloser(strings.NewReader(tc.body)), Request: r}, nil
			})
			var saved string
			f := caught(func() {
				saved = downloadFile("https://getbb.test/download/linux?placement=hero&first_page=%2F", t.TempDir())
			})
			if tc.saved == "" {
				if f.foreign == nil || f.foreign.Type != "web" {
					t.Errorf("died with %q, saved %q; want it recognised as a web page", f.msg, saved)
				}
			} else if data, _ := os.ReadFile(saved); filepath.Base(saved) != tc.saved || string(data) != tc.body {
				t.Errorf("saved %q (%d bytes), died with %q", saved, len(data), f.msg)
			}
		})
	}
}

func TestUnsupportedAdviceFitsTheSystem(t *testing.T) {
	sandbox(t)
	bin := t.TempDir()
	t.Setenv("PATH", bin)
	tool := func(name string) { os.WriteFile(filepath.Join(bin, name), []byte("#!/bin/sh\n"), 0o755) }

	if f := describeForeign(foreignByName("a.deb"), "google-chrome-stable_1.2_amd64.deb", true); strings.Contains(strings.Join(f.Advice, " "), "apt") {
		t.Errorf("suggests apt on a system without it: %v", f.Advice)
	}
	tool("apt")
	f := describeForeign(foreignByName("a.deb"), "google-chrome-stable_1.2_amd64.deb", true)
	if !strings.Contains(strings.Join(f.Advice, " "), "sudo apt install ./google-chrome-stable_1.2_amd64.deb") {
		t.Errorf("advice = %v", f.Advice)
	}
	if f.Search != "google-chrome-stable" {
		t.Errorf("search = %q", f.Search)
	}
	if f := describeForeign(foreignByName("a.exe"), "Setup.exe", true); strings.Contains(strings.Join(f.Advice, " "), "apt") {
		t.Errorf("suggests apt for a Windows program: %v", f.Advice)
	}
	// a name with shell characters must not become a command to paste
	if f := describeForeign(foreignByName("a.deb"), "a;rm -rf ~.deb", true); strings.Contains(strings.Join(f.Advice, " "), "./a;rm") {
		t.Errorf("unquoted name in a command: %v", f.Advice)
	}
}

func TestAppNameFromFileName(t *testing.T) {
	for file, want := range map[string]string{
		"google-chrome-stable_131.0_amd64.deb": "google-chrome-stable", "Slack-4.41.rpm": "Slack", "code-1.95.3-x64.rpm": "code",
		"zoom_x86_64.rpm": "zoom", "Discord Setup 1.0.exe": "Discord", "7z2408-linux.exe": "", "app.dmg": "",
	} {
		if got := appNameFrom(file); got != want {
			t.Errorf("%s = %q, want %q", file, got, want)
		}
	}
}

func TestFindsTheSystemsAppStore(t *testing.T) {
	sandbox(t)
	data := t.TempDir()
	t.Setenv("XDG_DATA_DIRS", data)
	if s := systemStore(); s != nil && strings.HasPrefix(s.path, data) {
		t.Errorf("found %v", s)
	}
	os.MkdirAll(filepath.Join(data, "applications"), 0o755)
	p := filepath.Join(data, "applications", "org.kde.discover.desktop")
	os.WriteFile(p, []byte("[Desktop Entry]\nType=Application\nName=Discover\nExec=plasma-discover\n"), 0o644)
	if s := storeIn([]string{data}); s == nil || s.Name != "Discover" || s.path != p {
		t.Errorf("store = %+v", s)
	}
}

// Beeper's AppImage has no "AI\x02" marker; what follows the ELF runtime
// (a squashfs or DwarFS image) still gives it away.
func TestAppImagesWithoutTheMarker(t *testing.T) {
	elf := func(payload string) string {
		h := make([]byte, 128)
		copy(h, "\x7fELF\x02\x01\x01")
		h[0x28] = 64             // section headers start at 64
		h[0x3a], h[0x3c] = 64, 1 // one header of 64 bytes: the ELF ends at 128
		return string(h) + payload + strings.Repeat("x", 64)
	}
	for name, tc := range map[string]struct {
		content string
		want    int
	}{
		"squashfs after the runtime": {elf("hsqs"), 2},
		"DwarFS after the runtime":   {elf("DWARFS"), 2},
		"a plain program":            {elf("\x00\x00\x00\x00"), 0},
	} {
		p := filepath.Join(t.TempDir(), "App.AppImage")
		os.WriteFile(p, []byte(tc.content), 0o755)
		if got := appimageType(p); got != tc.want {
			t.Errorf("%s: type %d, want %d", name, got, tc.want)
		}
	}
}
