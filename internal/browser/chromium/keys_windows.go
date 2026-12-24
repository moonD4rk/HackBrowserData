package chromium

import (
	"context"
	"fmt"

	"github.com/moond4rk/hackbrowserdata/internal/browser"
	"github.com/moond4rk/hackbrowserdata/internal/masterkey"
	"github.com/moond4rk/hackbrowserdata/internal/snapshot"
)

// RetrieveKeys fails once, not once per version, when it cannot read the copied Local State the keys live in.
func RetrieveKeys(ctx context.Context, _ masterkey.LoginKeychain, dir browser.UserDataDir) masterkey.Retrieval {
	captured, err := snapshot.Capture(ctx, dir.Path, []string{localState})
	if err != nil {
		return masterkey.Retrieval{Err: err}
	}
	defer captured.Close()
	path, err := captured.Lookup(localState)
	if err != nil {
		return masterkey.Retrieval{Err: fmt.Errorf("local state: %w", err)}
	}
	windows := dir.Browser.Windows
	var retrieval masterkey.Retrieval
	v10, err := masterkey.FindDPAPIKey(path)
	retrieval.Add(masterkey.V10, v10, err)
	v20, err := masterkey.FindAppBoundKey(path, windows.Executable, windows.ExecutableFallbacks, windows.ABE)
	retrieval.Add(masterkey.V20, v20, err)
	return retrieval
}
