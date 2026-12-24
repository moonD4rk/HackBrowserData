//go:build darwin

package masterkey

import (
	"bytes"
	"context"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/moond4rk/keychainbreaker"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/moond4rk/hackbrowserdata/internal/keychain"
)

// TestDeriveKey_Vector pins the v10 key derivation to Python's hashlib, because the other tests compare it with itself.
func TestDeriveKey_Vector(t *testing.T) {
	assert.Equal(t, "0657d81a61867ac09000bb263c64b540", hex.EncodeToString(deriveKey([]byte("mock-secret"))))
}

func TestFindStorageKey_Found(t *testing.T) {
	records := []keychainbreaker.GenericPassword{
		{Account: "Chrome", Password: []byte("mock-secret")},
		{Account: "Brave", Password: []byte("brave-secret")},
	}

	key, err := findStorageKey(records, "Chrome")
	require.NoError(t, err)
	assert.Equal(t, deriveKey([]byte("mock-secret")), key)
}

func TestFindStorageKey_NotFound(t *testing.T) {
	records := []keychainbreaker.GenericPassword{
		{Account: "Chrome", Password: []byte("mock-secret")},
	}

	key, err := findStorageKey(records, "Firefox")
	require.Error(t, err)
	assert.Nil(t, key)
	assert.ErrorIs(t, err, errStorageNotFound)
}

type fakeKeychain struct {
	secrets map[string][]byte
	err     error
	asked   []string
}

func (k *fakeKeychain) GenericPassword(_ context.Context, account string) ([]byte, error) {
	k.asked = append(k.asked, account)
	if k.err != nil {
		return nil, k.err
	}
	secret, ok := k.secrets[account]
	if !ok {
		return nil, fmt.Errorf("%q: not found", account)
	}
	return secret, nil
}

func TestLookupKeychain(t *testing.T) {
	ctx := context.Background()

	t.Run("no keychain steps aside", func(t *testing.T) {
		_, err := NewRetriever(nil).lookupKeychain(ctx, "Chrome")
		require.ErrorIs(t, err, errNotApplicable)
	})

	t.Run("locked keychain steps aside", func(t *testing.T) {
		loginKeychain := &fakeKeychain{err: fmt.Errorf("%w: wrong password", keychain.ErrLocked)}
		_, err := NewRetriever(loginKeychain).lookupKeychain(ctx, "Chrome")
		require.ErrorIs(t, err, errNotApplicable)
	})

	t.Run("missing account is an error", func(t *testing.T) {
		_, err := NewRetriever(&fakeKeychain{secrets: map[string][]byte{}}).lookupKeychain(ctx, "Chrome")
		require.Error(t, err)
		assert.NotErrorIs(t, err, errNotApplicable)
	})
}

// installSecurityCommand puts script first in PATH as the security command; each of its runs adds a line to the log.
func installSecurityCommand(t *testing.T, script string) (runs func() int) {
	t.Helper()
	directory := t.TempDir()
	log := filepath.Join(directory, "log")
	content := "#!/bin/sh\necho run >> '" + log + "'\n" + script + "\n"
	require.NoError(t, os.WriteFile(filepath.Join(directory, "security"), []byte(content), 0o700))
	t.Setenv("PATH", directory)
	return func() int {
		data, err := os.ReadFile(log)
		if err != nil {
			return 0
		}
		return bytes.Count(data, []byte("\n"))
	}
}

// TestRetriever_PromptsLastAndOnce: the security command may show a prompt, so it runs only when the login keychain has
// no answer, and once per account, however many user data dirs share it.
func TestRetriever_PromptsLastAndOnce(t *testing.T) {
	runs := installSecurityCommand(t, "echo from-command")
	ctx := context.Background()

	opened := NewRetriever(&fakeKeychain{secrets: map[string][]byte{"Chrome": []byte("from-keychain")}})
	retrieval := opened.Retrieve(ctx, "Chrome")
	require.NoError(t, retrieval.Err)
	assert.Equal(t, Set{V10: deriveKey([]byte("from-keychain"))}, retrieval.Keys)
	assert.Zero(t, runs())

	locked := NewRetriever(&fakeKeychain{err: keychain.ErrLocked})
	for i := 0; i < 2; i++ {
		retrieval = locked.Retrieve(ctx, "Chrome")
		require.NoError(t, retrieval.Err)
		assert.Equal(t, Set{V10: deriveKey([]byte("from-command"))}, retrieval.Keys)
	}
	assert.Equal(t, 1, runs())
	require.NoError(t, locked.Retrieve(ctx, "Brave").Err)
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
