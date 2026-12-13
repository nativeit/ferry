// Package testutil builds fake browser profiles for tests and local debugging.
// Schemas follow current Firefox and Chromium closely enough to exercise
// Ferry's readers and writers.
package testutil

import (
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"time"

	_ "modernc.org/sqlite"
)

const firefoxSchema = `
CREATE TABLE moz_origins (id INTEGER PRIMARY KEY, prefix TEXT NOT NULL, host TEXT NOT NULL,
  frecency INTEGER NOT NULL, recalc_frecency INTEGER NOT NULL DEFAULT 0, alt_frecency INTEGER,
  recalc_alt_frecency INTEGER NOT NULL DEFAULT 0, UNIQUE (prefix, host));
CREATE TABLE moz_places (id INTEGER PRIMARY KEY, url LONGVARCHAR, title LONGVARCHAR, rev_host LONGVARCHAR,
  visit_count INTEGER DEFAULT 0, hidden INTEGER DEFAULT 0 NOT NULL, typed INTEGER DEFAULT 0 NOT NULL,
  frecency INTEGER DEFAULT -1 NOT NULL, last_visit_date INTEGER, guid TEXT,
  foreign_count INTEGER DEFAULT 0 NOT NULL, url_hash INTEGER DEFAULT 0 NOT NULL, description TEXT,
  preview_image_url TEXT, site_name TEXT, origin_id INTEGER REFERENCES moz_origins(id),
  recalc_frecency INTEGER NOT NULL DEFAULT 0, alt_frecency INTEGER, recalc_alt_frecency INTEGER NOT NULL DEFAULT 0);
CREATE UNIQUE INDEX moz_places_guid_uniqueindex ON moz_places (guid);
CREATE TABLE moz_bookmarks (id INTEGER PRIMARY KEY, type INTEGER, fk INTEGER DEFAULT NULL, parent INTEGER,
  position INTEGER, title LONGVARCHAR, keyword_id INTEGER, folder_type TEXT, dateAdded INTEGER,
  lastModified INTEGER, guid TEXT, syncStatus INTEGER NOT NULL DEFAULT 0, syncChangeCounter INTEGER NOT NULL DEFAULT 1);
CREATE UNIQUE INDEX moz_bookmarks_guid_uniqueindex ON moz_bookmarks (guid);
INSERT INTO moz_bookmarks (id, type, parent, position, title, guid) VALUES
  (1, 2, 0, 0, '', 'root________'),
  (2, 2, 1, 0, 'menu', 'menu________'),
  (3, 2, 1, 1, 'toolbar', 'toolbar_____'),
  (4, 2, 1, 2, 'tags', 'tags________'),
  (5, 2, 1, 3, 'unfiled', 'unfiled_____'),
  (6, 2, 1, 4, 'mobile', 'mobile______');
`

const firefoxCookies = `
CREATE TABLE moz_cookies (id INTEGER PRIMARY KEY, originAttributes TEXT NOT NULL DEFAULT '', name TEXT,
  value TEXT, host TEXT, path TEXT, expiry INTEGER, lastAccessed INTEGER, creationTime INTEGER,
  isSecure INTEGER, isHttpOnly INTEGER, inBrowserElement INTEGER DEFAULT 0, sameSite INTEGER DEFAULT 0,
  rawSameSite INTEGER DEFAULT 0, schemeMap INTEGER DEFAULT 0, isPartitionedAttributeSet INTEGER DEFAULT 0,
  CONSTRAINT moz_uniqueid UNIQUE (name, host, path, originAttributes));
`

const chromiumCookies = `
CREATE TABLE meta(key LONGVARCHAR NOT NULL UNIQUE PRIMARY KEY, value LONGVARCHAR);
INSERT INTO meta VALUES ('version', '24');
CREATE TABLE cookies(creation_utc INTEGER NOT NULL, host_key TEXT NOT NULL, top_frame_site_key TEXT NOT NULL,
  name TEXT NOT NULL, value TEXT NOT NULL, encrypted_value BLOB NOT NULL, path TEXT NOT NULL,
  expires_utc INTEGER NOT NULL, is_secure INTEGER NOT NULL, is_httponly INTEGER NOT NULL,
  last_access_utc INTEGER NOT NULL, has_expires INTEGER NOT NULL, is_persistent INTEGER NOT NULL,
  priority INTEGER NOT NULL, samesite INTEGER NOT NULL, source_scheme INTEGER NOT NULL,
  source_port INTEGER NOT NULL, last_update_utc INTEGER NOT NULL, source_type INTEGER NOT NULL,
  has_cross_site_ancestor INTEGER NOT NULL);
CREATE UNIQUE INDEX cookies_unique_index ON cookies(host_key, top_frame_site_key, has_cross_site_ancestor, name, path, source_scheme, source_port);
`

func execSQL(path, script string) error {
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return err
	}
	defer db.Close()
	_, err = db.Exec(script)
	return err
}

// FirefoxProfile creates ~/.mozilla/firefox/<name> under home with
// profiles.ini, an empty places.sqlite and cookies.sqlite, and prefs.js.
func FirefoxProfile(home, name string) (string, error) {
	data := filepath.Join(home, ".mozilla", "firefox")
	prof := filepath.Join(data, name)
	if err := os.MkdirAll(prof, 0o755); err != nil {
		return "", err
	}
	ini := "[Profile0]\nName=default-release\nIsRelative=1\nPath=" + name + "\nDefault=1\n\n[General]\nStartWithLastProfile=1\nVersion=2\n"
	if err := os.WriteFile(filepath.Join(data, "profiles.ini"), []byte(ini), 0o644); err != nil {
		return "", err
	}
	if err := execSQL(filepath.Join(prof, "places.sqlite"), firefoxSchema); err != nil {
		return "", err
	}
	if err := execSQL(filepath.Join(prof, "cookies.sqlite"), firefoxCookies); err != nil {
		return "", err
	}
	prefs := `// Mozilla User Preferences
user_pref("browser.startup.homepage", "https://start.example.org/");
user_pref("privacy.donottrackheader.enabled", true);
`
	return prof, os.WriteFile(filepath.Join(prof, "prefs.js"), []byte(prefs), 0o644)
}

// ChromeProfile creates ~/.config/google-chrome/Default under home with a
// Bookmarks file, a cookie DB and Preferences.
func ChromeProfile(home string) (string, error) {
	data := filepath.Join(home, ".config", "google-chrome")
	prof := filepath.Join(data, "Default")
	if err := os.MkdirAll(filepath.Join(prof, "Network"), 0o755); err != nil {
		return "", err
	}
	if err := execSQL(filepath.Join(prof, "Network", "Cookies"), chromiumCookies); err != nil {
		return "", err
	}
	now := time.Now().UnixMicro() + 11644473600*1_000_000
	ts := itoa(now)
	bm := map[string]any{
		"version": 1,
		"roots": map[string]any{
			"bookmark_bar": map[string]any{"type": "folder", "name": "Bookmarks bar", "id": "1", "date_added": ts, "guid": "0bc5d13f-2cba-5d74-951f-3f233fe6c908",
				"children": []any{
					map[string]any{"type": "url", "name": "Go", "url": "https://go.dev/", "id": "4", "date_added": ts, "guid": "11111111-1111-4111-8111-111111111111"},
					map[string]any{"type": "folder", "name": "Work", "id": "5", "date_added": ts, "guid": "22222222-2222-4222-8222-222222222222",
						"children": []any{map[string]any{"type": "url", "name": "Forgejo", "url": "https://forgejo.org/", "id": "6", "date_added": ts, "guid": "33333333-3333-4333-8333-333333333333"}}},
				}},
			"other":  map[string]any{"type": "folder", "name": "Other bookmarks", "id": "2", "date_added": ts, "guid": "82b081ec-3dd3-529c-8475-ab6c344590dd", "children": []any{}},
			"synced": map[string]any{"type": "folder", "name": "Mobile bookmarks", "id": "3", "date_added": ts, "guid": "4cf2e351-0e85-532b-bb37-df045d8f8d0f", "children": []any{}},
		},
	}
	b, _ := json.MarshalIndent(bm, "", "  ")
	if err := os.WriteFile(filepath.Join(prof, "Bookmarks"), b, 0o600); err != nil {
		return "", err
	}
	prefs := `{"homepage":"https://www.google.com/","enable_do_not_track":false,"download":{"default_directory":"/tmp/dl","prompt_for_download":true}}`
	if err := os.WriteFile(filepath.Join(prof, "Preferences"), []byte(prefs), 0o600); err != nil {
		return "", err
	}
	return prof, os.WriteFile(filepath.Join(data, "Local State"), []byte(`{"profile":{"last_used":"Default"}}`), 0o600)
}

func itoa(n int64) string { return strconv.FormatInt(n, 10) }
