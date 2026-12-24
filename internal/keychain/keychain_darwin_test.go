package keychain

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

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
	prompts := 0
	loginKeychain := New(t.TempDir(), func(context.Context) (string, error) {
		prompts++
		return "secret", nil
	})

	_, err := loginKeychain.GenericPassword(context.Background(), "Chrome Safe Storage")
	require.ErrorContains(t, err, "open login keychain")
	_, secondErr := loginKeychain.InternetPasswords(context.Background())
	require.Equal(t, err, secondErr)

	assert.Equal(t, err, loginKeychain.Err())
	assert.Zero(t, prompts)
}

// TestQueries_AskForThePasswordOnce: every browser queries the one keychain, so a prompt per query would be one per
// browser, also after a wrong password. A locked keychain still yields metadata.
func TestQueries_AskForThePasswordOnce(t *testing.T) {
	const secret = "password#123"
	home := homeWithKeychain(t)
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
					require.ErrorIs(t, err, ErrLocked)
				} else {
					require.NoError(t, err)
				}
			}
			internet, err := loginKeychain.InternetPasswords(ctx)
			require.NoError(t, err)
			require.Len(t, internet, 2)
			assert.Equal(t, "admin", internet[0].Account)
			if testCase.locked {
				require.ErrorIs(t, loginKeychain.Err(), ErrLocked)
				assert.Empty(t, internet[0].Password)
			} else {
				require.NoError(t, loginKeychain.Err())
				assert.Equal(t, secret, string(generic))
				assert.Equal(t, secret, internet[0].Password)
			}
			assert.Equal(t, 1, prompts)
		})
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
