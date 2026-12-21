package chromium

import (
	"bytes"
	"crypto/aes"
	"crypto/sha1"
	"errors"
	"fmt"

	"github.com/moond4rk/hackbrowserdata/internal/crypto"

	"github.com/moond4rk/hackbrowserdata/internal/masterkey"
)

// decryptValue fails only the values sealed under a version whose key is missing, since a profile can mix versions.
func decryptValue(masterKeys masterkey.Set, ciphertext []byte) ([]byte, error) {
	if len(ciphertext) == 0 {
		return nil, nil
	}

	version := detectVersion(ciphertext)
	switch version {
	case masterkey.V10:
		// Key length tells which platform sealed v10: 32 bytes is GCM, 16 is CBC, so a key from another OS still works.
		if len(masterKeys[masterkey.V10]) == 32 {
			return decryptGCM(masterKeys[masterkey.V10], ciphertext)
		}
		return decryptCBC(masterKeys[masterkey.V10], ciphertext)
	case masterkey.V11:
		return decryptCBC(masterKeys[masterkey.V11], ciphertext)
	case masterkey.V12:
		return decryptGCM(masterKeys[masterkey.V12], ciphertext)
	case masterkey.V20:
		return decryptGCM(masterKeys[masterkey.V20], ciphertext)
	case unversioned:
		return masterkey.DecryptDPAPI(ciphertext)
	default:
		return nil, fmt.Errorf("unsupported cipher version: %s", version)
	}
}

const (
	// unversioned is a value without a version prefix, which Chromium on Windows sealed with DPAPI.
	unversioned masterkey.Version = ""

	versionPrefixLength = 3
)

// detectVersion reports any vNN prefix, known or not: a DPAPI blob starts with 01 00 00 00, so it is never one.
func detectVersion(ciphertext []byte) masterkey.Version {
	if len(ciphertext) < versionPrefixLength {
		return unversioned
	}
	prefix := ciphertext[:versionPrefixLength]
	if prefix[0] != 'v' || !isDigit(prefix[1]) || !isDigit(prefix[2]) {
		return unversioned
	}
	return masterkey.Version(prefix)
}

func isDigit(b byte) bool {
	return '0' <= b && b <= '9'
}

var errShortCiphertext = errors.New("ciphertext too short")

const gcmNonceSize = 12

var cbcIV = bytes.Repeat([]byte{0x20}, aes.BlockSize)

// emptyPasswordKey is Chromium's decrypt-only fallback for data a KWallet race corrupted (crbug.com/40055416).
var emptyPasswordKey = crypto.PBKDF2Key([]byte(""), []byte("saltysalt"), 1, 16, sha1.New)

func decryptGCM(key, ciphertext []byte) ([]byte, error) {
	if len(ciphertext) < versionPrefixLength+gcmNonceSize {
		return nil, errShortCiphertext
	}
	nonce := ciphertext[versionPrefixLength : versionPrefixLength+gcmNonceSize]
	payload := ciphertext[versionPrefixLength+gcmNonceSize:]
	return crypto.AESGCMDecrypt(key, nonce, payload)
}

func decryptCBC(key, ciphertext []byte) ([]byte, error) {
	if len(ciphertext) < versionPrefixLength+aes.BlockSize {
		return nil, errShortCiphertext
	}
	payload := ciphertext[versionPrefixLength:]
	plaintext, err := crypto.AESCBCDecrypt(key, cbcIV, payload)
	if err == nil {
		return plaintext, nil
	}
	if fallback, fallbackErr := crypto.AESCBCDecrypt(emptyPasswordKey, cbcIV, payload); fallbackErr == nil {
		return fallback, nil
	}
	return nil, err
}
