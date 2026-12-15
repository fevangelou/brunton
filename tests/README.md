# tests/

Build scripts, test helpers and raw screenshots. The Go tests live next to the
source (`*_test.go` in the project root), because they test package internals.
`make test` runs them and checks that the site matches the README.

## Releases
- `build-packages.sh`, `build-repos.sh`: the `.deb`, `.rpm` and Arch packages,
  and the signed repositories under `docs/repos/`. Run by the release workflow.
- `test-repos.sh`: runs the README's own install commands in a container of
  each distribution, then installs and removes a real app. Needs Docker.

## Site (`docs/`)
- `build-site.py`: writes `docs/index.html` and `docs/llms.txt` from
  `site/index.template.html`, `README.md` and `CHANGELOG.md`. Run it after
  changing any of them; never edit `docs/index.html` by hand.
- `site/demo.js`: the simulated server behind `docs/demo/`, which is the app's
  real page (`web/index.html`) with this in front of it. `site/demo-test.mjs`
  uses the demo like a visitor.
- `site/sketch.py`: draws `docs/assets/img/sketch.svg`, the pencil sketch on
  the install section (fixed seed, so the output only changes with the code).
- `site/test.mjs`: clicks through the site at five sizes. `site/og.mjs`:
  rebuilds the social image.

## Screenshots and previews
They show the real programs, running in an isolated home (`demo-home.sh`).
- `record-terminal.py` + `render-terminal.mjs`: CLI and terminal UI
- `record-web.mjs`: web UI. `web-screenshots.mjs`: stills of every state
- `chrome.mjs`, `video.mjs`, `block-font.py`: shared helpers

Published files are in `docs/images/screenshots/`; `screenshots/` here is for
raw captures and is not committed.
