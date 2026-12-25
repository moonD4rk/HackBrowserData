//go:build windows

package chromium

import (
	"bytes"
	"context"
	"encoding/base64"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/moond4rk/hackbrowserdata/internal/browser"
	"github.com/moond4rk/hackbrowserdata/internal/masterkey"
)

// TestRetrieveKeys_LocalStateUnreadable: a Local State that cannot be read fails once, not once per version.
func TestRetrieveKeys_LocalStateUnreadable(t *testing.T) {
	dir := browser.UserDataDir{Browser: testBrowser("chrome"), Path: filepath.Join(t.TempDir(), "absent")}

	retrieval := RetrieveKeys(context.Background(), nil, dir)
	require.Error(t, retrieval.Err)
	assert.Empty(t, retrieval.Keys)
	assert.NotContains(t, retrieval.Err.Error(), "v10", "the failure is reported once, not per version")
	assert.NotContains(t, retrieval.Err.Error(), "v20")
}

// TestRetrieveKeys_DPAPIKeyOnly: a readable Local State yields the v10 DPAPI key, and a browser with no elevator keeps
// no v20, which is no failure. Swapping the v10 and v20 providers would surface the key under the wrong version here.
func TestRetrieveKeys_DPAPIKeyOnly(t *testing.T) {
	key := bytes.Repeat([]byte{0x11}, 32)
	encrypted, err := encryptWithDPAPI(key)
	require.NoError(t, err)
	stored := base64.StdEncoding.EncodeToString(append([]byte("DPAPI"), encrypted...))

	dir := browser.UserDataDir{Browser: testBrowser("chrome"), Path: t.TempDir()}
	content := fmt.Sprintf(`{"os_crypt":{"encrypted_key":%q}}`, stored)
	require.NoError(t, os.WriteFile(filepath.Join(dir.Path, localState), []byte(content), 0o600))

	retrieval := RetrieveKeys(context.Background(), nil, dir)
	require.NoError(t, retrieval.Err)
	assert.Equal(t, key, retrieval.Keys[masterkey.V10], "v10 is the DPAPI key")
	assert.NotContains(t, retrieval.Keys, masterkey.V20, "no elevator means no v20, and that is no failure")
}
