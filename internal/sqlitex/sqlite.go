// Package sqlitex opens the copied SQLite databases that extractors read.
package sqlitex

import (
	"database/sql"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	_ "modernc.org/sqlite" // registers the "sqlite" driver for database/sql
)

// Open leaves SQLite its defaults, so a copy's -wal and -journal are applied to it first; that writes to the copy. It
// checks the file, so a missing database is an error rather than a new empty one.
func Open(path string) (*sql.DB, error) {
	if _, err := os.Stat(path); err != nil {
		return nil, fmt.Errorf("database file: %w", err)
	}
	location, err := fileURL(path)
	if err != nil {
		return nil, fmt.Errorf("database file: %w", err)
	}
	return sql.Open("sqlite", location)
}

// fileURL escapes the path, because SQLite ends a plain one at its first question mark.
func fileURL(path string) (string, error) {
	absolutePath, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	slashed := filepath.ToSlash(absolutePath)
	if !strings.HasPrefix(slashed, "/") {
		slashed = "/" + slashed // C:/Users
	}
	return (&url.URL{Scheme: "file", Path: slashed}).String(), nil
}
