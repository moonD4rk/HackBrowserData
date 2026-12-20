package masterkey

import (
	"context"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestKWalletLiveDaemon reads a real wallet entry over the session bus instead of a fake. Run it on a
// session whose kwalletd already holds the entry: KWALLET_E2E=1 KWALLET_E2E_WANT=<secret> go test -run Live
func TestKWalletLiveDaemon(t *testing.T) {
	if os.Getenv("KWALLET_E2E") != "1" {
		t.Skip("set KWALLET_E2E=1 to run against a real kwalletd")
	}
	want := os.Getenv("KWALLET_E2E_WANT")
	got, err := kwalletRetriever{}.Retrieve(context.Background(), Locator{SecretLabel: "Chrome Safe Storage"})
	require.NoError(t, err)
	assert.Equal(t, linuxParams.deriveKey([]byte(want)), got)
}
