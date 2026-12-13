package cookies

import (
	"fmt"
	"path/filepath"
	"time"

	"code.dev.nativeit.net/nativeit/ferry/internal/dbutil"
)

// FirefoxPath returns the cookie DB of a Firefox profile.
func FirefoxPath(profile string) string { return filepath.Join(profile, "cookies.sqlite") }

// Firefox stores expiry in seconds in older versions and in milliseconds in
// newer ones; values above this threshold are treated as milliseconds.
const msThreshold = 100_000_000_000

// ReadFirefox reads cookies that match f (only first-party, non-container ones).
func ReadFirefox(path string, f Filter) ([]Cookie, error) {
	db, done, err := dbutil.Snapshot(path)
	if err != nil {
		return nil, err
	}
	defer done()
	rows, err := db.Query(`SELECT host, name, value, path, expiry, isSecure, isHttpOnly, sameSite,
		creationTime, lastAccessed FROM moz_cookies WHERE originAttributes = ''`)
	if err != nil {
		return nil, fmt.Errorf("query cookies: %w", err)
	}
	defer rows.Close()
	var out []Cookie
	for rows.Next() {
		var c Cookie
		var exp, created, access int64
		var same int
		if err := rows.Scan(&c.Host, &c.Name, &c.Value, &c.Path, &exp, &c.Secure, &c.HTTPOnly, &same, &created, &access); err != nil {
			return nil, err
		}
		if !f.Match(c) {
			continue
		}
		if exp > msThreshold {
			c.Expires = time.UnixMilli(exp)
		} else if exp > 0 {
			c.Expires = time.Unix(exp, 0)
		}
		c.SameSite = same // Firefox: 0 none, 1 lax, 2 strict
		c.Created, c.LastAccess = time.UnixMicro(created), time.UnixMicro(access)
		out = append(out, c)
	}
	return out, rows.Err()
}

// WriteFirefox upserts cookies into cookies.sqlite. Firefox must be closed.
func WriteFirefox(path string, cs []Cookie) error {
	db, err := dbutil.OpenWrite(path)
	if err != nil {
		return err
	}
	defer db.Close()
	info, err := columnInfo(db, "moz_cookies")
	if err != nil {
		return err
	}
	var maxExp int64
	_ = db.QueryRow(`SELECT COALESCE(MAX(expiry), 0) FROM moz_cookies`).Scan(&maxExp)
	useMS := maxExp > msThreshold

	tx, err := db.Begin()
	if err != nil {
		return err
	}
	now := time.Now().UnixMicro()
	for _, c := range cs {
		exp := c.Expires
		if exp.IsZero() {
			// Firefox has no session flag in the DB; keep it for a day.
			exp = time.Now().Add(24 * time.Hour)
		}
		expiry := exp.Unix()
		if useMS {
			expiry = exp.UnixMilli()
		}
		same := c.SameSite
		if same < 0 {
			same = SameSiteNone
		}
		scheme := 1 // http
		if c.Secure {
			scheme = 2 // https
		}
		created := now
		if !c.Created.IsZero() {
			created = c.Created.UnixMicro()
		}
		vals := map[string]any{
			"originAttributes": "", "name": c.Name, "value": c.Value, "host": c.Host, "path": c.Path,
			"expiry": expiry, "lastAccessed": now, "creationTime": created, "isSecure": c.Secure,
			"isHttpOnly": c.HTTPOnly, "inBrowserElement": 0, "sameSite": same, "rawSameSite": same,
			"schemeMap": scheme, "isPartitionedAttributeSet": 0, "updateTime": now,
		}
		if _, err := tx.Exec(`DELETE FROM moz_cookies WHERE name = ? AND host = ? AND path = ? AND originAttributes = ''`,
			c.Name, c.Host, c.Path); err != nil {
			tx.Rollback()
			return err
		}
		q, args := buildInsert("moz_cookies", info, vals)
		if _, err := tx.Exec(q, args...); err != nil {
			tx.Rollback()
			return fmt.Errorf("insert cookie %s %s: %w", c.Host, c.Name, err)
		}
	}
	return tx.Commit()
}
