package main

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/moond4rk/hackbrowserdata/internal/app"
	"github.com/moond4rk/hackbrowserdata/internal/browser"
	"github.com/moond4rk/hackbrowserdata/internal/browser/browsertest"
	"github.com/moond4rk/hackbrowserdata/internal/category"
	"github.com/moond4rk/hackbrowserdata/internal/golden"
)

// hideBrowserNames puts placeholders where this OS's browsers are listed, so one golden serves every OS.
func hideBrowserNames(screen string) string {
	return strings.NewReplacer(
		browserNames(browser.Supported()), "<browsers>", browserNames(app.CrossHostBrowsers()), "<chromium browsers>",
	).Replace(screen)
}

func TestHelpGolden(t *testing.T) {
	var screens strings.Builder
	for _, args := range [][]string{
		{"-h"}, {"dump", "-h"}, {"dumpkeys", "-h"}, {"archive", "-h"}, {"restore", "-h"}, {"list", "-h"}, {"version", "-h"},
	} {
		_, screen, err := runRoot(args...)
		require.NoError(t, err, args)
		screens.WriteString(commandLine(args) + screen)
	}
	golden.Assert(t, "help.golden", screens.String())
}

// TestUsageErrorsGolden puts a marker where a run printed its usage: help.golden pins the wording, this pins when it shows.
func TestUsageErrorsGolden(t *testing.T) {
	setHome(t, t.TempDir())
	var screens []string
	for _, args := range [][]string{
		{"-b", "nosuch"},
		{"dump", "-b", "nosuch"},
		{"dump", "-b", "chrome,nosuch"},
		{"dump", "-b", ","},
		{"dump", "-p", "nosuch"},
		{"dump", "-b", "chrome,firefox", "-p", "nosuch"},
		{"dump", "-c", "nosuch"},
		{"dump", "-f", "xml"},
		{"dump", "--max-storage-value", "-1"},
		{"dump", "--max-storage-value", "many"},
		{"dump", "--keychain-pw", "secret", "--keychain-pw-stdin"},
		{"dumpkeys", "-b", "nosuch"},
		{"dumpkeys", "-b", "chrome,firefox"},
		{"dumpkeys", "-p", "nosuch"},
		{"archive", "-b", "firefox"},
		{"archive", "-c", "nosuch"},
		{"archive", "-p", "nosuch"},
		{"restore"},
		{"restore", "--keys", "keys.json"},
		{"restore", "--keys", "keys.json", "--data-dir", "data", "--data-zip", "data.zip"},
		{"restore", "--keys", "keys.json", "--data-dir", "data", "-b", ","},
		{"restore", "--keys", "keys.json", "--data-dir", "nosuch"},
		{"list", "--nosuch"},
		{"list", "-b", "nosuch"},
		{"list", "-p", "nosuch"},
		{"nosuch"},
	} {
		root, screen, err := runRoot(args...)
		require.Error(t, err, args)
		for _, command := range sortedCommands(root) {
			usage := hideBrowserNames(command.UsageString())
			screen = strings.Replace(screen, usage, "<usage: "+command.CommandPath()+">\n", 1)
		}
		screens = append(screens, commandLine(args)+strings.TrimRight(screen, "\n")+"\n")
	}
	golden.Assert(t, "errors.golden", strings.Join(screens, "\n"))
}

func TestVersion_NamesTheBuild(t *testing.T) {
	_, screen, err := runRoot("version")
	require.NoError(t, err)
	assert.Contains(t, screen, "\n  go:     "+runtime.Version()+" "+runtime.GOOS+"/"+runtime.GOARCH+"\n")
	assert.Equal(t, runtime.GOOS == "windows", strings.Contains(screen, "\n  abe:    "), "only a Windows build has a payload to report")
}

func TestNothingFound(t *testing.T) {
	setHome(t, t.TempDir())

	t.Run("dump creates no output dir", func(t *testing.T) {
		outputDir := filepath.Join(t.TempDir(), "results")
		_, screen, err := runRoot("dump", "-d", outputDir)
		require.NoError(t, err)
		assert.NoDirExists(t, outputDir)
		assert.Equal(t, "[WRN] no browsers found\n", screen)
	})

	t.Run("archive creates no archive", func(t *testing.T) {
		archivePath := filepath.Join(t.TempDir(), "browser-data.zip")
		_, screen, err := runRoot("archive", "-o", archivePath)
		require.NoError(t, err)
		assert.NoFileExists(t, archivePath)
		assert.Equal(t, "[WRN] no Chromium-based browsers found\n", screen)
	})

	t.Run("list says so", func(t *testing.T) {
		_, screen, err := runRoot("list")
		require.NoError(t, err)
		assert.Equal(t, "No browsers found.\n", screen)
	})

	t.Run("dumpkeys creates no key file", func(t *testing.T) {
		keyPath := filepath.Join(t.TempDir(), "keys.json")
		_, screen, err := runRoot("dumpkeys", "-o", keyPath)
		require.NoError(t, err)
		assert.NoFileExists(t, keyPath)
		assert.Equal(t, "[WRN] no Chromium-based browsers found\n", screen)
	})
}

// TestProfilePath guards -p on the commands that lacked it: an install the table does not know could not be archived.
func TestProfilePath(t *testing.T) {
	setHome(t, t.TempDir())
	custom := filepath.Join(t.TempDir(), "User Data")
	browsertest.WriteChromiumUserDataDir(t, custom, "chrome")

	_, screen, err := runRoot("list", "-b", "chrome", "-p", custom)
	require.NoError(t, err)
	assert.Contains(t, screen, filepath.Join(custom, "Default"))

	archivePath := filepath.Join(t.TempDir(), "browser-data.zip")
	_, _, err = runRoot("archive", "-b", "chrome", "-p", custom, "-o", archivePath)
	require.NoError(t, err)
	assert.FileExists(t, archivePath)

	_, screen, err = runRoot("list", "-b", "chrome", "-p", t.TempDir())
	require.NoError(t, err)
	assert.Contains(t, screen, "No Chrome profile data found in ")
}

// TestJSONSummary pins the summary a script reads: stdout holds the JSON document and nothing else.
func TestJSONSummary(t *testing.T) {
	home := t.TempDir()
	setHome(t, home)

	summary, err := runStdout("dump", "--json", "-d", filepath.Join(t.TempDir(), "results"))
	require.NoError(t, err)
	assert.JSONEq(t, `{"results": [], "browser_failures": [], "key_failures": [], "files": []}`, summary, "nothing found is still a document")

	browsertest.WriteFirefoxUserDataDir(t, userDataDirOf(t, home, "firefox"))
	outputDir := filepath.Join(t.TempDir(), "results")
	summary, err = runStdout("dump", "--json", "-d", outputDir)
	require.NoError(t, err)
	golden.Assert(t, "dump-summary.golden", strings.ReplaceAll(unescapeBackslashes(summary), outputDir, "<results>"))
}

// unescapeBackslashes undoes the JSON escaping of a Windows path, so a path placeholder still matches it.
func unescapeBackslashes(document string) string {
	return strings.ReplaceAll(document, `\\`, `\`)
}

// TestFirefoxPrimaryPasswordIsAskedFor: each login counts once and gives its reason; only the command names the flag.
func TestFirefoxPrimaryPasswordIsAskedFor(t *testing.T) {
	home := t.TempDir()
	setHome(t, home)
	browsertest.WriteFirefoxPrimaryPasswordProfile(t, filepath.Join(userDataDirOf(t, home, "firefox"), "a.default"),
		bytes.Repeat([]byte("16-byte-salt-abc"), 3), []byte("hunter2"), [][]byte{[]byte("firefox-pw-master-key-24")})
	dump := []string{"dump", "-b", "firefox", "-c", "password", "-d", filepath.Join(t.TempDir(), "results")}

	_, screen, err := runRoot(dump...)
	require.NoError(t, err)
	assert.Regexp(t, `partial +3 +3 not recovered: the profile has a primary password, which was not given\n`, screen)
	assert.Contains(t, screen, "--firefox-pw")

	_, screen, err = runRoot(append(dump, "--firefox-pw", "hunter2")...)
	require.NoError(t, err)
	assert.Regexp(t, `firefox +a\.default +password +ok +3 `, screen)
	assert.NotContains(t, screen, "--firefox-pw")
}

// TestUnreadableProfileIsReported guards a fixed bug: a profile dir that could not be read vanished from every command.
func TestUnreadableProfileIsReported(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("directory permissions do not deny reads here")
	}
	home := t.TempDir()
	setHome(t, home)
	userDataDir := userDataDirOf(t, home, "chrome")
	browsertest.WriteChromiumUserDataDir(t, userDataDir, "chrome")
	unreadable := filepath.Join(userDataDir, "Default")
	require.NoError(t, os.Chmod(unreadable, 0o000))
	defer func() { require.NoError(t, os.Chmod(unreadable, 0o700)) }()

	table, err := runStdout("list", "--detail")
	require.NoError(t, err)
	rows := strings.Split(table, "\n")
	require.Greater(t, len(rows), 2)
	assert.Equal(t, append([]string{"Chrome", "Default"}, repeat("error", len(category.All()))...), strings.Fields(rows[1]))

	_, screen, err := runRoot("archive", "-o", filepath.Join(t.TempDir(), "browser-data.zip"))
	require.NoError(t, err, "the readable profile is still archived")
	assert.Contains(t, screen, "permission denied")
}

func repeat(value string, count int) []string {
	values := make([]string, count)
	for i := range values {
		values[i] = value
	}
	return values
}

// runRoot returns the root it ran, for its commands' usage texts, and everything the run printed.
func runRoot(args ...string) (*cobra.Command, string, error) {
	var screen bytes.Buffer
	root := newRootCommand()
	root.SetOut(&screen)
	root.SetErr(&screen)
	root.SetArgs(args)
	err := root.Execute()
	return root, hideBrowserNames(screen.String()), err
}

// runStdout returns only what a run wrote to stdout, which is all a script reading --json sees.
func runStdout(args ...string) (string, error) {
	var stdout bytes.Buffer
	root := newRootCommand()
	root.SetOut(&stdout)
	root.SetErr(io.Discard)
	root.SetArgs(args)
	err := root.Execute()
	return stdout.String(), err
}

func commandLine(args []string) string {
	return "$ hack-browser-data " + strings.Join(args, " ") + "\n"
}
