package keychain

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/moond4rk/keychainbreaker"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNew_NeitherOpensNorPrompts(t *testing.T) {
	loginKeychain := New(t.TempDir(), func(context.Context) (string, error) {
		t.Fatal("building a keychain handle must not ask for the password")
		return "", nil
	})
	assert.NoError(t, loginKeychain.Err(), "a keychain that was never used has no error")
}

// TestOpenFailure_IsReportedOnceWithoutPrompting fails an unreadable keychain once, before any prompt, for every query.
func TestOpenFailure_IsReportedOnceWithoutPrompting(t *testing.T) {
	installSecurityCommand(t, "exit 1") // GenericPassword falls through to the command; keep the real one out of the test
	prompts := 0
	loginKeychain := New(t.TempDir(), func(context.Context) (string, error) {
		prompts++
		return "secret", nil
	})

	_, err := loginKeychain.GenericPassword(context.Background(), "Chrome Safe Storage")
	require.ErrorContains(t, err, "open login keychain")
	_, secondErr := loginKeychain.InternetPasswords(context.Background())
	require.ErrorContains(t, secondErr, "open login keychain")

	require.ErrorContains(t, loginKeychain.Err(), "open login keychain")
	assert.Zero(t, prompts)
}

// TestQueries_AskForThePasswordOnce: every browser queries the one keychain, so a prompt per query would be one per
// browser, also after a wrong password. A locked keychain still yields metadata, and its reason stays in Err().
func TestQueries_AskForThePasswordOnce(t *testing.T) {
	const secret = "password#123"
	home := homeWithKeychain(t)
	installSecurityCommand(t, "exit 1") // the locked cases fall through to the command; keep the real one out
	for _, testCase := range []struct {
		name, password string
		locked         bool
	}{
		{name: "right", password: "keychainbreaker-test"},
		{name: "wrong", password: "nosuch", locked: true},
		{name: "none", locked: true},
	} {
		testCase := testCase
		t.Run(testCase.name, func(t *testing.T) {
			ctx := context.Background()
			prompts := 0
			loginKeychain := New(home, func(context.Context) (string, error) {
				prompts++
				return testCase.password, nil
			})
			var generic []byte
			for i := 0; i < 2; i++ {
				var err error
				generic, err = loginKeychain.GenericPassword(ctx, "admin")
				if testCase.locked {
					require.Error(t, err)
					require.NotErrorIs(t, err, errLocked, "the locked reason belongs in Err(), not here")
				} else {
					require.NoError(t, err)
				}
			}
			internet, err := loginKeychain.InternetPasswords(ctx)
			require.NoError(t, err)
			require.Len(t, internet, 2)
			assert.Equal(t, "admin", internet[0].Account)
			if testCase.locked {
				require.ErrorIs(t, loginKeychain.Err(), errLocked)
				assert.Empty(t, internet[0].Password)
				assert.Empty(t, generic)
			} else {
				require.NoError(t, loginKeychain.Err())
				assert.Equal(t, secret, string(generic))
				assert.Equal(t, secret, internet[0].Password)
			}
			assert.Equal(t, 1, prompts)
		})
	}
}

// TestGenericPassword_ReportsEveryPlace: when no source has the password, each place's reason is reported, so an
// unreadable file and a failing security command both appear.
func TestGenericPassword_ReportsEveryPlace(t *testing.T) {
	installSecurityCommand(t, "echo denied >&2\nexit 1")
	loginKeychain := New(t.TempDir(), func(context.Context) (string, error) { return "secret", nil })

	_, err := loginKeychain.GenericPassword(context.Background(), "Chrome Safe Storage")
	require.ErrorContains(t, err, "open login keychain", "the file's reason")
	require.ErrorContains(t, err, "denied", "the security command's reason")
}

func TestFindAccountPassword_Found(t *testing.T) {
	records := []keychainbreaker.GenericPassword{
		{Account: "Chrome", Password: []byte("mock-secret")},
		{Account: "Brave", Password: []byte("brave-secret")},
	}
	password, err := findAccountPassword(records, "Chrome")
	require.NoError(t, err)
	assert.Equal(t, []byte("mock-secret"), password)
}

func TestFindAccountPassword_NotFound(t *testing.T) {
	records := []keychainbreaker.GenericPassword{{Account: "Chrome", Password: []byte("mock-secret")}}
	_, err := findAccountPassword(records, "Firefox")
	require.ErrorIs(t, err, errNotFound)
}

// TestFindAccountPassword_UndecryptableRecordCountsAsNotFound: a nil Password means the record did not decrypt, so it
// must count as not found instead of handing an empty password on as the answer.
func TestFindAccountPassword_UndecryptableRecordCountsAsNotFound(t *testing.T) {
	records := []keychainbreaker.GenericPassword{{Account: "Chrome", Password: nil}}
	_, err := findAccountPassword(records, "Chrome")
	require.ErrorIs(t, err, errNotFound)
}

// TestFindAccountPassword_SkipsUndecryptableRecord: an undecryptable record does not shadow a later decryptable one.
func TestFindAccountPassword_SkipsUndecryptableRecord(t *testing.T) {
	records := []keychainbreaker.GenericPassword{
		{Account: "Chrome", Password: nil},
		{Account: "Chrome", Password: []byte("mock-secret")},
	}
	password, err := findAccountPassword(records, "Chrome")
	require.NoError(t, err)
	assert.Equal(t, []byte("mock-secret"), password)
}

// TestFindAccountPassword_EmptyPasswordIsFound: an empty password that decrypted is non-nil, so it is still found.
func TestFindAccountPassword_EmptyPasswordIsFound(t *testing.T) {
	records := []keychainbreaker.GenericPassword{{Account: "Chrome", Password: []byte{}}}
	password, err := findAccountPassword(records, "Chrome")
	require.NoError(t, err)
	assert.NotNil(t, password)
	assert.Empty(t, password)
}

// TestGenericPassword_PromptsLastAndOnce: the security command may show a prompt, so it runs only when neither the dump
// nor the file has the password, and once per account, however many browsers share it.
func TestGenericPassword_PromptsLastAndOnce(t *testing.T) {
	home := homeWithKeychain(t)
	runs := installSecurityCommand(t, "echo from-command")
	ctx := context.Background()

	// The account is in the unlocked file, so the security command never runs.
	unlocked := New(home, func(context.Context) (string, error) { return "keychainbreaker-test", nil })
	password, err := unlocked.GenericPassword(ctx, "admin")
	require.NoError(t, err)
	assert.Equal(t, "password#123", string(password))
	assert.Zero(t, runs())

	// A locked file falls through to the command, which answers once per account however often it is queried.
	locked := New(home, func(context.Context) (string, error) { return "", nil })
	for i := 0; i < 2; i++ {
		password, err = locked.GenericPassword(ctx, "admin")
		require.NoError(t, err)
		assert.Equal(t, []byte("from-command"), password)
	}
	assert.Equal(t, 1, runs())
	_, err = locked.GenericPassword(ctx, "other")
	require.NoError(t, err)
	assert.Equal(t, 2, runs(), "another account has its own item")
}

// TestRunSecurityCommand_HintsOnlyAtASilentExit keeps the access-denied hint off a command that never ran.
func TestRunSecurityCommand_HintsOnlyAtASilentExit(t *testing.T) {
	t.Run("denied prompt", func(t *testing.T) {
		installSecurityCommand(t, "exit 128")
		_, err := runSecurityCommand(context.Background(), "Chrome")
		require.ErrorContains(t, err, "likely keychain access denied")
	})

	t.Run("no security command", func(t *testing.T) {
		t.Setenv("PATH", t.TempDir())
		_, err := runSecurityCommand(context.Background(), "Chrome")
		require.ErrorIs(t, err, exec.ErrNotFound)
		assert.NotContains(t, err.Error(), "denied")
	})
}

// installSecurityCommand puts script first in PATH as the security command; each of its runs adds a line to the log.
func installSecurityCommand(t *testing.T, script string) (runs func() int) {
	t.Helper()
	directory := t.TempDir()
	logPath := filepath.Join(directory, "log")
	content := "#!/bin/sh\necho run >> '" + logPath + "'\n" + script + "\n"
	require.NoError(t, os.WriteFile(filepath.Join(directory, "security"), []byte(content), 0o700))
	t.Setenv("PATH", directory)
	return func() int {
		data, err := os.ReadFile(logPath)
		if err != nil {
			return 0
		}
		return bytes.Count(data, []byte("\n"))
	}
}

// homeWithKeychain copies the test keychain of the keychainbreaker module, since nothing here can make one.
func homeWithKeychain(t *testing.T) string {
	t.Helper()
	output, err := exec.Command("go", "list", "-m", "-f", "{{.Dir}}", "github.com/moond4rk/keychainbreaker").Output()
	require.NoError(t, err)
	data, err := os.ReadFile(filepath.Join(strings.TrimSpace(string(output)), "testdata", "test.keychain-db"))
	require.NoError(t, err)
	home := t.TempDir()
	path := filepath.Join(home, "Library", "Keychains", "login.keychain-db")
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o700))
	require.NoError(t, os.WriteFile(path, data, 0o600))
	return home
}
