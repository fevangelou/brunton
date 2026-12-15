<p>
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/images/logo/svg/brunton-full-color-white.svg">
    <img alt="Brunton: install anything. no root. cli / tui / web" src="docs/images/logo/svg/brunton-full-color.svg" width="800">
  </picture>
</p>

# Brunton

**Latest Version:** **v1.0**, released on December 14, 2026 ([CHANGELOG](CHANGELOG.md))

**The installer AppImage never had.** Give **Brunton** an AppImage, a link to one, or just an app's name, and it becomes a proper **Linux** desktop app: menu entry, icon, terminal command, updates and a clean uninstall. One command, no root. Apps shipped as `tar.gz`, `tar.xz` or `zip` archives get the same treatment.

**Brunton** ships as a single static binary with three faces: a **command line**, a **terminal UI** and a **web UI** you can install as a desktop app. It handles **AppImage**, **tar.gz**, **tar.xz** and **zip**, and searches about 15,000 apps across three catalogs.

```bash
brunton ~/Downloads/Some-App-x86_64.AppImage      # a file you downloaded
brunton add https://example.com/Some-App.tar.gz   # a link
brunton add obsidian                              # a name from the catalogs
```

---

## Why Brunton?

AppImage is a brilliant format: one file that runs on almost any Linux distribution, straight from the developer. It never caught on the way it deserved, for one reason: **there was never a proper installer for it.** Download one and it sits in `~/Downloads` with no icon and no menu entry, `myapp://` links don't open it, and updating means hunting for the next file. The tools that tried to fix this are mostly unfinished or no longer work, and the big platforms had their own formats and app stores to push, Snap and Flatpak among them, so nobody championed AppImage.

**Brunton** is that missing installer: seamless, and done properly. It also handles apps shipped as plain archives, like Android Studio, which are even worse to set up by hand: unpack, find the launcher, write the desktop entry yourself.

This matters more every month. A new wave of apps, many of them AI tools, ships for Linux as an AppImage or an archive because it is the only download that reaches every distribution. Some offer nothing else; others add a `.deb` or `.rpm` for a few distributions and leave everyone else with the AppImage or the archive. Devin Desktop's own documentation warns that its tarball "does not update itself". On those distributions, Brunton turns that download into an app you can find, update and remove, just like one from your package manager.

Installed and updated with Brunton while building it: ArtCraft, Android Studio, Antigravity, bb, Beeper, Cursor, DataGrip, Devin Desktop, JetBrains Toolbox, Kiro, LM Studio, Obsidian, Paradev, RSCode, T3 Code, Unsloth, Viber and Z Code.

**Brunton** solves this with:
- **Real desktop integration:** menu entry, icons in every size the app ships, link and file type handlers, and a command in `~/.local/bin`.
- **No root, ever:** everything lives in your home folder. No system files are touched, and removing an app leaves nothing behind except your own settings.
- **More than AppImages:** `tar.gz`, `tar.xz` and `zip` bundles get the same treatment, even when they ship no icon or desktop entry of their own.
- **Updates that make sense:** Brunton works out how each app updates (by itself, through Brunton, or by hand), and can update everything at once.
- **Zero runtime dependencies:** a single static Go binary that runs on any Linux distribution.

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

#### `brunton: command not found`?
Your shell doesn't look in `~/.local/bin` yet. Many distributions add it at login once the folder exists, so log out and back in first. If that doesn't help, add it yourself, then open a new terminal:

| Shell | Run this once | Typical on |
| :--- | :--- | :--- |
| **bash** | `echo 'export PATH="$HOME/.local/bin:$PATH"' >> ~/.bashrc` | Most distributions, including Ubuntu, Fedora and openSUSE |
| **zsh** | `echo 'export PATH="$HOME/.local/bin:$PATH"' >> ~/.zshrc` | Some Manjaro editions |
| **fish** | `fish_add_path ~/.local/bin` | CachyOS, unless you chose another |

Not sure which one you have? Run `echo $SHELL`. The same folder holds the commands of the apps you install, so this is worth doing even if you install Brunton from a package.

### Keeping Brunton up to date
```bash
brunton self-update
```
This downloads the latest release, verifies its SHA-256 checksum, makes sure it runs, and only then replaces the old binary. The web UI and the terminal UI tell you when a new version is out and can update it for you.

*(To build from source with Go 1.24.2+: `git clone https://github.com/fevangelou/brunton && cd brunton && make`.)*

---

## One App, Three Faces

Use whichever suits the moment. They share the same engine, so an app you install in one shows up in the others.

### Web UI (`brunton gui`)
[Try the demo](https://brunton.nuevvo.com/demo/) in your browser, without installing anything. In the real one, paste a link, watch the bar, done. Install it as a desktop app from its footer, and it opens in its own window.

![Installing an app from a link in Brunton's web UI](docs/images/screenshots/brunton-web.gif)

<p>
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/images/screenshots/brunton-web-dark.png">
    <img alt="Brunton's web UI listing six installed apps" src="docs/images/screenshots/brunton-web.png" width="49%">
  </picture>
  <img alt="Details of Android Studio in Brunton's web UI" src="docs/images/screenshots/brunton-web-details.png" width="49%">
</p>

### Terminal UI (`brunton ui`)
Browse, search, install and update with the keyboard, also over SSH.

![Browsing apps in Brunton's terminal UI](docs/images/screenshots/brunton-tui.gif)

### Command line (`brunton`)
Search, install and list, with `--json` for scripts.

![Installing Obsidian by name from the command line](docs/images/screenshots/brunton-cli.gif)

*Also available as MP4: [web UI](docs/images/screenshots/brunton-web.mp4), [terminal UI](docs/images/screenshots/brunton-tui.mp4), [command line](docs/images/screenshots/brunton-cli.mp4).*

---

## Supported Linux Distributions & Package Repositories

**Brunton** runs on every major Linux family. If you prefer to get it, and its updates, from your package manager, the repositories at `brunton.nuevvo.com` carry the same static binary (`x86_64` and `arm64`), signed with Brunton's [release key](https://brunton.nuevvo.com/repos/gpg.asc). Only this step needs `sudo`; the apps you install with Brunton never do.

Every release is installed with the commands below on Debian, Ubuntu, Fedora, AlmaLinux, Rocky Linux, Arch Linux and openSUSE, and then has to install and remove a real app.

### Debian family

<table>
  <tr>
    <td align="center" width="140">
      <picture><source media="(prefers-color-scheme: dark)" srcset="docs/images/distros/debian-white.svg"><img src="docs/images/distros/debian.svg" width="48" height="48" alt=""></picture><br>
      <strong>Debian</strong>
    </td>
    <td align="center" width="140">
      <picture><source media="(prefers-color-scheme: dark)" srcset="docs/images/distros/ubuntu-white.svg"><img src="docs/images/distros/ubuntu.svg" width="48" height="48" alt=""></picture><br>
      <strong>Ubuntu</strong>
    </td>
    <td align="center" width="140">
      <picture><source media="(prefers-color-scheme: dark)" srcset="docs/images/distros/linuxmint-white.svg"><img src="docs/images/distros/linuxmint.svg" width="48" height="48" alt=""></picture><br>
      <strong>Linux Mint</strong>
    </td>
    <td align="center" width="140">
      <picture><source media="(prefers-color-scheme: dark)" srcset="docs/images/distros/zorin-white.svg"><img src="docs/images/distros/zorin.svg" width="48" height="48" alt=""></picture><br>
      <strong>Zorin OS</strong>
    </td>
    <td align="center" width="140">
      <picture><source media="(prefers-color-scheme: dark)" srcset="docs/images/distros/popos-white.svg"><img src="docs/images/distros/popos.svg" width="48" height="48" alt=""></picture><br>
      <strong>Pop!_OS</strong>
    </td>
    <td align="center" width="140">
      <picture><source media="(prefers-color-scheme: dark)" srcset="docs/images/distros/mxlinux-white.svg"><img src="docs/images/distros/mxlinux.svg" width="48" height="48" alt=""></picture><br>
      <strong>MX Linux</strong>
    </td>
  </tr>
</table>

…and all other distributions in the Debian family, such as elementary OS, KDE neon and deepin.

```bash
curl -fsSL https://brunton.nuevvo.com/repos/gpg.asc | sudo tee /usr/share/keyrings/brunton.asc >/dev/null
echo "deb [arch=amd64,arm64 signed-by=/usr/share/keyrings/brunton.asc] https://brunton.nuevvo.com/repos/apt stable main" | sudo tee /etc/apt/sources.list.d/brunton.list
sudo apt update && sudo apt install brunton
```

### Fedora & RHEL family

<table>
  <tr>
    <td align="center" width="140">
      <picture><source media="(prefers-color-scheme: dark)" srcset="docs/images/distros/fedora-white.svg"><img src="docs/images/distros/fedora.svg" width="48" height="48" alt=""></picture><br>
      <strong>Fedora</strong>
    </td>
    <td align="center" width="140">
      <picture><source media="(prefers-color-scheme: dark)" srcset="docs/images/distros/almalinux-white.svg"><img src="docs/images/distros/almalinux.svg" width="48" height="48" alt=""></picture><br>
      <strong>AlmaLinux</strong>
    </td>
    <td align="center" width="140">
      <picture><source media="(prefers-color-scheme: dark)" srcset="docs/images/distros/rockylinux-white.svg"><img src="docs/images/distros/rockylinux.svg" width="48" height="48" alt=""></picture><br>
      <strong>Rocky Linux</strong>
    </td>
    <td align="center" width="140">
      <picture><source media="(prefers-color-scheme: dark)" srcset="docs/images/distros/redhat-white.svg"><img src="docs/images/distros/redhat.svg" width="48" height="48" alt=""></picture><br>
      <strong>RHEL</strong>
    </td>
  </tr>
</table>

…and all other distributions in the RHEL family, such as CentOS Stream and Oracle Linux.

```bash
sudo tee /etc/yum.repos.d/brunton.repo <<'EOF'
[brunton]
name=Brunton
baseurl=https://brunton.nuevvo.com/repos/rpm
enabled=1
gpgcheck=1
repo_gpgcheck=1
gpgkey=https://brunton.nuevvo.com/repos/gpg.asc
EOF
sudo dnf install brunton
```

### Arch family

<table>
  <tr>
    <td align="center" width="140">
      <picture><source media="(prefers-color-scheme: dark)" srcset="docs/images/distros/archlinux-white.svg"><img src="docs/images/distros/archlinux.svg" width="48" height="48" alt=""></picture><br>
      <strong>Arch Linux</strong>
    </td>
    <td align="center" width="140">
      <picture><source media="(prefers-color-scheme: dark)" srcset="docs/images/distros/manjaro-white.svg"><img src="docs/images/distros/manjaro.svg" width="48" height="48" alt=""></picture><br>
      <strong>Manjaro</strong>
    </td>
    <td align="center" width="140">
      <picture><source media="(prefers-color-scheme: dark)" srcset="docs/images/distros/cachyos-white.svg"><img src="docs/images/distros/cachyos.svg" width="48" height="48" alt=""></picture><br>
      <strong>CachyOS</strong>
    </td>
    <td align="center" width="140">
      <picture><source media="(prefers-color-scheme: dark)" srcset="docs/images/distros/omarchy-white.svg"><img src="docs/images/distros/omarchy.svg" width="48" height="48" alt=""></picture><br>
      <strong>Omarchy</strong>
    </td>
    <td align="center" width="140">
      <picture><source media="(prefers-color-scheme: dark)" srcset="docs/images/distros/endeavouros-white.svg"><img src="docs/images/distros/endeavouros.svg" width="48" height="48" alt=""></picture><br>
      <strong>EndeavourOS</strong>
    </td>
  </tr>
</table>

…and all other distributions in the Arch family, such as Garuda Linux.

```bash
curl -fsSL https://brunton.nuevvo.com/repos/gpg.asc | sudo pacman-key --add -
sudo pacman-key --lsign-key 236D948FC71E5F218FD27DEAB33ED5E379FF877C
sudo tee -a /etc/pacman.conf <<'EOF'

[brunton]
Server = https://brunton.nuevvo.com/repos/arch/$arch
EOF
sudo pacman -Sy brunton
```

### openSUSE family

<table>
  <tr>
    <td align="center" width="140">
      <picture><source media="(prefers-color-scheme: dark)" srcset="docs/images/distros/opensuse-white.svg"><img src="docs/images/distros/opensuse.svg" width="48" height="48" alt=""></picture><br>
      <strong>openSUSE</strong>
    </td>
  </tr>
</table>

…both Leap and Tumbleweed, and all other distributions in the openSUSE family, such as SUSE Linux Enterprise.

```bash
sudo rpm --import https://brunton.nuevvo.com/repos/gpg.asc
sudo zypper addrepo --refresh https://brunton.nuevvo.com/repos/rpm brunton
sudo zypper install brunton
```

### Other distributions
Void, Gentoo, Slackware, SteamOS and others: use the [quick install](#quick-install-linux). The binary has no dependencies and relies only on [freedesktop.org](https://www.freedesktop.org) standards. See [Requirements](#requirements) for notes on Alpine, NixOS and FUSE.

### Switching from the `curl` install to a package
The copy in `~/.local/bin` would hide the packaged one, so remove it first. Your installed apps are not affected:
```bash
rm -f ~/.local/bin/brunton && hash -r
```
If Brunton starts at login, run `brunton service install` again afterwards, so it starts the packaged copy.

---

## Features

### What it installs
| Format | What you get |
| :--- | :--- |
| **AppImage** (type 1 and 2) | The app as a single file, with its own icons, menu entry and link handlers |
| **tar.gz**, **tar.xz**, **zip** | The unpacked app. Brunton finds its launcher, name, version and icon, and writes a menu entry if there is none |
| **Command-line tools and SDKs** (Google catalog) | The files, with their commands linked in `~/.local/bin` |

Anything else, like a `.deb`, an `.rpm`, a Flatpak, a Windows program or a link to a web page, is recognised before it is downloaded whenever possible. Brunton tells you what it is and what to do instead: the right command for your system, your app store, or a search in the catalogs.

### Where it finds apps
| Catalog | Apps | What it is |
| :--- | :--- | :--- |
| `official` | ~4,900 | [appimage.github.io](https://appimage.github.io): AppImages from their own developers, checked automatically |
| `google` | 10 | Built into Brunton: Google's portable Linux downloads, always resolved to the latest version |
| `jetbrains` | 12 | Built into Brunton: JetBrains' IDEs and Toolbox App, from JetBrains' own release data, with checksums |
| `brunton` | 2 | Built into Brunton: popular apps fetched straight from their makers, starting with Viber and Beeper |
| `am` | ~10,500 | [AM](https://github.com/ivan-hc/AM), the community database behind [Portable Linux Apps](https://portable-linux-apps.github.io). Builds may be unofficial, and are labeled as such |

The `google` catalog has Antigravity, Antigravity IDE, Android Studio, Chrome for Testing, Chromium, Flutter, the Dart SDK, Android platform tools (`adb`, `fastboot`), Android command-line tools and the Google Cloud SDK.

The `jetbrains` catalog has IntelliJ IDEA, PyCharm, WebStorm, GoLand, Rider, CLion, PhpStorm, RubyMine, DataGrip, RustRover, DataSpell and the JetBrains Toolbox App.

When the same name is in several catalogs, the built-in ones win, since they come straight from the vendor. Choose another with `am:pycharm` or `--source=official`. Before installing by name, Brunton shows the app's details and the exact download link, and asks first.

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

## How Brunton Reads Apps and Finds Updates

Brunton never runs an app to learn about it. It reads a few known files as data and saves what it finds in `~/.local/share/brunton/<app>/brunton.json`.

### 1. Opening the app

| | AppImage | App archive (`.tar.gz`, `.tar.xz`, `.zip`) |
| :--- | :--- | :--- |
| **Recognized by** | First bytes: ELF + AppImage marker, or ELF + SquashFS/DwarFS | First bytes: gzip, xz or zip |
| **Opened with** | Its own `--appimage-extract` (no FUSE, the app doesn't start) | Built-in tar/zip readers; paths escaping the folder are rejected |
| **Kept** | The `.AppImage` file only | The extracted folder (`app/`) |

`.deb`, `.rpm`, Flatpak, Snap, `.apk` and Windows files are refused, with a pointer to the right tool.

### 2. Name, version, icon and launcher

**AppImages:** the bundled `.desktop` file (top level, then `usr/share/applications/`).
- Name, icon, categories, link handlers, actions.
- Version: `X-AppImage-Version`.
- Icons: `usr/share/icons/hicolor`, then `pixmaps`, then the top-level icon, then `.DirIcon`.

**Archives:** the first of these that answers:
1. `product-info.json`: JetBrains IDEs, Android Studio (also gives launcher and icon)
2. `product.json`: VS Code-based editors
3. `package.json` inside `resources/app.asar`: other Electron apps
4. A `version` file
5. The folder name, minus version and processor suffixes

- A version in the download link wins over these files (they often state the engine's version).
- Launcher: the top-level program named like the app, then `bin/*.sh`, then any top-level program.
- A menu entry is written if the archive has none.
- SDKs and command-line tools from the `google` catalog only get links in `~/.local/bin`.

### 3. How the app gets updates

Checked in order; the first answer becomes the `UPDATE` value in `brunton ls`.

| Order | Where | Result |
| :--- | :--- | :--- |
| 1 | `resources/app-update.yml` ([electron-updater](https://www.electron.build/auto-update) settings) | `self` |
| 2 | `resources/app/product.json` (VS Code-based editors: `updateUrl`, `quality`) | `manual`, but `brunton update` uses the service |
| 3 | `resources/app.asar`: `app-update.yml`, then `package.json`, then the JavaScript code | `self` |
| 4 | `resources/app/` (unpacked Electron app), same checks | `self` |
| 5 | The AppImage's `.upd_info` section | `zsync` |
| 6 | Nothing found | `manual` |

- JavaScript scan: main script first, files up to 30 MB, 200 MB in total. The stable feed of the app's own repository beats test channels.
- Update addresses that aren't public HTTPS (`http`, `localhost`, private networks) are ignored.
- Brunton also records the download link, and for catalog installs the catalog and entry.

### 4. What `brunton update` does

The first source that answers wins:

| Order | Source | Used for |
| :--- | :--- | :--- |
| 1 | Vendor download page | Google Antigravity and Antigravity IDE |
| 2 | The app's update service | VS Code-based editors (standard or Kiro-style) |
| 3 | GitHub's latest release | GitHub downloads; same file, matched without its version |
| 4 | The catalog it came from | Catalog installs, same catalog |
| 5 | Electron update feed (`latest-linux.yml`) | Updaters on a plain web server |
| 6 | The original link | Downloaded again; identical file = no change |

Installed from a local file (no link):
- `self`: an AppImage updates itself. An archive's updater usually expects an AppImage, so add a newer build.
- `zsync`: Brunton shows the AppImageUpdate address.
- `manual`: download the new version, then `brunton add <file>`.

Before anything is replaced:
- **Checksum:** a published SHA-256 (GitHub, VS Code services, JetBrains) that matches = no download; a mismatch = refused.
- **Same format:** archives update to archives, AppImages to AppImages.
- **Right processor:** other architectures are skipped.
- **Real errors:** a failed check (rate limit, missing entry, no Linux file) stops with an error, never "up to date".
- **In place:** same id, menu entry, icons, link handlers and command. Settings untouched.

`brunton update --all` continues past failures and ends with a summary.

### 5. AppImages vs. archives

| | AppImage | App archive |
| :--- | :--- | :--- |
| **Installed as** | One file | An extracted folder |
| **Metadata** | Its `.desktop` file | Product files, a `version` file or the folder name |
| **Its own updater** | Usually works | Usually expects an AppImage; Brunton updates it |
| **Delta updates** | Possible (`zsync`) | No |

### 6. Current limitations

- `zsync` delta updates aren't applied; Brunton only shows the address.
- Only Electron and VS Code updaters are recognized; others show as `manual`.
- After an app updates itself, `brunton info` shows the old version until the next `brunton update`.
- No checksum check for most `google` and `am` downloads and for plain links.
- AppImage signatures aren't verified.
- No rollback: the previous version is removed.
- No automatic or scheduled checks.
- Some `am` apps have no direct download (built by their script); some `official` projects are gone.
- GitHub allows 60 checks an hour without `GITHUB_TOKEN` / `GH_TOKEN`.

---

## Requirements

- **Linux**, any [family](#supported-linux-distributions--package-repositories), on `x86_64` (`amd64`) or `arm64` (`aarch64`). The `arm64` build is cross-compiled and has had less testing.
- **Runtime dependencies:** none. `update-desktop-database`, `gtk-update-icon-cache` and `desktop-file-validate` are used if present, and most desktops have them. `tar.xz` files need `tar` and `xz`.
- **Desktops:** GNOME, KDE Plasma, XFCE, Cinnamon, MATE, LXQt, LXDE, Budgie, Pantheon and Deepin, on Wayland or X11. Tiling window managers such as Hyprland, Sway and i3 work too: launchers like Walker, rofi, wofi and fuzzel pick up the menu entries, and dmenu finds the commands.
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
| `--source <catalog>` | Use one catalog: `official`, `google`, `jetbrains`, `brunton` or `am` |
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

## Honorable Mentions

Brunton would not exist without these projects, and builds on all three:

- [AppImage](https://appimage.org): the format itself, started by Simon Peter. One file, any distribution.
- [AppImageHub](https://appimage.github.io): the AppImage project's own catalog of apps, submitted by their developers. Its feed is Brunton's `official` catalog.
- [AM](https://github.com/ivan-hc/AM): a package manager for AppImages and portable apps by Ivan Alessandro Sala. Its database is Brunton's `am` catalog.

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
