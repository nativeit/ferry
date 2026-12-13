package cookies

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"code.dev.nativeit.net/nativeit/ferry/internal/dbutil"
)

// unixToWebkit is the number of microseconds between 1601-01-01 and 1970-01-01.
// (time.Duration overflows over that span, so plain integer math is used.)
const unixToWebkit = 11644473600 * 1_000_000

func fromChrome(us int64) time.Time {
	if us <= 0 {
		return time.Time{}
	}
	return time.UnixMicro(us - unixToWebkit)
}

func toChrome(t time.Time) int64 {
	if t.IsZero() {
		return 0
	}
	return t.UnixMicro() + unixToWebkit
}

// ChromiumPath returns the cookie DB of a Chromium profile (Network/Cookies
// on current versions, Cookies on old ones).
func ChromiumPath(profile string) string {
	p := filepath.Join(profile, "Network", "Cookies")
	if _, err := os.Stat(p); err == nil {
		return p
	}
	return filepath.Join(profile, "Cookies")
}

func metaVersion(q interface {
	QueryRow(string, ...any) *sql.Row
}) int {
	var v string
	if err := q.QueryRow(`SELECT value FROM meta WHERE key = 'version'`).Scan(&v); err != nil {
		return 0
	}
	n, _ := strconv.Atoi(v)
	return n
}

// ReadChromium reads cookies that match f. Values that cannot be decrypted
// are skipped and counted in skipped.
func ReadChromium(path string, keys ChromiumKeys, f Filter) (out []Cookie, skipped int, err error) {
	db, done, err := dbutil.Snapshot(path)
	if err != nil {
		return nil, 0, err
	}
	defer done()
	ver := metaVersion(db)
	rows, err := db.Query(`SELECT host_key, name, value, encrypted_value, path, expires_utc,
		is_secure, is_httponly, samesite, creation_utc, last_access_utc FROM cookies`)
	if err != nil {
		return nil, 0, fmt.Errorf("query cookies: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var c Cookie
		var enc []byte
		var exp, created, access int64
		if err := rows.Scan(&c.Host, &c.Name, &c.Value, &enc, &c.Path, &exp, &c.Secure, &c.HTTPOnly,
			&c.SameSite, &created, &access); err != nil {
			return nil, 0, err
		}
		if !f.Match(c) {
			continue
		}
		if c.Value == "" && len(enc) > 0 {
			v, err := keys.Decrypt(enc, c.Host, ver)
			if err != nil {
				skipped++
				continue
			}
			c.Value = v
		}
		c.Expires, c.Created, c.LastAccess = fromChrome(exp), fromChrome(created), fromChrome(access)
		out = append(out, c)
	}
	return out, skipped, rows.Err()
}

// WriteChromium upserts cookies into a Chromium cookie DB. The browser must
// be closed.
func WriteChromium(path string, keys ChromiumKeys, cs []Cookie) error {
	db, err := dbutil.OpenWrite(path)
	if err != nil {
		return err
	}
	defer db.Close()
	ver := metaVersion(db)
	info, err := columnInfo(db, "cookies")
	if err != nil {
		return err
	}
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	now := toChrome(time.Now())
	for _, c := range cs {
		enc, err := keys.Encrypt(c.Value, c.Host, ver)
		if err != nil {
			tx.Rollback()
			return err
		}
		scheme, port := 1, 80
		if c.Secure {
			scheme, port = 2, 443
		}
		persistent := !c.Expires.IsZero()
		created := toChrome(c.Created)
		if created == 0 {
			created = now
		}
		vals := map[string]any{
			"creation_utc": created, "host_key": c.Host, "top_frame_site_key": "", "name": c.Name,
			"value": "", "encrypted_value": enc, "path": c.Path, "expires_utc": toChrome(c.Expires),
			"is_secure": c.Secure, "is_httponly": c.HTTPOnly, "last_access_utc": now,
			"has_expires": persistent, "is_persistent": persistent, "priority": 1, "samesite": c.SameSite,
			"source_scheme": scheme, "source_port": port, "last_update_utc": now, "source_type": 0,
			"has_cross_site_ancestor": 0,
		}
		where := `DELETE FROM cookies WHERE host_key = ? AND name = ? AND path = ?`
		args := []any{c.Host, c.Name, c.Path}
		if _, ok := info["top_frame_site_key"]; ok {
			where += ` AND top_frame_site_key = ''`
		}
		if _, err := tx.Exec(where, args...); err != nil {
			tx.Rollback()
			return err
		}
		q, qargs := buildInsert("cookies", info, vals)
		if _, err := tx.Exec(q, qargs...); err != nil {
			tx.Rollback()
			return fmt.Errorf("insert cookie %s %s: %w", c.Host, c.Name, err)
		}
	}
	return tx.Commit()
}
