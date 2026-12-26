package firefox

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strings"

	"github.com/tidwall/gjson"

	"github.com/moond4rk/hackbrowserdata/internal/browser"
	"github.com/moond4rk/hackbrowserdata/internal/crypto"
	"github.com/moond4rk/hackbrowserdata/internal/record"
	"github.com/moond4rk/hackbrowserdata/internal/sqlitex"
	"github.com/moond4rk/hackbrowserdata/internal/timeconv"
)

func decryptPBE(encoded string, masterKey []byte) ([]byte, error) {
	raw, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return nil, fmt.Errorf("base64 decode: %w", err)
	}
	encrypted, err := parseEncryptedValue(raw)
	if err != nil {
		return nil, fmt.Errorf("parse asn1 pbe: %w", err)
	}
	plaintext, err := encrypted.decrypt(masterKey)
	if err != nil {
		return nil, fmt.Errorf("decrypt: %w", err)
	}
	return plaintext, nil
}

// loginsQuery lists the logins as Firefox does: loginsM holds the synced ones, loginsL those added or changed since.
const loginsQuery = `SELECT COALESCE(NULLIF(formActionOrigin, ''), origin), COALESCE(secFields, ''), timeCreated
	FROM loginsL WHERE is_deleted = 0
	UNION ALL
	SELECT COALESCE(NULLIF(formActionOrigin, ''), origin), COALESCE(secFields, ''), timeCreated
	FROM loginsM WHERE is_overridden = 0`

func extractPasswords(ctx context.Context, files []browser.CopiedFile, primaryPassword string, out browser.Collector) error {
	isActive, err := isLoginsDBActive(files)
	if err != nil {
		return err
	}
	if isActive {
		return extractLoginsDB(ctx, files, primaryPassword, out)
	}
	return extractLoginsJSON(ctx, files, primaryPassword, out)
}

// isLoginsDBActive reads the profile's settings when both files exist: Firefox keeps the one it no longer updates.
func isLoginsDBActive(files []browser.CopiedFile) (bool, error) {
	if errors.Is(lookupFile(files, loginsDB).Err, fs.ErrNotExist) {
		return false, nil
	}
	if errors.Is(lookupFile(files, loginsJSON).Err, fs.ErrNotExist) {
		return true, nil
	}
	settings := lookupFile(files, prefsJS)
	if errors.Is(settings.Err, fs.ErrNotExist) {
		return false, nil
	}
	if settings.Err != nil {
		return false, settings.Err
	}
	data, err := os.ReadFile(settings.Path)
	return bytes.Contains(data, []byte(`user_pref("signon.storage.rust.active", true);`)), err
}

func extractLoginsDB(ctx context.Context, files []browser.CopiedFile, primaryPassword string, out browser.Collector) error {
	stored := lookupFile(files, loginsDB)
	if stored.Err != nil {
		return stored.Err
	}
	database, err := sqlitex.Open(stored.Path)
	if err != nil {
		return err
	}
	defer database.Close()

	rows, err := database.QueryContext(ctx, loginsQuery)
	if err != nil {
		return err
	}
	defer rows.Close()

	key, keyErr := loginsDBKey(ctx, files, primaryPassword)
	for rows.Next() {
		var url, encrypted string
		var created int64
		if err := rows.Scan(&url, &encrypted, &created); err != nil {
			out.Fail(err)
			continue
		}
		entry := record.Login{URL: url, CreatedAt: timeconv.UnixMilli(created), Store: record.StoreLocal}
		if keyErr != nil {
			out.Add(&entry, keyErr)
			continue
		}
		login, err := decryptJWE(encrypted, key)
		entry.Username, entry.Password = gjson.GetBytes(login, "u").String(), gjson.GetBytes(login, "p").String()
		out.Add(&entry, err)
	}
	return rows.Err()
}

func loginsDBKey(ctx context.Context, files []browser.CopiedFile, primaryPassword string) ([]byte, error) {
	stored := lookupFile(files, keyStore)
	if stored.Err != nil {
		return nil, stored.Err
	}
	return retrieveLoginsDBKey(ctx, stored.Path, []byte(primaryPassword))
}

// decryptJWE takes "header..nonce.ciphertext.tag"; the second part is empty because key is used as it is.
func decryptJWE(token string, key []byte) ([]byte, error) {
	parts := strings.Split(token, ".")
	if len(parts) != 5 {
		return nil, fmt.Errorf("login has %d parts, not the 5 of a JWE", len(parts))
	}
	header, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return nil, fmt.Errorf("base64 decode: %w", err)
	}
	if encryption := gjson.GetBytes(header, "enc").String(); encryption != "A256GCM" {
		return nil, fmt.Errorf("unknown login encryption %q", encryption)
	}
	var sealed []byte
	for _, part := range parts[2:] {
		decoded, err := base64.RawURLEncoding.DecodeString(part)
		if err != nil {
			return nil, fmt.Errorf("base64 decode: %w", err)
		}
		sealed = append(sealed, decoded...)
	}
	return crypto.AESGCMDecrypt(key, sealed, []byte(parts[0]))
}

// extractLoginsJSON derives the key only when there is a login; without one the logins export with empty secrets.
func extractLoginsJSON(ctx context.Context, files []browser.CopiedFile, primaryPassword string, out browser.Collector) error {
	stored := lookupFile(files, loginsJSON)
	if stored.Err != nil {
		return stored.Err
	}
	data, err := os.ReadFile(stored.Path)
	if err != nil {
		return err
	}
	logins := gjson.GetBytes(data, "logins").Array()
	if len(logins) > 0 {
		key, keyErr := profileKey(ctx, files, logins, primaryPassword)
		addLogins(logins, key, keyErr, out)
	}
	return browser.CheckJSON(stored.Path, data)
}

func profileKey(ctx context.Context, files []browser.CopiedFile, logins []gjson.Result, primaryPassword string) ([]byte, error) {
	stored := lookupFile(files, keyStore)
	if stored.Err != nil {
		return nil, stored.Err
	}
	return retrieveMasterKey(ctx, stored.Path, logins, []byte(primaryPassword))
}

// lookupFile returns one whose Err is fs.ErrNotExist when the profile has no such file.
func lookupFile(files []browser.CopiedFile, specPath string) browser.CopiedFile {
	for _, file := range files {
		if file.SpecPath == specPath {
			return file
		}
	}
	return browser.CopiedFile{Err: fmt.Errorf("%s: %w", specPath, fs.ErrNotExist)}
}

func addLogins(logins []gjson.Result, key []byte, keyErr error, out browser.Collector) {
	for _, value := range logins {
		url := value.Get("formSubmitURL").String()
		if url == "" {
			url = value.Get("hostname").String()
		}
		entry := record.Login{
			URL:       url,
			CreatedAt: timeconv.UnixMilli(value.Get("timeCreated").Int()),
			Store:     record.StoreLocal,
		}
		if keyErr != nil {
			out.Add(&entry, keyErr)
			continue
		}
		username, usernameErr := decryptPBE(value.Get("encryptedUsername").String(), key)
		password, passwordErr := decryptPBE(value.Get("encryptedPassword").String(), key)
		entry.Username, entry.Password = string(username), string(password)
		out.Add(&entry, errors.Join(usernameErr, passwordErr))
	}
}
