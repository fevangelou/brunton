package main

// User-scoped systemd service for the Brunton web GUI:
//   brunton service install|uninstall|status
// Writes ~/.config/systemd/user/brunton-gui.service and drives
// systemctl --user. Requires a running user systemd session.

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
)

const guiUnitName = "brunton-gui.service"

func guiUnitPath() string {
	return filepath.Join(homeDir(), ".config", "systemd", "user", guiUnitName)
}

func systemctlUser(args ...string) error {
	cmd := exec.Command("systemctl", append([]string{"--user"}, args...)...)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return cmd.Run()
}

func cmdService(action string, port int) {
	if _, err := exec.LookPath("systemctl"); err != nil {
		die("systemd user services unavailable: systemctl not found (non-systemd distro?)")
	}
	if !dirExists(fmt.Sprintf("/run/user/%d", os.Getuid())) {
		die("no running user systemd session (/run/user/%d missing); run from a logged-in desktop session", os.Getuid())
	}
	switch action {
	case "install":
		exe, err := os.Executable()
		if err != nil {
			die("%v", err)
		}
		if real, err := filepath.EvalSymlinks(exe); err == nil {
			exe = real
		}
		unit := fmt.Sprintf(`[Unit]
Description=Brunton web GUI (user service)
Documentation=https://brunton.nuevvo.com

[Service]
ExecStart=%s gui --port %d --no-open
Restart=on-failure
RestartSec=3

[Install]
WantedBy=default.target
`, exe, port)
		path := guiUnitPath()
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			die("%v", err)
		}
		if err := os.WriteFile(path, []byte(unit), 0o644); err != nil {
			die("cannot write unit: %v", err)
		}
		if err := systemctlUser("daemon-reload"); err != nil {
			die("systemctl --user daemon-reload failed: %v", err)
		}
		if err := systemctlUser("enable", "--now", guiUnitName); err != nil {
			die("systemctl --user enable --now failed: %v", err)
		}
		info("Installed and started %s", path)
		info("First visit (sets the session cookie): http://127.0.0.1:%d/?token=%s", port, guiToken())
		info("After that the PWA/browser works at plain http://127.0.0.1:%d/", port)
		info("Note: user services run while you are logged in; for headless persistence:")
		info("  loginctl enable-linger %s", os.Getenv("USER"))
		if jsonMode {
			jsonResult = map[string]any{"installed": true, "unit": path, "port": port}
		}
	case "uninstall", "remove":
		_ = systemctlUser("disable", "--now", guiUnitName)
		if err := os.Remove(guiUnitPath()); err != nil && !os.IsNotExist(err) {
			die("cannot remove unit: %v", err)
		}
		_ = systemctlUser("daemon-reload")
		info("Removed %s", guiUnitName)
		if jsonMode {
			jsonResult = map[string]any{"removed": guiUnitName}
		}
	case "status":
		_ = systemctlUser("status", guiUnitName, "--no-pager")
	default:
		die("unknown service action '%s' (use install, uninstall or status)", action)
	}
}
