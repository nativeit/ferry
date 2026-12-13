# Ferry: branding ideas

Working notes to come back to. Nothing here is final.

## Core idea

Ferry carries your stuff from one browser to another, quietly and on a schedule.
The metaphor is a small, dependable boat that crosses between islands (browsers)
at set times (the maintenance window) and only sails when there is cargo
(detected changes).

## Name usage

- Product name: **Ferry**
- Command: `ferry` (e.g. `ferry sync`, `ferry export bookmarks`, `ferry check`)
- Repo / package: `ferry`, Go module `.../ferry`
- Possible long form for disambiguation: "Ferry: browser sync" or "Ferry for browsers"
- To check before going public: GitHub, Codeberg, Homebrew, AUR, Snap, Flathub and
  Docker Hub for clashes. If `ferry` is taken somewhere that matters, fall back
  to `ferryman` or `bferry` for the binary/package while keeping "Ferry" as the brand.

## Taglines

- "Your browsers, on the same page."
- "Bookmarks and sessions, carried across."
- "Every browser, one shore."
- "Quiet crossings for your browser data."
- "Switch browsers. Keep your place."
- "Sails only when there's cargo." (good for explaining the change check)

## Voice and tone

- Calm, plain and reassuring. The tool touches cookies and bookmarks, so
  trust matters more than cleverness.
- Light nautical vocabulary used sparingly, never in error messages:
  - "crossing" = a sync run
  - "cargo" = pending changes
  - "harbor" / "port" = a configured browser
  - "manifest" = the list of what will change (dry run)
  - "timetable" = the maintenance window
- Errors and prompts stay literal: "Firefox is running, sync postponed to 00:00."

## Logo concepts

1. **Two shores, one wake**: two rounded squares (browser windows) with a curved
   wake line joining them, a small boat at the apex of the curve.
2. **Bookmark sail**: a ribbon bookmark shape used as the boat's sail on a
   simple hull. Works well as a monochrome favicon/tray icon.
3. **Circular route**: a ring made of two arrows (sync) where one arrow head is
   a bow of a boat. Reads as "sync" first, "ferry" second.
4. **Wordmark**: lowercase `ferry` in a rounded geometric sans, with the two
   `r`s joined by a wave stroke.

Tray / status icon states (concept 2 works best small):
- idle: outline
- changes pending: filled sail
- syncing: animated wake
- error: sail with a small dot

## Color ideas

| Role        | Name         | Hex       | Notes                                 |
|-------------|--------------|-----------|---------------------------------------|
| Primary     | Harbor Teal  | `#0F766E` | Calm, trustworthy, good on light/dark |
| Accent      | Buoy Orange  | `#F97316` | Pending changes, call-to-action       |
| Deep        | Night Water  | `#0B1F2A` | Dark mode background, wordmark        |
| Neutral     | Sailcloth    | `#F5F1E8` | Light mode surface                    |
| Success     | Calm Sea     | `#16A34A` |                                       |
| Danger      | Signal Red   | `#DC2626` |                                       |

Check contrast (WCAG AA) before locking these in.

## Typography

- Wordmark/headings: a rounded geometric sans (e.g. Nunito, Quicksand, Manrope).
- UI/body: system UI stack for the dashboard so it feels native and loads instantly.
- Monospace for logs/CLI docs: JetBrains Mono or the system monospace.

## CLI personality

- Banner on first run (onboarding), kept to one line:
  `ferry: let's get your browsers on the same page.`
- Status output uses a compact table; colors follow the palette (teal ok,
  orange pending, red error); `--no-color` and `NO_COLOR` respected.
- Dry-run output is called the "manifest".

## Dashboard look

- Single page, card per browser ("harbors"), each showing detected profile,
  priority, last crossing, pending cargo.
- Top bar: next crossing time (maintenance window) and a "Sail now" button.
- Log panel styled like a ship's log: timestamped, monospace, filterable.

## Open questions

- Is the nautical theme welcome, or should Ferry look neutral/utilitarian?
- Public project (needs a clash-free name, a site, maybe Codeberg) or personal tool?
- Mascot? (a small otter or gull piloting the boat), optional.
