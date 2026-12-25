package chromium

import (
	"context"

	"github.com/moond4rk/hackbrowserdata/internal/browser"
	"github.com/moond4rk/hackbrowserdata/internal/masterkey"
)

func RetrieveKeys(ctx context.Context, loginKeychain masterkey.LoginKeychain, dir browser.UserDataDir) masterkey.Retrieval {
	var retrieval masterkey.Retrieval
	key, err := masterkey.FindKeychainKey(ctx, loginKeychain, dir.Browser.Darwin.KeychainAccount)
	retrieval.Add(masterkey.V10, key, err)
	return retrieval
}
