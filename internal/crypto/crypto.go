// Package crypto holds the decryption and key derivation algorithms; the browsers' own formats are read elsewhere.
package crypto

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/des"
	"fmt"
)

func AESCBCDecrypt(key, iv, ciphertext []byte) ([]byte, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cbcDecrypt(block, iv, ciphertext)
}

func DES3CBCDecrypt(key, iv, ciphertext []byte) ([]byte, error) {
	block, err := des.NewTripleDESCipher(key)
	if err != nil {
		return nil, err
	}
	return cbcDecrypt(block, iv, ciphertext)
}

const gcmNonceSize = 12

// AESGCMDecrypt takes the nonce, the ciphertext and the tag in one piece, as browsers store them.
func AESGCMDecrypt(key, blob, aad []byte) ([]byte, error) {
	if len(blob) < gcmNonceSize {
		return nil, errShortCiphertext
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	return aead.Open(nil, blob[:gcmNonceSize], blob[gcmNonceSize:], aad)
}

func cbcDecrypt(block cipher.Block, iv, ciphertext []byte) ([]byte, error) {
	blockSize := block.BlockSize()
	if len(iv) != blockSize {
		return nil, errInvalidIVLength
	}
	if len(ciphertext) < blockSize {
		return nil, errShortCiphertext
	}
	if len(ciphertext)%blockSize != 0 {
		return nil, errInvalidBlockSize
	}

	decrypted := make([]byte, len(ciphertext))
	cipher.NewCBCDecrypter(block, iv).CryptBlocks(decrypted, ciphertext)

	decrypted, err := pkcs5Unpad(decrypted, blockSize)
	if err != nil {
		return nil, fmt.Errorf("decrypt: %w", err)
	}
	return decrypted, nil
}

func pkcs5Unpad(data []byte, blockSize int) ([]byte, error) {
	length := len(data)
	if length == 0 {
		return nil, errInvalidPadding
	}
	padding := int(data[length-1])
	if padding < 1 || padding > blockSize || padding > length {
		return nil, errInvalidPadding
	}
	for _, paddingByte := range data[length-padding:] {
		if int(paddingByte) != padding {
			return nil, errInvalidPadding
		}
	}
	return data[:length-padding], nil
}
