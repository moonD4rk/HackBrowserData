package export

import (
	"archive/zip"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/moond4rk/hackbrowserdata/internal/category"
	"github.com/moond4rk/hackbrowserdata/internal/record"
)

var testTime = time.Date(2026, 1, 15, 10, 30, 0, 0, time.UTC)

type extraction struct {
	dataCategory category.Category
	records      []record.Record
}

func chromeExtractions() []extraction {
	return []extraction{
		{category.Password, []record.Record{&record.Login{
			Browser: "Chrome", Profile: "Default",
			URL: "https://example.com", Username: "alice", Password: "secret", CreatedAt: testTime, Store: record.StoreAccount,
		}}},
		{category.Cookie, []record.Record{&record.Cookie{
			Browser: "Chrome", Profile: "Default",
			Host: ".example.com", Path: "/", Name: "session", Value: "abc123",
			IsSecure: true, IsHTTPOnly: true, HasExpire: true, IsPersistent: true,
			ExpireAt: testTime, CreatedAt: testTime,
		}}},
		{category.History, []record.Record{&record.History{
			Browser: "Chrome", Profile: "Default",
			URL: "https://example.com", Title: "Example", VisitCount: 5, LastVisit: testTime,
		}}},
	}
}

func writeAll(t *testing.T, dir string, format Format, extractions ...extraction) {
	t.Helper()
	writer := NewWriter(dir, format)
	for _, batch := range extractions {
		require.NoError(t, writer.Write(batch.dataCategory, batch.records))
	}
	require.NoError(t, writer.Close())
}

// TestMissingDirs_OnlyWhatDoesNotExistYet keeps a directory the user already had, as with -d ., out of Created.
func TestMissingDirs_OnlyWhatDoesNotExistYet(t *testing.T) {
	existing := t.TempDir()
	nested := filepath.Join(existing, "results", "nested")

	assert.ElementsMatch(t, []string{filepath.Join(existing, "results"), nested}, missingDirs(nested))
	assert.Empty(t, missingDirs(existing))
}

// TestWrite_NothingToWriteCreatesNothing: a run without a record leaves neither an empty file nor an empty directory.
func TestWrite_NothingToWriteCreatesNothing(t *testing.T) {
	existing := t.TempDir()
	writeAll(t, filepath.Join(existing, "results", "nested"), CSV, extraction{category.History, nil})
	assert.Empty(t, dirNames(t, existing))
}

func TestWrite_AppendsExtractionsInWriteOrder(t *testing.T) {
	dir := t.TempDir()
	older := &record.History{Browser: "Chrome", Profile: "Default", URL: "https://a.example", VisitCount: 1}
	busier := &record.History{Browser: "Chrome", Profile: "Profile 1", URL: "https://b.example", VisitCount: 99}
	quiet := &record.History{Browser: "Chrome", Profile: "Profile 1", URL: "https://c.example", VisitCount: 2}
	writeAll(t, dir, JSON,
		extraction{category.History, []record.Record{older}},
		extraction{category.History, []record.Record{quiet, busier}},
	)

	var rows []record.History
	readJSON(t, filepath.Join(dir, "history.json"), &rows)
	assert.Equal(t, []record.History{*older, *busier, *quiet}, rows, "each extraction is sorted on its own, then appended")
}

func TestClose_AfterFailedWriteKeepsEarlierFiles(t *testing.T) {
	dir := t.TempDir()
	writer := NewWriter(dir, JSON)
	require.NoError(t, writer.Write(category.Password, []record.Record{&record.Login{URL: "https://kept.example"}}))

	beyondJSON := time.Date(10000, 1, 1, 0, 0, 0, 0, time.UTC)
	require.Error(t, writer.Write(category.Cookie, []record.Record{&record.Cookie{Host: "bad.example", ExpireAt: beyondJSON}}))
	require.NoError(t, writer.Close())

	var logins []record.Login
	readJSON(t, filepath.Join(dir, "password.json"), &logins)
	require.Len(t, logins, 1)
	assert.Equal(t, "https://kept.example", logins[0].URL)

	var cookies []record.Cookie
	readJSON(t, filepath.Join(dir, "cookie.json"), &cookies)
	assert.Empty(t, cookies)
	assert.Equal(t, Listing{Dir: dir, Files: []File{{Name: "password.json", Count: 1}}}, writer.Listing(), "the incomplete file is not listed")
}

func TestClose_OutputListsTheFilesInCategoryOrder(t *testing.T) {
	dir := t.TempDir()
	writer := NewWriter(dir, JSON)
	require.NoError(t, writer.Write(category.History, []record.Record{&record.History{URL: "https://a.example"}}))
	require.NoError(t, writer.Write(category.Password, []record.Record{
		&record.Login{URL: "https://b.example"}, &record.Login{URL: "https://c.example"},
	}))
	require.NoError(t, writer.Close())

	assert.Equal(t, Listing{Dir: dir, Files: []File{{Name: "password.json", Count: 2}, {Name: "history.json", Count: 1}}}, writer.Listing())
}

// TestZip_LeavesOtherFilesAlone packs only this run's files; the rest of the directory is not the writer's.
func TestZip_LeavesOtherFilesAlone(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "results")
	require.NoError(t, os.MkdirAll(dir, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "notes.txt"), []byte("mine"), 0o600))

	require.NoError(t, zipAll(dir, chromeExtractions()...))
	assert.Equal(t, []string{"notes.txt", "results.zip"}, dirNames(t, dir))
	assert.NotContains(t, zipFiles(t, filepath.Join(dir, "results.zip")), "notes.txt")
}

func TestZip_FailureKeepsTheFiles(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "results")
	// A non-empty directory in the zip's place makes the final rename fail on every OS.
	require.NoError(t, os.MkdirAll(filepath.Join(dir, "results.zip", "taken"), 0o755))

	require.Error(t, zipAll(dir, chromeExtractions()...))
	assert.Equal(t, []string{"cookie.csv", "history.csv", "password.csv", "results.zip"}, dirNames(t, dir))
}

func TestZip_ListingNamesTheArchive(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "results")
	writer := NewWriter(dir, CSV)
	require.NoError(t, writer.Write(category.Password, []record.Record{&record.Login{URL: "https://a.example"}}))
	require.NoError(t, writer.Close())
	require.NoError(t, writer.Zip(context.Background()))

	assert.Equal(t, Listing{Dir: dir, Files: []File{{Name: "password.csv", Count: 1}}, ZipName: "results.zip"}, writer.Listing())
}

// TestZip_IsOwnerOnly gives the zip the category files' owner-only mode, since it holds the same records.
func TestZip_IsOwnerOnly(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows has no mode bits to check")
	}
	dir := filepath.Join(t.TempDir(), "results")
	require.NoError(t, zipAll(dir, chromeExtractions()...))

	info, err := os.Stat(filepath.Join(dir, "results.zip"))
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o600), info.Mode().Perm())
}

func TestZip_WithNothingWrittenFails(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "results")
	require.Error(t, zipAll(dir))
	assert.NoDirExists(t, dir)
}

// TestZip_StoppedKeepsTheFiles guards a fixed bug: Ctrl-C did not keep a run from packing what it had.
func TestZip_StoppedKeepsTheFiles(t *testing.T) {
	dir := t.TempDir()
	writer := NewWriter(dir, JSON)
	require.NoError(t, writer.Write(category.Password, []record.Record{&record.Login{URL: "https://a.example"}}))
	require.NoError(t, writer.Close())
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	require.ErrorIs(t, writer.Zip(ctx), context.Canceled)
	assert.Equal(t, []string{"password.json"}, dirNames(t, dir))
	assert.Equal(t, Listing{Dir: dir, Files: []File{{Name: "password.json", Count: 1}}}, writer.Listing())
}

// TestCreated_ListsWhatIsLeft: a run under sudo gives exactly these to the user who ran it, so none stays root's.
func TestCreated_ListsWhatIsLeft(t *testing.T) {
	login := []record.Record{&record.Login{URL: "https://a.example"}}
	for _, testCase := range []struct {
		name string
		want []string
		run  func(t *testing.T, writer *Writer)
	}{
		{name: "loose files", want: []string{"results", "results/nested", "results/nested/password.json"}, run: func(t *testing.T, writer *Writer) {
			require.NoError(t, writer.Write(category.Password, login))
			require.NoError(t, writer.Close())
		}},
		{name: "zip", want: []string{"results", "results/nested", "results/nested/nested.zip"}, run: func(t *testing.T, writer *Writer) {
			require.NoError(t, writer.Write(category.Password, login))
			require.NoError(t, writer.Close())
			require.NoError(t, writer.Zip(context.Background()))
		}},
		{name: "a failed write", want: []string{"results", "results/nested", "results/nested/cookie.json"}, run: func(t *testing.T, writer *Writer) {
			beyondJSON := time.Date(10000, 1, 1, 0, 0, 0, 0, time.UTC)
			require.Error(t, writer.Write(category.Cookie, []record.Record{&record.Cookie{ExpireAt: beyondJSON}}))
			require.NoError(t, writer.Close())
		}},
		{name: "nothing written", run: func(t *testing.T, writer *Writer) {
			require.NoError(t, writer.Close())
		}},
	} {
		testCase := testCase
		t.Run(testCase.name, func(t *testing.T) {
			root := t.TempDir()
			writer := NewWriter(filepath.Join(root, "results", "nested"), JSON)
			testCase.run(t, writer)

			var created []string
			for _, path := range writer.Created() {
				relativePath, err := filepath.Rel(root, path)
				require.NoError(t, err)
				created = append(created, filepath.ToSlash(relativePath))
			}
			assert.ElementsMatch(t, testCase.want, created)
		})
	}
}

func zipAll(dir string, extractions ...extraction) error {
	writer := NewWriter(dir, CSV)
	for _, batch := range extractions {
		if err := writer.Write(batch.dataCategory, batch.records); err != nil {
			return errors.Join(err, writer.Close())
		}
	}
	if err := writer.Close(); err != nil {
		return err
	}
	return writer.Zip(context.Background())
}

func dirNames(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	require.NoError(t, err)
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	return names
}

func zipFiles(t *testing.T, path string) map[string]string {
	t.Helper()
	zipReader, err := zip.OpenReader(path)
	require.NoError(t, err)
	defer zipReader.Close()
	files := make(map[string]string, len(zipReader.File))
	for _, zipFile := range zipReader.File {
		entryReader, err := zipFile.Open()
		require.NoError(t, err)
		data, err := io.ReadAll(entryReader)
		require.NoError(t, errors.Join(err, entryReader.Close()))
		files[zipFile.Name] = string(data)
	}
	return files
}

func readJSON(t *testing.T, path string, value any) {
	t.Helper()
	raw, err := os.ReadFile(path)
	require.NoError(t, err)
	require.NoError(t, json.Unmarshal(raw, value))
}
