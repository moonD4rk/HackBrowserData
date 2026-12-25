//go:build windows

package masterkey

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"os"

	"github.com/tidwall/gjson"

	"github.com/moond4rk/hackbrowserdata/internal/abe"
)

var appbPrefix = []byte{'A', 'P', 'P', 'B'}

var errNoABEKey = errors.New("abe: Local State has no app_bound_encrypted_key")

// FindAppBoundKey finds the v20 key: it asks the browser's own elevation service to unwrap the app-bound key.
func FindAppBoundKey(ctx context.Context, localStatePath string, installation *abe.Installation) ([]byte, error) {
	// Non-ABE forks (Opera/Vivaldi/Yandex) have no ABE; pre-v20 Chrome takes the errNoABEKey path below.
	if installation == nil {
		return nil, errNotApplicable
	}

	encKey, err := loadEncryptedKey(localStatePath)
	if errors.Is(err, errNoABEKey) {
		return nil, errNotApplicable
	}
	if err != nil {
		return nil, err
	}

	return abe.DecryptKey(ctx, encKey, installation)
}

func loadEncryptedKey(localStatePath string) ([]byte, error) {
	data, err := os.ReadFile(localStatePath)
	if err != nil {
		return nil, fmt.Errorf("abe: read Local State: %w", err)
	}

	raw := gjson.GetBytes(data, "os_crypt.app_bound_encrypted_key")
	if !raw.Exists() {
		return nil, errNoABEKey
	}

	decoded, err := base64.StdEncoding.DecodeString(raw.String())
	if err != nil {
		return nil, fmt.Errorf("abe: base64 decode: %w", err)
	}
	if len(decoded) <= len(appbPrefix) {
		return nil, fmt.Errorf("abe: encrypted key too short: %d bytes", len(decoded))
	}
	for i, b := range appbPrefix {
		if decoded[i] != b {
			return nil, fmt.Errorf("abe: unexpected prefix: got %q, want %q",
				decoded[:len(appbPrefix)], appbPrefix)
		}
	}
	return decoded[len(appbPrefix):], nil
}
