package crypto

import "errors"

var (
	errShortCiphertext  = errors.New("ciphertext too short")
	errInvalidBlockSize = errors.New("ciphertext is not a multiple of the block size")
	errInvalidIVLength  = errors.New("IV length must equal block size")
	errInvalidPadding   = errors.New("invalid PKCS5 padding")
)
