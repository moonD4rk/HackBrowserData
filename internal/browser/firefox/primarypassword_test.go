package firefox

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"

	"github.com/moond4rk/hackbrowserdata/internal/browser/browsertest"
)

func TestSelectPassword_PrimaryPassword(t *testing.T) {
	globalSalt := bytes.Repeat([]byte("moond4rk"), 3)
	const password = "hunter2"
	key4 := &key4DB{globalSalt: globalSalt, passwordCheck: browsertest.EncryptFirefoxPasswordCheck(t, globalSalt, []byte(password))}

	selected, err := key4.selectPassword([]byte(password))
	require.NoError(t, err)
	assert.Equal(t, []byte(password), selected, "the right primary password is selected")

	_, err = key4.selectPassword(nil)
	require.ErrorIs(t, err, ErrPrimaryPasswordRequired, "a protected profile with no password asks for one")

	_, err = key4.selectPassword([]byte("wrong"))
	require.ErrorIs(t, err, errPrimaryPasswordWrong, "a wrong password is reported as wrong")
}

func TestSelectPassword_NoPrimaryPassword(t *testing.T) {
	globalSalt := bytes.Repeat([]byte("moond4rk"), 3)
	key4 := &key4DB{globalSalt: globalSalt, passwordCheck: browsertest.EncryptFirefoxPasswordCheck(t, globalSalt, nil)}

	selected, err := key4.selectPassword([]byte("hunter2"))
	require.NoError(t, err)
	assert.Nil(t, selected, "the empty password fits, so a given one is not used")
}

func TestSelectPassword_CorruptCheck(t *testing.T) {
	// A password check that will not parse is a corrupt DB, not a wrong or missing password.
	key4 := &key4DB{globalSalt: []byte("salt"), passwordCheck: []byte("not a valid pbe blob")}
	_, err := key4.selectPassword([]byte("whatever"))
	require.Error(t, err)
	require.NotErrorIs(t, err, ErrPrimaryPasswordRequired)
	require.NotErrorIs(t, err, errPrimaryPasswordWrong)
}

func TestRetrieveMasterKey_PrimaryPassword(t *testing.T) {
	dir := t.TempDir()
	globalSalt := bytes.Repeat([]byte("16-byte-salt-abc"), 3) // NSS's 48-byte salt for a newly set primary password
	password := []byte("hunter2")
	masterKey := []byte("firefox-pw-master-key-24")
	browsertest.WriteFirefoxPrimaryPasswordProfile(t, dir, globalSalt, password, [][]byte{masterKey})
	key4 := filepath.Join(dir, "key4.db")
	data, err := os.ReadFile(filepath.Join(dir, "logins.json"))
	require.NoError(t, err)
	logins := gjson.GetBytes(data, "logins").Array()

	got, err := retrieveMasterKey(context.Background(), key4, logins, password)
	require.NoError(t, err)
	assert.Equal(t, masterKey, got, "the right password recovers the master key")

	_, err = retrieveMasterKey(context.Background(), key4, logins, nil)
	require.ErrorIs(t, err, ErrPrimaryPasswordRequired, "a protected profile with no password asks for one")

	_, err = retrieveMasterKey(context.Background(), key4, logins, []byte("wrong"))
	require.ErrorIs(t, err, errPrimaryPasswordWrong, "a wrong password is reported as wrong")
}
