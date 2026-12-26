package firefox

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"

	"github.com/tidwall/gjson"

	"github.com/moond4rk/hackbrowserdata/internal/log"
	"github.com/moond4rk/hackbrowserdata/internal/sqlitex"
)

// retrieveMasterKey derives the key candidates in key4.db and returns the one that opens the logins.
func retrieveMasterKey(ctx context.Context, key4Path string, logins []gjson.Result, primaryPassword []byte) ([]byte, error) {
	key4, err := readKey4DB(ctx, key4Path)
	if err != nil {
		return nil, err
	}

	keys, err := key4.deriveKeys(primaryPassword)
	if err != nil {
		return nil, err
	}
	if len(keys) == 0 {
		return nil, errors.New("no valid master key candidates in key4.db")
	}

	samples := sampleEncryptedLogins(logins)
	for _, key := range keys {
		if tryDecryptLogins(key, samples) {
			return key, nil
		}
	}
	return nil, fmt.Errorf("derived %d key(s) but none could decrypt logins", len(keys))
}

// retrieveLoginsDBKey returns the key that opens every login in logins.db.
func retrieveLoginsDBKey(ctx context.Context, key4Path string, primaryPassword []byte) ([]byte, error) {
	key4, err := readKey4DB(ctx, key4Path)
	if err != nil {
		return nil, err
	}
	password, err := key4.selectPassword(primaryPassword)
	if err != nil {
		return nil, err
	}
	for _, entry := range key4.privateKeys {
		if string(entry.label) == loginsKeyLabel {
			return key4.decryptPrivateKey(entry, password)
		}
	}
	return nil, fmt.Errorf("key4.db has no %s", loginsKeyLabel)
}

// key4DB mirrors key4.db; see https://searchfox.org/mozilla-central/source/security/nss/lib/softoken/ for its layout.
type key4DB struct {
	globalSalt    []byte       // metaData.item1: salt used as PBE decryption input
	passwordCheck []byte       // metaData.item2: encrypted marker to verify DB integrity
	privateKeys   []privateKey // nssPrivate rows: encrypted master key candidates
}

type privateKey struct {
	label     []byte // a3: the name some keys have
	encrypted []byte // a11: PBE-encrypted master key blob
	typeTag   []byte // a102: key type identifier (must match nssKeyTypeTag)
}

// nssKeyTypeTag is the a102 value of the nssPrivate rows that hold keys; see softoken/pkcs11i.h in NSS.
var nssKeyTypeTag = []byte{248, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 1}

// loginsKeyLabel names the key of logins.db; see components/logins in https://github.com/mozilla/application-services.
const loginsKeyLabel = "as-logins-key"

func readKey4DB(ctx context.Context, path string) (*key4DB, error) {
	database, err := sqlitex.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open key4.db: %w", err)
	}
	defer database.Close()

	var key4 key4DB

	const metaQuery = `SELECT item1, item2 FROM metaData WHERE id = 'password'`
	if err := database.QueryRowContext(ctx, metaQuery).Scan(&key4.globalSalt, &key4.passwordCheck); err != nil {
		return nil, fmt.Errorf("query metaData: %w", err)
	}

	const nssQuery = `SELECT a3, a11, a102 FROM nssPrivate`
	rows, err := database.QueryContext(ctx, nssQuery)
	if err != nil {
		return nil, fmt.Errorf("query nssPrivate: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var entry privateKey
		if err := rows.Scan(&entry.label, &entry.encrypted, &entry.typeTag); err != nil {
			return nil, fmt.Errorf("scan nssPrivate row: %w", err)
		}
		key4.privateKeys = append(key4.privateKeys, entry)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate nssPrivate: %w", err)
	}
	if len(key4.privateKeys) == 0 {
		return nil, errors.New("nssPrivate table is empty")
	}

	return &key4, nil
}

// ErrPrimaryPasswordRequired is why a protected profile's logins stay encrypted when no password was given.
var ErrPrimaryPasswordRequired = errors.New("the profile has a primary password, which was not given")

var errPrimaryPasswordWrong = errors.New("the primary password is incorrect")

func (k *key4DB) deriveKeys(primaryPassword []byte) ([][]byte, error) {
	password, err := k.selectPassword(primaryPassword)
	if err != nil {
		return nil, err
	}

	var keys [][]byte
	for _, entry := range k.privateKeys {
		if !bytes.Equal(entry.typeTag, nssKeyTypeTag) {
			continue
		}
		key, err := k.decryptPrivateKey(entry, password)
		if err != nil {
			log.Debugf("decrypt nss private key: %v", err)
			continue
		}
		keys = append(keys, key)
	}
	return keys, nil
}

// selectPassword uses the empty password for a profile with no primary password, else the user's once it checks out.
// A passwordCheck that will not parse is a corrupt DB, reported as such rather than as a wrong password.
func (k *key4DB) selectPassword(primaryPassword []byte) ([]byte, error) {
	check, err := parseEncryptedValue(k.passwordCheck)
	if err != nil {
		return nil, fmt.Errorf("parse key4.db password check: %w", err)
	}
	if passwordMatches(check, nssPasswordKey(k.globalSalt, nil)) {
		return nil, nil
	}
	if len(primaryPassword) > 0 && passwordMatches(check, nssPasswordKey(k.globalSalt, primaryPassword)) {
		return primaryPassword, nil
	}
	if len(primaryPassword) == 0 {
		return nil, ErrPrimaryPasswordRequired
	}
	return nil, errPrimaryPasswordWrong
}

// passwordMatches reports whether passwordKey decrypts the "password-check" marker the profile stored in metaData.item2.
func passwordMatches(check encryptedValue, passwordKey []byte) bool {
	plain, err := check.decrypt(passwordKey)
	return err == nil && bytes.Contains(plain, []byte("password-check"))
}

func (k *key4DB) decryptPrivateKey(entry privateKey, password []byte) ([]byte, error) {
	encrypted, err := parseEncryptedValue(entry.encrypted)
	if err != nil {
		return nil, fmt.Errorf("parse private key: %w", err)
	}
	derivedKey, err := encrypted.decrypt(nssPasswordKey(k.globalSalt, password))
	if err != nil {
		return nil, fmt.Errorf("decrypt private key: %w", err)
	}
	if len(derivedKey) < 24 {
		return nil, fmt.Errorf("derived key too short: %d bytes (need >= 24)", len(derivedKey))
	}
	// Firefox 144+ uses AES-256-CBC, so the whole derived key is kept rather than 3DES's 24 bytes.
	return derivedKey, nil
}

type encryptedLogin struct {
	username []byte
	password []byte
}

// sampleEncryptedLogins takes up to 5 logins, enough to tell which key opens them.
func sampleEncryptedLogins(logins []gjson.Result) []encryptedLogin {
	var samples []encryptedLogin
	for _, value := range logins {
		username, err := base64.StdEncoding.DecodeString(value.Get("encryptedUsername").String())
		if err != nil {
			continue
		}
		password, err := base64.StdEncoding.DecodeString(value.Get("encryptedPassword").String())
		if err != nil {
			continue
		}
		samples = append(samples, encryptedLogin{username: username, password: password})
		if len(samples) >= 5 {
			break
		}
	}
	return samples
}

func tryDecryptLogins(masterKey []byte, samples []encryptedLogin) bool {
	for _, login := range samples {
		username, err := parseEncryptedValue(login.username)
		if err != nil {
			continue
		}
		if _, err := username.decrypt(masterKey); err != nil {
			continue
		}
		password, err := parseEncryptedValue(login.password)
		if err != nil {
			continue
		}
		if _, err := password.decrypt(masterKey); err == nil {
			return true
		}
	}
	return false
}
