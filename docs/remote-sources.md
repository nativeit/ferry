# Online bookmark services ("remote sources")

Ferry can sync with popular open-source, self-hostable bookmark services:

| Type         | Service                                                     | Credential                                   | Folders                       |
|--------------|-------------------------------------------------------------|----------------------------------------------|-------------------------------|
| `linkding`   | [linkding](https://linkding.link)                           | API token (Settings > Integrations)          | flat; pushes add tags         |
| `nextcloud`  | [Nextcloud Bookmarks](https://apps.nextcloud.com/apps/bookmarks), also what Floccus' Nextcloud modes use | username + app password | real folders          |
| `karakeep`   | [Karakeep](https://karakeep.app) (formerly Hoarder)         | API key (Settings > API Keys)                | manual lists become folders   |
| `linkwarden` | [Linkwarden](https://linkwarden.app)                        | access token (Settings > Access Tokens)      | collections become folders    |
| `xbel`       | An XBEL file on WebDAV, as written by [Floccus](https://floccus.org) | optional username + password        | real folders                  |

Aliases: `hoarder` = `karakeep`, `floccus` / `webdav` = `xbel`.

## What sync does

- **pull** (default): the service's bookmarks are written into every configured
  browser, in a folder of their own: `From <id>` under Other Bookmarks (change
  it with `folder`). The folder is replaced on each sync, like the
  `Imported <browser>` folders.
- **push**: the primary browser's bookmarks are **added** to the service.
  Pushes never delete or edit anything on a service, and a URL the service
  already has is skipped. Folders pulled from services are never pushed back,
  so two services cannot feed each other in a loop.
  - linkding, Karakeep and Linkwarden: folder names become tags, plus the
    remote's `tags`. Linkwarden links go into the `target` collection
    (default `Ferry`).
  - Nextcloud: bookmarks go into the `target` folder (default `Ferry`),
    mirroring the browser's folders.
  - XBEL: bookmarks are added at their folder path; the file is written back
    with `If-Match`, so a concurrent change makes Ferry retry next time
    instead of losing it. Ferry does not write while Floccus' `.lock` file
    exists. Passphrase-encrypted Floccus files are not supported.
- **both**: push, then pull.

Browsers that are running are skipped and retried in the next window, as for
local sync. Only `http(s)` bookmarks are pushed.

## Schedule and resource use

The login/hourly change check stays offline: it only looks at local files.
Remote sources are checked once per maintenance window: if neither the
browsers nor any pulled service changed since the last sync, the window is
skipped as before.

## Credentials

Ferry never writes credentials to the `.conf` file (it refuses to load one
that has a `token` key). It looks in this order:

1. `FERRY_REMOTE_<ID>_TOKEN` in the environment or `.env` (id upper-cased,
   `-` becomes `_`; e.g. `FERRY_REMOTE_HOME_LINKS_TOKEN` for `home-links`);
2. the system keyring, via the Secret Service (`secret-tool` from libsecret:
   GNOME Keyring, KeePassXC, KWallet's Secret Service bridge). Entries are
   stored with the attributes `service=ferry remote=<id>`.

macOS and Windows keyrings are not supported yet; use the variable there.

## CLI

```sh
ferry remote add home-links --type linkding --url https://links.example.org --direction both --tags ferry
ferry remote login home-links          # prompts (hidden) and stores in the keyring
ferry remote test home-links           # checks URL and credential
ferry remote sync [id...] [--dry-run]  # remote work only, now
ferry remote export home-links -f html > links.html
ferry remote set home-links --direction pull --disable
ferry remote list
ferry remote logout home-links
ferry remote remove home-links         # also deletes the keyring entry

ferry sync --no-remotes                # a normal sync without services
```

`--secret-stdin` on `add` and `--stdin` on `login` read the secret from stdin
for scripts.

## .conf

```toml
[[remote]]
id = "home-links"
type = "linkding"
url = "https://links.example.org"
enabled = true
direction = "both"          # pull | push | both
folder = "From {remote}"    # browser folder for pulled bookmarks
target = "Ferry"            # Nextcloud folder / Linkwarden collection for pushes
tags = ["ferry"]            # extra tags for pushed bookmarks

[[remote]]
id = "nc"
type = "nextcloud"
url = "https://cloud.example.org"   # or the full .../index.php/apps/bookmarks URL
username = "steve"
enabled = true
direction = "pull"
```

## Dashboard

**Online sources** in the side menu lists each source with where its
credential comes from (never the credential itself), its last status and
counts, and buttons to test, sync now, edit and remove. The form stores the
token in the keyring.

## Not yet supported

Shiori, Wallabag, xBrowserSync (client-side encryption), encrypted XBEL,
Floccus' Google Drive and Git backends, and taking part in full-sync merges
(with deletions) rather than as a pulled folder. See ROADMAP.md.

## Tests

All adapters are tested against in-process fakes of each service's API
(`internal/remote/remotetest`), never real accounts.
