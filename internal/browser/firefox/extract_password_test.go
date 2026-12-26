package firefox

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"

	"github.com/moond4rk/hackbrowserdata/internal/browser"
	"github.com/moond4rk/hackbrowserdata/internal/browser/browsertest"
	"github.com/moond4rk/hackbrowserdata/internal/category"
	"github.com/moond4rk/hackbrowserdata/internal/record"
)

// loginPBEHex is from credentialPBETestCases: it decrypts to "Hello, World!" with globalSalt = "moond4rk" * 3.
const loginPBEHex = "303b0410f8000000000000000000000000000001301506092a864886f70d010503040830313233343536370410fe968b6565149114ea688defd6683e45"

var testGlobalSalt = bytes.Repeat([]byte("moond4rk"), 3) // 24 bytes

func loginPBEBase64(t *testing.T) string {
	t.Helper()
	raw, err := hex.DecodeString(loginPBEHex)
	require.NoError(t, err)
	return base64.StdEncoding.EncodeToString(raw)
}

func TestAddLogins(t *testing.T) {
	encB64 := loginPBEBase64(t)

	json := fmt.Sprintf(`{
		"logins": [
			{
				"hostname": "https://example.com",
				"formSubmitURL": "https://example.com/login",
				"encryptedUsername": "%s",
				"encryptedPassword": "%s",
				"timeCreated": 1700000000000
			}
		]
	}`, encB64, encB64)

	var out browsertest.Collector
	addLogins(gjson.Get(json, "logins").Array(), testGlobalSalt, nil, &out)
	got := browsertest.Collected[record.Login](t, &out)
	require.Len(t, got, 1)

	assert.Equal(t, "Hello, World!", got[0].Username)
	assert.Equal(t, "Hello, World!", got[0].Password)
	assert.Equal(t, "https://example.com/login", got[0].URL)
	assert.False(t, got[0].CreatedAt.IsZero())
}

func TestAddLogins_FormSubmitURLFallback(t *testing.T) {
	encB64 := loginPBEBase64(t)

	// When formSubmitURL is empty, should fall back to hostname
	json := fmt.Sprintf(`{
		"logins": [
			{
				"hostname": "https://fallback.com",
				"formSubmitURL": "",
				"encryptedUsername": "%s",
				"encryptedPassword": "%s",
				"timeCreated": 1700000000000
			}
		]
	}`, encB64, encB64)

	var out browsertest.Collector
	addLogins(gjson.Get(json, "logins").Array(), testGlobalSalt, nil, &out)
	got := browsertest.Collected[record.Login](t, &out)
	require.Len(t, got, 1)
	assert.Equal(t, "https://fallback.com", got[0].URL)
}

func TestAddLogins_DecryptFailureKeepsEntry(t *testing.T) {
	// Invalid base64 — decryptPBE fails, but entry is still kept with empty user/pwd
	json := `{
		"logins": [
			{
				"hostname": "https://bad.com",
				"encryptedUsername": "not-valid-base64!!!",
				"encryptedPassword": "also-bad",
				"timeCreated": 1700000000000
			}
		]
	}`

	var out browsertest.Collector
	addLogins(gjson.Get(json, "logins").Array(), testGlobalSalt, nil, &out)
	got := browsertest.Collected[record.Login](t, &out)
	require.Len(t, got, 1)
	assert.Equal(t, "https://bad.com", got[0].URL)
	assert.Empty(t, got[0].Username)
	assert.Empty(t, got[0].Password)
	assert.Len(t, out.Failures, 1, "one login is one loss, though both its name and its password are lost")
}

// TestExtractPasswords_WithoutKeyStore exports empty secrets without key4.db; a legacy-cipher login once panicked.
func TestExtractPasswords_WithoutKeyStore(t *testing.T) {
	encodedLogin := loginPBEBase64(t)
	out, err := extract(t, profileDir(t, map[string]string{
		"logins.json": createTestJSON(t, "logins.json", fmt.Sprintf(`{"logins": [{"hostname": "https://a.test",
			"encryptedUsername": %q, "encryptedPassword": %q, "timeCreated": 1700000000000}]}`, encodedLogin, encodedLogin)),
	}), category.Password)
	require.NoError(t, err)
	got := browsertest.Collected[record.Login](t, out)
	require.Len(t, got, 1)
	assert.Equal(t, "https://a.test", got[0].URL)
	assert.Empty(t, got[0].Username)
	assert.Empty(t, got[0].Password)
	require.Len(t, out.Failures, 1, "a login counts once, whatever kept it from being decrypted")
	assert.EqualError(t, out.Failures[0], "key4.db: file does not exist")
}

// TestExtractPasswords_NoLoginsNeverReadsTheKey leaves key4.db unread without logins, so an unreadable one is harmless.
func TestExtractPasswords_NoLoginsNeverReadsTheKey(t *testing.T) {
	out, err := extract(t, profileDir(t, map[string]string{
		"logins.json": createTestJSON(t, "logins.json", `{"logins": []}`),
		"key4.db":     createTestJSON(t, "key4.db", "not a database"),
	}), category.Password)
	require.NoError(t, err)
	assert.Empty(t, out.Records)
	assert.Empty(t, out.Failures)
}

// loginsInDatabase are the logins that Firefox lists from browsertest's logins.db.
var loginsInDatabase = []record.Login{
	{URL: "https://login.new.test", Username: "alice", Password: `pä"ss`, CreatedAt: time.UnixMilli(1700000000000).UTC(), Store: record.StoreLocal},
	{URL: "https://changed.test", Username: "bob", Password: "new password", CreatedAt: time.UnixMilli(1700000001000).UTC(), Store: record.StoreLocal},
	{URL: "https://synced.test", Username: "carol", Password: "synced password", CreatedAt: time.UnixMilli(1700000003000).UTC(), Store: record.StoreLocal},
}

// TestExtractPasswords_ReadsTheFileInUse: an upgraded profile keeps both files, and only one of them is up to date.
func TestExtractPasswords_ReadsTheFileInUse(t *testing.T) {
	for _, testCase := range []struct {
		name         string
		prefs        string
		withoutJSON  bool
		wantDatabase bool
	}{
		{name: "new profile without logins.json", withoutJSON: true, wantDatabase: true},
		{name: "logins.db in use", prefs: `user_pref("signon.storage.rust.active", true);`, wantDatabase: true},
		{name: "logins.json in use again", prefs: `user_pref("signon.storage.rust.active", false);`},
		{name: "logins.json in use, no setting", prefs: `user_pref("signon.storage.rust.enabled", true);`},
		{name: "logins.json in use, no prefs.js"},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			dir := t.TempDir()
			browsertest.WriteFirefoxPrimaryPasswordProfile(t, dir, testGlobalSalt, nil, [][]byte{testGlobalSalt})
			browsertest.WriteFirefoxLoginsDB(t, dir, testGlobalSalt, nil)
			if testCase.withoutJSON {
				require.NoError(t, os.Remove(filepath.Join(dir, "logins.json")))
			}
			if testCase.prefs != "" {
				require.NoError(t, os.WriteFile(filepath.Join(dir, "prefs.js"), []byte(testCase.prefs+"\n"), 0o600))
			}

			out, err := extract(t, dir, category.Password)
			require.NoError(t, err)
			require.Empty(t, out.Failures)
			got := browsertest.Collected[record.Login](t, out)
			if testCase.wantDatabase {
				assert.Equal(t, loginsInDatabase, got)
				return
			}
			require.Len(t, got, 3)
			assert.Equal(t, "https://login.pw.firefox.test", got[0].URL)
		})
	}
}

func TestExtractPasswords_LoginsDBWithPrimaryPassword(t *testing.T) {
	dir := t.TempDir()
	password := []byte("hunter2")
	browsertest.WriteFirefoxPrimaryPasswordProfile(t, dir, testGlobalSalt, password, [][]byte{testGlobalSalt})
	browsertest.WriteFirefoxLoginsDB(t, dir, testGlobalSalt, password)
	require.NoError(t, os.Remove(filepath.Join(dir, "logins.json")))
	files := browsertest.FindFiles(t, dir, browser.Profile{}, FileSpecs()[category.Password])

	var opened browsertest.Collector
	require.NoError(t, Extract(context.Background(), category.Password, files, string(password), &opened))
	require.Empty(t, opened.Failures)
	assert.Equal(t, loginsInDatabase, browsertest.Collected[record.Login](t, &opened))

	var locked browsertest.Collector
	require.NoError(t, Extract(context.Background(), category.Password, files, "", &locked))
	require.Len(t, locked.Records, len(loginsInDatabase), "a login that stays encrypted is still listed")
	require.Len(t, locked.Failures, len(loginsInDatabase))
	require.ErrorIs(t, locked.Failures[0], ErrPrimaryPasswordRequired)
	assert.Empty(t, browsertest.Collected[record.Login](t, &locked)[0].Password)
}
