# Changelog

## v1.0 — 2026-12-14

Initial public release of **Brunton**: install AppImages and portable app bundles as proper Linux desktop apps, without root.

### Highlights
- **Desktop integration:** Menu entries, icons, link and file type handlers, and a command in `~/.local/bin` for every app.
- **Formats:** AppImage (type 1 and 2), `tar.gz`, `tar.xz` and `zip` bundles, plus command-line tools and SDKs.
- **Helpful with other files:** Recognises `.deb`, `.rpm`, Flatpak, Snap, Windows, macOS and other files, and web pages, and suggests what works on your system.
- **Catalogs:** Search and install about 15,000 apps by name from the official AppImage feed, the AM community database, and three built-in catalogs that go straight to the vendor: Google, JetBrains (all IDEs and Toolbox App, with checksums) and Brunton (Viber, Beeper).
- **Updates:** Skips the download when the publisher's checksum shows nothing changed, and verifies downloads against it (GitHub releases, VS Code-based apps such as Devin Desktop). Updates keep the format you installed. Detects how each app updates, finds new versions for apps installed from links or catalogs, and updates everything at once with `brunton update --all`.
- **Three interfaces:** Command line (with `--json`), terminal UI (`brunton ui`) and web UI (`brunton gui`), which can be installed as a desktop app and started at login.
- **Self-update:** `brunton self-update` verifies and installs new Brunton versions; both UIs show when one is available.
- **Package repositories:** Signed `apt`, `rpm` and `pacman` repositories for the Debian, RHEL, Arch and openSUSE families.
- **Static binaries** for `x86_64` and `arm64`, with no runtime dependencies.
