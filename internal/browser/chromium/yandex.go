package chromium

import (
	"bytes"
	"context"
	"crypto/sha1"
	"database/sql"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/moond4rk/hackbrowserdata/internal/browser"
	"github.com/moond4rk/hackbrowserdata/internal/crypto"
	"github.com/moond4rk/hackbrowserdata/internal/masterkey"
	"github.com/moond4rk/hackbrowserdata/internal/record"
	"github.com/moond4rk/hackbrowserdata/internal/sqlitex"
	"github.com/moond4rk/hackbrowserdata/internal/timeconv"
)

func yandexLoginAAD(originURL, usernameElement, usernameValue, passwordElement, signonRealm string, keyID []byte) []byte {
	hasher := sha1.New()
	hasher.Write([]byte(originURL))
	hasher.Write([]byte{0})
	hasher.Write([]byte(usernameElement))
	hasher.Write([]byte{0})
	hasher.Write([]byte(usernameValue))
	hasher.Write([]byte{0})
	hasher.Write([]byte(passwordElement))
	hasher.Write([]byte{0})
	hasher.Write([]byte(signonRealm))
	sum := hasher.Sum(nil)
	if len(keyID) == 0 {
		return sum
	}
	out := make([]byte, 0, len(sum)+len(keyID))
	out = append(out, sum...)
	out = append(out, keyID...)
	return out
}

func yandexCardAAD(guid string, keyID []byte) []byte {
	if len(keyID) == 0 {
		return []byte(guid)
	}
	out := make([]byte, 0, len(guid)+len(keyID))
	out = append(out, guid...)
	out = append(out, keyID...)
	return out
}

// errYandexMasterPasswordSet fails the extraction; decrypting a master-password profile is deferred.
var errYandexMasterPasswordSet = errors.New("yandex: profile protected by master password, skipping")

func loadYandexDataKey(ctx context.Context, dbPath string, masterKeys masterkey.Set) ([]byte, error) {
	if len(masterKeys) == 0 {
		return nil, fmt.Errorf("yandex: master key not available")
	}
	database, err := sqlitex.Open(dbPath)
	if err != nil {
		return nil, fmt.Errorf("yandex db: %w", err)
	}
	defer database.Close()

	if hasMasterPassword(ctx, database) {
		return nil, errYandexMasterPasswordSet
	}

	var blob []byte
	if err := database.QueryRowContext(ctx, "SELECT value FROM meta WHERE key = 'local_encryptor_data'").Scan(&blob); err != nil {
		return nil, fmt.Errorf("read local_encryptor_data: %w", err)
	}

	dataKey, err := decryptYandexIntermediateKey(masterKeys, blob)
	if err != nil {
		return nil, fmt.Errorf("derive yandex data key: %w", err)
	}
	return dataKey, nil
}

// hasMasterPassword: missing table (Ya Credit Cards) or empty sealed_key both mean false.
func hasMasterPassword(ctx context.Context, database *sql.DB) bool {
	var sealedKey sql.NullString
	if err := database.QueryRowContext(ctx, "SELECT sealed_key FROM active_keys").Scan(&sealedKey); err != nil {
		return false
	}
	return sealedKey.Valid && strings.TrimSpace(sealedKey.String) != ""
}

// yandexSignature is the protobuf wire-format header (field1 varint=1, field2 len=32) on every wrapped key.
var yandexSignature = []byte{0x08, 0x01, 0x12, 0x20}

const yandexDataKeyLength = 32

var (
	errYandexEncryptedKeyNotFound = errors.New("yandex: encrypted key not found in local_encryptor_data")
	errYandexBadSignature         = errors.New("yandex: invalid protobuf signature on decrypted key")
	errYandexKeyTooShort          = errors.New("yandex: decrypted intermediate key shorter than 32 bytes")
)

const (
	yandexKeyEntryField     = 2
	yandexEncryptedKeyField = 2
)

// decryptYandexIntermediateKey leaves the cipher to the version prefix the encrypted key carries, as any value does.
func decryptYandexIntermediateKey(masterKeys masterkey.Set, blob []byte) ([]byte, error) {
	keyEntry, ok := findProtobufBytes(blob, yandexKeyEntryField)
	if !ok {
		return nil, errYandexEncryptedKeyNotFound
	}
	encryptedKey, ok := findProtobufBytes(keyEntry, yandexEncryptedKeyField)
	if !ok {
		return nil, errYandexEncryptedKeyNotFound
	}

	plaintext, err := decryptValue(masterKeys, encryptedKey)
	if err != nil {
		return nil, err
	}
	if !bytes.HasPrefix(plaintext, yandexSignature) {
		return nil, errYandexBadSignature
	}
	plaintext = plaintext[len(yandexSignature):]
	if len(plaintext) < yandexDataKeyLength {
		return nil, errYandexKeyTooShort
	}
	return plaintext[:yandexDataKeyLength], nil
}

const (
	protobufVarint = 0
	protobufBytes  = 2
)

// findProtobufBytes returns the first bytes field numbered field; it knows only the varint and bytes wire types.
func findProtobufBytes(message []byte, field uint64) ([]byte, bool) {
	for len(message) > 0 {
		tag, n := binary.Uvarint(message)
		if n <= 0 {
			return nil, false
		}
		message = message[n:]
		// Both wire types go on with a varint: a varint field's value, a bytes field's length.
		varint, n := binary.Uvarint(message)
		if n <= 0 {
			return nil, false
		}
		message = message[n:]

		wireType := tag & 0x7
		if wireType == protobufVarint {
			continue
		}
		length := varint
		if wireType != protobufBytes || length > uint64(len(message)) {
			return nil, false
		}
		if tag>>3 == field {
			return message[:length], true
		}
		message = message[length:]
	}
	return nil, false
}

const yandexLoginQuery = `SELECT origin_url, username_element, username_value,
		password_element, password_value, signon_realm, date_created FROM logins`

// extractYandexPasswords reads origin_url, which the per-row AAD covers, not action_url.
func extractYandexPasswords(ctx context.Context, file browser.CopiedFile, masterKeys masterkey.Set, out browser.Collector) error {
	database, err := sqlitex.Open(file.Path)
	if err != nil {
		return err
	}
	defer database.Close()

	rows, err := database.QueryContext(ctx, yandexLoginQuery)
	if err != nil {
		return err
	}
	defer rows.Close()

	// The data key is loaded by the first row, so an empty table fetches no key.
	var (
		dataKey []byte
		keyErr  error
	)
	for rows.Next() {
		var originURL, usernameElement, usernameValue, passwordElement, signonRealm string
		var passwordValue []byte
		var created int64
		if err := rows.Scan(&originURL, &usernameElement, &usernameValue, &passwordElement, &passwordValue, &signonRealm, &created); err != nil {
			out.Fail(err)
			continue
		}
		entry := record.Login{
			URL:       originURL,
			Username:  usernameValue,
			CreatedAt: timeconv.Chromium(created),
			Store:     record.StoreLocal,
		}
		if dataKey == nil && keyErr == nil {
			dataKey, keyErr = loadYandexDataKey(ctx, file.Path, masterKeys)
		}
		if dataKey == nil {
			out.Fail(fmt.Errorf("yandex: password for %s: %w", originURL, keyErr))
			out.Add(&entry)
			continue
		}
		aad := yandexLoginAAD(originURL, usernameElement, usernameValue, passwordElement, signonRealm, nil)
		plaintext, err := crypto.AESGCMDecryptBlob(dataKey, passwordValue, aad)
		if err != nil {
			out.Fail(fmt.Errorf("yandex: decrypt password for %s: %w", originURL, err))
			out.Add(&entry)
			continue
		}
		entry.Password = string(plaintext)
		out.Add(&entry)
	}
	return rows.Err()
}

const yandexCreditCardQuery = `SELECT guid, public_data, private_data FROM records`

type yandexPublicData struct {
	CardHolder      string `json:"card_holder"`
	CardTitle       string `json:"card_title"`
	ExpireDateYear  string `json:"expire_date_year"`
	ExpireDateMonth string `json:"expire_date_month"`
}

type yandexPrivateData struct {
	FullCardNumber string `json:"full_card_number"`
	PinCode        string `json:"pin_code"`
	SecretComment  string `json:"secret_comment"`
}

// extractYandexCreditCards reads the records table (not Chromium's credit_cards). AAD = guid.
func extractYandexCreditCards(ctx context.Context, file browser.CopiedFile, masterKeys masterkey.Set, out browser.Collector) error {
	database, err := sqlitex.Open(file.Path)
	if err != nil {
		return err
	}
	defer database.Close()

	rows, err := database.QueryContext(ctx, yandexCreditCardQuery)
	if err != nil {
		return err
	}
	defer rows.Close()

	// The data key is loaded by the first row, so an empty table fetches no key.
	var (
		dataKey []byte
		keyErr  error
	)
	for rows.Next() {
		var guid, publicData string
		var privateData []byte
		if err := rows.Scan(&guid, &publicData, &privateData); err != nil {
			out.Fail(err)
			continue
		}

		var public yandexPublicData
		if publicData != "" {
			if err := json.Unmarshal([]byte(publicData), &public); err != nil {
				out.Fail(fmt.Errorf("yandex: parse public_data for %s: %w", guid, err))
			}
		}
		entry := record.CreditCard{
			GUID:     guid,
			Name:     public.CardHolder,
			ExpMonth: public.ExpireDateMonth,
			ExpYear:  public.ExpireDateYear,
			NickName: public.CardTitle,
		}
		if dataKey == nil && keyErr == nil {
			dataKey, keyErr = loadYandexDataKey(ctx, file.Path, masterKeys)
		}
		if dataKey == nil {
			out.Fail(fmt.Errorf("yandex: card %s: %w", guid, keyErr))
			out.Add(&entry)
			continue
		}

		plaintext, err := crypto.AESGCMDecryptBlob(dataKey, privateData, yandexCardAAD(guid, nil))
		if err != nil {
			out.Fail(fmt.Errorf("yandex: decrypt card %s: %w", guid, err))
			out.Add(&entry)
			continue
		}

		var private yandexPrivateData
		if err := json.Unmarshal(plaintext, &private); err != nil {
			out.Fail(fmt.Errorf("yandex: parse private_data for %s: %w", guid, err))
			out.Add(&entry)
			continue
		}
		entry.Number = private.FullCardNumber
		entry.CVC = private.PinCode
		entry.Comment = private.SecretComment
		out.Add(&entry)
	}
	return rows.Err()
}
