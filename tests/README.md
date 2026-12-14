# tests/

Build scripts, test helpers and raw screenshots.

- `screenshots/` holds raw captures and is not committed. Pick the ones worth
  publishing and move them to `docs/images/screenshots/`.
- The Go tests live next to the source (`*_test.go` in the project root),
  because they test package internals. Run them with `make test`.
- `web-screenshots.mjs` captures the web UI in light, dark and mobile. Run it
  against an instance started in a throwaway `HOME`:
  `node tests/web-screenshots.mjs "http://127.0.0.1:9999/?token=…"`
