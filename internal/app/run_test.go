package app

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/moond4rk/hackbrowserdata/internal/browser"
	"github.com/moond4rk/hackbrowserdata/internal/browser/browsertest"
	"github.com/moond4rk/hackbrowserdata/internal/category"
	"github.com/moond4rk/hackbrowserdata/internal/masterkey"
	"github.com/moond4rk/hackbrowserdata/internal/record"
)

type keySourceFunc func(ctx context.Context, dir browser.UserDataDir) masterkey.Retrieval

func (f keySourceFunc) MasterKeys(ctx context.Context, dir browser.UserDataDir) masterkey.Retrieval {
	return f(ctx, dir)
}

func keysNeverRetrieved(t *testing.T) keySource {
	return keySourceFunc(func(context.Context, browser.UserDataDir) masterkey.Retrieval {
		t.Error("keys were retrieved")
		return masterkey.Retrieval{}
	})
}

// trackSnapshots gives the run a temporary directory of its own, and returns what lists the snapshots in it.
func trackSnapshots(t *testing.T) func() []string {
	t.Helper()
	tempRoot := t.TempDir()
	for _, variable := range []string{"TMPDIR", "TMP", "TEMP"} {
		t.Setenv(variable, tempRoot)
	}
	return func() []string {
		snapshots, err := filepath.Glob(filepath.Join(tempRoot, "hbd-snapshot-*"))
		require.NoError(t, err)
		return snapshots
	}
}

// writerFunc lets a test act as the run writes one extraction's records, before the next extraction starts.
type writerFunc func(dataCategory category.Category, records []record.Record) error

func (f writerFunc) Write(dataCategory category.Category, records []record.Record) error {
	return f(dataCategory, records)
}

func chromeDir(t *testing.T, profiles ...string) browser.UserDataDir {
	t.Helper()
	dir := browser.UserDataDir{ID: "chrome", Browser: lookup(t, "chrome"), Path: t.TempDir()}
	for _, name := range profiles {
		touch(t, dir.Path, name, "History")
		dir.Profiles = append(dir.Profiles, browser.Profile{Name: name, RelativePath: name})
	}
	return dir
}

// chromeDirWithData holds browsertest's two profiles, whose values are encrypted with browsertest.ChromiumKeys.
func chromeDirWithData(t *testing.T, id browser.UserDataDirID) browser.UserDataDir {
	t.Helper()
	dir := browser.UserDataDir{ID: id, Browser: lookup(t, "chrome"), Path: t.TempDir()}
	browsertest.WriteChromiumUserDataDir(t, dir.Path, "chrome")
	for _, profile := range browsertest.ChromiumProfiles {
		dir.Profiles = append(dir.Profiles, browser.Profile{Name: profile.Dir, RelativePath: profile.Dir})
	}
	return dir
}

func run(t *testing.T, keys keySource, categories []category.Category, dirs ...browser.UserDataDir) (Summary, string) {
	t.Helper()
	output := OutputOptions{Dir: t.TempDir()}
	summary := runExport(context.Background(), Discovery{Dirs: dirs}, categories, secrets{keySource: keys}, output)
	require.NoError(t, summary.Err)
	return summary, output.Dir
}

// TestRun_ExportsTheRecordsReadBeforeAnError breaks one of Chrome's two login stores; the other's logins still export.
func TestRun_ExportsTheRecordsReadBeforeAnError(t *testing.T) {
	dir := chromeDirWithData(t, "chrome")
	dir.Profiles = dir.Profiles[:1]
	broken := filepath.Join(dir.Path, "Default", "Login Data For Account")
	require.NoError(t, os.WriteFile(broken, []byte("not a database"), 0o600))

	summary, out := run(t, keyFileKeys{"chrome": browsertest.ChromiumKeys}, []category.Category{category.Password}, dir)

	require.Len(t, summary.Results, 1)
	assert.Equal(t, OutcomeError, summary.Results[0].Outcome)
	assert.Equal(t, 2, summary.Results[0].Records)
	data, err := os.ReadFile(filepath.Join(out, "password.json"))
	require.NoError(t, err)
	assert.Contains(t, string(data), `"password": "correct-horse-battery-staple"`)
	assert.Contains(t, string(data), `"browser": "Chrome"`, "the collector sets the browser's display name")
	assert.Contains(t, string(data), `"profile": "Default"`)
}

// TestRun_UnreadableStorageIsNeverOK keeps an origin that cannot be read from passing for one without localStorage.
func TestRun_UnreadableStorageIsNeverOK(t *testing.T) {
	for _, testCase := range []struct {
		locked  string
		outcome Outcome
		records int
	}{
		{locked: "storage/default/https+++app.home.firefox.test/ls", outcome: OutcomePartial, records: 1},
		{locked: "storage/default", outcome: OutcomeError},
	} {
		t.Run(testCase.locked, func(t *testing.T) {
			profile := browser.Profile{Name: "home", RelativePath: "abcd1234.default-release"}
			dir := browser.UserDataDir{ID: "firefox", Browser: lookup(t, "firefox"), Path: t.TempDir(), Profiles: []browser.Profile{profile}}
			browsertest.WriteFirefoxUserDataDir(t, dir.Path)
			lock(t, filepath.Join(dir.Path, profile.RelativePath, filepath.FromSlash(testCase.locked)))

			summary, _ := run(t, noKeys{}, []category.Category{category.LocalStorage}, dir)

			require.Len(t, summary.Results, 1)
			assert.Equal(t, testCase.outcome, summary.Results[0].Outcome)
			assert.Equal(t, testCase.records, summary.Results[0].Records)
		})
	}
}

// TestRunExport_ListsWhatItCreated: under sudo the command gives exactly these paths to the user who ran it.
func TestRunExport_ListsWhatItCreated(t *testing.T) {
	output := OutputOptions{Dir: filepath.Join(t.TempDir(), "results"), Zip: true}
	summary := runExport(context.Background(), Discovery{Dirs: []browser.UserDataDir{chromeDirWithData(t, "chrome")}},
		[]category.Category{category.History}, secrets{keySource: noKeys{}}, output)
	require.NoError(t, summary.Err)
	assert.Equal(t, []string{output.Dir, filepath.Join(output.Dir, "results.zip")}, summary.Created)
}

// TestRunExport_StoppedRunIsNotZipped guards a fixed bug: a run stopped with Ctrl-C still packed what it had.
func TestRunExport_StoppedRunIsNotZipped(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	stopAtSecondDir := keySourceFunc(func(_ context.Context, dir browser.UserDataDir) masterkey.Retrieval {
		if dir.ID == "chrome-2" {
			cancel()
		}
		return masterkey.Retrieval{Keys: browsertest.ChromiumKeys}
	})
	output := OutputOptions{Dir: filepath.Join(t.TempDir(), "results"), Zip: true}
	discovery := Discovery{Dirs: []browser.UserDataDir{chromeDirWithData(t, "chrome"), chromeDirWithData(t, "chrome-2")}}

	summary := runExport(ctx, discovery, []category.Category{category.Cookie}, secrets{keySource: stopAtSecondDir}, output)
	require.ErrorIs(t, summary.Err, context.Canceled)
	assert.Empty(t, summary.Exported.ZipName)
	assert.FileExists(t, filepath.Join(output.Dir, "cookie.json"))
	assert.NoFileExists(t, filepath.Join(output.Dir, "results.zip"))
}

func TestRun_ReportsEachDirWhatNeverRanFirst(t *testing.T) {
	failed := DirFailure{DirID: "edge", Err: errors.New("permission denied")}
	chrome, second := chromeDirWithData(t, "chrome"), chromeDirWithData(t, "chrome-2")
	for _, dir := range []*browser.UserDataDir{&chrome, &second} {
		dir.Profiles = dir.Profiles[:1]
		for _, name := range []string{"Bookmarks", "AccountBookmarks"} {
			require.NoError(t, os.Remove(filepath.Join(dir.Path, "Default", name)))
		}
	}
	categories := []category.Category{category.History, category.Bookmark}
	discovery := Discovery{Dirs: []browser.UserDataDir{chrome, second}, DirFailures: []DirFailure{failed}}

	summary := runExport(context.Background(), discovery, categories, secrets{keySource: noKeys{}}, OutputOptions{Dir: t.TempDir()})
	require.NoError(t, summary.Err)
	assert.Equal(t, []DirFailure{failed}, summary.DirFailures, "discovery's failures are reported with the run's")
	var got []string
	for _, result := range summary.Results {
		got = append(got, fmt.Sprintf("%s/%s %s", result.DirID, result.Category, result.Outcome))
	}
	assert.Equal(t, []string{
		"chrome/bookmark absent", "chrome/history ok",
		"chrome-2/bookmark absent", "chrome-2/history ok",
	}, got)
}

func TestRun_KeysAreRetrievedOncePerUserDataDir(t *testing.T) {
	calls := 0
	keys := keySourceFunc(func(context.Context, browser.UserDataDir) masterkey.Retrieval {
		calls++
		return masterkey.Retrieval{Keys: browsertest.ChromiumKeys, Err: errors.New("v20: no ABE")}
	})
	categories := []category.Category{category.Cookie, category.Password}

	summary, out := run(t, keys, categories, chromeDirWithData(t, "chrome"))

	assert.Equal(t, 1, calls, "two profiles and two categories share one retrieval")
	require.Len(t, summary.KeyFailures, 1, "a retrieval error is reported once, for the dir")
	assert.Equal(t, browser.UserDataDirID("chrome"), summary.KeyFailures[0].DirID)
	require.EqualError(t, summary.KeyFailures[0].Err, "v20: no ABE")
	assert.Empty(t, summary.DirFailures, "the dir was read, so its other data is exported")
	assert.Len(t, summary.Results, 4)
	data, err := os.ReadFile(filepath.Join(out, "cookie.json"))
	require.NoError(t, err)
	assert.Contains(t, string(data), `"value": "theme=dark"`, "keys retrieved beside an error still decrypt")
}

// TestRun_HistoryNeverRetrievesKeys checks nothing to decrypt means no key retrieval, so no prompt on macOS.
func TestRun_HistoryNeverRetrievesKeys(t *testing.T) {
	path := t.TempDir()
	touch(t, path, "Local State")
	touch(t, path, "Default", "History")
	dir := browser.UserDataDir{ID: "chrome", Browser: lookup(t, "chrome"), Path: path, Profiles: []browser.Profile{{Name: "Default", RelativePath: "Default"}}}

	run(t, keysNeverRetrieved(t), []category.Category{category.History, category.Download}, dir)
}

// TestRun_PlainBookmarksNeverRetrieveKeys keeps a bookmark-only run free of key prompts while Bookmarks is written.
func TestRun_PlainBookmarksNeverRetrieveKeys(t *testing.T) {
	path := t.TempDir()
	touch(t, path, "Local State")
	touch(t, path, "Default", "Bookmarks")
	touch(t, path, "Default", "EncryptedBookmarks2")
	dir := browser.UserDataDir{ID: "chrome", Browser: lookup(t, "chrome"), Path: path, Profiles: []browser.Profile{{Name: "Default", RelativePath: "Default"}}}

	run(t, keysNeverRetrieved(t), []category.Category{category.Bookmark}, dir)
}

func TestRun_RemovesEachSnapshotBeforeTheNextDir(t *testing.T) {
	snapshots := trackSnapshots(t)
	written := 0
	countingSnapshots := writerFunc(func(category.Category, []record.Record) error {
		written++
		assert.Len(t, snapshots(), 1, "an earlier dir's copies are still on disk")
		return nil
	})
	discovery := Discovery{Dirs: []browser.UserDataDir{chromeDirWithData(t, "chrome"), chromeDirWithData(t, "chrome-2")}}

	summary := runner{secrets: secrets{keySource: noKeys{}}, writer: countingSnapshots}.run(context.Background(), discovery, []category.Category{category.Cookie})

	require.NoError(t, summary.Err)
	assert.Equal(t, 4, written)
	assert.Empty(t, snapshots())
}

func TestRun_StopEndsTheRunBeforeTheNextExtractionAndRemovesTheCopy(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	snapshots := trackSnapshots(t)
	written := 0
	stopping := writerFunc(func(category.Category, []record.Record) error {
		written++
		cancel()
		return nil
	})
	discovery := Discovery{Dirs: []browser.UserDataDir{chromeDirWithData(t, "chrome"), chromeDirWithData(t, "chrome-2")}}

	summary := runner{secrets: secrets{keySource: noKeys{}}, writer: stopping}.run(ctx, discovery, []category.Category{category.Cookie, category.Password})

	require.ErrorIs(t, summary.Err, context.Canceled)
	require.Len(t, summary.Results, 1, "what ran before the stop is still reported")
	assert.Equal(t, 1, written, "an extraction ran after the stop")
	assert.Empty(t, snapshots())
}

// TestRun_StoppedExtractionWritesNothing stops the run while an extraction reads, whose half of the records must not
// pass for all of them.
func TestRun_StoppedExtractionWritesNothing(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	keys := keySourceFunc(func(context.Context, browser.UserDataDir) masterkey.Retrieval {
		return masterkey.Retrieval{Keys: browsertest.ChromiumKeys}
	})
	dir := chromeDirWithData(t, "chrome")
	plan := planExtractions(dir, []category.Category{category.Cookie})
	captured, err := captureFiles(ctx, dir, plan.files())
	require.NoError(t, err)
	defer captured.Close()
	cancel()

	unwritten := writerFunc(func(category.Category, []record.Record) error {
		t.Error("a stopped extraction was written")
		return nil
	})
	_, err = runner{secrets: secrets{keySource: keys}, writer: unwritten}.runExtraction(ctx, dir, plan.extractions[0], captured, browsertest.ChromiumKeys)
	require.ErrorIs(t, err, context.Canceled)
}

// TestRunExtraction_FilesGoneSincePlannedAreAbsent covers a file the browser deletes before it is copied.
func TestRunExtraction_FilesGoneSincePlannedAreAbsent(t *testing.T) {
	dir := chromeDir(t, "Default")
	plan := planExtractions(dir, []category.Category{category.History})
	require.NoError(t, os.Remove(filepath.Join(dir.Path, "Default", "History")))
	captured, err := captureFiles(context.Background(), dir, plan.files())
	require.NoError(t, err)
	defer captured.Close()

	result, err := runner{writer: discard{}}.runExtraction(context.Background(), dir, plan.extractions[0], captured, nil)
	require.NoError(t, err)
	assert.Equal(t, Result{Extraction: plan.extractions[0].Extraction, Outcome: OutcomeAbsent}, result)
}

func TestRun_OutputFailureStopsTheRunAndLeavesNoCopies(t *testing.T) {
	snapshots := trackSnapshots(t)
	diskFull := errors.New("disk full")
	written := 0
	failing := writerFunc(func(category.Category, []record.Record) error {
		written++
		return diskFull
	})
	discovery := Discovery{Dirs: []browser.UserDataDir{chromeDirWithData(t, "chrome"), chromeDirWithData(t, "chrome-2")}}

	summary := runner{secrets: secrets{keySource: noKeys{}}, writer: failing}.run(
		context.Background(), discovery, []category.Category{category.Cookie, category.Password})

	require.ErrorIs(t, summary.Err, diskFull)
	require.Len(t, summary.Results, 1, "the extraction whose records were not written is reported")
	assert.Equal(t, OutcomeError, summary.Results[0].Outcome)
	require.ErrorIs(t, summary.Results[0].Err, diskFull)
	assert.Equal(t, 1, written, "an extraction ran after the output failed")
	assert.Empty(t, snapshots())
}

func TestDump_FirefoxPrimaryPasswordOpensEveryProtectedProfile(t *testing.T) {
	home := t.TempDir()
	firefoxBrowser, ok := browser.Lookup("firefox")
	require.True(t, ok)
	profilesDir := filepath.Join(home, filepath.FromSlash(firefoxBrowser.UserDataDirPaths()[0]))
	globalSalt, masterKey := bytes.Repeat([]byte("16-byte-salt-abc"), 3), []byte("firefox-pw-master-key-24")
	for _, profile := range []string{"a.default", "b.work"} {
		browsertest.WriteFirefoxPrimaryPasswordProfile(t, filepath.Join(profilesDir, profile), globalSalt, []byte("hunter2"), [][]byte{masterKey})
	}

	summary, err := Dump(context.Background(), DumpOptions{
		Search:                 SearchOptions{Browsers: []browser.Browser{firefoxBrowser}, HomeDir: home},
		Categories:             []category.Category{category.Password},
		Output:                 OutputOptions{Dir: t.TempDir()},
		FirefoxPrimaryPassword: "hunter2",
	})
	require.NoError(t, err)
	require.NoError(t, summary.Err)
	require.Len(t, summary.Results, 2)
	for _, result := range summary.Results {
		assert.Equal(t, OutcomeOK, result.Outcome, result.Profile.Name)
	}
}
