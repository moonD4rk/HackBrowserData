package chromium

import (
	"context"

	"github.com/moond4rk/hackbrowserdata/internal/browser"
	"github.com/moond4rk/hackbrowserdata/internal/masterkey"
)

func RetrieveKeys(ctx context.Context, retriever *masterkey.Retriever, dir browser.UserDataDir) masterkey.Retrieval {
	return retriever.Retrieve(ctx, dir.Browser.Darwin.KeychainAccount)
}
