package sqlitex

import (
	"bytes"
	"database/sql"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func execute(t *testing.T, database *sql.DB, statements ...string) {
	t.Helper()
	for _, statement := range statements {
		_, err := database.Exec(statement)
		require.NoError(t, err, statement)
	}
}

func countRows(t *testing.T, path string) int {
	t.Helper()
	database, err := Open(path)
	require.NoError(t, err)
	defer database.Close()

	var count int
	require.NoError(t, database.QueryRow("SELECT COUNT(*) FROM t").Scan(&count))
	return count
}

// TestOpen_PathsThatNeedEscaping guards a fixed bug: SQLite took what follows a question mark for its parameters, and
// opened a new, empty database at the shortened path.
func TestOpen_PathsThatNeedEscaping(t *testing.T) {
	names := []string{"plain", "with space", "50%", "a#b", "a%20b", "配置", "a[b]"}
	if runtime.GOOS != "windows" {
		names = append(names, "what?.default")
	}
	for _, name := range names {
		t.Run(name, func(t *testing.T) {
			source := filepath.Join(t.TempDir(), "source.db")
			database, err := sql.Open("sqlite", source)
			require.NoError(t, err)
			execute(t, database, "CREATE TABLE t (v TEXT)", "INSERT INTO t VALUES ('x')")
			require.NoError(t, database.Close())
			path := filepath.Join(t.TempDir(), name, "places.sqlite")
			require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o700))
			require.NoError(t, os.Rename(source, path))

			assert.Equal(t, 1, countRows(t, path))
		})
	}
}

// TestOpen_RelativePath covers a relative TMPDIR, which makes the path of every copy relative.
func TestOpen_RelativePath(t *testing.T) {
	path := filepath.Join(t.TempDir(), "source.db")
	database, err := sql.Open("sqlite", path)
	require.NoError(t, err)
	execute(t, database, "CREATE TABLE t (v TEXT)", "INSERT INTO t VALUES ('x')")
	require.NoError(t, database.Close())

	workingDir, err := os.Getwd()
	require.NoError(t, err)
	require.NoError(t, os.Chdir(filepath.Dir(path)))
	t.Cleanup(func() { assert.NoError(t, os.Chdir(workingDir)) })
	assert.Equal(t, 1, countRows(t, "source.db"))
}

func TestOpen_MissingFileCreatesNothing(t *testing.T) {
	path := filepath.Join(t.TempDir(), "missing.db")
	_, err := Open(path)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "database file")
	assert.NoFileExists(t, path)
}

// TestOpen_AppliesTheJournals copies a database the way a browser that is running, or that crashed, leaves it.
func TestOpen_AppliesTheJournals(t *testing.T) {
	t.Run("wal", func(t *testing.T) {
		database, path := openLive(t)
		execute(t, database, "PRAGMA journal_mode=WAL", "PRAGMA wal_autocheckpoint=0", "CREATE TABLE t (v TEXT)", "INSERT INTO t VALUES ('x')")
		assert.Equal(t, 1, countRows(t, copyDatabase(t, path, "-wal")))
	})

	// The rows the interrupted DELETE has taken out of the file are only in the journal.
	t.Run("journal", func(t *testing.T) {
		database, path := openLive(t)
		execute(t, database, "PRAGMA cache_size=1", "CREATE TABLE t (v TEXT)",
			"INSERT INTO t WITH RECURSIVE n(i) AS (SELECT 1 UNION ALL SELECT i+1 FROM n WHERE i < 4000) SELECT hex(randomblob(50)) FROM n",
			"BEGIN", "DELETE FROM t WHERE rowid % 2 = 0")
		assert.Equal(t, 4000, countRows(t, copyDatabase(t, path, "-journal")))
	})
}

// openLive keeps one connection, so that the statements of a transaction share it.
func openLive(t *testing.T) (database *sql.DB, path string) {
	t.Helper()
	path = filepath.Join(t.TempDir(), "live.db")
	database, err := sql.Open("sqlite", path)
	require.NoError(t, err)
	database.SetMaxOpenConns(1)
	t.Cleanup(func() { assert.NoError(t, database.Close()) })
	return database, path
}

func copyDatabase(t *testing.T, path, sidecar string) string {
	t.Helper()
	copied := filepath.Join(t.TempDir(), "copy.db")
	for _, suffix := range []string{"", sidecar} {
		data, err := os.ReadFile(path + suffix)
		require.NoError(t, err)
		require.False(t, suffix != "" && len(bytes.Trim(data, "\x00")) == 0, "the %s holds nothing to apply", sidecar)
		require.NoError(t, os.WriteFile(copied+suffix, data, 0o600))
	}
	return copied
}
