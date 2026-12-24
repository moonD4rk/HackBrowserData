package app

import (
	"context"
	"fmt"

	"github.com/moond4rk/hackbrowserdata/internal/browser"
	"github.com/moond4rk/hackbrowserdata/internal/browser/chromium"
	"github.com/moond4rk/hackbrowserdata/internal/browser/firefox"
	"github.com/moond4rk/hackbrowserdata/internal/browser/safari"
	"github.com/moond4rk/hackbrowserdata/internal/category"
	"github.com/moond4rk/hackbrowserdata/internal/masterkey"
)

// findProfiles returns dir with its profiles. Like every function in this file, it dispatches on Base here because the
// base packages import browser.
func findProfiles(ctx context.Context, dir browser.UserDataDir) (browser.UserDataDir, error) {
	switch dir.Browser.Base {
	case browser.Chromium:
		return chromium.FindProfiles(dir)
	case browser.Firefox:
		return firefox.FindProfiles(dir)
	case browser.Safari:
		return safari.FindProfiles(ctx, dir)
	default:
		return browser.UserDataDir{}, fmt.Errorf("%s: no base package", dir.Browser.Name)
	}
}

// findUserDataDir returns the user data dir at path, or that of the profile at path, which then is its only one.
func findUserDataDir(ctx context.Context, targetBrowser browser.Browser, path string) (browser.UserDataDir, error) {
	switch targetBrowser.Base {
	case browser.Chromium:
		return chromium.FindUserDataDir(targetBrowser, path)
	case browser.Firefox:
		return firefox.FindUserDataDir(targetBrowser, path)
	case browser.Safari:
		return safari.FindUserDataDir(ctx, targetBrowser, path)
	default:
		return browser.UserDataDir{}, fmt.Errorf("%s: no base package", targetBrowser.Name)
	}
}

// lookupFileSpecs leaves out the categories that the profile's browser does not support.
func lookupFileSpecs(dir browser.UserDataDir, profile browser.Profile) map[category.Category][]browser.FileSpec {
	switch dir.Browser.Base {
	case browser.Chromium:
		return chromium.FileSpecs(dir)
	case browser.Firefox:
		return firefox.FileSpecs()
	case browser.Safari:
		return safari.FileSpecs(dir, profile)
	default:
		return nil
	}
}

// extract hands each base its own secret: Chromium the dir's master keys, Firefox the primary password, and Safari the
// login keychain.
func (r runner) extract(
	ctx context.Context, dir browser.UserDataDir, extraction Extraction, files []browser.CopiedFile, masterKeys masterkey.Set,
	out browser.Collector,
) error {
	switch dir.Browser.Base {
	case browser.Chromium:
		return chromium.Extract(ctx, dir, extraction.Category, files, masterKeys, out)
	case browser.Firefox:
		return firefox.Extract(ctx, extraction.Category, files, r.firefoxPrimaryPassword, out)
	case browser.Safari:
		return safari.Extract(ctx, dir, extraction.Profile, extraction.Category, files, r.loginKeychain, out)
	default:
		return fmt.Errorf("%s: no base package", dir.Browser.Name)
	}
}
