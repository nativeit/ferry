# Ferry

**Your browsers, on the same page.** Ferry is a small, CLI-first tool that keeps
bookmarks, session cookies and settings in step across Firefox and
Chromium-based browsers. It runs as an ultra-light scheduled job: a quick check
at login and every hour, and a real sync only in your maintenance window, and
only when something changed.

> Status: early development (v0.x). Linux first; Windows and macOS are on the
> [roadmap](ROADMAP.md). The original spec is in [IDEA.md](IDEA.md).

<p align="center">
  <img src="docs/images/dashboard-dark.png" alt="The Ferry dashboard home screen in dark mode: sync status, browser cards for Brave, Google Chrome and Firefox, and toggles for what Ferry syncs" width="900">
</p>

## Features

| Area | Default | What it does |
|------|---------|--------------|
| Bookmarks | **on** | Copies the primary browser's bookmarks into an `Imported <Browser>` folder in every other browser. Or **Full Sync**: the same tree everywhere (three-way merge; priority wins conflicts; deletions propagate). |
| Cookies | **off (opt-in)** | Syncs session cookies only for domains you whitelist (or common session-cookie names with auto mode). |
| Settings | on (report only) | Compares settings (homepage, downloads, Do Not Track, passwords, autofill, session restore, plus your own mappings) and proposes changes. Nothing is applied without your approval. |
| Extensions | off | Lists and matches extensions by name; links to store pages for missing ones (manual install). |
| Service | prompted | systemd user timers: change check at login + hourly, sync in the maintenance window (default daily `00:00:00`). No resident daemon. |
| Dashboard | `ferry dashboard` | Local web UI on 127.0.0.1: a home screen with sync status and one-click check/dry run/sync, a side menu with a page per feature (browsers, bookmarks, cookies, browser settings, extensions, schedule, activity log), and an All settings page with every option plus import/export. Works offline: icons and fonts are built in. |

Supported on Linux: Firefox, LibreWolf, Google Chrome, Chromium, Brave,
Microsoft Edge, Vivaldi, Opera (deb, snap and flatpak installs).

**Safety:** Ferry reads browser databases through snapshot copies, so reads are
safe while a browser runs. It only *writes* to a browser that is closed; a
running browser is deferred to the next window. Every write first saves a
`*.ferry-bak` copy of the file it changes.

## Quick start

```sh
make build              # -> ./bin/ferry (needs Go 1.26+), or: make docker-build
./bin/ferry             # first run: interactive setup, writes ./.conf
./bin/ferry sync -n     # dry run: show what would change
./bin/ferry sync        # sync now
./bin/ferry dashboard   # local web UI
```

On first run (no `.conf` found) Ferry walks you through choosing browsers, the
primary browser, priorities, features and the maintenance window, saves
everything to `$PWD/.conf`, and offers to install the background service.

![First-run setup in the terminal: Ferry finds Brave, Chrome and Firefox, asks for priorities, features and a maintenance window, saves .conf and installs the service](docs/images/onboarding.gif)

## Dashboard

`ferry dashboard` opens a local web UI (127.0.0.1 only, token-protected). It
follows your system's light or dark theme, or you can pick one.

| Home (light) | Browsers |
|---|---|
| ![Dashboard home screen in light mode](docs/images/dashboard-light.png) | ![Browsers page with priorities, status and the primary browser](docs/images/browsers.png) |

The **All settings** page keeps every option on one screen, with settings
proposals and import/export of your preferences:

![All settings page: browsers table, options form, status, settings proposals and log](docs/images/all-settings.png)

The images above come from a sandbox with fake browser profiles; see
[docs/images/README.md](docs/images/README.md) to regenerate them.

## Configuration

Precedence, highest first: **CLI flags > environment variables (incl. `.env`) > `.conf` > defaults.**

- `.conf` (TOML) in the working directory, or `--config FILE` / `FERRY_CONF`.
- `.env` in the working directory (or `--env-file`) is sourced before anything
  else runs. See [.env.example](.env.example) for every variable.
- Primary browser: the system default browser unless you set
  `--primary` / `FERRY_PRIMARY` / `general.primary`.
- Priority (`0`-`100`, default `0` = automatic) orders browsers and decides
  conflicts: `--priority`, `FERRY_PRIORITY`, or per browser in `.conf`.
- Full sync: `--full-sync`, `FERRY_FULL_SYNC=true`, `bookmarks.mode = "full"`, or the dashboard.
- Cookie whitelist: `cookies.domains`, or a file via `--cookies-whitelist` /
  `FERRY_COOKIES_WHITELIST` ([example](examples/cookies-whitelist.conf)).
- Settings mappings: `--browser-prefs` / `FERRY_BROWSER_PREFS`
  ([example](examples/browser-prefs.conf)).

```sh
ferry config set bookmarks.mode full
ferry config set cookies.domains "github.com,example.org"
ferry config browser add brave --priority 50
ferry config export -o my-ferry.conf      # and: ferry config import my-ferry.conf
```

## Commands

```
ferry                      status (or onboarding on first run)
ferry init                 run the setup again
ferry browsers             browsers found on this system
ferry status               config, browsers, last check/sync
ferry check                quick change check (used by the service)
ferry sync [--bookmarks] [--cookies] [--prefs] [-n]
ferry run --scheduled      maintenance-window job (used by the service)
ferry export bookmarks [-b BROWSER] [-f html|json] [-o FILE]
ferry cookies list|sync
ferry prefs diff|apply
ferry extensions list|match|install --to BROWSER [--open]
ferry config path|show|get|set|export|import|browser add|remove
ferry service install [--window "03:30"]|uninstall|status|print
ferry dashboard [--addr 127.0.0.1:7878] [--no-open]
ferry version
```

The maintenance window accepts `HH:MM[:SS]` (daily) or any systemd calendar
expression such as `"Sun *-*-* 03:00"`. User timers run while you are logged
in; a missed window runs at your next login.

## Known limits

- Cookies: Chromium cookie keys come from the Secret Service (GNOME Keyring /
  KeePassXC) via `secret-tool`; KWallet is not supported yet. Sites using
  Chrome's device-bound sessions (e.g. Google sign-in on newer Chrome) cannot
  be carried to another browser.
- Browser cloud sync (Chrome Sync, Firefox Sync) may overwrite what Ferry wrote.
- Extension *data* is not synced; only matching and install links.

## Development

```sh
make help            # all targets
make test lint       # tests + gofmt/vet
make fixtures        # fake Firefox/Chrome profiles in ./tmp/fakehome
make docker-test     # tests in Docker
make docker-shell    # Go + delve + sqlite3 container
make docker-debug    # ferry under delve on :2345 against fake profiles (ARGS="sync -n")
```

Layout: `cmd/ferry` (entry point), `internal/cli` (commands), `internal/config`,
`internal/browser` (detection), `internal/bookmarks`, `internal/cookies`,
`internal/prefs`, `internal/extensions`, `internal/syncer` (engine),
`internal/state`, `internal/service` (systemd), `internal/dashboard`,
`internal/onboard`.

### Versioning and releases

Semantic versions come from git tags and [Conventional Commits](https://www.conventionalcommits.org/)
(`feat:` -> minor, `fix:`/other -> patch, `feat!:` or `BREAKING CHANGE` -> major,
minor while below v1.0.0). Forgejo Actions:

- any branch / PR: `.forgejo/workflows/ci.yml` (lint, test, build)
- push to `main`: tag and publish a pre-release `vX.Y.Z-rc.N`
- push to `release`: tag and publish the stable `vX.Y.Z`

Releases contain Linux amd64/arm64 archives plus `SHA256SUMS`. The release
workflow needs a repository secret `RELEASE_TOKEN` (a Forgejo token with
`write:repository`). The workflows use the runner label `docker`; adjust
`runs-on` if your runner uses another label.
