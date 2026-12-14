<p>
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/images/logo/svg/brunton-full-color-white.svg">
    <img alt="Brunton: install anything. no root. cli / tui / web" src="docs/images/logo/svg/brunton-full-color.svg" width="800">
  </picture>
</p>

# Brunton

**Latest Version:** **v1.0**, released on December 14, 2026 ([CHANGELOG](CHANGELOG.md))

Install AppImages and portable app bundles as proper **Linux** desktop apps, with one command and no root. Give **Brunton** a file, a link or just a name, and the app gets its menu entry, icon and terminal command, and can be updated or removed cleanly.

**Brunton** ships as a single static binary with three faces: a **command line**, a **terminal UI** and a **web UI** you can install as a desktop app. It handles **AppImage**, **tar.gz**, **tar.xz** and **zip**, and searches about 15,000 apps across three catalogs.

```bash
brunton ~/Downloads/Some-App-x86_64.AppImage      # a file you downloaded
brunton add https://example.com/Some-App.tar.gz   # a link
brunton add obsidian                              # a name from the catalogs
```

---

## Quick Install (Linux)

Download the static binary for your computer into `~/.local/bin`. No `sudo` needed:

### Intel / AMD (`x86_64`)
```bash
mkdir -p ~/.local/bin && curl -fsSL -o ~/.local/bin/brunton https://github.com/fevangelou/brunton/releases/latest/download/brunton-linux-amd64 && chmod +x ~/.local/bin/brunton
```

### ARM (`aarch64` / `arm64`)
```bash
mkdir -p ~/.local/bin && curl -fsSL -o ~/.local/bin/brunton https://github.com/fevangelou/brunton/releases/latest/download/brunton-linux-arm64 && chmod +x ~/.local/bin/brunton
```

Then run it the way you like:
```bash
brunton --help    # command line
brunton ui        # terminal UI
brunton gui       # web UI, opens in your browser
```

If your shell says `brunton: command not found`, log out and back in. Many distributions add `~/.local/bin` to your `PATH` at login, once the folder exists. If yours does not, add `export PATH="$HOME/.local/bin:$PATH"` to your shell's startup file.

### Keeping Brunton up to date
```bash
brunton self-update
```
This downloads the latest release, verifies its SHA-256 checksum, makes sure it runs, and only then replaces the old binary. The web UI and the terminal UI tell you when a new version is out and can update it for you.

*(To build from source with Go 1.24.2+: `git clone https://github.com/fevangelou/brunton && cd brunton && make`.)*

---

## Why Brunton?

An AppImage is a great way to ship an app and an awkward way to own one. It sits in `~/Downloads` with no icon and no menu entry, `myapp://` links don't open it, and updating means hunting for the next file. Apps shipped as plain archives, like Android Studio, are worse: you unpack them, find the launcher and write the desktop entry yourself.

**Brunton** solves this with:
- **Real desktop integration:** menu entry, icons in every size the app ships, link and file type handlers, and a command in `~/.local/bin`.
- **No root, ever:** everything lives in your home folder. No system files are touched, and removing an app leaves nothing behind except your own settings.
- **More than AppImages:** `tar.gz`, `tar.xz` and `zip` bundles get the same treatment, even when they ship no icon or desktop entry of their own.
- **Updates that make sense:** Brunton works out how each app updates (by itself, through Brunton, or by hand), and can update everything at once.
- **Zero runtime dependencies:** a single static Go binary that runs on any Linux distribution.

---

## Supported Linux Distributions

<table>
  <tr>
    <td align="center" width="150">
      <picture><source media="(prefers-color-scheme: dark)" srcset="docs/images/distros/ubuntu-white.svg"><img src="docs/images/distros/ubuntu.svg" width="48" height="48" alt="Ubuntu"></picture><br>
      <strong>Ubuntu</strong>
    </td>
    <td align="center" width="150">
      <picture><source media="(prefers-color-scheme: dark)" srcset="docs/images/distros/debian-white.svg"><img src="docs/images/distros/debian.svg" width="48" height="48" alt="Debian"></picture><br>
      <strong>Debian</strong>
    </td>
    <td align="center" width="150">
      <picture><source media="(prefers-color-scheme: dark)" srcset="docs/images/distros/linuxmint-white.svg"><img src="docs/images/distros/linuxmint.svg" width="48" height="48" alt="Linux Mint"></picture><br>
      <strong>Linux Mint</strong>
    </td>
    <td align="center" width="150">
      <picture><source media="(prefers-color-scheme: dark)" srcset="docs/images/distros/popos-white.svg"><img src="docs/images/distros/popos.svg" width="48" height="48" alt="Pop!_OS"></picture><br>
      <strong>Pop!_OS</strong>
    </td>
    <td align="center" width="150">
      <picture><source media="(prefers-color-scheme: dark)" srcset="docs/images/distros/zorin-white.svg"><img src="docs/images/distros/zorin.svg" width="48" height="48" alt="Zorin OS"></picture><br>
      <strong>Zorin OS</strong>
    </td>
  </tr>
  <tr>
    <td align="center" width="150">
      <picture><source media="(prefers-color-scheme: dark)" srcset="docs/images/distros/elementary-white.svg"><img src="docs/images/distros/elementary.svg" width="48" height="48" alt="elementary OS"></picture><br>
      <strong>elementary OS</strong>
    </td>
    <td align="center" width="150">
      <picture><source media="(prefers-color-scheme: dark)" srcset="docs/images/distros/kdeneon-white.svg"><img src="docs/images/distros/kdeneon.svg" width="48" height="48" alt="KDE neon"></picture><br>
      <strong>KDE neon</strong>
    </td>
    <td align="center" width="150">
      <picture><source media="(prefers-color-scheme: dark)" srcset="docs/images/distros/mxlinux-white.svg"><img src="docs/images/distros/mxlinux.svg" width="48" height="48" alt="MX Linux"></picture><br>
      <strong>MX Linux</strong>
    </td>
    <td align="center" width="150">
      <picture><source media="(prefers-color-scheme: dark)" srcset="docs/images/distros/deepin-white.svg"><img src="docs/images/distros/deepin.svg" width="48" height="48" alt="deepin"></picture><br>
      <strong>deepin</strong>
    </td>
    <td align="center" width="150">
      <picture><source media="(prefers-color-scheme: dark)" srcset="docs/images/distros/fedora-white.svg"><img src="docs/images/distros/fedora.svg" width="48" height="48" alt="Fedora"></picture><br>
      <strong>Fedora</strong>
    </td>
  </tr>
  <tr>
    <td align="center" width="150">
      <picture><source media="(prefers-color-scheme: dark)" srcset="docs/images/distros/redhat-white.svg"><img src="docs/images/distros/redhat.svg" width="48" height="48" alt="RHEL"></picture><br>
      <strong>RHEL</strong>
    </td>
    <td align="center" width="150">
      <picture><source media="(prefers-color-scheme: dark)" srcset="docs/images/distros/rockylinux-white.svg"><img src="docs/images/distros/rockylinux.svg" width="48" height="48" alt="Rocky Linux"></picture><br>
      <strong>Rocky Linux</strong>
    </td>
    <td align="center" width="150">
      <picture><source media="(prefers-color-scheme: dark)" srcset="docs/images/distros/almalinux-white.svg"><img src="docs/images/distros/almalinux.svg" width="48" height="48" alt="AlmaLinux"></picture><br>
      <strong>AlmaLinux</strong>
    </td>
    <td align="center" width="150">
      <picture><source media="(prefers-color-scheme: dark)" srcset="docs/images/distros/centos-white.svg"><img src="docs/images/distros/centos.svg" width="48" height="48" alt="CentOS Stream"></picture><br>
      <strong>CentOS Stream</strong>
    </td>
    <td align="center" width="150">
      <picture><source media="(prefers-color-scheme: dark)" srcset="docs/images/distros/opensuse-white.svg"><img src="docs/images/distros/opensuse.svg" width="48" height="48" alt="openSUSE"></picture><br>
      <strong>openSUSE</strong>
    </td>
  </tr>
  <tr>
    <td align="center" width="150">
      <picture><source media="(prefers-color-scheme: dark)" srcset="docs/images/distros/archlinux-white.svg"><img src="docs/images/distros/archlinux.svg" width="48" height="48" alt="Arch Linux"></picture><br>
      <strong>Arch Linux</strong>
    </td>
    <td align="center" width="150">
      <picture><source media="(prefers-color-scheme: dark)" srcset="docs/images/distros/manjaro-white.svg"><img src="docs/images/distros/manjaro.svg" width="48" height="48" alt="Manjaro"></picture><br>
      <strong>Manjaro</strong>
    </td>
    <td align="center" width="150">
      <picture><source media="(prefers-color-scheme: dark)" srcset="docs/images/distros/endeavouros-white.svg"><img src="docs/images/distros/endeavouros.svg" width="48" height="48" alt="EndeavourOS"></picture><br>
      <strong>EndeavourOS</strong>
    </td>
    <td align="center" width="150">
      <picture><source media="(prefers-color-scheme: dark)" srcset="docs/images/distros/garudalinux-white.svg"><img src="docs/images/distros/garudalinux.svg" width="48" height="48" alt="Garuda Linux"></picture><br>
      <strong>Garuda Linux</strong>
    </td>
    <td align="center" width="150">
      <picture><source media="(prefers-color-scheme: dark)" srcset="docs/images/distros/cachyos-white.svg"><img src="docs/images/distros/cachyos.svg" width="48" height="48" alt="CachyOS"></picture><br>
      <strong>CachyOS</strong>
    </td>
  </tr>
  <tr>
    <td align="center" width="150">
      <picture><source media="(prefers-color-scheme: dark)" srcset="docs/images/distros/omarchy-white.svg"><img src="docs/images/distros/omarchy.svg" width="48" height="48" alt="Omarchy"></picture><br>
      <strong>Omarchy</strong>
    </td>
    <td align="center" width="150">
      <picture><source media="(prefers-color-scheme: dark)" srcset="docs/images/distros/steamdeck-white.svg"><img src="docs/images/distros/steamdeck.svg" width="48" height="48" alt="SteamOS"></picture><br>
      <strong>SteamOS</strong>
    </td>
    <td align="center" width="150">
      <picture><source media="(prefers-color-scheme: dark)" srcset="docs/images/distros/voidlinux-white.svg"><img src="docs/images/distros/voidlinux.svg" width="48" height="48" alt="Void Linux"></picture><br>
      <strong>Void Linux</strong>
    </td>
    <td align="center" width="150">
      <picture><source media="(prefers-color-scheme: dark)" srcset="docs/images/distros/gentoo-white.svg"><img src="docs/images/distros/gentoo.svg" width="48" height="48" alt="Gentoo"></picture><br>
      <strong>Gentoo</strong>
    </td>
    <td align="center" width="150">
      <picture><source media="(prefers-color-scheme: dark)" srcset="docs/images/distros/slackware-white.svg"><img src="docs/images/distros/slackware.svg" width="48" height="48" alt="Slackware"></picture><br>
      <strong>Slackware</strong>
    </td>
  </tr>
</table>

Brunton relies only on [freedesktop.org](https://www.freedesktop.org) standards, not on any distribution's tools. It is developed and tested on Ubuntu; the others follow the same standards, and [reports](https://github.com/fevangelou/brunton/issues) are welcome.

**Desktops:** GNOME, KDE Plasma, XFCE, Cinnamon, MATE, LXQt, LXDE, Budgie, Pantheon and Deepin, on Wayland or X11. Tiling window managers such as Hyprland, Sway and i3 work too: launchers like Walker, rofi, wofi and fuzzel pick up the menu entries, and dmenu finds the commands.

See [Requirements](#requirements) for notes on Alpine, NixOS and FUSE.

---

## Features

### What it installs
| Format | What you get |
| :--- | :--- |
| **AppImage** (type 1 and 2) | The app as a single file, with its own icons, menu entry and link handlers |
| **tar.gz**, **tar.xz**, **zip** | The unpacked app. Brunton finds its launcher, name, version and icon, and writes a menu entry if there is none |
| **Command-line tools and SDKs** (Google catalog) | The files, with their commands linked in `~/.local/bin` |

### Where it finds apps
| Catalog | Apps | What it is |
| :--- | :--- | :--- |
| `official` | ~4,900 | [appimage.github.io](https://appimage.github.io): AppImages from their own developers, checked automatically |
| `google` | 10 | Built into Brunton: Google's portable Linux downloads, always resolved to the latest version |
| `am` | ~10,500 | [AM](https://github.com/ivan-hc/AM), the community database behind [Portable Linux Apps](https://portable-linux-apps.github.io). Builds may be unofficial, and are labeled as such |

The `google` catalog has Antigravity, Antigravity IDE, Android Studio, Chrome for Testing, Chromium, Flutter, the Dart SDK, Android platform tools (`adb`, `fastboot`), Android command-line tools and the Google Cloud SDK.

When the same name is in several catalogs, choose one with `am:android-studio` or `--source=google`. Before installing by name, Brunton shows the app's details and the exact download link, and asks first.

### Three ways to use it
- **Command line:** every feature, with `--json` output for scripts.
- **Terminal UI** (`brunton ui`): browse, search, install, update and remove with the keyboard, also over SSH.
- **Web UI** (`brunton gui`): the same in your browser, following your light or dark theme. Install it as a desktop app from its footer, and let Brunton start at login so it is always ready.

### Safe by design
- Downloads are fingerprinted with SHA-256, so identical files are never reinstalled by accident.
- Archives are unpacked with guards against files or links that try to escape their folder.
- Community install scripts are only read for their download link, never run.
- The web UI answers only to your own computer, and needs a private token.
- New versions replace old ones in one step, so a failed download never leaves you with a broken app.

---

## How Apps Are Updated

`brunton ls` shows how each app gets new versions:

| `UPDATE` | Meaning |
| :--- | :--- |
| `self` | The app has its own updater (e.g. `electron-updater`) |
| `zsync` | The app supports delta updates through [AppImageUpdate](https://github.com/AppImageCommunity/AppImageUpdate) |
| `manual` | No updater found inside the app |

Whatever the value, `brunton update <app>` can fetch a new version for any app installed from a link or a catalog. It looks for the latest GitHub release, the vendor's download page, the app's catalog entry or its update feed. If a check fails, Brunton says so instead of claiming the app is current.

```bash
brunton update obsidian                    # one app
brunton update --all                       # everything, with a summary at the end
brunton add ~/Downloads/App-2.0.AppImage   # or bring a newer file yourself
```

A newer file of an installed app replaces it in place: same menu entry, same command, your settings untouched.

---

## Requirements

- **Linux** on `x86_64` (`amd64`) or `arm64` (`aarch64`). The `arm64` build is cross-compiled and has had less testing.
- **Runtime dependencies:** none. `update-desktop-database`, `gtk-update-icon-cache` and `desktop-file-validate` are used if present, and most desktops have them. `tar.xz` files need `tar` and `xz`.
- **Running AppImages** may need `libfuse2` on your system. Installing them with Brunton does not.
- **Alpine (musl):** Brunton runs, but most AppImages need a glibc compatibility layer.
- **NixOS:** Brunton runs, but AppImages need `programs.appimage.enable`.
- **Starting at login** (`brunton service`) needs systemd.

---

## Usage Guide

The [CLI guide](CLI-GUIDE.md) covers every command in detail.

### Commands
| Command | What it does |
| :--- | :--- |
| `brunton <file>` | Install a local file (short for `add`) |
| `brunton add <file, link or name>` | Install from a file, a link or a catalog. Also `install` |
| `brunton search <query>` | Search the catalogs |
| `brunton ls` | List installed apps and how they update. Also `list` |
| `brunton info <app>` | Everything about an installed app, or a catalog entry and its source. Also `show` |
| `brunton update <app>` | Update one app. Also `upgrade` |
| `brunton update --all` | Update every app |
| `brunton rm <app>` | Remove an app, keeping your settings. Also `remove`, `del`, `delete`, `uninstall` |
| `brunton refresh` | Refresh the catalogs now (they refresh daily). Also `sync` |
| `brunton ui` | Open the terminal UI |
| `brunton gui` | Open the web UI at `http://127.0.0.1:9999` |
| `brunton service <action>` | Run the web UI in the background: `install`, `restart`, `status`, `uninstall` |
| `brunton self-update` | Update Brunton itself |
| `brunton self-uninstall` | Remove Brunton itself, keeping your apps |

### Options
| Option | Description |
| :--- | :--- |
| `--yes` | Don't ask before installing by name |
| `--force` | Reinstall even if the same file is already installed |
| `--source <catalog>` | Use one catalog: `official`, `google` or `am` |
| `--refresh` | Refresh the catalogs before searching |
| `--check` | With `self-update`: only check for a new version |
| `--port <number>` | Port for `gui` and `service install` (default: `9999`) |
| `--no-open` | With `gui`: don't open a browser |
| `--json` | Machine-readable output |
| `--version`, `--help` | Show the version or the help |

### Terminal UI keys
| Key | Action |
| :--- | :--- |
| `↑`/`↓` or `j`/`k` | Move |
| `Enter` | Show details |
| `/` | Search the catalogs |
| `i` | Install (in an app's details) |
| `u` / `U` | Update the selected app / all apps |
| `x` | Remove |
| `b` | Update Brunton, when a new version is out |
| `Ctrl+R` | Refresh the catalogs (in search) |
| `Esc` / `q` | Back / quit |

### Environment variables
| Variable | Description |
| :--- | :--- |
| `GITHUB_TOKEN` | Raises GitHub's limit on release checks. `GH_TOKEN` works too |
| `BRUNTON_NO_UPDATE_CHECK` | Set to `1` to stop the daily check for new Brunton versions |
| `NO_COLOR` | Turns off colors |

### Where things go
| What | Where |
| :--- | :--- |
| Apps and their records | `~/.local/share/brunton/<app>/` |
| Menu entries | `~/.local/share/applications/` |
| Icons | `~/.local/share/icons/hicolor/` |
| Commands | `~/.local/bin/` |
| Catalog cache | `~/.cache/brunton/` |
| Web UI token | `~/.config/brunton/` |

### Removing Brunton
```bash
brunton service uninstall   # only if you set it to start at login
brunton self-uninstall
```
The apps you installed stay and keep working.

---

## Feedback & Issues

Found a bug, have an idea, or an app that won't install? Please use the repository's [GitHub Issues](https://github.com/fevangelou/brunton/issues) for all feedback, bug reports, feature requests and questions. Search the [existing issues](https://github.com/fevangelou/brunton/issues?q=is%3Aissue) first; if yours is already there, add your details or a 👍 to it.

A good bug report includes:
- Your Linux distribution and version, desktop environment, architecture (`x86_64` / `arm64`), and the output of `brunton --version`.
- The app you were installing, with its download link or catalog name.
- The command you ran and its full output, or a screenshot if it happened in the terminal UI or the web UI.
- What you expected and what happened instead.

[Open a new issue](https://github.com/fevangelou/brunton/issues/new)

---

## Third-Party Software

**Brunton** is built in pure Go (`CGO_ENABLED=0`). Everything except the terminal UI uses only Go's standard library. It includes:

- **Terminal UI:**
  - [charmbracelet/bubbletea](https://github.com/charmbracelet/bubbletea): Elm-architecture terminal UI framework
  - [charmbracelet/bubbles](https://github.com/charmbracelet/bubbles): text input and spinner components
  - [charmbracelet/lipgloss](https://github.com/charmbracelet/lipgloss): terminal styling and layout
- **Web UI fonts** ([SIL Open Font License](web/fonts)):
  - [Archivo](https://github.com/Omnibus-Type/Archivo)
  - [IBM Plex Mono](https://github.com/IBM/plex)

The distribution logos on this page come from [Simple Icons](https://simpleicons.org). All product names and logos belong to their owners.

---

## License

Brunton is released under the [GNU General Public License v3.0 (GPL-3.0)](LICENSE).

## Credits

Made by [Nuevvo](https://nuevvo.com). Follow Nuevvo on [X](https://x.com/nuevvo) and [Facebook](https://www.facebook.com/nuevvo).

Copyright © 2010 - 2026 Nuevvo Webware P.C.
