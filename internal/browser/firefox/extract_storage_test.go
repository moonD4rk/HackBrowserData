package firefox

import (
	"encoding/binary"
	"fmt"
	"strings"
	"testing"
	"unicode/utf16"

	"github.com/golang/snappy"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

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

func TestReadWebappsStore(t *testing.T) {
	path := setupWebappsDB(t)

	var out browsertest.Collector
	err := readWebappsStore(path, &out)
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
	localStorageDatabaseSchema = `CREATE TABLE database (origin TEXT NOT NULL, usage INTEGER NOT NULL DEFAULT 0,
		last_vacuum_time INTEGER NOT NULL DEFAULT 0, last_analyze_time INTEGER NOT NULL DEFAULT 0,
		last_vacuum_size INTEGER NOT NULL DEFAULT 0)`
	localStorageDataSchema = `CREATE TABLE data (key TEXT PRIMARY KEY, utf16_length INTEGER NOT NULL,
		conversion_type INTEGER NOT NULL, compression_type INTEGER NOT NULL,
		last_access_time INTEGER NOT NULL DEFAULT 0, value BLOB NOT NULL)`
)

func insertLocalStorageData(key string, utf16Length, conversion, compression int, value []byte) string {
	return fmt.Sprintf(
		`INSERT INTO data (key, utf16_length, conversion_type, compression_type, value) VALUES ('%s', %d, %d, %d, x'%x')`,
		key, utf16Length, conversion, compression, value,
	)
}

func utf16LE(text string) []byte {
	units := utf16.Encode([]rune(text))
	out := make([]byte, 2*len(units))
	for i, unit := range units {
		binary.LittleEndian.PutUint16(out[2*i:], unit)
	}
	return out
}

func TestReadLocalStorageDB(t *testing.T) {
	long := strings.Repeat("ab", 2000)
	path := createTestDB(t, "data.sqlite", []string{localStorageDatabaseSchema, localStorageDataSchema},
		`INSERT INTO database (origin) VALUES ('https://example.com')`,
		insertLocalStorageData("plain", 5, 1, 0, []byte("hello")),
		insertLocalStorageData("long", len(long), 1, 1, snappy.Encode(nil, []byte(long))),
		insertLocalStorageData("utf16", 4, 0, 0, utf16LE("café")),
	)

	var out browsertest.Collector
	require.NoError(t, readLocalStorageDB(path, &out))
	got := browsertest.Collected[record.LocalStorage](t, &out)
	require.Len(t, got, 3)

	byKey := map[string]record.LocalStorage{}
	for _, entry := range got {
		byKey[entry.Key] = entry
	}
	assert.Equal(t, "https://example.com", byKey["plain"].URL)
	assert.Equal(t, "hello", byKey["plain"].Value)
	assert.Equal(t, long, byKey["long"].Value)
	assert.Equal(t, "café", byKey["utf16"].Value)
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
