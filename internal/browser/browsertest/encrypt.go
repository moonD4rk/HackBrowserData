package browsertest

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/des"
	"testing"

	"github.com/stretchr/testify/require"
)

func EncryptAESCBC(t testing.TB, key, iv, plaintext []byte) []byte {
	t.Helper()
	block, err := aes.NewCipher(key)
	require.NoError(t, err)
	return encryptCBC(t, block, iv, plaintext)
}

func EncryptDES3CBC(t testing.TB, key, iv, plaintext []byte) []byte {
	t.Helper()
	block, err := des.NewTripleDESCipher(key)
	require.NoError(t, err)
	return encryptCBC(t, block, iv, plaintext)
}

func EncryptAESGCM(t testing.TB, key, nonce, plaintext []byte) []byte {
	t.Helper()
	block, err := aes.NewCipher(key)
	require.NoError(t, err)
	aead, err := cipher.NewGCM(block)
	require.NoError(t, err)
	return aead.Seal(nil, nonce, plaintext, nil)
}

func encryptCBC(t testing.TB, block cipher.Block, iv, plaintext []byte) []byte {
	t.Helper()
	require.Len(t, iv, block.BlockSize())
	padding := block.BlockSize() - len(plaintext)%block.BlockSize()
	padded := append(bytes.Clone(plaintext), bytes.Repeat([]byte{byte(padding)}, padding)...)
	cipher.NewCBCEncrypter(block, iv).CryptBlocks(padded, padded)
	return padded
}
