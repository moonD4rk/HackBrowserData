package app

import (
	"archive/zip"
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/moond4rk/hackbrowserdata/internal/browser"
	"github.com/moond4rk/hackbrowserdata/internal/masterkey"
)

func keysFile(t *testing.T, vaults ...masterkey.Vault) string {
	t.Helper()
	keyFile := masterkey.NewKeyFile()
	keyFile.Vaults = append(keyFile.Vaults, vaults...)
	var buffer bytes.Buffer
	require.NoError(t, keyFile.Write(&buffer))
	path := filepath.Join(t.TempDir(), "keys.json")
	require.NoError(t, os.WriteFile(path, buffer.Bytes(), 0o600))
	return path
}

func testVault(browserName string) masterkey.Vault {
	return masterkey.Vault{Browser: browserName, Kind: "chromium", Keys: masterkey.Set{masterkey.V10: []byte(browserName)}}
}

func layoutProfile(t *testing.T, root, relativePath string) {
	t.Helper()
	touch(t, root, filepath.FromSlash(relativePath), "Default", "Preferences")
	touch(t, root, filepath.FromSlash(relativePath), "Default", "History")
}

func TestRestore_RejectsBadInput(t *testing.T) {
	data := t.TempDir()
	base := RestoreOptions{KeyFilePath: keysFile(t, testVault("chrome")), DataDir: data, Output: OutputOptions{Dir: t.TempDir()}}
	for name, edit := range map[string]func(options *RestoreOptions){
		"unreadable keys":   func(options *RestoreOptions) { options.KeyFilePath = filepath.Join(data, "missing.json") },
		"missing data dir":  func(options *RestoreOptions) { options.DataDir = filepath.Join(data, "missing") },
		"browser not in it": func(options *RestoreOptions) { options.BrowserNames = []string{"edge"} },
	} {
		options := base
		edit(&options)
		_, err := Restore(context.Background(), options, nil)
		require.Error(t, err, name)
	}
}

// TestRestore_BadPathsLeaveStdinUnread: the piped key file is gone once read, so nothing else may fail after it.
func TestRestore_BadPathsLeaveStdinUnread(t *testing.T) {
	file := filepath.Join(t.TempDir(), "file")
	require.NoError(t, os.WriteFile(file, nil, 0o600))
	for name, options := range map[string]RestoreOptions{
		"output dir": {DataDir: t.TempDir(), Output: OutputOptions{Dir: file}},
		"data dir":   {DataDir: file, Output: OutputOptions{Dir: t.TempDir()}},
		"data zip":   {DataZip: file + "-missing", Output: OutputOptions{Dir: t.TempDir()}},
	} {
		stdin := strings.NewReader("keys")
		options.KeyFilePath = "-"
		_, err := Restore(context.Background(), options, stdin)
		require.Error(t, err, name)
		assert.Equal(t, len("keys"), stdin.Len(), name)
	}
}

func TestSelectVaults(t *testing.T) {
	vaults := []masterkey.Vault{testVault("chrome"), testVault("Edge"), testVault("brave")}

	selected, err := selectVaults(vaults, nil)
	require.NoError(t, err)
	assert.Equal(t, vaults, selected)

	selected, err = selectVaults(vaults, []string{"brave", "edge"})
	require.NoError(t, err)
	assert.Equal(t, vaults[1:], selected, "the key file's order")

	_, err = selectVaults(vaults, []string{"chrome", "opera"})
	require.Error(t, err, "a browser the key file lacks is not skipped")
}

func TestDiscoverArchive_SecondUserDataDir(t *testing.T) {
	root := t.TempDir()
	layoutProfile(t, root, "arc")
	layoutProfile(t, root, "arc-2")
	second := testVault("arc")
	second.ID = "arc-2"
	second.Keys = masterkey.Set{masterkey.V10: []byte("arc-2")}
	discovery, keys, err := discoverArchive(root, []masterkey.Vault{testVault("arc"), second})
	require.NoError(t, err)
	assert.Equal(t, []browser.UserDataDirID{"arc", "arc-2"}, userDataDirIDs(discovery), "a vault's ID names its directory")
	assert.Equal(t, filepath.Join(root, "arc-2"), discovery.Dirs[1].Path)
	assert.Equal(t, "Arc", discovery.Dirs[1].Browser.DisplayName, "restore sets the display name, as dump does")
	assert.Equal(t, masterkey.Set{masterkey.V10: []byte("arc-2")}, keys["arc-2"])
}

func TestDiscoverArchive_FromLayout(t *testing.T) {
	root := t.TempDir()
	layoutProfile(t, root, "chrome")
	layoutProfile(t, root, "nightly")
	require.NoError(t, os.Mkdir(filepath.Join(root, "brave"), 0o700))
	nightly := testVault("Nightly")
	nightly.Kind = "chromium-yandex"
	vaults := []masterkey.Vault{testVault("chrome"), nightly, testVault("chrome"), testVault("edge"), testVault("brave")}

	discovery, keys, err := discoverArchive(root, vaults)
	require.NoError(t, err)
	assert.Equal(t, []browser.UserDataDirID{"chrome", "nightly"}, userDataDirIDs(discovery), "a repeated vault restores once, one without data not at all")
	assert.Len(t, keys, 2)
	require.Len(t, discovery.DirFailures, 3, "a vault that is not restored is reported")
	assert.Equal(t, DirFailure{DirID: "chrome", Err: errRepeatedVault}, discovery.DirFailures[0])
	assert.Equal(t, browser.UserDataDirID("edge"), discovery.DirFailures[1].DirID, "no directory")
	assert.Equal(t, browser.UserDataDirID("brave"), discovery.DirFailures[2].DirID, "no profile in it")
	assert.Equal(t, browser.Browser{Name: "nightly", DisplayName: "Nightly", Base: browser.Chromium}, discovery.Dirs[1].Browser,
		"a browser this build does not know keeps its own name")
	assert.Equal(t, "chromium-yandex", discovery.Dirs[1].VaultKind, "and its vault's kind picks the format")
}

func TestDiscoverArchive_OneUserDataNeedsOneVault(t *testing.T) {
	root := t.TempDir()
	touch(t, root, "Default", "Preferences")
	touch(t, root, "Default", "History")
	_, _, err := discoverArchive(root, []masterkey.Vault{testVault("chrome"), testVault("edge")})
	require.Error(t, err)

	discovery, _, err := discoverArchive(root, []masterkey.Vault{testVault("edge")})
	require.NoError(t, err)
	require.Equal(t, []browser.UserDataDirID{"edge"}, userDataDirIDs(discovery))
	assert.Equal(t, root, discovery.Dirs[0].Path)
}

// TestUnzipArchive_RejectedArchiveLeavesNothingBehind: a restore must not leave part of an archive in the temp dir.
func TestUnzipArchive_RejectedArchiveLeavesNothingBehind(t *testing.T) {
	tempRoot := t.TempDir()
	for _, variable := range []string{"TMPDIR", "TMP", "TEMP"} {
		t.Setenv(variable, tempRoot)
	}
	archive := filepath.Join(t.TempDir(), "data.zip")
	file, err := os.Create(archive)
	require.NoError(t, err)
	zipWriter := zip.NewWriter(file)
	_, err = zipWriter.Create("../escape.txt")
	require.NoError(t, err)
	require.NoError(t, zipWriter.Close())
	require.NoError(t, file.Close())

	_, err = unzipArchive(context.Background(), archive)
	require.Error(t, err)
	entries, err := os.ReadDir(tempRoot)
	require.NoError(t, err)
	assert.Empty(t, entries)
}
