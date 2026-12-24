//go:build darwin

package masterkey

import "context"

// pbkdf2Iterations follows Chromium's os_crypt_mac.mm:
// https://source.chromium.org/chromium/chromium/src/+/master:components/os_crypt/os_crypt_mac.mm;l=157
const pbkdf2Iterations = 1003

// FindKeychainKey finds the v10 key, the only one on macOS, from the browser's Safe Storage password in the login keychain.
func FindKeychainKey(ctx context.Context, loginKeychain LoginKeychain, keychainAccount string) ([]byte, error) {
	password, err := loginKeychain.GenericPassword(ctx, keychainAccount)
	if err != nil {
		return nil, err
	}
	return deriveKey(password), nil
}
