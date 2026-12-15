# Ferry roadmap

Ferry's core is file-based: it reads and writes each browser's own profile
files, so it works offline and on a schedule (the maintenance window). Items
below are planned on top of that core.

## Now (v0.x, Linux first)

- [x] CLI, `.conf` (TOML) + `.env` configuration, interactive onboarding
- [x] Browser detection on Linux (Firefox, LibreWolf, Chrome, Chromium, Brave, Edge, Vivaldi, Opera; deb, snap and flatpak paths)
- [x] Bookmarks: import mode ("Imported {browser}" folder) and full sync (three-way merge, priority wins conflicts)
- [x] Cookies (opt-in): whitelist / auto-common selection, Chromium v10/v11 decryption via Secret Service
- [x] Preferences: built-in Chromium <-> Firefox mappings, diff + approve-to-apply
- [x] Extensions: list and match by name, store search links for missing ones
- [x] Lightweight service: systemd user timers for the login/hourly change check and the maintenance window
- [x] Local web dashboard
- [x] Online bookmark services ("remote sources", `ferry remote`): linkding, Nextcloud Bookmarks
      (also Floccus' Nextcloud modes), Karakeep (Hoarder), Linkwarden, Floccus XBEL files on WebDAV.
      Pull into a browser folder, additive push from the primary; credentials in the keyring or `.env`
- [ ] More remote sources: Shiori, Wallabag (read-it-later), xBrowserSync (needs its client-side
      encryption), Floccus encrypted XBEL, Floccus Google Drive / Git backends
- [ ] Remote sources in full-sync mode as merge participants (with deletions), not only as folders
- [ ] Keyring backends for macOS (Keychain) and Windows (Credential Manager); env vars work everywhere
- [ ] KWallet support for Chromium cookie keys on KDE
- [ ] Bookmark separators and Firefox keywords/tags
- [ ] Per-site preferences (zoom, permissions) translation

## Next: Windows and macOS

- [ ] Windows: profile paths, default browser (UserChoice), Task Scheduler service, DPAPI cookie keys.
      Chrome 127+ app-bound cookie encryption blocks external decryption; cookie sync for
      Chromium on Windows is expected to need Ferry Bridge (below).
- [ ] macOS: profile paths, default browser (LaunchServices), launchd LaunchAgent,
      Keychain cookie keys, Safari (WebKit) bookmarks plist and `Cookies.binarycookies`
      (needs Full Disk Access).

## Later: Ferry Bridge (optional browser extension)

An optional companion WebExtension for Chromium, Firefox and Safari that talks to
the local `ferry` binary over **native messaging**. The file-based adapters stay
the core; the bridge is an add-on for users who want live sync.

What it adds:

- Live bookmark and cookie sync **while a browser is open**, through the official
  `bookmarks` and `cookies` APIs (including HttpOnly cookies). This removes today's
  rule that a browser must be closed before Ferry writes to it.
- No database parsing or cookie decryption for those data types, so browser updates
  are less likely to break sync (and it sidesteps Chrome's app-bound encryption on Windows).

Limits and costs to plan for:

- Works only while the browser runs; scheduled/offline sync still uses the file adapters.
- Most settings and the installed-extension list are out of reach of extension APIs,
  so preference matching and extension install stay file-based.
- Three extensions to ship and maintain: Firefox needs Mozilla (AMO) signing, Chrome
  warns about extensions not from the Web Store, Safari needs an Xcode app wrapper and
  an Apple developer account.
- Users must install it in every browser and profile they want live sync for.

Rough plan:

- [ ] Native messaging host manifest installed by `ferry service install` (per browser)
- [ ] Bridge protocol (JSON over stdio): hello/version, push changes, pull pending changes
- [ ] Chromium (MV3) and Firefox extensions from one codebase; Safari wrapper last
- [ ] Ferry prefers the bridge for a browser when it is connected, file adapters otherwise

## Ideas / maybe

- Tray icon with status (see branding notes)
- Packaging: .deb, AUR, Homebrew, winget
- Extension data sync for specific popular extensions that offer export/import
