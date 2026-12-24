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

// decryptValue fails only the values encrypted under a version whose key is missing, since a profile can mix versions.
func decryptValue(masterKeys masterkey.Set, ciphertext []byte) ([]byte, error) {
	if len(ciphertext) == 0 {
		return nil, nil
	}

	version := detectVersion(ciphertext)
	key := masterKeys[version]
	var plaintext []byte
	var err error
	switch version {
	case masterkey.V10:
		// Key length tells which platform encrypted v10: 32 bytes is GCM, 16 is CBC, so a key from another OS still works.
		if len(key) == 32 {
			plaintext, err = decryptGCM(key, ciphertext)
		} else {
			plaintext, err = decryptCBC(key, ciphertext)
		}
	case masterkey.V11:
		plaintext, err = decryptCBC(key, ciphertext)
	case masterkey.V12, masterkey.V20:
		plaintext, err = decryptGCM(key, ciphertext)
	case unversioned:
		return masterkey.DecryptDPAPI(ciphertext)
	default:
		return nil, fmt.Errorf("unsupported cipher version: %s", version)
	}
	// The key is tried even when missing, since decryptCBC still opens a value encrypted with the empty password.
	if err != nil && len(key) == 0 {
		return nil, fmt.Errorf("%w for %s", ErrNoMasterKey, version)
	}
	return plaintext, err
}

const (
	// unversioned is a value without a version prefix, which Chromium on Windows encrypted with DPAPI.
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

// ErrNoMasterKey fails what a missing key leaves encrypted; list's keyless count says nothing of a file it fails whole.
var ErrNoMasterKey = errors.New("no master key")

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
