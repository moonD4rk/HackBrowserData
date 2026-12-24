//go:build darwin

package masterkey

import (
	"context"
	"encoding/hex"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestDeriveKey_Vector pins the v10 key derivation to Python's hashlib, because the other tests compare it with itself.
func TestDeriveKey_Vector(t *testing.T) {
	assert.Equal(t, "0657d81a61867ac09000bb263c64b540", hex.EncodeToString(deriveKey([]byte("mock-secret"))))
}

type fakeLoginKeychain struct {
	passwords map[string]string
}

func (k fakeLoginKeychain) GenericPassword(_ context.Context, account string) ([]byte, error) {
	password, ok := k.passwords[account]
	if !ok {
		return nil, fmt.Errorf("no password for account %q", account)
	}
	return []byte(password), nil
}

// TestFindKeychainKey_DerivesTheKey: the v10 key is the browser's Safe Storage password run through deriveKey, not raw.
func TestFindKeychainKey_DerivesTheKey(t *testing.T) {
	const account, password = "Chrome Safe Storage", "s3cr3t-safe-storage"
	keychain := fakeLoginKeychain{passwords: map[string]string{account: password}}
	key, err := FindKeychainKey(context.Background(), keychain, account)
	require.NoError(t, err)
	assert.Equal(t, deriveKey([]byte(password)), key)
	assert.NotEqual(t, []byte(password), key, "the Safe Storage password is derived, not returned raw")
}
