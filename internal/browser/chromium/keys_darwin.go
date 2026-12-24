package chromium

import (
	"context"

	"github.com/moond4rk/hackbrowserdata/internal/browser"
	"github.com/moond4rk/hackbrowserdata/internal/masterkey"
)

func RetrieveKeys(ctx context.Context, loginKeychain masterkey.LoginKeychain, dir browser.UserDataDir) masterkey.Retrieval {
	return masterkey.RetrieveAll(ctx, masterkey.Locator{SecretLabel: dir.Browser.Darwin.KeychainAccount, Keychain: loginKeychain})
}
