package app

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/moond4rk/hackbrowserdata/internal/browser"
	"github.com/moond4rk/hackbrowserdata/internal/masterkey"
)

func dirOf(t *testing.T, userDataDirID browser.UserDataDirID, browserName string) browser.UserDataDir {
	t.Helper()
	dir := browser.UserDataDir{ID: userDataDirID, Browser: lookup(t, browserName), Path: t.TempDir()}
	dir.Profiles = []browser.Profile{{Name: "Default", RelativePath: "Default"}}
	return dir
}

func TestBuildKeyFile(t *testing.T) {
	chrome := chromeDir(t, "Default", "Profile 1")
	touch(t, chrome.Path, "Local State")
	arc2, opera, vivaldi, brave := dirOf(t, "arc-2", "arc"), dirOf(t, "opera", "opera"), dirOf(t, "vivaldi", "vivaldi"), dirOf(t, "brave", "brave")

	keys := keySourceFunc(func(_ context.Context, dir browser.UserDataDir) masterkey.Retrieval {
		switch dir.ID {
		case "vivaldi":
			return masterkey.Retrieval{Err: errors.New("v10 failed")}
		case "brave":
			return masterkey.Retrieval{Keys: masterkey.Set{masterkey.V10: []byte("brave")}, Err: errors.New("v20 failed")}
		}
		return masterkey.Retrieval{Keys: masterkey.Set{masterkey.V10: []byte(dir.ID)}}
	})

	keyFile, keyFailures, err := buildKeyFile(context.Background(), []browser.UserDataDir{chrome, arc2, opera, vivaldi, brave}, keys)
	require.NoError(t, err)
	assert.Equal(t, []DirFailure{
		{DirID: "vivaldi", Err: errors.New("v10 failed")}, {DirID: "brave", Err: errors.New("v20 failed")},
	}, keyFailures, "a key that is missing from the file is always reported")

	assert.Equal(t, []masterkey.Vault{
		{
			Browser: "chrome", Kind: "chromium", UserDataDir: chrome.Path, Profiles: []string{"Default", "Profile 1"},
			Keys: masterkey.Set{masterkey.V10: []byte("chrome")},
		},
		{
			Browser: "arc", ID: "arc-2", Kind: "chromium", UserDataDir: arc2.Path, Profiles: []string{"Default"},
			Keys: masterkey.Set{masterkey.V10: []byte("arc-2")},
		},
		{
			Browser: "opera", Kind: "chromium-opera", UserDataDir: opera.Path, Profiles: []string{"Default"},
			Keys: masterkey.Set{masterkey.V10: []byte("opera")},
		},
		{
			Browser: "brave", Kind: "chromium", UserDataDir: brave.Path, Profiles: []string{"Default"},
			Keys: masterkey.Set{masterkey.V10: []byte("brave")},
		},
	}, keyFile.Vaults, "a failed dir is left out, a partly failed one keeps what it has")
}

func TestBuildKeyFile_StoppedRunReturnsNoKeyFile(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	chrome, brave := chromeDir(t, "Default"), dirOf(t, "brave", "brave")
	touch(t, chrome.Path, "Local State")
	keys := keySourceFunc(func(_ context.Context, dir browser.UserDataDir) masterkey.Retrieval {
		require.Equal(t, browser.UserDataDirID("chrome"), dir.ID, "keys were retrieved after the stop")
		cancel()
		return masterkey.Retrieval{Keys: masterkey.Set{masterkey.V10: []byte("chrome")}}
	})

	keyFile, _, err := buildKeyFile(ctx, []browser.UserDataDir{chrome, brave}, keys)
	require.ErrorIs(t, err, context.Canceled)
	assert.Empty(t, keyFile.Vaults)
}

func TestWriteKeyFile_ReplacesTheFileWhole(t *testing.T) {
	path := filepath.Join(t.TempDir(), "keys.json")
	require.NoError(t, os.WriteFile(path, []byte("stale"), 0o600))
	keyFile := masterkey.NewKeyFile()
	keyFile.Vaults = append(keyFile.Vaults, masterkey.Vault{
		Browser: "chrome", Kind: "chromium", Profiles: []string{"Default"}, Keys: masterkey.Set{masterkey.V10: []byte("key")},
	})

	require.NoError(t, writeKeyFile(path, keyFile))
	file, err := os.Open(path)
	require.NoError(t, err)
	defer file.Close()
	written, err := masterkey.ReadKeyFile(file)
	require.NoError(t, err)
	assert.Equal(t, keyFile.Vaults, written.Vaults)
}
