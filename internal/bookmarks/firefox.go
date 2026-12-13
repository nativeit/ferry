package bookmarks

import (
	"crypto/rand"
	"database/sql"
	"encoding/base64"
	"fmt"
	"net/url"
	"path/filepath"
	"strings"
	"time"

	"code.dev.nativeit.net/nativeit/ferry/internal/dbutil"
)

// Firefox stores bookmarks in <profile>/places.sqlite (moz_bookmarks joined
// to moz_places). Firefox timestamps are microseconds since the Unix epoch.

// Firefox root GUIDs.
const (
	ffRoot    = "root________"
	ffMenu    = "menu________"
	ffToolbar = "toolbar_____"
	ffUnfiled = "unfiled_____"
	ffMobile  = "mobile______"
)

const (
	ffTypeURL    = 1
	ffTypeFolder = 2
)

// FirefoxPath returns the places database of a Firefox profile.
func FirefoxPath(profile string) string { return filepath.Join(profile, "places.sqlite") }

// ReadFirefox reads bookmarks from places.sqlite via a snapshot copy, so it
// is safe while Firefox is running.
func ReadFirefox(path string) (*Tree, error) {
	db, done, err := dbutil.Snapshot(path)
	if err != nil {
		return nil, err
	}
	defer done()

	rows, err := db.Query(`
		SELECT b.id, b.type, b.parent, COALESCE(b.title, ''), COALESCE(p.url, ''),
		       COALESCE(b.dateAdded, 0), b.guid
		FROM moz_bookmarks b LEFT JOIN moz_places p ON p.id = b.fk
		ORDER BY b.parent, b.position`)
	if err != nil {
		return nil, fmt.Errorf("query bookmarks: %w", err)
	}
	defer rows.Close()

	type rec struct {
		id, typ, parent int64
		node            *Node
		guid            string
	}
	byID := map[int64]*rec{}
	var order []*rec
	for rows.Next() {
		var r rec
		var title, u string
		var added int64
		if err := rows.Scan(&r.id, &r.typ, &r.parent, &title, &u, &added, &r.guid); err != nil {
			return nil, err
		}
		if r.typ != ffTypeURL && r.typ != ffTypeFolder {
			continue // separators are skipped
		}
		r.node = &Node{Title: title, Added: unixMicro(added)}
		if r.typ == ffTypeURL {
			if u == "" || strings.HasPrefix(u, "place:") {
				continue // smart bookmarks / queries
			}
			r.node.URL = u
		}
		byID[r.id] = &r
		order = append(order, &r)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	t := NewTree()
	roots := map[string]*Node{ffToolbar: t.Toolbar, ffMenu: t.Menu, ffUnfiled: t.Other, ffMobile: t.Mobile}
	for _, r := range order {
		if n, ok := roots[r.guid]; ok {
			r.node = n
		}
	}
	for _, r := range order {
		if _, isRoot := roots[r.guid]; isRoot || r.guid == ffRoot {
			continue
		}
		if p, ok := byID[r.parent]; ok && p.guid != ffRoot {
			p.node.Children = append(p.node.Children, r.node)
		}
	}
	return t, nil
}

func unixMicro(us int64) time.Time {
	if us <= 0 {
		return time.Time{}
	}
	return time.UnixMicro(us)
}

// FirefoxWriter writes into places.sqlite. Firefox must not be running.
type FirefoxWriter struct {
	db  *sql.DB
	tx  *sql.Tx
	now int64
	// optional columns, which vary across Firefox versions
	placeCols, bmCols map[string]bool
}

// OpenFirefoxWriter opens places.sqlite for writing (a backup is made).
func OpenFirefoxWriter(path string) (*FirefoxWriter, error) {
	db, err := dbutil.OpenWrite(path)
	if err != nil {
		return nil, err
	}
	w := &FirefoxWriter{db: db, now: time.Now().UnixMicro()}
	if w.placeCols, err = dbutil.Columns(db, "moz_places"); err != nil {
		db.Close()
		return nil, err
	}
	if w.bmCols, err = dbutil.Columns(db, "moz_bookmarks"); err != nil {
		db.Close()
		return nil, err
	}
	if w.tx, err = db.Begin(); err != nil {
		db.Close()
		return nil, err
	}
	return w, nil
}

// Commit commits and closes.
func (w *FirefoxWriter) Commit() error {
	err := w.tx.Commit()
	if cerr := w.db.Close(); err == nil {
		err = cerr
	}
	return err
}

// Rollback aborts and closes.
func (w *FirefoxWriter) Rollback() {
	_ = w.tx.Rollback()
	_ = w.db.Close()
}

func (w *FirefoxWriter) idByGUID(guid string) (int64, error) {
	var id int64
	err := w.tx.QueryRow(`SELECT id FROM moz_bookmarks WHERE guid = ?`, guid).Scan(&id)
	return id, err
}

// ReplaceImportFolder creates (or empties) a folder named title directly
// under "Other Bookmarks" and fills it with folder's children.
func (w *FirefoxWriter) ReplaceImportFolder(folder *Node) error {
	unfiled, err := w.idByGUID(ffUnfiled)
	if err != nil {
		return fmt.Errorf("find unfiled root: %w", err)
	}
	var id int64
	err = w.tx.QueryRow(`SELECT id FROM moz_bookmarks WHERE parent = ? AND type = 2 AND title = ?`, unfiled, folder.Title).Scan(&id)
	switch {
	case err == sql.ErrNoRows:
		id, err = w.insert(unfiled, &Node{Title: folder.Title, Added: folder.Added})
		if err != nil {
			return err
		}
	case err != nil:
		return err
	default:
		if err := w.deleteChildren(id); err != nil {
			return err
		}
	}
	for _, c := range folder.Children {
		if _, err := w.insertTree(id, c); err != nil {
			return err
		}
	}
	return w.touch(id)
}

// ReplaceAll replaces the contents of all four roots with t.
func (w *FirefoxWriter) ReplaceAll(t *Tree) error {
	for guid, n := range map[string]*Node{ffToolbar: t.Toolbar, ffMenu: t.Menu, ffUnfiled: t.Other, ffMobile: t.Mobile} {
		id, err := w.idByGUID(guid)
		if err != nil {
			if err == sql.ErrNoRows && guid == ffMobile {
				continue
			}
			return fmt.Errorf("find root %s: %w", guid, err)
		}
		if err := w.deleteChildren(id); err != nil {
			return err
		}
		if n == nil {
			continue
		}
		for _, c := range n.Children {
			if _, err := w.insertTree(id, c); err != nil {
				return err
			}
		}
		if err := w.touch(id); err != nil {
			return err
		}
	}
	return nil
}

func (w *FirefoxWriter) insertTree(parent int64, n *Node) (int64, error) {
	id, err := w.insert(parent, n)
	if err != nil || !n.IsFolder() {
		return id, err
	}
	for _, c := range n.Children {
		if _, err := w.insertTree(id, c); err != nil {
			return 0, err
		}
	}
	return id, nil
}

func (w *FirefoxWriter) insert(parent int64, n *Node) (int64, error) {
	var pos int64
	if err := w.tx.QueryRow(`SELECT COALESCE(MAX(position) + 1, 0) FROM moz_bookmarks WHERE parent = ?`, parent).Scan(&pos); err != nil {
		return 0, err
	}
	added := w.now
	if !n.Added.IsZero() {
		added = n.Added.UnixMicro()
	}
	typ := ffTypeFolder
	var fk any
	if !n.IsFolder() {
		typ = ffTypeURL
		pid, err := w.place(n.URL, n.Title)
		if err != nil {
			return 0, err
		}
		fk = pid
	}
	cols := []string{"type", "fk", "parent", "position", "title", "dateAdded", "lastModified", "guid"}
	vals := []any{typ, fk, parent, pos, n.Title, added, w.now, NewGUID()}
	if w.bmCols["syncStatus"] {
		cols, vals = append(cols, "syncStatus"), append(vals, 1) // NEW
	}
	if w.bmCols["syncChangeCounter"] {
		cols, vals = append(cols, "syncChangeCounter"), append(vals, 1)
	}
	res, err := w.tx.Exec(insertSQL("moz_bookmarks", cols), vals...)
	if err != nil {
		return 0, fmt.Errorf("insert bookmark %q: %w", n.Title, err)
	}
	if fk != nil && w.placeCols["foreign_count"] {
		if _, err := w.tx.Exec(`UPDATE moz_places SET foreign_count = foreign_count + 1 WHERE id = ?`, fk); err != nil {
			return 0, err
		}
	}
	return res.LastInsertId()
}

// place finds or creates the moz_places row for u.
func (w *FirefoxWriter) place(u, title string) (int64, error) {
	var id int64
	err := w.tx.QueryRow(`SELECT id FROM moz_places WHERE url_hash = ? AND url = ?`, URLHash(u), u).Scan(&id)
	if err == nil {
		return id, nil
	}
	if err != sql.ErrNoRows {
		return 0, err
	}
	cols := []string{"url", "title", "rev_host", "guid"}
	vals := []any{u, title, revHost(u), NewGUID()}
	if w.placeCols["url_hash"] {
		cols, vals = append(cols, "url_hash"), append(vals, int64(URLHash(u)))
	}
	if w.placeCols["frecency"] {
		cols, vals = append(cols, "frecency"), append(vals, -1) // recalculated by Firefox
	}
	if w.placeCols["origin_id"] {
		oid, err := w.origin(u)
		if err != nil {
			return 0, err
		}
		if oid != 0 {
			cols, vals = append(cols, "origin_id"), append(vals, oid)
		}
	}
	res, err := w.tx.Exec(insertSQL("moz_places", cols), vals...)
	if err != nil {
		return 0, fmt.Errorf("insert place %s: %w", u, err)
	}
	return res.LastInsertId()
}

func (w *FirefoxWriter) origin(raw string) (int64, error) {
	pu, err := url.Parse(raw)
	if err != nil || pu.Host == "" {
		return 0, nil
	}
	prefix := pu.Scheme + "://"
	host := strings.ToLower(pu.Host)
	var id int64
	err = w.tx.QueryRow(`SELECT id FROM moz_origins WHERE prefix = ? AND host = ?`, prefix, host).Scan(&id)
	if err == nil {
		return id, nil
	}
	if err != sql.ErrNoRows {
		return 0, nil // no moz_origins table: leave it to Firefox
	}
	res, err := w.tx.Exec(`INSERT INTO moz_origins (prefix, host, frecency) VALUES (?, ?, 0)`, prefix, host)
	if err != nil {
		return 0, nil
	}
	return res.LastInsertId()
}

func (w *FirefoxWriter) deleteChildren(parent int64) error {
	rows, err := w.tx.Query(`SELECT id, type, fk FROM moz_bookmarks WHERE parent = ?`, parent)
	if err != nil {
		return err
	}
	type child struct {
		id, typ int64
		fk      sql.NullInt64
	}
	var kids []child
	for rows.Next() {
		var c child
		if err := rows.Scan(&c.id, &c.typ, &c.fk); err != nil {
			rows.Close()
			return err
		}
		kids = append(kids, c)
	}
	rows.Close()
	for _, c := range kids {
		if c.typ == ffTypeFolder {
			if err := w.deleteChildren(c.id); err != nil {
				return err
			}
		}
		if _, err := w.tx.Exec(`DELETE FROM moz_bookmarks WHERE id = ?`, c.id); err != nil {
			return err
		}
		if c.fk.Valid && w.placeCols["foreign_count"] {
			if _, err := w.tx.Exec(`UPDATE moz_places SET foreign_count = MAX(foreign_count - 1, 0) WHERE id = ?`, c.fk.Int64); err != nil {
				return err
			}
		}
	}
	return nil
}

func (w *FirefoxWriter) touch(id int64) error {
	_, err := w.tx.Exec(`UPDATE moz_bookmarks SET lastModified = ? WHERE id = ?`, w.now, id)
	return err
}

func insertSQL(table string, cols []string) string {
	return fmt.Sprintf("INSERT INTO %s (%s) VALUES (%s)", table, strings.Join(cols, ", "),
		strings.TrimSuffix(strings.Repeat("?, ", len(cols)), ", "))
}

// NewGUID returns a 12 character Places GUID (URL-safe base64 of 9 bytes).
func NewGUID() string {
	b := make([]byte, 9)
	_, _ = rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}

// revHost returns Places' reversed host ("moc.elpmaxe.www.").
func revHost(raw string) string {
	pu, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	h := []rune(strings.ToLower(pu.Hostname()))
	for i, j := 0, len(h)-1; i < j; i, j = i+1, j-1 {
		h[i], h[j] = h[j], h[i]
	}
	return string(h) + "."
}

// URLHash reproduces Places' hash(url) SQL function: for URL-like strings,
// the upper 16 bits hold a hash of the scheme and the lower 32 bits a hash of
// the full string (first 1500 bytes), both using mozilla::HashString.
func URLHash(s string) uint64 {
	const maxChars = 1500
	str := s
	if len(str) > maxChars {
		str = str[:maxChars]
	}
	colon := strings.IndexByte(s, ':')
	if colon == -1 || colon >= 50 {
		return uint64(mozHash(str))
	}
	prefix := uint64(mozHash(s[:colon]) & 0xFFFF)
	return prefix<<32 + uint64(mozHash(str))
}

// mozHash is mozilla::HashString over bytes (golden-ratio rotate hash).
func mozHash(s string) uint32 {
	const golden = 0x9E3779B9
	var h uint32
	for i := 0; i < len(s); i++ {
		h = golden * (((h << 5) | (h >> 27)) ^ uint32(s[i]))
	}
	return h
}
