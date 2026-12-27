package zipfile

import (
	"archive/zip"
	"bytes"
	"compress/flate"
	"context"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestWriter_AddsFilesAndDirs(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "Default", "Network", "Cookies"), "cookies")
	writeFile(t, filepath.Join(root, "Local State"), "{}")
	loose := filepath.Join(t.TempDir(), "history.json")
	writeFile(t, loose, "[]")
	archivePath := filepath.Join(t.TempDir(), "out.zip")

	archive, err := Create(archivePath)
	require.NoError(t, err)
	require.NoError(t, archive.AddDir(context.Background(), "chrome", root))
	require.NoError(t, archive.AddFile(context.Background(), "history.json", loose))
	assert.Equal(t, 3, archive.Count())
	require.NoError(t, archive.Commit(context.Background()))
	require.NoError(t, archive.Close())
	assert.Equal(t, map[string]string{
		"chrome/Default/Network/Cookies": "cookies", "chrome/Local State": "{}", "history.json": "[]",
	}, entries(t, archivePath))
	assert.Equal(t, []string{"out.zip"}, filesIn(t, filepath.Dir(archivePath)))
}

func TestWriter_FailureKeepsAnExistingArchive(t *testing.T) {
	out := t.TempDir()
	archivePath := filepath.Join(out, "out.zip")
	writeFile(t, archivePath, "precious")

	missing := filepath.Join(t.TempDir(), "missing")
	archive, err := Create(archivePath)
	require.NoError(t, err)
	require.Error(t, archive.AddFile(context.Background(), "missing", missing))
	require.NoError(t, archive.Close())
	got, err := os.ReadFile(archivePath)
	require.NoError(t, err)
	assert.Equal(t, "precious", string(got))
	assert.Equal(t, []string{"out.zip"}, filesIn(t, out), "no temp file may survive a failed zip")
}

func TestExtract_RoundTripsWhatAWriterZipped(t *testing.T) {
	files := map[string]string{
		"chrome/Default/History": "history",
		"chrome/Local State":     "{}",
		"empty":                  "",
		"big.bin":                strings.Repeat("A", 3<<20+1), // more than one chunk of the copy loop
		"chunks.bin":             strings.Repeat("B", 2<<20),   // whole chunks, so the end comes with none left
	}
	root := t.TempDir()
	for name, data := range files {
		writeFile(t, filepath.Join(root, filepath.FromSlash(name)), data)
	}
	archivePath := filepath.Join(t.TempDir(), "out.zip")
	archive, err := Create(archivePath)
	require.NoError(t, err)
	require.NoError(t, archive.AddDir(context.Background(), "", root))
	require.NoError(t, archive.Commit(context.Background()))

	dir := t.TempDir()
	require.NoError(t, Extract(context.Background(), archivePath, dir, 1<<30))
	for name, want := range files {
		got, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(name)))
		require.NoError(t, err, name)
		assert.Truef(t, bytes.Equal([]byte(want), got), "%s: got %d bytes, want %d", name, len(got), len(want))
	}
}

func TestExtract_RejectsAnEntryOutsideTheDir(t *testing.T) {
	for _, name := range []string{"../escape.txt", "/abs/escape.txt", "a/../../escape.txt"} {
		t.Run(name, func(t *testing.T) {
			parent := t.TempDir()
			dir := filepath.Join(parent, "snap")
			require.Error(t, Extract(context.Background(), zipWith(t, name), dir, 1<<30))
			assert.NoFileExists(t, filepath.Join(parent, "escape.txt"))
		})
	}
}

func TestExtract_RefusesTooMuchDataBeforeWriting(t *testing.T) {
	archivePath := zipWith(t, "Cookies", "History") // each file holds its own name, 7 bytes
	needed := uint64(2 * (blockSize + 7))
	require.NoError(t, Extract(context.Background(), archivePath, t.TempDir(), needed))

	dir := t.TempDir()
	require.ErrorIs(t, Extract(context.Background(), archivePath, dir, needed-1), ErrTooLarge)
	assert.Empty(t, filesIn(t, dir))
}

func TestExtract_DirectoriesCountTowardTheLimit(t *testing.T) {
	nested := strings.Repeat("a"+string(filepath.Separator), 100) + "History"
	dir := t.TempDir()
	require.ErrorIs(t, Extract(context.Background(), zipWith(t, nested), dir, 100*blockSize), ErrTooLarge)
	assert.Empty(t, filesIn(t, dir))
}

// TestExtract_FalseSizeDoesNotPassTheLimit: the limit counts declared sizes, so no file may be larger than declared.
func TestExtract_FalseSizeDoesNotPassTheLimit(t *testing.T) {
	dir := t.TempDir()
	require.Error(t, Extract(context.Background(), zipDeclaring(t, 1), dir, 1<<20))
	info, err := os.Stat(filepath.Join(dir, "History"))
	require.NoError(t, err)
	assert.Less(t, info.Size(), int64(1<<20))

	require.ErrorIs(t, Extract(context.Background(), zipDeclaring(t, math.MaxUint64), t.TempDir(), 1<<20), ErrTooLarge)
}

// zipDeclaring returns an archive with one file of 4 MiB that claims to have the given size.
func zipDeclaring(t *testing.T, size uint64) string {
	t.Helper()
	var deflated bytes.Buffer
	deflater, err := flate.NewWriter(&deflated, flate.BestCompression)
	require.NoError(t, err)
	_, err = deflater.Write(make([]byte, 4<<20))
	require.NoError(t, err)
	require.NoError(t, deflater.Close())

	archivePath := filepath.Join(t.TempDir(), "test.zip")
	file, err := os.Create(archivePath)
	require.NoError(t, err)
	zipWriter := zip.NewWriter(file)
	entryWriter, err := zipWriter.CreateRaw(&zip.FileHeader{
		Name: "History", Method: zip.Deflate, CompressedSize64: uint64(deflated.Len()), UncompressedSize64: size,
	})
	require.NoError(t, err)
	_, err = entryWriter.Write(deflated.Bytes())
	require.NoError(t, err)
	require.NoError(t, zipWriter.Close())
	require.NoError(t, file.Close())
	return archivePath
}

// TestStoppedRunLeavesNoArchive guards a fixed bug: Ctrl-C did not end a zip that had begun, which then was kept.
func TestStoppedRunLeavesNoArchive(t *testing.T) {
	root, out := t.TempDir(), t.TempDir()
	writeFile(t, filepath.Join(root, "History"), "history")
	ctx, cancel := context.WithCancel(context.Background())
	archive, err := Create(filepath.Join(out, "out.zip"))
	require.NoError(t, err)
	require.NoError(t, archive.AddDir(ctx, "chrome", root))
	cancel()

	require.ErrorIs(t, archive.AddDir(ctx, "edge", root), context.Canceled)
	require.ErrorIs(t, archive.Commit(ctx), context.Canceled)
	require.NoError(t, archive.Close())
	assert.Empty(t, filesIn(t, out))
}

func TestExtract_EndsWithTheRun(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	for _, name := range []string{"History", "Default/"} {
		require.ErrorIs(t, Extract(ctx, zipWith(t, name), t.TempDir(), 1<<30), context.Canceled, name)
	}
}

func zipWith(t *testing.T, names ...string) string {
	t.Helper()
	archive := filepath.Join(t.TempDir(), "test.zip")
	file, err := os.Create(archive)
	require.NoError(t, err)
	zipWriter := zip.NewWriter(file)
	for _, name := range names {
		writer, err := zipWriter.Create(name)
		require.NoError(t, err)
		if strings.HasSuffix(name, "/") {
			continue // a directory holds no data
		}
		_, err = writer.Write([]byte(name))
		require.NoError(t, err)
	}
	require.NoError(t, zipWriter.Close())
	require.NoError(t, file.Close())
	return archive
}

func filesIn(t *testing.T, dir string) []string {
	t.Helper()
	dirEntries, err := os.ReadDir(dir)
	require.NoError(t, err)
	names := make([]string, 0, len(dirEntries))
	for _, entry := range dirEntries {
		names = append(names, entry.Name())
	}
	return names
}

func entries(t *testing.T, archive string) map[string]string {
	t.Helper()
	zipReader, err := zip.OpenReader(archive)
	require.NoError(t, err)
	defer zipReader.Close()
	contents := make(map[string]string, len(zipReader.File))
	for _, zipFile := range zipReader.File {
		entryReader, err := zipFile.Open()
		require.NoError(t, err)
		data, err := io.ReadAll(entryReader)
		require.NoError(t, err)
		require.NoError(t, entryReader.Close())
		contents[zipFile.Name] = string(data)
	}
	return contents
}

func writeFile(t *testing.T, path, data string) {
	t.Helper()
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
	require.NoError(t, os.WriteFile(path, []byte(data), 0o600))
}
