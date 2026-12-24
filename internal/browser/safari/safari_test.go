package safari

import (
	"context"
	"database/sql"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/moond4rk/hackbrowserdata/internal/browser"
)

func libraryAt(t *testing.T, home string) (container string) {
	t.Helper()
	mkFile(t, home, "Library", "Safari", "History.db")
	return filepath.Join(home, "Library", "Containers", "com.apple.Safari", "Data", "Library")
}

func findProfilesBelow(t *testing.T, home string) []browser.Profile {
	t.Helper()
	found, err := FindProfiles(context.Background(), browser.UserDataDir{Browser: testBrowser, Path: filepath.Join(home, "Library")})
	require.NoError(t, err)
	require.NoError(t, found.ProfilesErr)
	return found.Profiles
}

func named(name, uuid string) browser.Profile {
	return browser.Profile{Name: name, RelativePath: namedProfilesDir + "/" + uuid, UUID: uuid}
}

func TestFindProfiles_DefaultOnly(t *testing.T) {
	home := t.TempDir()
	libraryAt(t, home)
	assert.Equal(t, []browser.Profile{defaultProfile}, findProfilesBelow(t, home))
}

func TestFindProfiles_MissingSafariIsNotExist(t *testing.T) {
	_, err := FindProfiles(context.Background(), browser.UserDataDir{Browser: testBrowser, Path: t.TempDir()})
	require.ErrorIs(t, err, fs.ErrNotExist)
}

func TestFindUserDataDir_ParentStandsInForLibrary(t *testing.T) {
	const uuid = "5604E6F5-02ED-4E40-8249-63DE7BC986C8"
	copied := t.TempDir()
	mkFile(t, copied, "Library", "SafariCopy", "History.db")
	container := filepath.Join(copied, "Library", "Containers", "com.apple.Safari", "Data", "Library")
	mkFile(t, container, "Safari", "Profiles", uuid, "History.db")
	writeSafariTabsDB(t, filepath.Join(container, "Safari", "SafariTabs.db"), []tabRow{{uuid: uuid, title: "work"}})

	dir, err := FindUserDataDir(context.Background(), testBrowser, filepath.Join(copied, "Library", "SafariCopy"))
	require.NoError(t, err)
	assert.Equal(t, browser.UserDataDir{
		ID: "safari", Browser: testBrowser, Path: filepath.Join(copied, "Library"),
		Profiles: []browser.Profile{{Name: "default", RelativePath: "SafariCopy"}, named("work", uuid)},
	}, dir)
}

func TestFindProfiles_WithNamedProfile(t *testing.T) {
	const uuid = "5604E6F5-02ED-4E40-8249-63DE7BC986C8"
	home := t.TempDir()
	container := libraryAt(t, home)
	mkFile(t, container, "Safari", "Profiles", uuid, "History.db")
	writeSafariTabsDB(t, filepath.Join(container, "Safari", "SafariTabs.db"), []tabRow{
		{uuid: "DefaultProfile", title: ""},
		{uuid: uuid, title: "work"},
	})
	assert.Equal(t, []browser.Profile{defaultProfile, named("work", uuid)}, findProfilesBelow(t, home))
}

// TestFindProfiles_NamedProfileDirHoldsTheHistory: Safari makes a dir for each of a profile's two IDs, and has kept the
// history in either.
func TestFindProfiles_NamedProfileDirHoldsTheHistory(t *testing.T) {
	const uuid = "AAAAAAAA-0000-0000-0000-000000000001"
	const serverID = "BBBBBBBB-0000-0000-0000-000000000002"
	for name, historyDir := range map[string]string{"Safari 17": uuid, "Safari 27": serverID} {
		t.Run(name, func(t *testing.T) {
			home := t.TempDir()
			container := libraryAt(t, home)
			mkFile(t, container, "Safari", "Profiles", uuid, "TopSites.plist")
			mkFile(t, container, "Safari", "Profiles", serverID, "WebExtensions", "Extensions.plist")
			mkFile(t, container, "Safari", "Profiles", historyDir, "History.db")
			writeSafariTabsDB(t, filepath.Join(container, "Safari", "SafariTabs.db"), []tabRow{{uuid: uuid, serverID: serverID, title: "work"}})
			work := browser.Profile{Name: "work", RelativePath: namedProfilesDir + "/" + historyDir, UUID: uuid}
			assert.Equal(t, []browser.Profile{defaultProfile, work}, findProfilesBelow(t, home))
		})
	}
}

// TestFindProfiles_ProfileJustCreated is still only in the -wal while Safari runs; a run once left it out. Safari's own
// files must stay as they are.
func TestFindProfiles_ProfileJustCreated(t *testing.T) {
	const uuid = "5604E6F5-02ED-4E40-8249-63DE7BC986C8"
	home := t.TempDir()
	container := libraryAt(t, home)
	mkFile(t, container, "WebKit", "WebsiteDataStore", strings.ToLower(uuid), "Cookies", "Cookies.binarycookies")
	tabsDir := filepath.Join(container, "Safari")
	writeSafariTabsDB(t, filepath.Join(tabsDir, "SafariTabs.db"), nil)
	running, err := sql.Open("sqlite", filepath.Join(tabsDir, "SafariTabs.db"))
	require.NoError(t, err)
	defer running.Close()
	running.SetMaxOpenConns(1)
	for _, statement := range []string{
		`PRAGMA journal_mode=WAL`, `PRAGMA wal_autocheckpoint=0`,
		`INSERT INTO bookmarks (external_uuid, title, subtype) VALUES ('` + uuid + `', 'work', 2)`,
	} {
		_, err := running.Exec(statement)
		require.NoError(t, err)
	}
	before := readFiles(t, tabsDir)

	assert.Equal(t, []browser.Profile{defaultProfile, named("work", uuid)}, findProfilesBelow(t, home))
	assert.Equal(t, before, readFiles(t, tabsDir))
}

func readFiles(t *testing.T, dir string) map[string]string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	require.NoError(t, err)
	files := make(map[string]string, len(entries))
	for _, entry := range entries {
		data, err := os.ReadFile(filepath.Join(dir, entry.Name()))
		require.NoError(t, err)
		files[entry.Name()] = string(data)
	}
	return files
}

func TestFindProfiles_EmptyTitleFallbackToUUID(t *testing.T) {
	const uuid = "ABCDEF01-2345-6789-ABCD-EF0123456789"
	home := t.TempDir()
	container := libraryAt(t, home)
	mkFile(t, container, "Safari", "Profiles", uuid, "History.db")
	writeSafariTabsDB(t, filepath.Join(container, "Safari", "SafariTabs.db"), []tabRow{{uuid: uuid, title: ""}})
	assert.Equal(t, []browser.Profile{defaultProfile, named("profile-abcdef01", uuid)}, findProfilesBelow(t, home))
}

// TestFindProfiles_OrphanUUIDWithoutDBEntry hides a profile dir SafariTabs.db omits, as a readable DB is authoritative.
func TestFindProfiles_OrphanUUIDWithoutDBEntry(t *testing.T) {
	const dbUUID = "AAAAAAAA-BBBB-CCCC-DDDD-EEEEEEEEEEEE"
	const orphanUUID = "11111111-2222-3333-4444-555555555555"
	home := t.TempDir()
	container := libraryAt(t, home)
	mkFile(t, container, "Safari", "Profiles", dbUUID, "History.db")
	mkFile(t, container, "Safari", "Profiles", orphanUUID, "History.db")
	writeSafariTabsDB(t, filepath.Join(container, "Safari", "SafariTabs.db"), []tabRow{{uuid: dbUUID, title: "declared"}})
	assert.Equal(t, []browser.Profile{defaultProfile, named("declared", dbUUID)}, findProfilesBelow(t, home))
}

func TestFindProfiles_EmptyDBIsAuthoritative(t *testing.T) {
	home := t.TempDir()
	container := libraryAt(t, home)
	mkFile(t, container, "Safari", "Profiles", "99999999-AAAA-BBBB-CCCC-DDDDDDDDDDDD", "History.db")
	writeSafariTabsDB(t, filepath.Join(container, "Safari", "SafariTabs.db"), nil)
	assert.Equal(t, []browser.Profile{defaultProfile}, findProfilesBelow(t, home))
}

func TestFindProfiles_MissingDBFallsBackToReadDir(t *testing.T) {
	const uuid = "11111111-2222-3333-4444-555555555555"
	const empty = "4E2D8DD0-A7D2-4684-939A-898B7675C700"
	home := t.TempDir()
	container := libraryAt(t, home)
	mkFile(t, container, "Safari", "Profiles", uuid, "History.db")
	require.NoError(t, os.MkdirAll(filepath.Join(container, "Safari", "Profiles", empty), 0o755))
	require.NoError(t, os.MkdirAll(filepath.Join(container, "Safari", "Profiles", "Bogus"), 0o755))
	assert.Equal(t, []browser.Profile{defaultProfile, named("profile-11111111", uuid)}, findProfilesBelow(t, home))
}

// TestFindProfiles_UnreadableNamedProfilesAreReported guards a fixed bug: they silently vanished or lost their names.
func TestFindProfiles_UnreadableNamedProfilesAreReported(t *testing.T) {
	const uuid = "11111111-2222-3333-4444-555555555555"
	for _, testCase := range []struct {
		name  string
		spoil func(t *testing.T, safariDir string)
		want  []browser.Profile
	}{
		{name: "a damaged database costs the names", spoil: func(t *testing.T, safariDir string) {
			mkFile(t, safariDir, "SafariTabs.db")
		}, want: []browser.Profile{defaultProfile, named("profile-11111111", uuid)}},
		{name: "an unreadable directory hides them", spoil: func(t *testing.T, safariDir string) {
			if os.Geteuid() == 0 || runtime.GOOS == "windows" {
				t.Skip("directory permissions do not deny reads here")
			}
			require.NoError(t, os.Chmod(safariDir, 0))
			t.Cleanup(func() { assert.NoError(t, os.Chmod(safariDir, 0o700)) })
		}, want: []browser.Profile{defaultProfile}},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			home := t.TempDir()
			container := libraryAt(t, home)
			mkFile(t, container, "Safari", "Profiles", uuid, "History.db")
			testCase.spoil(t, filepath.Join(container, "Safari"))

			found, err := FindProfiles(context.Background(), browser.UserDataDir{Browser: testBrowser, Path: filepath.Join(home, "Library")})
			require.NoError(t, err)
			assert.Equal(t, testCase.want, found.Profiles)
			assert.Error(t, found.ProfilesErr)
		})
	}
}

func TestFindProfiles_DuplicateTitlesDisambiguate(t *testing.T) {
	const uuidA = "AAAAAAAA-0000-0000-0000-000000000001"
	const uuidB = "BBBBBBBB-0000-0000-0000-000000000002"
	home := t.TempDir()
	container := libraryAt(t, home)
	mkFile(t, container, "Safari", "Profiles", uuidA, "History.db")
	mkFile(t, container, "Safari", "Profiles", uuidB, "History.db")
	writeSafariTabsDB(t, filepath.Join(container, "Safari", "SafariTabs.db"), []tabRow{
		{uuid: uuidA, title: "team"},
		{uuid: uuidB, title: "team"},
	})
	assert.Equal(t, []browser.Profile{defaultProfile, named("team", uuidA), named("team-2", uuidB)}, findProfilesBelow(t, home))
}

func TestFindProfiles_DefaultProfileSentinelIgnored(t *testing.T) {
	home := t.TempDir()
	container := libraryAt(t, home)
	writeSafariTabsDB(t, filepath.Join(container, "Safari", "SafariTabs.db"), []tabRow{{uuid: defaultProfileSentinel, title: ""}})
	assert.Equal(t, []browser.Profile{defaultProfile}, findProfilesBelow(t, home))
}

func TestResolveProfileName(t *testing.T) {
	tests := []struct {
		title string
		uuid  string
		want  string
	}{
		{"work", "5604E6F5-02ED-4E40-8249-63DE7BC986C8", "work"},
		{"  spaced  ", "5604E6F5-02ED-4E40-8249-63DE7BC986C8", "spaced"},
		{"", "5604E6F5-02ED-4E40-8249-63DE7BC986C8", "profile-5604e6f5"},
		{"with/slash", "AAAAAAAA-0000-0000-0000-000000000000", "with_slash"},
		{"中文", "AAAAAAAA-0000-0000-0000-000000000000", "中文"},
	}
	for _, testCase := range tests {
		t.Run(testCase.title, func(t *testing.T) {
			assert.Equal(t, testCase.want, resolveProfileName(testCase.title, testCase.uuid))
		})
	}
}

type tabRow struct {
	uuid     string
	serverID string
	title    string
}

// writeSafariTabsDB gives every row subtype=2, the profile record the production query selects.
func writeSafariTabsDB(t *testing.T, path string, rows []tabRow) {
	t.Helper()
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))

	database, err := sql.Open("sqlite", path)
	require.NoError(t, err)
	defer database.Close()

	_, err = database.Exec(`CREATE TABLE bookmarks (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		external_uuid TEXT,
		server_id TEXT,
		title TEXT,
		subtype INTEGER DEFAULT 0
	)`)
	require.NoError(t, err)

	for _, row := range rows {
		_, err = database.Exec(`INSERT INTO bookmarks (external_uuid, server_id, title, subtype) VALUES (?, ?, ?, 2)`,
			row.uuid, row.serverID, row.title)
		require.NoError(t, err)
	}
}

func mkFile(t *testing.T, parts ...string) {
	t.Helper()
	path := filepath.Join(parts...)
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
	require.NoError(t, os.WriteFile(path, []byte("test"), 0o644))
}
