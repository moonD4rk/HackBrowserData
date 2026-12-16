//go:build darwin

package masterkey

import (
	"context"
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

func TestFindStorageKey_Found(t *testing.T) {
	records := []keychainbreaker.GenericPassword{
		{Account: "Chrome", Password: []byte("mock-secret")},
		{Account: "Brave", Password: []byte("brave-secret")},
	}

	key, err := findStorageKey(records, "Chrome")
	require.NoError(t, err)
	assert.Equal(t, darwinParams.deriveKey([]byte("mock-secret")), key)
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

func TestKeychainRetriever(t *testing.T) {
	ctx := context.Background()
	locatorFor := func(loginKeychain LoginKeychain) Locator {
		return Locator{SecretLabel: "Chrome", Keychain: loginKeychain}
	}

	t.Run("no keychain steps aside", func(t *testing.T) {
		_, err := keychainRetriever{}.Retrieve(ctx, Locator{SecretLabel: "Chrome"})
		require.ErrorIs(t, err, errNotApplicable)
	})

	t.Run("locked keychain steps aside", func(t *testing.T) {
		loginKeychain := &fakeKeychain{err: fmt.Errorf("%w: wrong password", keychain.ErrLocked)}
		_, err := keychainRetriever{}.Retrieve(ctx, locatorFor(loginKeychain))
		require.ErrorIs(t, err, errNotApplicable)
	})

	t.Run("secret derives the v10 key", func(t *testing.T) {
		loginKeychain := &fakeKeychain{secrets: map[string][]byte{"Chrome": []byte("mock-secret")}}
		key, err := keychainRetriever{}.Retrieve(ctx, locatorFor(loginKeychain))
		require.NoError(t, err)
		assert.Equal(t, darwinParams.deriveKey([]byte("mock-secret")), key)
		assert.Equal(t, []string{"Chrome"}, loginKeychain.asked)
	})

	t.Run("missing label is an error", func(t *testing.T) {
		_, err := keychainRetriever{}.Retrieve(ctx, locatorFor(&fakeKeychain{secrets: map[string][]byte{}}))
		require.Error(t, err)
		assert.NotErrorIs(t, err, errNotApplicable)
	})
}

// TestSecurityRetriever_HintsOnlyAtASilentExit keeps the access-denied hint off a command that never ran.
func TestSecurityRetriever_HintsOnlyAtASilentExit(t *testing.T) {
	retrieve := func() error {
		_, err := (&securityRetriever{cache: make(map[string]securityResult)}).Retrieve(context.Background(), Locator{SecretLabel: "Chrome"})
		return err
	}

	t.Run("denied prompt", func(t *testing.T) {
		directory := t.TempDir()
		require.NoError(t, os.WriteFile(filepath.Join(directory, "security"), []byte("#!/bin/sh\nexit 128\n"), 0o700))
		t.Setenv("PATH", directory)
		require.ErrorContains(t, retrieve(), "likely keychain access denied")
	})

	t.Run("no security command", func(t *testing.T) {
		t.Setenv("PATH", t.TempDir())
		err := retrieve()
		require.ErrorIs(t, err, exec.ErrNotFound)
		assert.NotContains(t, err.Error(), "denied")
	})
}

func TestPlatformRetrievers_Darwin(t *testing.T) {
	require.Len(t, platformRetrievers, 3)
	assert.IsType(t, &gcoredumpRetriever{}, platformRetrievers[0])
	assert.IsType(t, keychainRetriever{}, platformRetrievers[1])
	assert.IsType(t, &securityRetriever{}, platformRetrievers[2])
	for _, retriever := range platformRetrievers {
		assert.Equal(t, V10, retriever.Version())
	}
}
