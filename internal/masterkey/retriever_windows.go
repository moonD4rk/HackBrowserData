//go:build windows

package masterkey

import (
	"encoding/base64"
	"fmt"
	"os"

	"github.com/tidwall/gjson"

	"github.com/moond4rk/hackbrowserdata/internal/winapi"
)

// Retriever finds the master keys of one run's browsers. It holds nothing, as each browser's Local State has its keys.
type Retriever struct{}

// NewRetriever needs no login keychain, which only macOS has.
func NewRetriever(LoginKeychain) *Retriever { return &Retriever{} }

// Retrieve finds both keys, because a profile upgraded past Chrome 127 holds v10 and v20 values side by side.
func (*Retriever) Retrieve(localStatePath, executable string, executableFallbacks []string, elevator *ABEElevator) Retrieval {
	return retrieveAll([]lookup{
		{V10, "Local State", func() ([]byte, error) { return decryptLocalStateKey(localStatePath) }},
		{V20, "browser's elevation service", func() ([]byte, error) {
			return askElevator(localStatePath, executable, executableFallbacks, elevator)
		}},
	})
}

func decryptLocalStateKey(localStatePath string) ([]byte, error) {
	data, err := os.ReadFile(localStatePath)
	if err != nil {
		return nil, fmt.Errorf("read Local State: %w", err)
	}

	encryptedKey := gjson.GetBytes(data, "os_crypt.encrypted_key")
	if !encryptedKey.Exists() {
		return nil, fmt.Errorf("os_crypt.encrypted_key not found in Local State")
	}

	keyBytes, err := base64.StdEncoding.DecodeString(encryptedKey.String())
	if err != nil {
		return nil, fmt.Errorf("base64 decode encrypted_key: %w", err)
	}

	const dpapiPrefix = "DPAPI"
	if len(keyBytes) <= len(dpapiPrefix) {
		return nil, fmt.Errorf("encrypted_key too short: %d bytes", len(keyBytes))
	}
	if string(keyBytes[:len(dpapiPrefix)]) != dpapiPrefix {
		return nil, fmt.Errorf("encrypted_key unexpected prefix: got %q, want %q", keyBytes[:len(dpapiPrefix)], dpapiPrefix)
	}

	masterKey, err := winapi.DecryptDPAPI(keyBytes[len(dpapiPrefix):])
	if err != nil {
		return nil, fmt.Errorf("DPAPI decrypt: %w", err)
	}
	return masterKey, nil
}

// DecryptDPAPI decrypts a legacy Chromium value that has no version prefix, with the live user's DPAPI context.
func DecryptDPAPI(blob []byte) ([]byte, error) {
	return winapi.DecryptDPAPI(blob)
}
