package safari

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/moond4rk/plist/v2"
	"github.com/stretchr/testify/require"
	_ "modernc.org/sqlite"

	"github.com/moond4rk/hackbrowserdata/internal/browser"
	"github.com/moond4rk/hackbrowserdata/internal/browser/browsertest"
	"github.com/moond4rk/hackbrowserdata/internal/category"
	"github.com/moond4rk/hackbrowserdata/internal/snapshot"
)

// Real Safari schemas from sqlite3 History.db .schema, so the queries are tested against the columns Safari has.

const safariHistoryItemsSchema = `CREATE TABLE history_items (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	url TEXT NOT NULL UNIQUE,
	domain_expansion TEXT NULL,
	visit_count INTEGER NOT NULL DEFAULT 0,
	daily_visit_counts BLOB NOT NULL DEFAULT x'',
	weekly_visit_counts BLOB NULL,
	autocomplete_triggers BLOB NULL,
	should_recompute_derived_visit_counts INTEGER NOT NULL DEFAULT 1,
	visit_count_score INTEGER NOT NULL DEFAULT 0
)`

const safariHistoryVisitsSchema = `CREATE TABLE history_visits (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	history_item INTEGER NOT NULL REFERENCES history_items(id),
	visit_time REAL NOT NULL,
	title TEXT NULL,
	load_successful BOOLEAN NOT NULL DEFAULT 1,
	http_non_get INTEGER NOT NULL DEFAULT 0,
	synthesized INTEGER NOT NULL DEFAULT 0,
	redirect_source INTEGER NULL,
	redirect_destination INTEGER NULL,
	origin INTEGER NOT NULL DEFAULT 0,
	generation INTEGER NOT NULL DEFAULT 0,
	attributes INTEGER NOT NULL DEFAULT 0,
	score INTEGER NOT NULL DEFAULT 0
)`

func insertHistoryItem(id int, url, domainExpansion string, visitCount int) string {
	return fmt.Sprintf(
		`INSERT INTO history_items (id, url, domain_expansion, visit_count)
		 VALUES (%d, '%s', '%s', %d)`,
		id, url, domainExpansion, visitCount,
	)
}

func insertHistoryVisit(id, historyItem int, visitTime float64, title string) string {
	return fmt.Sprintf(
		`INSERT INTO history_visits (id, history_item, visit_time, title)
		 VALUES (%d, %d, %f, '%s')`,
		id, historyItem, visitTime, title,
	)
}

func createTestDB(t *testing.T, name string, schemas []string, inserts ...string) string { //nolint:unparam // name will vary when future data types are added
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

const (
	workUUID       = "5604E6F5-02ED-4E40-8249-63DE7BC986C8"
	workHistoryDir = namedProfilesDir + "/C7A1D0B2-6E3F-4B58-9A47-2F1E0D9C8B7A"
)

func testBrowser() browser.Browser {
	platform := browser.Platform{UserDataDirPaths: []string{"Library/Safari"}}
	return browser.Browser{Name: "safari", DisplayName: "Safari", Base: browser.Safari, Darwin: platform, Linux: platform, Windows: platform}
}

var defaultProfile = browser.Profile{Name: "default", RelativePath: "Safari"}

var (
	workProfile = browser.Profile{Name: "work", RelativePath: workHistoryDir, UUID: workUUID}
	libraryDir  = browser.UserDataDir{Browser: testBrowser(), Profiles: []browser.Profile{defaultProfile, workProfile}}
)

func snapshotOf(t *testing.T, files map[string]string) snapshot.Snapshot {
	t.Helper()
	root := t.TempDir()
	for relativePath, fixturePath := range files {
		data, err := os.ReadFile(fixturePath)
		require.NoError(t, err)
		target := filepath.Join(root, "safari", filepath.FromSlash(relativePath))
		require.NoError(t, os.MkdirAll(filepath.Dir(target), 0o755))
		require.NoError(t, os.WriteFile(target, data, 0o644))
	}
	return snapshot.Open(root).Snapshot("safari")
}

func writeTestPlist(t *testing.T, value any) string {
	t.Helper()
	plistPath := filepath.Join(t.TempDir(), "fixture.plist")
	file, err := os.Create(plistPath)
	require.NoError(t, err)
	defer file.Close()
	require.NoError(t, plist.NewEncoder(file, plist.FormatBinary).Encode(value))
	return plistPath
}

func extract(t *testing.T, dirSnapshot snapshot.Snapshot, profile browser.Profile, loginKeychain LoginKeychain, dataCategory category.Category) (*browsertest.Collector, error) {
	t.Helper()
	_, supported := Sources(libraryDir, profile, dataCategory)
	require.Truef(t, supported, "no %s extractor for %s", dataCategory, profile.Name)
	var out browsertest.Collector
	err := Extract(context.Background(), browser.NewProfileSnapshot(libraryDir, profile, dirSnapshot), loginKeychain, dataCategory, &out)
	return &out, err
}
