package chromium

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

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
