package firefox

import (
	"context"
	"encoding/base64"
	"fmt"
	"io/fs"
	"os"

	"github.com/tidwall/gjson"

	"github.com/moond4rk/hackbrowserdata/internal/browser"
	"github.com/moond4rk/hackbrowserdata/internal/crypto"
	"github.com/moond4rk/hackbrowserdata/internal/record"
	"github.com/moond4rk/hackbrowserdata/internal/timeconv"
)

func decryptPBE(encoded string, masterKey []byte) ([]byte, error) {
	raw, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return nil, fmt.Errorf("base64 decode: %w", err)
	}
	pbe, err := crypto.NewASN1PBE(raw)
	if err != nil {
		return nil, fmt.Errorf("parse asn1 pbe: %w", err)
	}
	plaintext, err := pbe.Decrypt(masterKey)
	if err != nil {
		return nil, fmt.Errorf("decrypt: %w", err)
	}
	return plaintext, nil
}

// extractPasswords derives the key only when there is a login; without one the logins export with empty secrets.
func extractPasswords(ctx context.Context, files []browser.CopiedFile, primaryPassword string, out browser.Collector) error {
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
		key, err := profileKey(ctx, files, logins, primaryPassword)
		if err != nil {
			out.Fail(fmt.Errorf("master key: %w", err))
		}
		decryptLogins(logins, key, out)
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

func decryptLogins(logins []gjson.Result, key []byte, out browser.Collector) {
	for _, value := range logins {
		url := value.Get("formSubmitURL").String()
		if url == "" {
			url = value.Get("hostname").String()
		}

		user, err := decryptPBE(value.Get("encryptedUsername").String(), key)
		if err != nil {
			out.Fail(fmt.Errorf("decrypt username for %s: %w", url, err))
		}
		password, err := decryptPBE(value.Get("encryptedPassword").String(), key)
		if err != nil {
			out.Fail(fmt.Errorf("decrypt password for %s: %w", url, err))
		}

		out.Add(&record.Login{
			URL:       url,
			Username:  string(user),
			Password:  string(password),
			CreatedAt: timeconv.UnixMilli(value.Get("timeCreated").Int()),
			Store:     record.StoreLocal,
		})
	}
}
