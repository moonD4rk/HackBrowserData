package firefox

import (
	"crypto/aes"
	"crypto/des"
	"crypto/hmac"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/asn1"
	"errors"

	"github.com/moond4rk/hackbrowserdata/internal/crypto"
)

const des3KeySize = 24 // 3DES uses 24-byte (192-bit) keys

var (
	errDecodeASN1          = errors.New("failed to decode ASN1 data")
	errShortKey            = errors.New("key is shorter than the cipher needs")
	errUnsupportedIVLength = errors.New("unsupported IV length")
)

// encryptedValue is a value as key4.db and logins.json store it. privateKeyPBE and passwordCheckPBE open with an
// nssPasswordKey, and credentialPBE with the profile's master key.
type encryptedValue interface {
	decrypt(key []byte) ([]byte, error)
}

// nssPasswordKey hashes globalSalt+password as NSS does: a newly set primary password gets a 48-byte salt and SHA-384.
func nssPasswordKey(globalSalt, password []byte) []byte {
	input := make([]byte, 0, len(globalSalt)+len(password))
	input = append(append(input, globalSalt...), password...)
	if len(globalSalt) == sha512.Size384 {
		sum := sha512.Sum384(input)
		return sum[:]
	}
	sum := sha1.Sum(input)
	return sum[:]
}

func parseEncryptedValue(encoded []byte) (encryptedValue, error) {
	var (
		key   privateKeyPBE
		check passwordCheckPBE
		login credentialPBE
	)
	if _, err := asn1.Unmarshal(encoded, &key); err == nil {
		return key, nil
	}
	if _, err := asn1.Unmarshal(encoded, &check); err == nil {
		return check, nil
	}
	if _, err := asn1.Unmarshal(encoded, &login); err == nil {
		return login, nil
	}
	return nil, errDecodeASN1
}

type privateKeyPBE struct {
	Algorithm struct {
		asn1.ObjectIdentifier
		Salt struct {
			EntrySalt []byte
			KeyLength int
		}
	}
	Encrypted []byte
}

func (pbe privateKeyPBE) decrypt(passwordKey []byte) ([]byte, error) {
	key, iv := pbe.deriveKeyAndIV(passwordKey)
	return crypto.DES3CBCDecrypt(key, iv, pbe.Encrypted)
}

// deriveKeyAndIV follows https://searchfox.org/mozilla-central/source/security/nss/lib/softoken/lowpbe.c
func (pbe privateKeyPBE) deriveKeyAndIV(passwordKey []byte) ([]byte, []byte) {
	entrySalt := pbe.Algorithm.Salt.EntrySalt
	combinedHash := sha1.Sum(append(append([]byte(nil), passwordKey...), entrySalt...))
	paddedSalt := zeroPad(entrySalt, 20)

	saltHMAC := hmac.New(sha1.New, combinedHash[:])
	saltHMAC.Write(paddedSalt)

	firstHMAC := hmac.New(sha1.New, combinedHash[:])
	firstHMAC.Write(append(paddedSalt, entrySalt...))

	secondHMAC := hmac.New(sha1.New, combinedHash[:])
	secondHMAC.Write(append(saltHMAC.Sum(nil), entrySalt...))

	derivedKey := append(firstHMAC.Sum(nil), secondHMAC.Sum(nil)...)
	return derivedKey[:24], derivedKey[len(derivedKey)-8:]
}

type passwordCheckPBE struct {
	Algorithm algorithmAttributes
	Encrypted []byte
}

type algorithmAttributes struct {
	asn1.ObjectIdentifier
	KDFParams struct {
		PBKDF2 struct {
			asn1.ObjectIdentifier
			Salt saltAttributes
		}
		IVData ivAttributes
	}
}

type ivAttributes struct {
	asn1.ObjectIdentifier
	IV []byte
}

type saltAttributes struct {
	EntrySalt      []byte
	IterationCount int
	KeySize        int
	Algorithm      struct {
		asn1.ObjectIdentifier
	}
}

func (pbe passwordCheckPBE) decrypt(passwordKey []byte) ([]byte, error) {
	key, iv := pbe.deriveKeyAndIV(passwordKey)
	return crypto.AESCBCDecrypt(key, iv, pbe.Encrypted)
}

func (pbe passwordCheckPBE) deriveKeyAndIV(passwordKey []byte) ([]byte, []byte) {
	params := pbe.Algorithm.KDFParams.PBKDF2.Salt
	key := crypto.PBKDF2Key(passwordKey, params.EntrySalt, params.IterationCount, params.KeySize, sha256.New)

	// Firefox stores the IV with its ASN.1 OCTET STRING header (tag=0x04, length=0x0E).
	// The full 16-byte IV = [0x04, 0x0E] + 14-byte IV value from the parsed structure.
	iv := append([]byte{0x04, 0x0E}, pbe.Algorithm.KDFParams.IVData.IV...)
	return key, iv
}

type credentialPBE struct {
	KeyCheck  []byte
	Algorithm struct {
		asn1.ObjectIdentifier
		IV []byte
	}
	Encrypted []byte
}

func (pbe credentialPBE) decrypt(masterKey []byte) ([]byte, error) {
	iv := pbe.Algorithm.IV
	// The cipher is inferred from IV length (avoids fragile OID checks):
	switch len(iv) {
	case des.BlockSize: // 8: 3DES-CBC (legacy Firefox)
		if len(masterKey) < des3KeySize {
			return nil, errShortKey
		}
		return crypto.DES3CBCDecrypt(masterKey[:des3KeySize], iv, pbe.Encrypted)
	case aes.BlockSize: // 16: AES-256-CBC (Firefox 144+)
		return crypto.AESCBCDecrypt(masterKey, iv, pbe.Encrypted)
	default:
		return nil, errUnsupportedIVLength
	}
}

// zeroPad returns data unchanged if already long enough; otherwise a zero-padded new slice.
func zeroPad(data []byte, length int) []byte {
	if len(data) >= length {
		return data
	}
	padded := make([]byte, length)
	copy(padded, data)
	return padded
}
