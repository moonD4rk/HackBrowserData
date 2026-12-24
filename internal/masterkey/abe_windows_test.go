//go:build windows

package masterkey

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

// TestFindAppBoundKey_StepsAside: the two states with no v20 key are not failures. A browser with no elevator is not
// app-bound, and a Local State without an app-bound key predates v20.
func TestFindAppBoundKey_StepsAside(t *testing.T) {
	elevator := &ABEElevator{
		CLSID: "{708860E0-F641-4611-8895-7D867DD3675B}",
		IIDs:  []string{"{463ABECF-410D-407F-8AF5-0DF35A005CC8}"},
		Slot:  5,
	}

	t.Run("a browser without an elevator is not app-bound", func(t *testing.T) {
		_, err := FindAppBoundKey(filepath.Join(t.TempDir(), "Local State"), "chrome.exe", nil, nil)
		require.ErrorIs(t, err, errNotApplicable)
	})

	t.Run("a Local State without an app-bound key predates v20", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "Local State")
		require.NoError(t, os.WriteFile(path, []byte(`{"os_crypt":{}}`), 0o600))
		_, err := FindAppBoundKey(path, "chrome.exe", nil, elevator)
		require.ErrorIs(t, err, errNotApplicable)
	})
}
