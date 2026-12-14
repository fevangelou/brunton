package main

// Self-update for the standalone binary: "brunton self-update" (same design
// as dbtop). A small manifest on the project site names the latest version,
// the download and its SHA-256; the binary is verified, test-run and swapped
// in atomically. Packaged installs are left to the package manager.

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

const updateManifestURL = projectURL + "/updates/latest.json"

type updateManifest struct {
	Version     string            `json:"version"`
	ReleaseDate string            `json:"release_date"`
	URL         string            `json:"url"`
	Assets      map[string]string `json:"assets"` // by GOOS-GOARCH
	SHA256      map[string]string `json:"sha256"`
}

// fetchUpdateManifest reads the manifest; cached allows a copy up to a day
// old (background checks), otherwise it always asks the site.
func fetchUpdateManifest(cached bool) (*updateManifest, error) {
	var data []byte
	var err error
	if cached {
		data, err = fetchCached(updateManifestURL, "brunton-latest.json", false)
	} else {
		data, err = fetchURLBytes(updateManifestURL)
	}
	if err != nil {
		return nil, err
	}
	var m updateManifest
	if err := json.Unmarshal(data, &m); err != nil || m.Version == "" {
		return nil, fmt.Errorf("malformed update information")
	}
	m.Version = strings.TrimPrefix(m.Version, "v")
	return &m, nil
}

func isNewerVersion(remote, current string) bool {
	parse := func(v string) (out [3]int) {
		v, _, _ = strings.Cut(strings.TrimPrefix(strings.TrimSpace(v), "v"), "-")
		for i, p := range strings.SplitN(v, ".", 4) {
			if i < 3 {
				out[i], _ = strconv.Atoi(p)
			}
		}
		return out
	}
	r, c := parse(remote), parse(current)
	for i := range r {
		if r[i] != c[i] {
			return r[i] > c[i]
		}
	}
	return false
}

// cannotSelfUpdate explains why the binary at exe must not be replaced, or "".
func cannotSelfUpdate(exe string) string {
	for _, dir := range []string{"/usr/bin/", "/usr/sbin/", "/bin/", "/nix/", "/gnu/"} {
		if strings.HasPrefix(exe, dir) {
			return "Brunton was installed by your package manager (" + exe + "); update it from there"
		}
	}
	tmp, err := os.CreateTemp(filepath.Dir(exe), ".brunton-update-*")
	if err != nil {
		return filepath.Dir(exe) + " is not writable by you; download the new version there by hand"
	}
	tmp.Close()
	_ = os.Remove(tmp.Name())
	return ""
}

func ownExecutable() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	return filepath.EvalSymlinks(exe)
}

// applyUpdate downloads the build for this machine next to exe, verifies it
// and renames it into place. On any error exe is untouched.
func applyUpdate(m *updateManifest, exe string) error {
	key := runtime.GOOS + "-" + runtime.GOARCH
	src := m.Assets[key]
	if src == "" {
		return fmt.Errorf("version %s has no build for %s", m.Version, key)
	}
	if !strings.HasPrefix(src, "https://") {
		return fmt.Errorf("refusing a download that is not https: %s", src)
	}
	want := strings.ToLower(strings.TrimSpace(m.SHA256[key]))
	if want == "" {
		return fmt.Errorf("the update information has no checksum for %s", key)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, src, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "brunton/"+version)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return fmt.Errorf("download failed: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("download failed: HTTP %s", resp.Status)
	}
	tmp, err := os.CreateTemp(filepath.Dir(exe), ".brunton-update-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name()) // gone already after a successful rename
	h := sha256.New()
	_, err = io.Copy(io.MultiWriter(tmp, h), io.LimitReader(resp.Body, 200<<20))
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return fmt.Errorf("download failed: %v", err)
	}
	if got := hex.EncodeToString(h.Sum(nil)); got != want {
		return fmt.Errorf("SHA-256 mismatch, download rejected (got %s, want %s)", got, want)
	}
	if err := os.Chmod(tmp.Name(), 0o755); err != nil {
		return err
	}
	// a build that cannot start here must never replace one that can
	out, err := exec.CommandContext(ctx, tmp.Name(), "--version").Output()
	if err != nil || strings.TrimSpace(string(out)) != "brunton "+m.Version {
		return fmt.Errorf("the downloaded version does not run on this computer; keeping %s", version)
	}
	return os.Rename(tmp.Name(), exe)
}

type updateState struct {
	Current   string `json:"current"`
	Latest    string `json:"latest"`
	Available bool   `json:"available"`
	Notes     string `json:"notes,omitempty"`   // release page
	Blocked   string `json:"blocked,omitempty"` // why it cannot update itself
}

// updateStatus is the quiet check behind the notices in the web and terminal
// UIs. Failures just mean no notice. BRUNTON_NO_UPDATE_CHECK=1 turns it off.
func updateStatus(cached bool) updateState {
	st := updateState{Current: version, Latest: version}
	if os.Getenv("BRUNTON_NO_UPDATE_CHECK") != "" {
		return st
	}
	m, err := fetchUpdateManifest(cached)
	if err != nil || !isNewerVersion(m.Version, version) {
		return st
	}
	st.Latest, st.Available, st.Notes = m.Version, true, m.URL
	if exe, err := ownExecutable(); err == nil {
		st.Blocked = cannotSelfUpdate(exe)
	}
	return st
}

// cmdSelfUpdate updates the running binary. With restart, a running
// background service is moved to the new version too (the web GUI restarts
// itself instead: it is that service).
func cmdSelfUpdate(check, restart bool) {
	m, err := fetchUpdateManifest(false)
	if err != nil {
		die("cannot check for a new version: %v", err)
	}
	newer := isNewerVersion(m.Version, version)
	jsonResult = map[string]any{"status": "current", "version": version, "latest": m.Version}
	if !newer {
		info("Brunton %s is the latest version.", version)
		return
	}
	if check {
		jsonResult = map[string]any{"status": "available", "version": version, "latest": m.Version}
		info("Brunton %s is available (you have %s): %s", m.Version, version, m.URL)
		info("Update with: brunton self-update")
		return
	}
	exe, err := ownExecutable()
	if err != nil {
		die("cannot locate the running executable: %v", err)
	}
	if why := cannotSelfUpdate(exe); why != "" {
		die("Brunton %s is available, but %s", m.Version, why)
	}
	info("Updating Brunton %s → %s …", version, m.Version)
	if err := applyUpdate(m, exe); err != nil {
		die("%v", err)
	}
	jsonResult = map[string]any{"status": "updated", "version": m.Version, "latest": m.Version}
	info("Brunton is now %s (%s). What changed: %s", m.Version, exe, m.URL)
	if restart && serviceRuns(exe) && getServiceState().Active {
		if err := systemctlUser("restart", guiUnitName); err != nil {
			info("  warning: could not restart the background service; run: brunton service restart")
		} else {
			info("Restarted the background service.")
		}
	}
}
