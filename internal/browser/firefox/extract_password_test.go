package firefox

import (
	"bytes"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"io/fs"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"

	"github.com/moond4rk/hackbrowserdata/internal/browser/browsertest"
	"github.com/moond4rk/hackbrowserdata/internal/category"
	"github.com/moond4rk/hackbrowserdata/internal/record"
)

// loginPBEHex is from crypto's credentialPBETestCases: it decrypts to "Hello, World!" with globalSalt = "moond4rk" * 3.
const loginPBEHex = "303b0410f8000000000000000000000000000001301506092a864886f70d010503040830313233343536370410fe968b6565149114ea688defd6683e45"

var testGlobalSalt = bytes.Repeat([]byte("moond4rk"), 3) // 24 bytes

func loginPBEBase64(t *testing.T) string {
	t.Helper()
	raw, err := hex.DecodeString(loginPBEHex)
	require.NoError(t, err)
	return base64.StdEncoding.EncodeToString(raw)
}

func TestDecryptLogins(t *testing.T) {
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
	decryptLogins(gjson.Get(json, "logins").Array(), testGlobalSalt, &out)
	got := browsertest.Collected[record.Login](t, &out)
	require.Len(t, got, 1)

	assert.Equal(t, "Hello, World!", got[0].Username)
	assert.Equal(t, "Hello, World!", got[0].Password)
	assert.Equal(t, "https://example.com/login", got[0].URL)
	assert.False(t, got[0].CreatedAt.IsZero())
}

func TestDecryptLogins_FormSubmitURLFallback(t *testing.T) {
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
	decryptLogins(gjson.Get(json, "logins").Array(), testGlobalSalt, &out)
	got := browsertest.Collected[record.Login](t, &out)
	require.Len(t, got, 1)
	assert.Equal(t, "https://fallback.com", got[0].URL)
}

func TestDecryptLogins_DecryptFailureKeepsEntry(t *testing.T) {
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
	decryptLogins(gjson.Get(json, "logins").Array(), testGlobalSalt, &out)
	got := browsertest.Collected[record.Login](t, &out)
	require.Len(t, got, 1)
	assert.Equal(t, "https://bad.com", got[0].URL)
	assert.Empty(t, got[0].Username)
	assert.Empty(t, got[0].Password)
	assert.Len(t, out.Failures, 2)
}

// TestExtractPasswords_WithoutKeyStore exports empty secrets without key4.db; a legacy-cipher login once panicked.
func TestExtractPasswords_WithoutKeyStore(t *testing.T) {
	encodedLogin := loginPBEBase64(t)
	logins := createTestJSON(t, "logins.json", fmt.Sprintf(`{"logins": [{"hostname": "https://a.test",
		"encryptedUsername": %q, "encryptedPassword": %q, "timeCreated": 1700000000000}]}`, encodedLogin, encodedLogin))
	captured := profileP(snapshotOf(t, map[string]string{"p/logins.json": logins}))

	var out browsertest.Collector
	require.NoError(t, extractors[category.Password].extract(captured, "", &out))
	got := browsertest.Collected[record.Login](t, &out)
	require.Len(t, got, 1)
	assert.Equal(t, "https://a.test", got[0].URL)
	assert.Empty(t, got[0].Username)
	assert.Empty(t, got[0].Password)
	require.Len(t, out.Failures, 3)
	assert.ErrorIs(t, out.Failures[0], fs.ErrNotExist)
}

// TestExtractPasswords_NoLoginsNeverReadsTheKey leaves key4.db unread without logins, so an unreadable one is harmless.
func TestExtractPasswords_NoLoginsNeverReadsTheKey(t *testing.T) {
	captured := profileP(snapshotOf(t, map[string]string{
		"p/logins.json": createTestJSON(t, "logins.json", `{"logins": []}`),
		"p/key4.db":     createTestJSON(t, "key4.db", "not a database"),
	}))

	var out browsertest.Collector
	require.NoError(t, extractors[category.Password].extract(captured, "", &out))
	assert.Empty(t, out.Records)
	assert.Empty(t, out.Failures)
}
