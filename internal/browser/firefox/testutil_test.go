package firefox

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
	_ "modernc.org/sqlite"

	"github.com/moond4rk/hackbrowserdata/internal/browser"
	"github.com/moond4rk/hackbrowserdata/internal/browser/browsertest"
	"github.com/moond4rk/hackbrowserdata/internal/category"
)

// Real Firefox schemas from sqlite3 .schema, so the queries are tested against the columns browsers have.

const mozCookiesSchema = `CREATE TABLE moz_cookies (
	id INTEGER PRIMARY KEY,
	originAttributes TEXT NOT NULL DEFAULT '',
	name TEXT,
	value TEXT,
	host TEXT,
	path TEXT,
	expiry INTEGER,
	lastAccessed INTEGER,
	creationTime INTEGER,
	isSecure INTEGER,
	isHttpOnly INTEGER,
	inBrowserElement INTEGER DEFAULT 0,
	sameSite INTEGER DEFAULT 0,
	rawSameSite INTEGER DEFAULT 0,
	schemeMap INTEGER DEFAULT 0,
	isPartitionedAttributeSet INTEGER DEFAULT 0,
	CONSTRAINT moz_uniqueid UNIQUE (name, host, path, originAttributes)
)`

const mozPlacesSchema = `CREATE TABLE moz_places (
	id INTEGER PRIMARY KEY,
	url LONGVARCHAR,
	title LONGVARCHAR,
	rev_host LONGVARCHAR,
	visit_count INTEGER DEFAULT 0,
	hidden INTEGER DEFAULT 0 NOT NULL,
	typed INTEGER DEFAULT 0 NOT NULL,
	frecency INTEGER DEFAULT -1 NOT NULL,
	last_visit_date INTEGER,
	guid TEXT,
	foreign_count INTEGER DEFAULT 0 NOT NULL,
	url_hash INTEGER DEFAULT 0 NOT NULL,
	description TEXT,
	preview_image_url TEXT,
	site_name TEXT,
	origin_id INTEGER,
	recalc_frecency INTEGER NOT NULL DEFAULT 0,
	alt_frecency INTEGER,
	recalc_alt_frecency INTEGER NOT NULL DEFAULT 0
)`

const mozBookmarksSchema = `CREATE TABLE moz_bookmarks (
	id INTEGER PRIMARY KEY,
	type INTEGER,
	fk INTEGER DEFAULT NULL,
	parent INTEGER,
	position INTEGER,
	title LONGVARCHAR,
	keyword_id INTEGER,
	folder_type TEXT,
	dateAdded INTEGER,
	lastModified INTEGER,
	guid TEXT,
	syncStatus INTEGER NOT NULL DEFAULT 0,
	syncChangeCounter INTEGER NOT NULL DEFAULT 1
)`

const mozAnnosSchema = `CREATE TABLE moz_annos (
	id INTEGER PRIMARY KEY,
	place_id INTEGER NOT NULL,
	anno_attribute_id INTEGER,
	content LONGVARCHAR,
	flags INTEGER DEFAULT 0,
	expiration INTEGER DEFAULT 0,
	type INTEGER DEFAULT 0,
	dateAdded INTEGER DEFAULT 0,
	lastModified INTEGER DEFAULT 0
)`

const webappsstore2Schema = `CREATE TABLE webappsstore2 (
	originAttributes TEXT,
	originKey TEXT,
	scope TEXT,
	key TEXT,
	value TEXT
)`

func insertMozCookie(name, value, host, path string, creationTime, expiry int64, isSecure, isHTTPOnly int) string {
	return fmt.Sprintf(
		`INSERT INTO moz_cookies (name, value, host, path, creationTime, expiry, isSecure, isHttpOnly, lastAccessed)
		 VALUES ('%s', '%s', '%s', '%s', %d, %d, %d, %d, %d)`,
		name, value, host, path, creationTime, expiry, isSecure, isHTTPOnly, creationTime,
	)
}

func insertMozPlace(id int, url, title string, visitCount int, lastVisitDate int64) string {
	return fmt.Sprintf(
		`INSERT INTO moz_places (id, url, title, visit_count, last_visit_date, rev_host, guid, url_hash)
		 VALUES (%d, '%s', '%s', %d, %d, '', 'guid-%d', 0)`,
		id, url, title, visitCount, lastVisitDate, id,
	)
}

func insertMozBookmark(id, foreignKey, bookmarkType int, title string, dateAdded int64) string {
	return fmt.Sprintf(
		`INSERT INTO moz_bookmarks (id, type, fk, parent, position, title, dateAdded, lastModified, guid)
		 VALUES (%d, %d, %d, 0, 0, '%s', %d, %d, 'bm-guid-%d')`,
		id, bookmarkType, foreignKey, title, dateAdded, dateAdded, id,
	)
}

func insertMozAnno(placeID int, content string, dateAdded int64) string {
	return fmt.Sprintf(
		`INSERT INTO moz_annos (place_id, anno_attribute_id, content, dateAdded, lastModified)
		 VALUES (%d, 1, '%s', %d, %d)`,
		placeID, content, dateAdded, dateAdded,
	)
}

func insertWebappsstore(originKey, key, value string) string {
	return fmt.Sprintf(
		`INSERT INTO webappsstore2 (originAttributes, originKey, scope, key, value)
		 VALUES ('', '%s', '', '%s', '%s')`,
		originKey, key, value,
	)
}

func installFile(t *testing.T, profileDir, srcPath, dstName string) {
	t.Helper()
	data, err := os.ReadFile(srcPath)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(profileDir, dstName), data, 0o644))
}

func createTestDB(t *testing.T, name string, schemas []string, inserts ...string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	database, err := sql.Open("sqlite", path)
	require.NoError(t, err)
	defer database.Close()

	for _, schema := range schemas {
		_, err = database.Exec(schema)
		require.NoError(t, err)
	}
	for _, statement := range inserts {
		_, err = database.Exec(statement)
		require.NoError(t, err)
	}
	return path
}

func createTestJSON(t *testing.T, name, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	require.NoError(t, os.WriteFile(path, []byte(content), 0o644))
	return path
}

// profileDir installs each fixture under its path relative to a new profile, which is a user data dir of its own.
func profileDir(t *testing.T, fixtures map[string]string) string {
	t.Helper()
	profilePath := t.TempDir()
	for relativePath, fixturePath := range fixtures {
		dir := filepath.Join(profilePath, filepath.Dir(filepath.FromSlash(relativePath)))
		require.NoError(t, os.MkdirAll(dir, 0o700))
		installFile(t, dir, fixturePath, filepath.Base(relativePath))
	}
	return profilePath
}

func extract(t *testing.T, profilePath string, dataCategory category.Category) (*browsertest.Collector, error) {
	t.Helper()
	specs, supported := FileSpecs()[dataCategory]
	require.True(t, supported, dataCategory)
	var out browsertest.Collector
	files := browsertest.FindFiles(t, profilePath, browser.Profile{}, specs)
	err := Extract(context.Background(), dataCategory, files, "", &out)
	return &out, err
}
