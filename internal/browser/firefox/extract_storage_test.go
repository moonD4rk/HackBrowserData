package firefox

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/golang/snappy"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/moond4rk/hackbrowserdata/internal/browser"
	"github.com/moond4rk/hackbrowserdata/internal/browser/browsertest"
	"github.com/moond4rk/hackbrowserdata/internal/record"
)

func setupWebappsDB(t *testing.T) string {
	t.Helper()
	return createTestDB(t, "webappsstore.sqlite", []string{webappsstore2Schema},
		insertWebappsstore("moc.buhtig.:https:443", "theme", "dark"),
		insertWebappsstore("moc.buhtig.:https:443", "lang", "en"),
		insertWebappsstore("moc.elpmaxe.:http:8080", "token", "abc123"),
	)
}

func TestExtractLegacyStorage(t *testing.T) {
	path := setupWebappsDB(t)

	var out browsertest.Collector
	err := extractLegacyStorage(path, &out)
	got := browsertest.Collected[record.LocalStorage](t, &out)
	require.NoError(t, err)
	require.Len(t, got, 3)

	byKey := map[string]string{}
	for _, entry := range got {
		byKey[entry.URL+"/"+entry.Key] = entry.Value
	}
	assert.Equal(t, "dark", byKey["https://github.com:443/theme"])
	assert.Equal(t, "en", byKey["https://github.com:443/lang"])
	assert.Equal(t, "abc123", byKey["http://example.com:8080/token"])
}

const (
	originDatabaseSchema = `CREATE TABLE database (origin TEXT NOT NULL, usage INTEGER NOT NULL DEFAULT 0)`
	storageSchemaV5      = `CREATE TABLE data (key TEXT PRIMARY KEY, utf16_length INTEGER NOT NULL, conversion_type INTEGER NOT NULL,
		compression_type INTEGER NOT NULL, last_access_time INTEGER NOT NULL DEFAULT 0, value BLOB NOT NULL)`
	storageSchemaV4 = `CREATE TABLE data (key TEXT PRIMARY KEY, value TEXT NOT NULL, utf16Length INTEGER NOT NULL DEFAULT 0,
		compressed INTEGER NOT NULL DEFAULT 0, lastAccessTime INTEGER NOT NULL DEFAULT 0)`
)

func insertValueV5(key string, conversion, compression int, value []byte) string {
	return fmt.Sprintf(`INSERT INTO data (key, utf16_length, conversion_type, compression_type, value) VALUES ('%s', 0, %d, %d, x'%x')`,
		key, conversion, compression, value)
}

func insertValueV4(key string, compressed int, value []byte) string {
	return fmt.Sprintf(`INSERT INTO data (key, compressed, value) VALUES ('%s', %d, CAST(x'%x' AS TEXT))`, key, compressed, value)
}

func TestExtractLocalStorage_ReadsEveryOriginOnce(t *testing.T) {
	long := strings.Repeat("ab", 2000)
	current := createTestDB(t, "data.sqlite", []string{originDatabaseSchema, storageSchemaV5, `PRAGMA user_version = 80`},
		`INSERT INTO database (origin) VALUES ('https://current.test^partitionKey=%28https%2Cnews.test%29')`,
		insertValueV5("plain", 1, 0, []byte("hello")),
		insertValueV5("long", 1, 1, snappy.Encode(nil, []byte(long))),
		insertValueV5("lone surrogate", 0, 0, []byte{'x', 0, 0x00, 0xd8, 'y', 0}),
		insertValueV5("future compression", 1, 2, []byte{0x28, 0xb5, 0x2f, 0xfd}),
	)
	old := createTestDB(t, "data.sqlite", []string{originDatabaseSchema, storageSchemaV4, `PRAGMA user_version = 64`},
		`INSERT INTO database (origin) VALUES ('https://old.test')`,
		insertValueV4("plain", 0, []byte("café")),
		insertValueV4("long", 1, snappy.Encode(nil, []byte(long))),
	)
	broken := filepath.Join(t.TempDir(), "data.sqlite")
	require.NoError(t, os.WriteFile(broken, []byte("not a database"), 0o600))
	archive := createTestDB(t, "ls-archive.sqlite", []string{webappsstore2Schema}, insertWebappsstore("tset.devihcra.:https:443", "plain", "kept"))
	outdated := createTestDB(t, "webappsstore.sqlite", []string{webappsstore2Schema}, insertWebappsstore("tset.tnerruc.:https:443", "plain", "outdated"))
	captured := browser.NewProfileSnapshot(browser.UserDataDir{ID: "firefox"}, browser.Profile{RelativePath: "p"}, snapshotOf(t, map[string]string{
		"p/storage/default/https+++broken.test/ls/data.sqlite":  broken,
		"p/storage/default/https+++current.test/ls/data.sqlite": current,
		"p/storage/default/https+++old.test/ls/data.sqlite":     old,
		"p/storage/ls-archive.sqlite":                           archive,
		"p/webappsstore.sqlite":                                 outdated,
	}))

	var out browsertest.Collector
	require.NoError(t, extractLocalStorage(captured, "", &out))
	assert.Equal(t, []record.LocalStorage{
		{URL: "https://current.test", Key: "plain", Value: "hello"},
		{URL: "https://current.test", Key: "long", Value: long},
		{URL: "https://current.test", Key: "lone surrogate", Value: "x\uFFFDy"},
		{URL: "https://old.test", Key: "plain", Value: "café"},
		{URL: "https://old.test", Key: "long", Value: long},
		{URL: "https://archived.test:443", Key: "plain", Value: "kept"},
	}, browsertest.Collected[record.LocalStorage](t, &out))
	require.Len(t, out.Failures, 2, "a broken origin and an unreadable value cost only themselves")
	require.ErrorContains(t, out.Failures[0], "https+++broken.test")
	require.ErrorContains(t, out.Failures[1], "unknown compression type 2")
}

func TestParseOriginKey(t *testing.T) {
	tests := []struct {
		name      string
		originKey string
		want      string
	}{
		{
			name:      "https with port",
			originKey: "moc.buhtig.:https:443",
			want:      "https://github.com:443",
		},
		{
			name:      "http with non-standard port",
			originKey: "moc.elpmaxe.:http:8080",
			want:      "http://example.com:8080",
		},
		{
			name:      "no port",
			originKey: "moc.elpmaxe.:https",
			want:      "https://example.com",
		},
		{
			name:      "invalid format",
			originKey: "something",
			want:      "something",
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			got := parseOriginKey(testCase.originKey)
			assert.Equal(t, testCase.want, got)
		})
	}
}
