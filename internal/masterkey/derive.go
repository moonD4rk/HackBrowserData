//go:build darwin || linux

package masterkey

import (
	"crypto/sha1"

	"github.com/moond4rk/hackbrowserdata/internal/crypto"
)

// deriveKey makes the AES-128 key from the password that a browser keeps in the OS's store, as Chromium's os_crypt does.
func deriveKey(password []byte) []byte {
	return crypto.PBKDF2Key(password, []byte("saltysalt"), pbkdf2Iterations, 16, sha1.New)
}
