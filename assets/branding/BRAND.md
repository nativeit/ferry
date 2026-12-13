# Ferry brand kit

![Ferry brand sheet](ferry-brand-sheet.png)

**The mark** is a small ferry whose sail is a bookmark ribbon, riding a single
wave. It says "carries your bookmarks across" without leaning on any browser's
logo, and it stays legible as a flat, single-colour tray icon. The wordmark is
lowercase `ferry` set in [Orbit](https://fonts.google.com/specimen/Orbit) and
converted to outlines, so no font needs to be installed. Orbit only ships in
one weight, so the wordmark's letter spacing is tightened (-60 units) and the
letters get a thin stroke in the same colour (40 units) so the text has about
the same visual weight as the solid mark.

## Files

| File | Use |
|------|-----|
| `svg/ferry-logo.svg` | Primary horizontal logo, light backgrounds |
| `svg/ferry-logo-dark.svg` | Horizontal logo, dark backgrounds |
| `svg/ferry-logo-mono.svg` | One colour; inherits CSS `color` (`currentColor`) |
| `svg/ferry-wordmark.svg` | Wordmark only |
| `svg/ferry-mark.svg`, `ferry-mark-dark.svg`, `ferry-mark-mono.svg` | Mark only, no tile |
| `svg/ferry-icon.svg` | App icon (teal tile, 64-unit grid, scales to any size) |
| `svg/ferry-favicon.svg` | Favicon/small icon: tighter crop, no wave (24px and up) |
| `svg/ferry-favicon-16.svg` | Pixel-snapped 16x16 version |
| `svg/tray-idle.svg`, `tray-pending.svg`, `tray-error.svg` | Status/tray icons, `currentColor` |
| `favicon.ico` | 16 (pixel-snapped), 32, 48 |
| `png/ferry-icon-{48..1024}.png` | App icon exports |
| `png/favicon-{16,24,32}.png`, `apple-touch-icon.png`, `android-chrome-{192,512}.png` | Web icons |
| `png/ferry-logo*.png` | Logo rasters at 404 and 808 px wide |
| `colors.css`, `palette.json` | Colour tokens |

Dashboard `<head>` snippet:

```html
<link rel="icon" href="/favicon.ico" sizes="any">
<link rel="icon" href="/ferry-favicon.svg" type="image/svg+xml">
<link rel="apple-touch-icon" href="/apple-touch-icon.png">
```

## Colours

| Role | Name | Hex | Notes |
|------|------|-----|-------|
| Primary | Harbor Teal | `#0F766E` | Brand colour, light-mode primary |
| Primary (dark) | Harbor Teal Light | `#2DD4BF` | Teal on dark backgrounds |
| Accent | Buoy Orange | `#F97316` | Sail, "pending" state, calls to action (fills only on light) |
| Accent text | Deep Orange | `#C2410C` | Orange used as text on light backgrounds |
| Deep | Night Water | `#0B1F2A` | Wordmark, dark-mode background |
| Neutral | Sailcloth | `#F5F1E8` | Light-mode background, hull |

### Light theme

| Token | Hex | Contrast on bg `#F5F1E8` / surface `#FFFFFF` |
|-------|-----|------|
| text | `#0B1F2A` | 15.0 / 16.9 |
| text-muted | `#4A5D66` | 6.1 / 6.9 |
| primary | `#0F766E` | 4.9 / 5.5 (white on primary 5.5) |
| accent-text | `#C2410C` | 4.6 / 5.2 |
| accent (fill) | `#F97316` | 2.5, so never for text; Night Water on it is 6.0 |
| success | `#137333` | 5.3 / 6.0 |
| danger | `#B91C1C` | 5.7 / 6.5 |
| border | `#E2DBCB` | decorative |

### Dark theme

| Token | Hex | Contrast on bg `#0B1F2A` / surface `#12303D` |
|-------|-----|------|
| text | `#F5F1E8` | 15.0 / 12.3 |
| text-muted | `#9DB2BA` | 7.7 / 6.3 |
| primary | `#2DD4BF` | 9.1 / 7.4 (Night Water on primary 9.1) |
| accent | `#FB923C` | 7.5 / 6.1 |
| success | `#4ADE80` | 9.7 / 8.0 |
| danger | `#F87171` | 6.1 / 5.0 |
| border | `#1F4250` | decorative |

Every text pairing above meets WCAG AA (4.5:1). In the icon, orange on teal is
only 1.95:1 by luminance, but the two are near-complementary hues and the sail
also contrasts with the sailcloth hull, so the shape holds up for common colour
vision deficiencies and in greyscale via the mono variants.

### Browser colours

Each browser gets its own colour in the dashboard (card stripe, monogram,
swatches). They echo each browser's own identity without copying its logo,
and every value meets AA (4.5:1) as text on both the surface and the
background of its theme. Light values carry white text; dark values carry
Night Water text. The same values are in `palette.json` under `browsers`.

| Browser | Light | On white / bg | Dark | On surface / bg |
|---------|-------|---------------|------|-----------------|
| Firefox | `#7E22CE` | 7.0 / 6.2 | `#D8B4FE` | 7.8 / 9.6 |
| LibreWolf | `#3949AB` | 7.7 / 6.9 | `#A5B4FC` | 7.0 / 8.5 |
| Google Chrome | `#92600A` | 5.4 / 4.8 | `#FDE047` | 10.5 / 12.8 |
| Chromium | `#0369A1` | 5.9 / 5.3 | `#7DD3FC` | 8.3 / 10.1 |
| Brave | `#9A3412` | 7.3 / 6.5 | `#FDBA74` | 8.2 / 10.0 |
| Microsoft Edge | `#047857` | 5.5 / 4.9 | `#6EE7B7` | 9.1 / 11.1 |
| Vivaldi | `#BE123C` | 6.3 / 5.6 | `#FDA4AF` | 7.3 / 8.9 |
| Opera | `#A21CAF` | 6.3 / 5.6 | `#F0ABFC` | 7.9 / 9.6 |
| Other | `#4A5D66` | 6.9 / 6.1 | `#9DB2BA` | 6.3 / 7.7 |

Colour is never the only signal: browser names are always shown next to it.

### Icons

The dashboard uses [Radix Icons](https://github.com/radix-ui/icons) (MIT),
vendored as a sprite in `internal/dashboard/static/icons.svg` so nothing loads
from a CDN. Draw them at 15px (their native grid) in `currentColor`. To add
one, append its `<symbol>` from the Radix repository's
`packages/radix-icons/icons/` folder; the dashboard test fails if the page uses
an icon the sprite lacks.

### Terminal

Use the basic ANSI colours so user themes are respected: cyan for ok, yellow
for pending, red for errors. With truecolor, use the dark-theme values
(`#2DD4BF`, `#FB923C`, `#F87171`). Always honour `--no-color` and `NO_COLOR`.

## Type

- Logo and headings: Orbit (SIL Open Font License 1.1, licence in
  `src/OFL-Orbit.txt`). It has a single Regular weight and some unusual
  letterforms (`n`, `M`, `N`), so use it for the wordmark, headings and short
  labels, not for body text or dense UI.
- Dashboard headings and the side menu's section labels use a Latin subset of
  Orbit embedded in the binary (`internal/dashboard/static/orbit-latin.woff2`,
  about 15 KB).
- Dashboard UI: `system-ui, -apple-system, "Segoe UI", Roboto, sans-serif`.
- Logs and code: `"JetBrains Mono", ui-monospace, monospace`.

## Usage

- Keep clear space around the logo of at least the sail's width.
- Don't recolour the mark outside the variants here, rotate it, or add effects.
- Below 24px use `ferry-favicon` (no wave); at exactly 16px use the
  pixel-snapped file or `favicon.ico`.
- The bookmark-sail motif and the name "Ferry" were chosen to stay clear of
  browser vendor marks and of the unrelated "Browsersync" project. Run a
  trademark search before any public release.

## Rebuilding

`src/build_assets.py` regenerates every SVG, PNG and the ICO from code:

```sh
pip install fonttools cairosvg pillow
curl -LO "https://raw.githubusercontent.com/google/fonts/main/ofl/orbit/Orbit-Regular.ttf"
python3 src/build_assets.py Orbit-Regular.ttf .
python3 src/brand_sheet.py . Orbit-Regular.ttf   # regenerates ferry-brand-sheet.png
```

Wordmark tuning: `FERRY_TRACKING` (default `-60`) and `FERRY_EMBOLDEN`
(default `40`, set `0` for Orbit's plain weight) are read from the
environment.
