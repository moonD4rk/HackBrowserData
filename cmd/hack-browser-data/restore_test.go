package main

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/moond4rk/hackbrowserdata/internal/browser/browsertest"
	"github.com/moond4rk/hackbrowserdata/internal/masterkey"
)

// restoreFixture zips the Chromium fixture dirs and writes the key file that opens them; it also names withoutData.
func restoreFixture(t *testing.T, withoutData ...string) (keys, dataZip string) {
	t.Helper()
	userData := t.TempDir()
	browsertest.WriteChromiumUserDataDirs(t, userData)
	dataZip = filepath.Join(t.TempDir(), "data.zip")
	browsertest.ZipDir(t, userData, dataZip)

	keyFile := masterkey.NewKeyFile()
	for _, fixture := range browsertest.ChromiumUserDataDirs {
		keyFile.Vaults = append(keyFile.Vaults, masterkey.Vault{Browser: fixture.Name, Kind: "chromium", Keys: browsertest.ChromiumKeys})
	}
	for _, name := range withoutData {
		keyFile.Vaults = append(keyFile.Vaults, masterkey.Vault{Browser: name, Kind: "chromium", Keys: browsertest.ChromiumKeys})
	}
	var buffer bytes.Buffer
	require.NoError(t, keyFile.Write(&buffer))
	keys = filepath.Join(t.TempDir(), "keys.json")
	require.NoError(t, os.WriteFile(keys, buffer.Bytes(), 0o600))
	return keys, dataZip
}

// TestRestore_FromADataZip runs the command from its flags to the file it writes.
func TestRestore_FromADataZip(t *testing.T) {
	keys, dataZip := restoreFixture(t)
	out := t.TempDir()
	_, _, err := runRoot("restore", "--keys", keys, "--data-zip", dataZip, "-c", "cookie", "-d", out)
	require.NoError(t, err)
	cookies, err := os.ReadFile(filepath.Join(out, "cookie.json"))
	require.NoError(t, err)
	assert.Contains(t, string(cookies), `"value": "theme=dark"`)
}

func TestRestore_KeysFromStdin(t *testing.T) {
	keys, dataZip := restoreFixture(t)
	keyFile, err := os.Open(keys)
	require.NoError(t, err)
	defer keyFile.Close()
	out := t.TempDir()
	root := newRootCommand()
	root.SetIn(keyFile)
	root.SetErr(io.Discard)
	root.SetArgs([]string{"restore", "--keys", "-", "--data-zip", dataZip, "-b", "Edge, chrome", "-c", "cookie", "-d", out})

	require.NoError(t, root.Execute())
	assert.FileExists(t, filepath.Join(out, "cookie.json"))
}

// TestRestore_ReportsABrowserWithoutData: a script reads only the JSON, so a browser it could not restore is in there.
func TestRestore_ReportsABrowserWithoutData(t *testing.T) {
	keys, dataZip := restoreFixture(t, "vivaldi")
	document, err := runStdout("restore", "--json", "--keys", keys, "--data-zip", dataZip, "-c", "cookie", "-d", t.TempDir())
	require.NoError(t, err)
	var summary summaryJSON
	require.NoError(t, json.Unmarshal([]byte(document), &summary))
	assert.Equal(t, []failureJSON{{Browser: "vivaldi", Error: "no vivaldi directory in the copied data"}}, summary.BrowserFailures)
	assert.NotEmpty(t, summary.Results, "the other browsers are restored")
}

// TestRestore_FailsWhenItsOutputCannotBeWritten: the run's own error is in its Summary, which the command returns.
func TestRestore_FailsWhenItsOutputCannotBeWritten(t *testing.T) {
	keys, dataZip := restoreFixture(t)
	out := t.TempDir()
	require.NoError(t, os.Mkdir(filepath.Join(out, "cookie.json"), 0o700))
	_, _, err := runRoot("restore", "--keys", keys, "--data-zip", dataZip, "-c", "cookie", "-d", out)
	require.Error(t, err)
}
