package chromium

import (
	"context"
	"path/filepath"
	"strings"

	"github.com/moond4rk/hackbrowserdata/internal/browser"
	"github.com/moond4rk/hackbrowserdata/internal/masterkey"
)

func RetrieveKeys(ctx context.Context, _ masterkey.LoginKeychain, dir browser.UserDataDir) masterkey.Retrieval {
	linux := dir.Browser.Linux
	return masterkey.RetrieveAll(ctx, masterkey.Locator{
		SecretLabel: linux.KeyringLabel, PortalAppID: portalAppID(dir.Path, linux.PortalAppID),
	})
}

// portalAppID is the v12 app id for a dir: a Flatpak install's id is fixed by its sandbox, taken from the
// .var/app/<id>/ path, so it wins outright; otherwise the browser's registered id applies.
func portalAppID(dirPath, registeredID string) string {
	if flatpak := flatpakAppID(dirPath); flatpak != "" {
		return flatpak
	}
	return registeredID
}

// flatpakAppID returns the Flatpak application id in a path like ".../.var/app/<id>/config/...", or "" if absent.
func flatpakAppID(dirPath string) string {
	_, after, found := strings.Cut(filepath.ToSlash(dirPath), ".var/app/")
	if !found {
		return ""
	}
	id, _, _ := strings.Cut(after, "/")
	return id
}
