//go:build windows

package masterkey

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/moond4rk/hackbrowserdata/internal/abe"
)

// TestFindAppBoundKey_StepsAside: the two states with no v20 key are not failures. A browser with no ABE is
// not app-bound, and a Local State without an app-bound key predates v20.
func TestFindAppBoundKey_StepsAside(t *testing.T) {
	installation := &abe.Installation{
		ExecutableName: "chrome.exe",
		Elevator: abe.Elevator{
			CLSID: "{708860E0-F641-4611-8895-7D867DD3675B}",
			IIDs:  []string{"{463ABECF-410D-407F-8AF5-0DF35A005CC8}"},
			Slot:  5,
		},
	}

	t.Run("a browser without ABE is not app-bound", func(t *testing.T) {
		_, err := FindAppBoundKey(context.Background(), filepath.Join(t.TempDir(), "Local State"), nil)
		require.ErrorIs(t, err, errNotApplicable)
	})

	t.Run("a Local State without an app-bound key predates v20", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "Local State")
		require.NoError(t, os.WriteFile(path, []byte(`{"os_crypt":{}}`), 0o600))
		_, err := FindAppBoundKey(context.Background(), path, installation)
		require.ErrorIs(t, err, errNotApplicable)
	})
}
