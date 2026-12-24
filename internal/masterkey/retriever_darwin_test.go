//go:build darwin

package masterkey

import (
	"encoding/hex"
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestDeriveKey_Vector pins the v10 key derivation to Python's hashlib, because the other tests compare it with itself.
func TestDeriveKey_Vector(t *testing.T) {
	assert.Equal(t, "0657d81a61867ac09000bb263c64b540", hex.EncodeToString(deriveKey([]byte("mock-secret"))))
}
