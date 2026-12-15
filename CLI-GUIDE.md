# Brunton CLI Guide

Complete command reference for `brunton` (v1.0).

Brunton installs `.AppImage` files **and portable app bundles** (tar.gz,
zip, tar.xz — Google-style: Antigravity, Android Studio, Chrome for Testing,
…) as proper desktop applications: menu entry, icons, MIME/URL-scheme
handlers, and a terminal launcher — all per-user, no root. CLI/SDK archives
get files + terminal launchers only. Re-installing a newer build of the same
app upgrades it in place.

---

## Quick start

```bash
brunton ~/Downloads/Paradev-x86_64.AppImage
brunton add https://storage.googleapis.com/antigravity-public/antigravity-hub/2.40.0-5902526466359296/linux-x64/Antigravity.tar.gz
```

The app now appears in your application menu with its icon, and can be
launched from a terminal by its id (`paradev`).

---

## Commands

### `brunton <file.AppImage>` — install a local file (shortcut)

The bare-argument form is a shortcut for `brunton add`. It also accepts
a URL.

```bash
brunton ~/Downloads/Paradev-x86_64.AppImage
brunton ./MyApp.AppImage                 # relative paths work
brunton ~/Downloads/"My App.AppImage"    # quote paths with spaces
```

If the same app is already installed, this **upgrades it in place** (same
menu entry, icon and launcher). If the file is byte-identical to what is
installed, it is a no-op.

### `brunton add <file|URL|name>` — install or upgrade

Alias: `install`.

Install from a local path, download from an HTTP(S) URL, or install **by
name** from the app catalogs (see [App catalogs](#app-catalogs) below).
Supported file formats: **AppImage**, **tar.gz**, **zip** and **tar.xz**
(detected by content, not extension).

```bash
brunton add ~/Downloads/Paradev-x86_64.AppImage
brunton install ~/Downloads/Paradev-x86_64.AppImage   # same thing

# tar.gz bundles (Google-style apps):
brunton add https://storage.googleapis.com/antigravity-public/antigravity-hub/2.40.0-5902526466359296/linux-x64/Antigravity.tar.gz
brunton add ~/Downloads/android-studio-linux.tar.gz

# Remote install: downloads, verifies it is an AppImage, installs.
brunton add https://github.com/ParadevAI/Paradev/releases/download/desktop-v2.0.16/Paradev-x86_64.AppImage

# By catalog name: shows full details + source, asks to confirm, then installs.
brunton add obsidian
brunton add appimagetool --yes      # skip the confirmation (scripts)

# From a specific hub (when a name exists in several):
brunton add am:android-studio       # hub:name prefix
brunton add android-studio --source=google
brunton add android-studio --source am   # space form works too

# Force reinstall even if the identical file is already installed.
brunton add ~/Downloads/Paradev-x86_64.AppImage --force
```

Notes:

- Installing from a URL **records the URL** as the app's source, enabling
  `brunton update <app>` later. Catalog installs record the resolved asset
  URL plus catalog provenance.
- Name-based installs always display the app's details and the exact source
  URL, then ask `Proceed? [y/N]` (default: no). Non-interactive runs without
  `--yes` never install.
- Downloads show progress when run in a terminal; plain HTTP URLs produce a
  warning (use HTTPS).
- The downloaded file is magic-checked; a non-AppImage is rejected.
- `--force` and `--yes` may appear before or after the target.

### `brunton search <query>` — search app catalogs

Searches both catalogs by name and description (exact matches first, then
prefix, substring, description).

```bash
brunton search obsidian
brunton search "markdown notes"
brunton search obsidian --refresh   # force-refresh cached catalogs
```

Example output:

```text
NAME                         CATALOG   DESCRIPTION
Obsidian                     official  Obsidian
obsidian                     am        A powerful knowledge base, plain text Markdown files.
…
```

Results show which catalog each entry comes from; `official` entries are
preferred when a name exists in both. Follow up with `brunton info <name>`
for details and `brunton add <name>` to install.

### `brunton ls` — list installed apps

Alias: `list`. Legacy flag: `brunton --list`.

```bash
brunton ls
```

Example output:

```text
ID                   NAME                     VERSION      UPDATE
paradev              Paradev                  2.0.16       self

UPDATE: self = app updates itself · zsync = AppImageUpdate · manual = brunton add <newer file>
```

The **UPDATE** column:

| Value    | Meaning                                                             |
|----------|---------------------------------------------------------------------|
| `self`   | Built-in updater detected (e.g. `electron-updater`) — app self-updates |
| `zsync`  | Embedded update info — delta updates possible via AppImageUpdate     |
| `manual` | No updater detected — fetch a newer `.AppImage` and re-install       |

### `brunton info <app>` — detailed metadata

Alias: `show`.

Works for **installed apps** and, as a fallback, for **catalog entries**
(not yet installed) — showing description, author, license, source repo and
the resolved download URL(s) before you commit to installing.

```bash
brunton info paradev        # installed app
brunton info obsidian       # catalog entry + resolved release assets
brunton info Paradev        # name matching is case-insensitive
```

Example output:

```text
Paradev (paradev)
  version    : 2.0.16
  installed  : 2026-12-14T16:44:49Z
  updated    : 2026-12-14T16:55:44Z
  appimage   : /home/you/.local/share/appimages/paradev/Paradev-x86_64.AppImage (275.0 MB)
  menu entry : /home/you/.local/share/applications/paradev.desktop
  launcher   : /home/you/.local/bin/paradev
  source url : https://github.com/ParadevAI/Paradev/releases/download/desktop-v2.0.16/Paradev-x86_64.AppImage
  source file: /home/you/Downloads/Paradev-x86_64.AppImage
  sha256     : d8ab2d1c9ba83cb4…
  updates    : self (electron-updater → github:paradevai/paradev)
               feed: https://github.com/paradevai/paradev/releases/latest/download
  icons      : 8 sizes in /home/you/.local/share/icons/hicolor
  mime types : x-scheme-handler/superset;x-scheme-handler/paradev
  comment    : The last developer tool you’ll ever need
```

Notes:

- The `source file` line is only shown while the original file **still
  exists** on disk — handy if you keep a folder of AppImage source files.
  If you deleted it (e.g. cleaned out `~/Downloads`), the line is omitted
  rather than pointing at a dead path.
- URL installs record no `source file` at all (the download was a temporary
  file); the `source url` line is the origin instead.

### `brunton rm <app>` — uninstall

Aliases: `remove`, `del`, `delete`, `uninstall`.
Legacy flag: `brunton --uninstall <id>`.

```bash
brunton rm paradev
brunton remove Paradev
brunton uninstall paradev
```

Removes the AppImage, menu entry, icons, launcher and MIME registration.
**User settings are kept** (`~/.config/<app>`, `~/.<app>`, …).

### `brunton update <app>` / `brunton update --all` — update

Alias: `upgrade`. `--all` updates every installed app in one run (no app
argument); per-app failures are reported and the batch continues, ending
with a summary like `1 updated · 2 already current · 1 self-updating`.

```bash
brunton update paradev
brunton update --all
```

Behavior — Brunton first tries to **discover the newest source**, then falls
back to the recorded one:

1. **Vendor download page** (Google Antigravity family): the current
   versioned URLs are scraped from <https://antigravity.google/download>
   (covers both Antigravity and Antigravity IDE, x64/arm).
2. **GitHub release URL** recorded → resolves the repo's *latest* release
   and picks the matching asset (true "update to latest").
3. **Catalog provenance** recorded → re-resolves the catalog entry.
4. **Generic electron-updater feed** detected → fetches the standard
   `latest-linux.yml` manifest from the feed.
5. **Fallback**: re-fetches the recorded source URL as-is. Identical
   content → no-op; newer content → in-place upgrade.

If check 1, 2 or 3 applies but fails (GitHub rate limit, missing catalog
entry, no installable asset in the new release) and nothing else finds a
source, Brunton reports the error instead of re-fetching the old URL and
calling the app current.

With no recorded URL:

- **`self` updater, AppImage**: the app updates itself; nothing to do.
- **`self` updater, tar bundle**: built-in Linux updaters typically target
  AppImage installs — re-add a newer build with `brunton add <file|URL>`.
- **`zsync`**: prints the AppImageUpdate feed URL for delta updates.
- **Otherwise**: explains how to update manually.

> Note: vendors with custom update protocols and no discoverable download
> page still fall back to the recorded (possibly version-pinned) URL; for
> those, `brunton add <newer URL or file>` moves you to a newer release.

### `brunton refresh` — refresh catalog caches

Alias: `sync`. Force-refreshes the cached catalogs (official feed + AM
list) regardless of the 24-hour TTL and reports the counts. The google
catalog is built-in and always current. (`search --refresh` does the same
for a single search.)

```bash
brunton refresh
```

### `brunton gui` — web GUI / PWA

Serves an embedded single-page app at **http://127.0.0.1:9999/** (loopback
only) and opens your browser. Installable as a **standalone-window app**
from Chrome/Edge/Brave: use the Install button in the footer
(manifest + service worker; the API is never cached).

```bash
brunton gui                    # port 9999, opens browser
brunton gui --port 8080        # custom port (0 = random)
brunton gui --no-open          # don't launch a browser
```

Type in the search field (or press `/`) to search the catalogs, or paste a
download link or an absolute file path to install it. `Esc` clears. The red bar moves while Brunton is working. Apps that Brunton cannot
update (it does not know where they came from) show "How to update" instead
of an Update button. Follows your light/dark setting, and
all fonts are built in, so nothing is loaded from the internet.

Security model: a persistent session token (`~/.config/brunton/gui.token`,
0600) is accepted via URL, header or HttpOnly cookie — the first visit with
the printed URL sets the cookie, after which plain `/` works (including for
an installed PWA). Independently of the token, the server rejects
non-loopback Host headers (DNS rebinding), `Sec-Fetch-Site: cross-site`
requests, and POSTs without `Content-Type: application/json` (forces CORS
preflight, so malicious web pages cannot fire "simple request"
installs/removes). The token additionally protects against **other local
users** on multi-user machines, where 127.0.0.1 is shared.

Click an installed app for the same details as `brunton info`: its files,
menu entry, command, icons and source.

The installed web app is only a window: it needs Brunton running. Right
after installing it, the page offers to start Brunton at login (the same as
`brunton service install`; the `brunton gui` you have open hands over to the
service). Until then, opening the app while Brunton is stopped shows the
command to run, and the window reconnects by itself once Brunton is back.

### `brunton service install|restart|status|uninstall` — user systemd service

Keeps the GUI running across logins on systemd distros (user scope, no
root): writes `~/.config/systemd/user/brunton-gui.service`, then
`systemctl --user enable --now`. `install` prints the first-visit URL.
For headless persistence beyond logout: `loginctl enable-linger $USER`.

```bash
brunton service install        # default port 9999; --port N honored
                               # (stop a running `brunton gui` first)
brunton service restart        # after updating or rebuilding Brunton (interrupts a running install)
brunton service status
brunton service uninstall
```

### `brunton self-update` — update Brunton itself

```bash
brunton self-update            # download, verify (SHA-256), test-run, replace
brunton self-update --check    # only look
```

Replaces the running binary in one step; any failure leaves the current
version in place. A background service running the same binary is restarted.
Copies installed by a package manager (in `/usr/bin`) are left to it.

The web and terminal UIs look for a new version at most once a day. Set
`BRUNTON_NO_UPDATE_CHECK=1` to turn that off.

### `brunton self-uninstall` — remove Brunton itself

Removes Brunton's PATH launcher (`~/.local/bin/brunton`) and its caches
(`~/.cache/brunton`). **Installed apps are kept** — their menu entries and
launchers point at the app files, not at Brunton, so everything keeps
working. Asks for confirmation (`--yes` to skip). If the executable lives
elsewhere (e.g. a project directory), its path is reported for manual
deletion.

```bash
brunton self-uninstall
brunton self-uninstall --yes
```

### `brunton --version` / `brunton --help`

```bash
brunton --version      # brunton 1.0
brunton --help         # usage summary (also: -h, help)
```

Running bare `brunton` (or `--help`) shows the ASCII banner, the full usage,
and a footer with the version, release date and project URL
(<https://brunton.nuevvo.com>). Bare `brunton` exits with code 2 (no command
given).

---

## Options

| Option      | Applies to    | Effect                                              |
|-------------|---------------|-----------------------------------------------------|
| `--force`   | add / bare    | Reinstall even if the identical file is installed   |
| `--yes`/`-y`| add by name   | Skip the install confirmation                       |
| `--refresh` | search        | Force-refresh the cached catalogs                   |
| `--source`  | add/info/search | Restrict to one hub: `official`, `google`, `jetbrains`, `brunton`, `am` |
| `--all`     | update        | Update every installed app (no app argument)        |
| `--yes`/`-y`| self-uninstall | Skip the confirmation                              |

Legacy options kept for compatibility: `--list`, `--uninstall <id>`.

---

## App catalogs

Brunton searches five catalogs. The two feeds are cached in
`~/.cache/brunton/` (24-hour TTL, stale cache used as offline fallback); the
three built-in ones need no cache:

| Catalog    | Source                                        | Trust model                          |
|------------|-----------------------------------------------|--------------------------------------|
| `official` | [appimage.github.io](https://appimage.github.io) `feed.json` (~5,000 apps) | Community-curated, automated-tested upstream AppImages; links point to the authors' own releases |
| `google`   | Built-in Brunton-curated table of Google products (10 entries, see below) | First-party Google downloads, every entry's "latest" mechanism verified |
| `jetbrains` | Built-in: JetBrains IDEs and Toolbox App (12 entries), from JetBrains' release data service | First-party downloads with JetBrains' published SHA-256, checked on install and update |
| `brunton`  | Built-in: popular apps fetched from their makers (Viber, Beeper) | First-party downloads, every entry's "latest" mechanism verified |
| `am`       | [AM database](https://github.com/ivan-hc/AM) (`programs/<arch>-appimages`, ~10,500 AppImages) | Community database; builds **may be unofficial** — results are labeled, check the source |

Name collisions prefer `brunton` > `jetbrains` > `official` > `google` > `am`:
the built-in entries go straight to the vendor.

### Choosing a hub explicitly

When the same app exists in several catalogs, pick the source explicitly
with either syntax (they can't contradict each other — conflicts error out):

```bash
brunton add am:android-studio            # hub:name prefix
brunton add android-studio --source=am   # flag (also: --source am)
brunton info official:appimagetool       # inspect a specific hub's entry
brunton search android --source=google   # filter search results
```

The chosen hub is recorded as provenance, so `brunton update <app>`
afterwards re-resolves **that same hub** — an AM-sourced install keeps
updating from AM, a google-sourced one from Google.

AM entries for multi-variant apps (e.g. `appimagetool` with official/fork
choices) resolve to the **first declared source** (the official upstream);
Brunton never runs AM's interactive selection.

### The google catalog

Google products shipped as portable Linux archives, installable by name
(`brunton add android-studio`) and updatable (`brunton update android-studio`
re-resolves the latest version):

| Entry | Product | Format | "Latest" mechanism |
|-------|---------|--------|--------------------|
| `antigravity` | Antigravity agentic desktop app | tar.gz | antigravity.google/download page |
| `antigravity-ide` | Antigravity IDE | tar.gz | same page |
| `android-studio` | Android Studio (x64 only) | tar.gz | developer.android.com/studio page |
| `chrome-for-testing` | Chrome for Testing (Stable) | zip | official JSON API |
| `chromium` | Chromium snapshots (x64 only) | zip | LAST_CHANGE endpoint |
| `flutter` | Flutter SDK (CLI) | tar.xz | releases_linux.json |
| `dart-sdk` | Dart SDK (CLI) | zip | VERSION endpoint |
| `android-platform-tools` | adb + fastboot (CLI) | zip | fixed `_latest` URL |
| `android-cmdline-tools` | sdkmanager + avdmanager (CLI) | zip | fixed `_latest` URL |
| `google-cloud-sdk` | gcloud + gsutil + bq (CLI) | tar.gz | fixed rapid-channel URL |

### The jetbrains and brunton catalogs

`jetbrains`: `intellij-idea`, `pycharm`, `webstorm`, `goland`, `rider`,
`clion`, `phpstorm`, `rubymine`, `datagrip`, `rustrover`, `dataspell` and
`jetbrains-toolbox`, resolved through
`data.services.jetbrains.com/products/releases` (x86_64 and arm64). The
published SHA-256 is verified, and an update downloads nothing when it
matches the installed file.

`brunton`: `viber` (x86_64) and `beeper` (x86_64, arm64), from the makers'
own "latest" download links.

CLI/SDK entries install files and `~/.local/bin` symlinks only — no menu
entries, icons or MIME handlers. Entries unsupported on your architecture
(e.g. Android Studio on ARM) are hidden from search.

Resolution: catalog entries pointing at GitHub repos are resolved through
the GitHub releases API to the newest release's `.AppImage` assets, filtered
to your architecture. AM install scripts are **read, never executed** —
Brunton extracts their `SITE="owner/repo"` declaration or direct URLs.

- GitHub API is rate-limited (60 requests/hour unauthenticated). Set
  `GITHUB_TOKEN` (or `GH_TOKEN`) for a higher quota.
- Some catalog entries have dead upstream links or no direct AppImage
  (script-built apps, download-page-only entries); Brunton reports this
  clearly instead of guessing.
- AppImageHub.com / pling.com are currently **not** used: their sites and
  APIs sit behind anti-bot walls.

---

## How `<app>` is matched

Commands taking `<app>` (`info`, `rm`, `update`) resolve in this order:

1. exact app **id** (the `ID` column in `brunton ls`),
2. case-insensitive **name** or id,
3. slugified name (`My App` → `my-app`).

The id is derived from the app's `Name` at first install and stays stable
across upgrades.

---

## Typical workflows

### Install a downloaded AppImage

```bash
brunton ~/Downloads/CoolApp-x86_64.AppImage
brunton ls                     # confirm, check UPDATE column
```

### Upgrade to a newer local build

```bash
brunton add ~/Downloads/CoolApp-2.1-x86_64.AppImage
# → "Upgraded CoolApp 2.1" — same menu entry, settings preserved
```

### Install from the web, keep it updateable

```bash
brunton add https://example.com/releases/CoolApp-x86_64.AppImage
brunton update coolapp           # later: re-fetch the same URL
```

### Discover and install from catalogs

```bash
brunton search obsidian          # find apps across both catalogs
brunton info obsidian            # details + exact source URL, before installing
brunton add obsidian             # confirm → download → install
brunton update obsidian          # later: re-fetch the recorded source
```

### Inspect before removing

```bash
brunton info coolapp
brunton rm coolapp
```

---

## Where things live

| Item            | Path                                                |
|-----------------|-----------------------------------------------------|
| App store root  | `~/.local/share/brunton/<id>/` (legacy pre-release: `appimages/`, auto-migrated) |
| AppImage        | `~/.local/share/brunton/<id>/<Name>.AppImage`         |
| tar.gz app tree | `~/.local/share/brunton/<id>/app/`                    |
| Metadata        | `~/.local/share/brunton/<id>/brunton.json`            |
| Menu entry      | `~/.local/share/applications/<id>.desktop`            |
| Icons           | `~/.local/share/icons/hicolor/<size>/apps/<id>.png`   |
| Terminal launcher | `~/.local/bin/<id>` (symlink to the AppImage/binary) |

## Supported formats

- **AppImage** (type 1 ISO9660 / type 2 ELF): installed as a single file,
  metadata read from the embedded `.desktop` and icons.
- **tar.gz bundles**: extracted with a safety-guarded pure-Go extractor
  (no absolute paths, no `..` escapes, contained symlinks, 8 GB cap).
  Brunton detects the launcher (root executable matching the app name, e.g.
  `antigravity`; or `bin/*.sh`, e.g. Android Studio's `studio.sh`), reads
  `product-info.json` (IntelliJ platform), `product.json` (VS Code-style) or
  the asar `package.json` for name/version, extracts icons (including from
  inside `app.asar`), and generates a desktop entry when none is bundled.
  Electron apps keep their sandbox when the kernel allows unprivileged user
  namespaces. Where AppArmor blocks them
  (`kernel.apparmor_restrict_unprivileged_userns=1`, stock Ubuntu 24.04+),
  Brunton generates a launcher that sets `ELECTRON_DISABLE_SANDBOX=1`
  instead — automatically, at install time. For URL installs, the
  vendor-published release version from the URL wins over internal engine
  versions (e.g. Antigravity IDE 2.10.0, not the VS Code base 1.107.0 inside
  product.json).
- **zip bundles**: extracted with the same safety guards (pure Go).
- **tar.xz bundles**: extracted via the system `tar` (needs xz support,
  e.g. `xz-utils`); the result is sanitized for escaping symlinks.
- **CLI/SDK archives** (google catalog): files + `~/.local/bin` symlinks
  only, no desktop integration; `brunton rm` removes the symlinks too.

### Files Brunton does not install

`.deb`, `.rpm`, Arch packages, Flatpak, Snap, Windows and macOS programs,
Android apps, `.jar`, installer scripts, other archive types, disk images and
web pages are refused with an explanation. Links are judged by their name, then
by the server's reply, so the file itself is rarely downloaded. The advice fits
the system: `sudo apt install …` only appears where `apt` exists, and the app
store is the one installed (App Center, GNOME Software, Discover, …). With
`--json`, the error has an `unsupported` object (`type`, `file`, `what`,
`advice`, `store`, `search`).

## Exit codes

| Code | Meaning                          |
|------|----------------------------------|
| 0    | success (including no-op)        |
| 1    | error (message on stderr)        |
| 2    | no arguments given               |

## Terminal colors

`brunton --help` and `brunton ls` use ANSI colors when stdout is a
terminal: commands in cyan, headings in bold, alias lines dimmed, and
UPDATE values color-coded — **self** green, **zsync** cyan, **manual**
yellow — matching the legend.

Colors are disabled automatically when output is piped or redirected, when
`NO_COLOR` is set (any value), or when `TERM=dumb`, so scripts and logs stay
clean.
