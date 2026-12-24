package main

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/moond4rk/hackbrowserdata/internal/browser"
	"github.com/moond4rk/hackbrowserdata/internal/browser/browsertest"
	"github.com/moond4rk/hackbrowserdata/internal/golden"
)

func TestListGolden(t *testing.T) {
	home := t.TempDir()
	setHome(t, home)
	var paths []string
	for _, fixture := range browsertest.ChromiumUserDataDirs {
		dir := userDataDirOf(t, home, fixture.Name)
		browsertest.WriteChromiumUserDataDir(t, dir, fixture.Name)
		paths = append(paths, dir, "<"+fixture.Name+">")
	}
	dir := userDataDirOf(t, home, "firefox")
	browsertest.WriteFirefoxUserDataDir(t, dir)
	paths = append(paths, dir, "<firefox>", `\`, "/")
	assertListGoldens(t, "list", strings.NewReplacer(paths...))
}

func TestListGoldenSafari(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("Safari is in the browser table on macOS only")
	}
	home := t.TempDir()
	setHome(t, home)
	library := filepath.Join(home, "Library")
	browsertest.WriteSafariLibrary(t, library)
	assertListGoldens(t, "list-safari", strings.NewReplacer(library, "<library>"))
}

// TestListDetail_SaysWhichRowsItCouldNotRead guards a fixed bug: list passed the records it could read for all of them.
func TestListDetail_SaysWhichRowsItCouldNotRead(t *testing.T) {
	home := t.TempDir()
	setHome(t, home)
	userDataDir := userDataDirOf(t, home, "chrome")
	browsertest.WriteChromiumUserDataDir(t, userDataDir, "chrome")
	database, err := sql.Open("sqlite", filepath.Join(userDataDir, "Default", "History"))
	require.NoError(t, err)
	_, err = database.Exec(`INSERT INTO urls (url, title, visit_count, last_visit_time) VALUES (NULL, 'broken', 1, 0)`)
	require.NoError(t, err)
	require.NoError(t, database.Close())

	_, screen, err := runRoot("list", "--detail", "-b", "chrome")
	require.NoError(t, err)
	assert.Contains(t, screen, "[WRN] chrome Default history: 1 not recovered: sql: Scan error")

	document, err := runStdout("list", "--detail", "--json", "-b", "chrome")
	require.NoError(t, err)
	var list listJSON
	require.NoError(t, json.Unmarshal([]byte(document), &list))
	for _, count := range list.Counts {
		if count.Profile == "Default" && count.Category == "history" {
			assert.Equal(t, "partial", count.Outcome)
			assert.Equal(t, 1, count.NotRecovered)
			return
		}
	}
	t.Error("the list has no count for the profile's history")
}

// assertListGoldens compares with the fixture's paths as placeholders, so one golden serves every OS.
func assertListGoldens(t *testing.T, prefix string, paths *strings.Replacer) {
	t.Helper()
	for _, variant := range []struct {
		name string
		args []string
	}{
		{name: prefix + ".golden"},
		{name: prefix + "-detail.golden", args: []string{"--detail"}},
		{name: prefix + "-json.golden", args: []string{"--json"}},
		{name: prefix + "-detail-json.golden", args: []string{"--detail", "--json"}},
	} {
		var out bytes.Buffer
		command := newListCommand()
		command.SetOut(&out)
		runCmd(t, command, variant.args...)
		golden.Assert(t, variant.name, paths.Replace(unescapeBackslashes(out.String())))
	}
}

func userDataDirOf(t *testing.T, home, browserName string) string {
	t.Helper()
	namedBrowser, ok := browser.Lookup(browserName)
	require.True(t, ok, browserName)
	return filepath.Join(home, filepath.FromSlash(namedBrowser.UserDataDirPaths()[0]))
}
