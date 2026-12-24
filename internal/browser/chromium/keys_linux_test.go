package chromium

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/moond4rk/hackbrowserdata/internal/browser"
	"github.com/moond4rk/hackbrowserdata/internal/masterkey"
)

// TestRetrieveKeys_WithoutKeyringOrWallet points D-Bus at a dead address: v10 still comes from the built-in password,
// v11 fails, and v12 (which most profiles lack) steps aside, so the version each key maps to is pinned.
func TestRetrieveKeys_WithoutKeyringOrWallet(t *testing.T) {
	t.Setenv("DBUS_SESSION_BUS_ADDRESS", "unix:path=/nonexistent/hbd-no-bus")
	dir := browser.UserDataDir{
		Browser: browser.Browser{
			Name: "chrome", Base: browser.Chromium,
			Linux: browser.Linux{KeyringLabel: "Chrome Safe Storage", PortalAppID: "com.google.Chrome"},
		},
		Path: t.TempDir(),
	}

	retrieval := RetrieveKeys(context.Background(), nil, dir)
	assert.Equal(t, masterkey.BuiltInKey(), retrieval.Keys[masterkey.V10], "v10 needs no keyring")
	require.ErrorContains(t, retrieval.Err, "v11", "v11 has no keyring or wallet to read")
	assert.NotContains(t, retrieval.Err.Error(), "v12", "a profile with no v12 value is no failure")
}

func TestPortalAppID(t *testing.T) {
	tests := []struct {
		name         string
		dirPath      string
		registeredID string
		want         string
	}{
		{name: "deb install uses the registered id", dirPath: "/home/u/.config/google-chrome", registeredID: "com.google.Chrome", want: "com.google.Chrome"},
		{
			// a Flatpak sandbox fixes the app id, so the path id wins over the table id and never falls back to it.
			name: "flatpak id overrides the registered id", registeredID: "org.chromium.Chromium",
			dirPath: "/home/u/.var/app/io.github.ungoogled_software.ungoogled_chromium/config/chromium",
			want:    "io.github.ungoogled_software.ungoogled_chromium",
		},
		{name: "no registered id leaves only the flatpak id", dirPath: "/home/u/.var/app/com.brave.Browser/config/BraveSoftware/Brave-Browser", want: "com.brave.Browser"},
		{name: "no portal id for a browser without one", dirPath: "/home/u/.config/microsoft-edge", want: ""},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			assert.Equal(t, testCase.want, portalAppID(testCase.dirPath, testCase.registeredID))
		})
	}
}
