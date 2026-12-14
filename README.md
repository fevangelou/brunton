<h1 align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/images/logo/svg/brunton-full-color-white.svg">
    <img src="docs/images/logo/svg/brunton-full-color.svg" alt="Brunton: install anything. no root. cli / tui / web" width="640">
  </picture>
</h1>

Install AppImages and portable app bundles (tar.gz, zip, tar.xz — like
Google's Antigravity or Android Studio) as proper Linux desktop applications.
One command, no root.

```bash
brunton ~/Downloads/Paradev-x86_64.AppImage
brunton add https://storage.googleapis.com/antigravity-public/antigravity-hub/2.40.0-5902526466359296/linux-x64/Antigravity.tar.gz
```

That's it. The app gets:

- an **application menu entry** (with icon, comment, categories, actions),
- **icons** in all shipped sizes, installed into your hicolor icon theme,
- **MIME / URL-scheme handler registration** (e.g. `paradev://` links),
- a **terminal launcher** in `~/.local/bin` (e.g. `paradev`).

Everything is installed per-user under `~/.local/share` — no `sudo`, no system
files touched. Works on Ubuntu/Debian and any other distro with a
freedesktop.org-compliant desktop (GNOME, KDE, XFCE, …).

See **[CLI-GUIDE.md](CLI-GUIDE.md)** for the full command reference.

## Requirements

**None.** Brunton is a single statically linked Go binary — no runtime
dependencies, works on any x86-64 Linux.

Optional helpers, used if present: `desktop-file-validate`,
`update-desktop-database`, `gtk-update-icon-cache` (packages
`desktop-file-utils` / `libgtk-3-bin`; usually already installed on Ubuntu).

## Compatibility

Brunton only relies on freedesktop.org standards (XDG base directories,
desktop-entry spec, hicolor icon theme) and the AppImage's own bundled
runtime for extraction — no distro-specific tooling. The binary itself is
static and runs on any Linux of its architecture.

**Linux families** (glibc-based):

| Family | Status |
|--------|--------|
| Debian / Ubuntu + derivatives (Mint, Pop!_OS, elementary, Zorin, KDE neon, …) | Primary target, tested |
| Fedora / RHEL / Rocky / Alma / CentOS Stream | Supported (same standards) |
| Arch / Manjaro / EndeavourOS / CachyOS / Omarchy | Supported |
| openSUSE (Leap / Tumbleweed) | Supported |
| Void / Gentoo / Slackware | Supported |
| Immutable distros (Fedora Silverblue/Kinoite, SteamOS) | Supported — user-level install needs no system writes |

Caveats:

- **Alpine / musl**: Brunton runs (static), but AppImage runtimes and most
  AppImage apps are glibc-linked and won't run without a glibc compatibility
  layer — not a supported target for the apps themselves.
- **NixOS**: Brunton runs, but AppImages need `programs.appimage.enable`
  (binfmt/appimage-run) to execute.
- **Running** an installed AppImage may require `libfuse2` (type-2 images
  mount via FUSE). Installation itself never needs FUSE. On systems without
  it, apps that support `--appimage-extract-and-run` still work.

**Desktop environments:**

- **GNOME** (tested, Wayland and X11), **KDE Plasma**, **XFCE**, **Cinnamon**,
  **MATE**, **LXQt / LXDE**, **Budgie**, **Pantheon**, **Deepin/DDE** — all
  read the same `.desktop`/hicolor/MIME mechanisms Brunton writes.
- **Tiling WMs** (i3, sway, Hyprland, …): `.desktop`-aware launchers
  (rofi, wofi, fuzzel, walker, …) pick up the menu entry; PATH-based
  launchers (dmenu, …) pick up the `~/.local/bin/<id>` symlink.
  **Omarchy** (Arch + Hyprland) works out of the box: its Walker launcher
  (and the newer Quickshell-based shell) indexes
  `~/.local/share/applications/` and honors desktop-entry `Exec`/`Icon`.
- **Headless / no DE**: installation and the terminal launcher still work;
  menu entries and icons are simply unused.

## Install Brunton itself

Copy or symlink the binary into your `PATH`:

```bash
ln -sf "$PWD/brunton" ~/.local/bin/brunton
```

(Ensure `~/.local/bin` is in your `PATH` — Ubuntu does this by default via
`~/.profile` once the directory exists; log out/in if it was just created.)

## Building from source

Requires Go 1.24.2+ (build-time only):

```bash
make            # or: CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o brunton .
make test       # go vet + unit tests
make install    # symlink into ~/.local/bin
```

Cross-compile for other architectures, e.g. ARM64:

```bash
GOOS=linux GOARCH=arm64 CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o brunton-arm64 .
```

## Usage

```text
brunton <file.AppImage>      install a local file (shortcut for add)
brunton add <file|URL|[hub:]name>  install from a file, URL, or catalog name
    aliases: install
brunton search <query>       search app catalogs (official + google + am)
brunton ls                   list installed apps and how they update
    aliases: list
brunton info <app>           details: installed app, or catalog entry + source
    aliases: show
brunton rm <app>             uninstall an app (keeps user settings)
    aliases: remove, del, delete, uninstall
brunton update <app>         update from the recorded or re-resolved source
    aliases: upgrade
brunton update --all         update every installed app
brunton refresh              force-refresh the catalog caches
    aliases: sync
brunton ui                   interactive terminal UI (browse, install, update)
brunton gui                  web GUI/PWA at 127.0.0.1:9999 (installable standalone)
brunton service install      user systemd service for the GUI (also: restart, status, uninstall)
brunton self-uninstall       remove Brunton itself (keeps installed apps)
brunton --force …            reinstall even if the identical file is installed
brunton --yes                skip confirmation when installing by catalog name
brunton --refresh            force-refresh cached catalogs (search)
brunton --source=HUB         pick a hub: official, google, am (add/info/search)
brunton --version | --help
```

`<app>` matches an installed app by **id or name**, case-insensitive
(`brunton info Paradev` and `brunton info paradev` both work).

Examples:

```bash
brunton ~/Downloads/Paradev-x86_64.AppImage          # local install
brunton add https://example.com/app.AppImage         # download + install
brunton search obsidian                              # find apps in catalogs
brunton add obsidian                                 # details + confirm + install
brunton add am:android-studio                        # from a specific hub
brunton add android-studio --source=google           # equivalent flag form
brunton ls                                           # see UPDATE column
brunton info paradev                                 # feed URL, sha256, paths…
brunton update paradev                               # re-fetch recorded URL
brunton rm paradev                                   # uninstall
```

Installing from a URL (or by catalog name) records the source, so `brunton
update <app>` can re-fetch it later. Re-downloading the identical file is a
no-op (content is SHA-256 verified).

### App catalogs

`brunton search` / `info` / `add <name>` use three catalogs:

- **official** — [appimage.github.io](https://appimage.github.io): ~5,000
  community-curated, automated-tested AppImages, linking to the authors'
  own GitHub/download releases. Cached 24h in `~/.cache/brunton/`.
- **google** — a **built-in, Brunton-curated catalog of Google products**
  shipped as portable Linux archives, each with a verified "latest version"
  resolution mechanism (no cache needed):

  | Entry | What it is | Format |
  |-------|-----------|--------|
  | `antigravity` | Antigravity agentic desktop app | tar.gz |
  | `antigravity-ide` | Antigravity IDE (AI-first code editor) | tar.gz |
  | `android-studio` | Official Android IDE (x64) | tar.gz |
  | `chrome-for-testing` | Stable-channel Chrome for automation | zip |
  | `chromium` | Chromium snapshot builds (x64) | zip |
  | `flutter` | Flutter SDK (CLI) | tar.xz |
  | `dart-sdk` | Dart SDK (CLI) | zip |
  | `android-platform-tools` | adb + fastboot (CLI) | zip |
  | `android-cmdline-tools` | sdkmanager + avdmanager (CLI) | zip |
  | `google-cloud-sdk` | gcloud + gsutil + bq (CLI) | tar.gz |

  CLI/SDK entries install files + `~/.local/bin` symlinks only — no menu
  entries or icons. `brunton update <name>` re-resolves the latest version.
- **am** — the [AM database](https://github.com/ivan-hc/AM) behind
  [Portable Linux Apps](https://portable-linux-apps.github.io): ~10,500
  AppImages, the largest collection — but builds may be unofficial, so
  results are clearly labeled. Cached 24h.

Installing by name always shows the app's full details and exact source
URL, then asks for confirmation (`--yes` to skip). GitHub-hosted apps are
resolved to the latest release's architecture-matching `.AppImage` asset;
AM install scripts are read for their source declaration, never executed.
Set `GITHUB_TOKEN` to raise the GitHub API rate limit. See
[CLI-GUIDE.md](CLI-GUIDE.md#app-catalogs) for details.

### Supported formats

- **AppImage** (type 1 and type 2) — installed as a single executable file.
- **tar.gz bundles** — the way Google ships Linux apps (Antigravity, Android
  Studio, …) and many other vendors. Brunton extracts the archive safely
  (pure Go, path-traversal-guarded), detects the launcher (root binary like
  `antigravity`, or `bin/*.sh` like Android Studio's `studio.sh`), reads
  metadata (`product-info.json`, `product.json`, asar `package.json`),
  extracts the icon, and generates a desktop entry if none is bundled.
  Electron bundles keep their sandbox where the kernel allows it; on
  systems where AppArmor blocks unprivileged user namespaces (stock
  Ubuntu 24.04+), the generated launcher sets `ELECTRON_DISABLE_SANDBOX=1`
  automatically.
- **zip bundles** (Chrome for Testing, Chromium, Dart SDK, Android tools) —
  same treatment, pure-Go extraction.
- **tar.xz bundles** (Flutter SDK) — extracted via the system `tar` with xz
  support (optional helper, present on most distros), then sanitized.
- **CLI/SDK archives** from the google catalog install files + terminal
  launchers only (no desktop integration).

All formats get the same treatment: menu entry, icons, MIME handlers where
declared, terminal launcher, update detection, and in-place upgrades.

### What happens under the hood

The pipeline is the same for every medium — only the unpacking and payload
placement differ:

1. **Identify the medium by content**, not extension: AppImage (type 1
   ISO9660 / type 2 ELF magic), tar.gz, zip or tar.xz.
2. **Fetch it** — local file, or download with progress display. URL
   installs record their source for later updates.
3. **Unpack safely**:
   - *AppImage*: the runtime's own `--appimage-extract` (no FUSE needed).
   - *tar.gz / zip*: pure-Go extraction, guarded against path traversal,
     escaping symlinks and decompression bombs (8 GB cap).
   - *tar.xz*: system `tar` (optional helper), then sanitized.
4. **Read the app's metadata**:
   - *AppImage*: the embedded `.desktop` file and icon set.
   - *Archives*: `product-info.json` (IntelliJ / Android Studio),
     `product.json` (VS Code-style) or asar `package.json` for name/version;
     launcher detection (root binary like `antigravity`, or `bin/*.sh` like
     `studio.sh`); icon discovery — including extraction from inside
     `app.asar`; a bundled `.desktop` file when present.
5. **Place the payload atomically** in `~/.local/share/brunton/<id>/`:
   AppImages as a single executable, archives as an `app/` tree
   (cross-device-safe). Legacy pre-release `appimages/` installs migrate
   automatically.
6. **Integrate with the desktop**: a rewritten or generated `.desktop`
   entry (including action groups), icons in all shipped sizes plus an
   icon-cache rebuild (a stale cache can hide new icons), and a
   `~/.local/bin/<id>` launcher. CLI/SDK archives get bin symlinks only —
   no menu entries or icons.
7. **Refresh** the desktop/MIME database.
8. **Detect the update mechanism** (see below).
9. **Record metadata** — version, SHA-256, source path/URL, catalog
   provenance, update info — in `brunton.json` inside the app's directory.

The app id is derived from the app's name (e.g. `Paradev` → `paradev`) and
stays stable across upgrades.

## Updating installed apps

`brunton ls` shows an **UPDATE** column telling you how each app stays
current:

| Value    | Meaning                                                        |
|----------|----------------------------------------------------------------|
| `self`   | Built-in updater (e.g. `electron-updater`); the app updates itself |
| `zsync`  | Embedded update info; supports delta updates via AppImageUpdate |
| `manual` | No updater detected; re-fetch a newer build and re-install      |

Brunton detects this at install time by inspecting the installed app's
contents (AppImage or extracted archive):

- **`self`** — for Electron apps, it reads `app-update.yml` (standard
  electron-builder layout) or, for bundled builds, scans the main JS bundle
  for updater markers and reads the GitHub repo from `package.json`. It
  records the provider, owner/repo and feed URL (shown by `brunton info`).
- **`zsync`** — reads the `.upd_info` ELF section.
- **`manual`** — neither present.

### 1. The app updates itself (`self`, e.g. Paradev)

Paradev uses `electron-updater` with its GitHub releases feed and checks for
updates on launch. This works with Brunton installs because the AppImage
lives in a **user-writable** location and is launched **directly** (the
runtime sets `$APPIMAGE`, which the updater uses to replace the file in
place). Nothing to do. Note that after a self-update, Brunton's recorded
SHA-256 refers to the old file; re-installing that old file would downgrade.
For **tar/zip bundles**, built-in Linux updaters generally target AppImage
installs — use `brunton update` instead.

### 2. Re-fetch / re-resolve the source (`brunton update <app>`)

`brunton update` first tries to discover the newest source — Google
Antigravity-family URLs are re-resolved from the official download page,
GitHub release URLs from the latest release, catalog installs re-resolve
their entry, and generic electron-updater feeds are checked for a
`latest-linux.yml` manifest — then falls back to re-fetching the recorded
URL. If a check fails (e.g. GitHub's rate limit), Brunton says so instead of
reporting the app as current. Newer content upgrades in place; identical content is a no-op.

### 3. Re-install a newer local file (universal fallback)

```bash
brunton add ~/Downloads/App-2.0.AppImage       # newer AppImage, same app
brunton add ~/Downloads/App-2.0.tar.gz         # newer archive build, same app
```

Brunton recognises the already-installed app (by id, embedded desktop id,
or content hash) and **upgrades it in place**: same menu entry, icon and
launcher, atomic replacement of the binary or app tree. User settings
(`~/.config/<app>`, …) are untouched. Identical file → no-op.

### 4. AppImageUpdate / zsync (only if the vendor supports it)

AppImages can embed a `zsync|<url>` string enabling bandwidth-saving delta
updates via [AppImageUpdate](https://github.com/AppImageCommunity/AppImageUpdate).
Paradev's `.upd_info` is empty, so this route is unavailable for it.

## Uninstall

```bash
brunton rm paradev        # aliases: remove / del / delete / uninstall
```

Removes the app files (AppImage or extracted tree), menu entry, icons and
launcher(s). User settings are left alone.

To remove **Brunton itself** (keeping your installed apps working):

```bash
brunton self-uninstall
```

### Web GUI, PWA and user service

`brunton gui` serves a local web app (127.0.0.1:9999 by default, `--port N`
to change) that installs as a standalone-window PWA from Chrome/Edge/Brave.
`brunton service install` keeps it running as a user-scoped systemd service
(no root). See [CLI-GUIDE.md](CLI-GUIDE.md) for the security model.
