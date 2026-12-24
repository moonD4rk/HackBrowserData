package chromium

import (
	"context"
	"fmt"

	"github.com/moond4rk/hackbrowserdata/internal/browser"
	"github.com/moond4rk/hackbrowserdata/internal/masterkey"
	"github.com/moond4rk/hackbrowserdata/internal/snapshot"
)

// RetrieveKeys reads a copy of Local State, where a Windows browser keeps its keys encrypted.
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
	return masterkey.RetrieveAll(ctx, masterkey.Locator{
		LocalState: path, Executable: windows.Executable, ExecutableFallbacks: windows.ExecutableFallbacks, ABE: windows.ABE,
	})
}
