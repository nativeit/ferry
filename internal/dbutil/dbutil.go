// Package dbutil opens browser SQLite databases safely.
package dbutil

import (
	"database/sql"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"

	_ "modernc.org/sqlite" // pure-Go SQLite driver, no cgo
)

// Snapshot copies a SQLite database (with its -wal and -shm files) into a
// temporary directory and opens the copy read-only. Browsers keep their
// databases locked while running, so reads always go through a snapshot.
// Call the returned cleanup when done.
func Snapshot(path string) (*sql.DB, func(), error) {
	dir, err := os.MkdirTemp("", "ferry-db-*")
	if err != nil {
		return nil, nil, err
	}
	cleanup := func() { os.RemoveAll(dir) }
	dst := filepath.Join(dir, filepath.Base(path))
	if err := copyFile(path, dst); err != nil {
		cleanup()
		return nil, nil, err
	}
	for _, suf := range []string{"-wal", "-shm"} {
		if _, err := os.Stat(path + suf); err == nil {
			if err := copyFile(path+suf, dst+suf); err != nil {
				cleanup()
				return nil, nil, err
			}
		}
	}
	// Not read-only at the SQLite level so the WAL can be replayed into the copy.
	db, err := sql.Open("sqlite", dsn(dst, false))
	if err != nil {
		cleanup()
		return nil, nil, err
	}
	if err := db.Ping(); err != nil {
		db.Close()
		cleanup()
		return nil, nil, fmt.Errorf("open snapshot of %s: %w", path, err)
	}
	return db, func() { db.Close(); cleanup() }, nil
}

// OpenWrite opens a database in place for writing. Only call this when the
// owning browser is not running. A backup copy is written to <path>.ferry-bak.
func OpenWrite(path string) (*sql.DB, error) {
	if _, err := os.Stat(path); err != nil {
		return nil, err
	}
	if err := copyFile(path, path+".ferry-bak"); err != nil {
		return nil, fmt.Errorf("backup %s: %w", path, err)
	}
	db, err := sql.Open("sqlite", dsn(path, false))
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	if err := db.Ping(); err != nil {
		db.Close()
		return nil, err
	}
	return db, nil
}

func dsn(path string, ro bool) string {
	q := url.Values{}
	q.Add("_pragma", "busy_timeout(5000)")
	if ro {
		q.Add("mode", "ro")
	}
	return "file:" + path + "?" + q.Encode()
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

// Columns returns the column names of a table.
func Columns(q interface {
	Query(string, ...any) (*sql.Rows, error)
}, table string) (map[string]bool, error) {
	rows, err := q.Query("SELECT name FROM pragma_table_info(?)", table)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	cols := map[string]bool{}
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			return nil, err
		}
		cols[n] = true
	}
	return cols, rows.Err()
}
