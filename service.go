package main

// User-scoped systemd service for the Brunton web GUI:
//   brunton service install|uninstall|status
// Writes ~/.config/systemd/user/brunton-gui.service and drives
// systemctl --user. Requires a running user systemd session.

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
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

// serviceState is what the web GUI needs to know to offer autostart.
type serviceState struct {
	Supported bool `json:"supported"` // a user systemd session is available
	Enabled   bool `json:"enabled"`   // starts at login
	Active    bool `json:"active"`    // running now
}

// serviceUnsupported explains why user services cannot work here, or "".
func serviceUnsupported() string {
	if _, err := exec.LookPath("systemctl"); err != nil {
		return "systemd user services unavailable: systemctl not found (non-systemd distro?)"
	}
	if !dirExists(fmt.Sprintf("/run/user/%d", os.Getuid())) {
		return fmt.Sprintf("no running user systemd session (/run/user/%d missing); run from a logged-in desktop session", os.Getuid())
	}
	return ""
}

func getServiceState() serviceState {
	if serviceUnsupported() != "" {
		return serviceState{}
	}
	is := func(what string) bool {
		return exec.Command("systemctl", "--user", "--quiet", what, guiUnitName).Run() == nil
	}
	return serviceState{Supported: true, Enabled: is("is-enabled"), Active: is("is-active")}
}

func guiUnit(exe string, port int) string {
	quoted := `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`, `%`, `%%`, `$`, `$$`).Replace(exe) + `"`
	return fmt.Sprintf(`[Unit]
Description=Brunton web GUI (user service)
Documentation=https://brunton.nuevvo.com

[Service]
ExecStart=%s gui --port %d --no-open
Restart=on-failure
RestartSec=3

[Install]
WantedBy=default.target
`, quoted, port)
}

// enableGUIService writes the unit and enables it for the next login,
// without starting it now.
func enableGUIService(port int) error {
	if why := serviceUnsupported(); why != "" {
		return errors.New(why)
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	if real, err := filepath.EvalSymlinks(exe); err == nil {
		exe = real
	}
	path := guiUnitPath()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(path, []byte(guiUnit(exe, port)), 0o644); err != nil {
		return fmt.Errorf("cannot write unit: %v", err)
	}
	if err := systemctlUser("daemon-reload"); err != nil {
		return fmt.Errorf("systemctl --user daemon-reload failed: %v", err)
	}
	if err := systemctlUser("enable", guiUnitName); err != nil {
		return fmt.Errorf("systemctl --user enable failed: %v", err)
	}
	return nil
}

func cmdService(action string, port int) {
	if why := serviceUnsupported(); why != "" {
		die("%s", why)
	}
	switch action {
	case "install":
		if err := enableGUIService(port); err != nil {
			die("%v", err)
		}
		if err := systemctlUser("start", guiUnitName); err != nil {
			die("systemctl --user start failed: %v", err)
		}
		path := guiUnitPath()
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
