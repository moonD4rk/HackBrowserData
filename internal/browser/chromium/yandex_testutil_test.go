package chromium

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"database/sql"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"path/filepath"
	"testing"

	_ "modernc.org/sqlite"

	"github.com/stretchr/testify/require"

	"github.com/moond4rk/hackbrowserdata/internal/crypto"
	"github.com/moond4rk/hackbrowserdata/internal/masterkey"
)

// Ya Passman Data holds meta, active_keys, and logins; Ya Credit Cards holds meta and records.

const yandexLoginsSchema = `CREATE TABLE logins (
	origin_url VARCHAR NOT NULL,
	action_url VARCHAR,
	username_element VARCHAR,
	username_value VARCHAR,
	password_element VARCHAR,
	password_value BLOB,
	signon_realm VARCHAR NOT NULL,
	date_created INTEGER NOT NULL DEFAULT 0
)`

const yandexMetaSchema = `CREATE TABLE meta (
	key LONGVARCHAR NOT NULL UNIQUE PRIMARY KEY,
	value LONGVARCHAR
)`

const yandexActiveKeysSchema = `CREATE TABLE active_keys (
	key_id TEXT,
	sealed_key TEXT
)`

const yandexRecordsSchema = `CREATE TABLE records (
	guid TEXT PRIMARY KEY,
	public_data TEXT,
	private_data BLOB
)`

// yandexTestNonce is fixed to keep failures reproducible by hand; Yandex itself draws a random one per row.
var yandexTestNonce = bytes.Repeat([]byte{0x77}, 12)

// yandexMasterKeyBlobNonce differs from yandexTestNonce, so mixing the two up fails to decrypt instead of passing.
var yandexMasterKeyBlobNonce = bytes.Repeat([]byte{0xAB}, 12)

// yandexSignatureForFixtures is a protobuf header: field 1 varint 1, field 2 length 32.
var yandexSignatureForFixtures = []byte{0x08, 0x01, 0x12, 0x20}

func encryptYandexAESGCM(t *testing.T, key, nonce, plaintext, aad []byte) []byte {
	t.Helper()
	block, err := aes.NewCipher(key)
	require.NoError(t, err)
	aead, err := cipher.NewGCM(block)
	require.NoError(t, err)
	return aead.Seal(nil, nonce, plaintext, aad)
}

// yandexTestKeyID stands in for the 32-byte id Yandex stores next to each encrypted key.
var yandexTestKeyID = bytes.Repeat([]byte{0x4B}, 32)

// buildYandexLocalEncryptorBlob lays out meta.local_encryptor_data as Yandex on Windows writes it: the data key
// encrypted as a v10 AES-GCM value, then a second entry, encrypted without a prefix, that decryption must skip.
func buildYandexLocalEncryptorBlob(t *testing.T, masterKey, dataKey []byte) []byte {
	t.Helper()
	blob := wrapYandexEncryptedKey(encryptYandexKeyGCM(t, masterKey, encodeYandexKey(dataKey)))
	secondEntry := appendProtobufBytes(nil, 1, yandexTestKeyID)
	secondEntry = appendProtobufBytes(secondEntry, 2, bytes.Repeat([]byte{0x5A}, 96))
	return appendProtobufBytes(blob, 3, secondEntry)
}

// wrapYandexEncryptedKey lays out meta.local_encryptor_data as Yandex on macOS and Linux writes it.
func wrapYandexEncryptedKey(encryptedKey []byte) []byte {
	keyEntry := appendProtobufBytes(nil, 1, yandexTestKeyID)
	keyEntry = appendProtobufBytes(keyEntry, 2, encryptedKey)
	formatVersion := []byte{0x08, 0x01}
	return appendProtobufBytes(formatVersion, 2, keyEntry)
}

// encodeYandexKey pads the signed data key to the 68 bytes Yandex encrypts.
func encodeYandexKey(dataKey []byte) []byte {
	plaintext := append([]byte{}, yandexSignatureForFixtures...)
	plaintext = append(plaintext, dataKey...)
	return append(plaintext, make([]byte, 68-len(plaintext))...)
}

func encryptYandexKeyGCM(t *testing.T, masterKey, plaintext []byte) []byte {
	t.Helper()
	prefix := append([]byte("v10"), yandexMasterKeyBlobNonce...)
	return append(prefix, encryptYandexAESGCM(t, masterKey, yandexMasterKeyBlobNonce, plaintext, nil)...)
}

func encryptYandexKeyCBC(t *testing.T, version masterkey.Version, masterKey, plaintext []byte) []byte {
	t.Helper()
	ciphertext, err := crypto.AESCBCEncrypt(masterKey, cbcIV, plaintext)
	require.NoError(t, err)
	return append([]byte(version), ciphertext...)
}

func appendProtobufBytes(message []byte, field byte, value []byte) []byte {
	message = append(message, field<<3|protobufBytes)
	message = binary.AppendUvarint(message, uint64(len(value)))
	return append(message, value...)
}

type yandexPassword struct {
	OriginURL, UsernameElem, UsernameVal, PasswordElem, SignonRealm, Password string
	DateCreated                                                               int64
}

// setupYandexPasswordDB adds a non-empty sealed_key row when hasMasterPassword, as a master-password profile has.
func setupYandexPasswordDB(t *testing.T, masterKey, dataKey []byte, hasMasterPassword bool, rows ...yandexPassword) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "Ya Passman Data")
	database, err := sql.Open("sqlite", path)
	require.NoError(t, err)
	defer database.Close()

	for _, schema := range []string{yandexLoginsSchema, yandexMetaSchema, yandexActiveKeysSchema} {
		_, err = database.Exec(schema)
		require.NoError(t, err)
	}

	blob := buildYandexLocalEncryptorBlob(t, masterKey, dataKey)
	_, err = database.Exec(`INSERT INTO meta (key, value) VALUES ('local_encryptor_data', ?)`, blob)
	require.NoError(t, err)

	if hasMasterPassword {
		_, err = database.Exec(`INSERT INTO active_keys (key_id, sealed_key) VALUES ('kid', 'sealed-opaque')`)
		require.NoError(t, err)
	}

	for _, row := range rows {
		aad := yandexLoginAAD(row.OriginURL, row.UsernameElem, row.UsernameVal, row.PasswordElem, row.SignonRealm, nil)
		ciphertext := encryptYandexAESGCM(t, dataKey, yandexTestNonce, []byte(row.Password), aad)
		passwordBlob := append([]byte{}, yandexTestNonce...)
		passwordBlob = append(passwordBlob, ciphertext...)
		statement := fmt.Sprintf(
			`INSERT INTO logins (origin_url, action_url, username_element, username_value,
				password_element, password_value, signon_realm, date_created)
			 VALUES ('%s', '', '%s', '%s', '%s', x'%s', '%s', %d)`,
			row.OriginURL, row.UsernameElem, row.UsernameVal, row.PasswordElem,
			hex.EncodeToString(passwordBlob), row.SignonRealm, row.DateCreated,
		)
		_, err = database.Exec(statement)
		require.NoError(t, err)
	}
	return path
}

type yandexCreditCard struct {
	GUID                                     string
	CardHolder, CardTitle, ExpYear, ExpMonth string
	FullCardNumber, PinCode, SecretComment   string
}

func setupYandexCreditCardDB(t *testing.T, masterKey, dataKey []byte, rows ...yandexCreditCard) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "Ya Credit Cards")
	database, err := sql.Open("sqlite", path)
	require.NoError(t, err)
	defer database.Close()

	for _, schema := range []string{yandexRecordsSchema, yandexMetaSchema} {
		_, err = database.Exec(schema)
		require.NoError(t, err)
	}

	blob := buildYandexLocalEncryptorBlob(t, masterKey, dataKey)
	_, err = database.Exec(`INSERT INTO meta (key, value) VALUES ('local_encryptor_data', ?)`, blob)
	require.NoError(t, err)

	for _, row := range rows {
		public := yandexPublicData{
			CardHolder:      row.CardHolder,
			CardTitle:       row.CardTitle,
			ExpireDateYear:  row.ExpYear,
			ExpireDateMonth: row.ExpMonth,
		}
		publicJSON, err := json.Marshal(public)
		require.NoError(t, err)

		private := yandexPrivateData{
			FullCardNumber: row.FullCardNumber,
			PinCode:        row.PinCode,
			SecretComment:  row.SecretComment,
		}
		privateJSON, err := json.Marshal(private)
		require.NoError(t, err)

		aad := yandexCardAAD(row.GUID, nil)
		ciphertext := encryptYandexAESGCM(t, dataKey, yandexTestNonce, privateJSON, aad)
		privateBlob := append([]byte{}, yandexTestNonce...)
		privateBlob = append(privateBlob, ciphertext...)

		_, err = database.Exec(
			`INSERT INTO records (guid, public_data, private_data) VALUES (?, ?, ?)`,
			row.GUID, string(publicJSON), privateBlob,
		)
		require.NoError(t, err)
	}
	return path
}
