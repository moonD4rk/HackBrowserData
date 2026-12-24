package app

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/moond4rk/hackbrowserdata/internal/masterkey"
)

type openKeychain struct{}

func (openKeychain) GenericPassword(context.Context, string) ([]byte, error) {
	return []byte("secret"), nil
}

// TestMachineKeys_UnreadableLocalState guards a fixed bug: macOS keeps no key in it, but not reading it lost every key.
func TestMachineKeys_UnreadableLocalState(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root reads it anyway")
	}
	chrome := chromeDir(t, "Default")
	touch(t, chrome.Path, "Local State")
	require.NoError(t, os.Chmod(filepath.Join(chrome.Path, "Local State"), 0))

	retrieval := machineKeys{retriever: masterkey.NewRetriever(openKeychain{})}.MasterKeys(context.Background(), chrome)
	require.NoError(t, retrieval.Err)
	assert.Contains(t, retrieval.Keys, masterkey.V10)
}
