package main

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestIsNewerVersion(t *testing.T) {
	for _, tc := range []struct {
		remote, current string
		want            bool
	}{
		{"1.1", "1.0", true}, {"v1.0.1", "1.0", true}, {"2.0", "1.9", true}, {"1.10", "1.9", true},
		{"1.0", "1.0", false}, {"1.0.0", "1.0", false}, {"0.9", "1.0", false}, {"", "1.0", false}, {"junk", "1.0", false},
	} {
		if got := isNewerVersion(tc.remote, tc.current); got != tc.want {
			t.Errorf("isNewerVersion(%q, %q) = %v", tc.remote, tc.current, got)
		}
	}
}

const newBinary = "#!/bin/sh\necho brunton 9.0\n"

func manifestFor(body, sha, url string) string {
	if sha == "" {
		sum := sha256.Sum256([]byte(body))
		sha = hex.EncodeToString(sum[:])
	}
	key := runtime.GOOS + "-" + runtime.GOARCH
	return fmt.Sprintf(`{"version":"9.0","release_date":"2027-01-01","url":"https://x.test/notes","assets":{%q:%q},"sha256":{%q:%q}}`, key, url, key, sha)
}

func TestSelfUpdateReplacesTheBinary(t *testing.T) {
	const url = "https://x.test/brunton"
	for name, tc := range map[string]struct {
		body, sha, url string
		wantErr        string
	}{
		"good":                  {body: newBinary, url: url},
		"tampered download":     {body: newBinary, sha: strings.Repeat("0", 64), url: url, wantErr: "SHA-256"},
		"no checksum":           {body: newBinary, sha: " ", url: url, wantErr: "checksum"},
		"not https":             {body: newBinary, url: "http://x.test/brunton", wantErr: "https"},
		"new binary won't run":  {body: "#!/bin/sh\nexit 1\n", url: url, wantErr: "does not run"},
		"wrong version inside":  {body: "#!/bin/sh\necho brunton 8.0\n", url: url, wantErr: "does not run"},
		"missing download file": {body: newBinary, url: "https://x.test/gone", wantErr: "404"},
	} {
		t.Run(name, func(t *testing.T) {
			fakeHTTP(t, map[string]string{updateManifestURL: manifestFor(tc.body, tc.sha, tc.url), url: tc.body, "http://x.test/brunton": tc.body}, 404)
			dir := t.TempDir()
			exe := filepath.Join(dir, "brunton")
			os.WriteFile(exe, []byte("old"), 0o755)
			m, err := fetchUpdateManifest(false)
			if err != nil {
				t.Fatal(err)
			}
			err = applyUpdate(m, exe)
			got, _ := os.ReadFile(exe)
			if tc.wantErr == "" {
				if err != nil || string(got) != tc.body {
					t.Fatalf("err %v, binary %q", err, got)
				}
				if st, _ := os.Stat(exe); st.Mode().Perm() != 0o755 {
					t.Errorf("mode = %v", st.Mode())
				}
			} else if err == nil || !strings.Contains(err.Error(), tc.wantErr) || string(got) != "old" {
				t.Fatalf("err %v (want %q), binary %q (want it untouched)", err, tc.wantErr, got)
			}
			if left, _ := os.ReadDir(dir); len(left) != 1 {
				t.Errorf("temp files left behind: %v", left)
			}
		})
	}
}

func TestPackagedBinariesAreLeftToThePackageManager(t *testing.T) {
	for _, p := range []string{"/usr/bin/brunton", "/bin/brunton", "/nix/store/x/bin/brunton"} {
		if why := cannotSelfUpdate(p); !strings.Contains(why, "package manager") {
			t.Errorf("%s: %q", p, why)
		}
	}
	dir := t.TempDir()
	if why := cannotSelfUpdate(filepath.Join(dir, "brunton")); why != "" {
		t.Errorf("writable folder refused: %s", why)
	}
	os.Chmod(dir, 0o555)
	defer os.Chmod(dir, 0o755)
	if why := cannotSelfUpdate(filepath.Join(dir, "brunton")); os.Getuid() != 0 && !strings.Contains(why, "not writable") {
		t.Errorf("read-only folder: %q", why)
	}
}

func TestBackgroundUpdateCheckCanBeTurnedOff(t *testing.T) {
	sandbox(t)
	fakeHTTP(t, map[string]string{updateManifestURL: manifestFor(newBinary, "", "https://x.test/b")}, 404)
	if st := updateStatus(true); !st.Available || st.Latest != "9.0" {
		t.Errorf("status = %+v, want 9.0 available", st)
	}
	t.Setenv("BRUNTON_NO_UPDATE_CHECK", "1")
	if st := updateStatus(true); st.Available {
		t.Errorf("checked although turned off: %+v", st)
	}
}

// Two copies of Brunton can exist; updating one must not restart the other.
func TestServiceRestartOnlyForTheUpdatedCopy(t *testing.T) {
	sandbox(t)
	if serviceRuns("/a b/brunton") {
		t.Error("no unit installed")
	}
	os.MkdirAll(filepath.Dir(guiUnitPath()), 0o755)
	os.WriteFile(guiUnitPath(), []byte(guiUnit("/a b/brunton", 9999)), 0o644)
	if !serviceRuns("/a b/brunton") || serviceRuns("/other/brunton") || serviceRuns("/a b/brunton2") {
		t.Error("serviceRuns does not match the unit's program")
	}
}
