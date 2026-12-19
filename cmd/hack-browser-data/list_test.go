package main

import (
	"bytes"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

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
	return filepath.Join(home, filepath.FromSlash(namedBrowser.Platform().UserDataDirPaths[0]))
}
