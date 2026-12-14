# Brunton — logo package (v1)

Direction III-c, "man page". All type is converted to outlines; no fonts are needed to use these files.

## Versions

| File stem | What it is |
|---|---|
| `brunton-full-*` | Primary logo: wordmark, bar, `install anything. no root.` bottom left, `cli / tui / web` bottom right |
| `brunton-man-*` | Primary logo plus the man-page header line (`BRUNTON(1) · User Commands · BRUNTON(1)`) for hero/editorial use |
| `brunton-wordmark-*` | Wordmark and bar only, for headers, small spaces and anything under ~400 px wide |
| `brunton-icon-*` | Icon: the B and its bar, on a square |

## Colourways

| Suffix | Use |
|---|---|
| `-color` | Black type, red bar. Transparent background. **Default.** |
| `-mono` | Black type, black bar. Transparent background. One-colour print, stamps, etc. |
| `-color-reversed` / `-mono-reversed` | White type on a black panel (padding included) |
| `-color-white` / `-mono-white` | White type, transparent, for placing on your own dark background |

Icons: `-color` / `-mono` are white on a black tile (default app icon), `-light` is black on white, `-transparent` has no tile.

## Colours

- Black `#000000`
- White `#FFFFFF`
- Red `#E4251B` (bar only; never for the wordmark)

## Rules

- Clear space on every side: half the height of the capital letters in the wordmark.
- Minimum width: the full logo 320 px, the wordmark 120 px. Below that use the icon.
- The bar always spans the full width of the wordmark. Don't stretch, re-space or re-set the type.

## Typefaces (for the site, all SIL Open Font License)

- Wordmark: Archivo, Black (900), width 125 (Expanded)
- Tagline and labels: IBM Plex Mono, Medium (500)

## Favicon

`favicon/` holds `favicon.ico` (16/32/48), `favicon.svg`, PNGs at 16/32/48, `apple-touch-icon.png` (180) and `icon-192.png` / `icon-512.png` for a web manifest / PWA.

```html
<link rel="icon" href="/favicon.ico" sizes="any">
<link rel="icon" href="/favicon.svg" type="image/svg+xml">
<link rel="apple-touch-icon" href="/apple-touch-icon.png">
```
