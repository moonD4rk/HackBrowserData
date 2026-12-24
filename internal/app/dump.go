package app

import (
	"context"

	"github.com/moond4rk/hackbrowserdata/internal/category"
	"github.com/moond4rk/hackbrowserdata/internal/keychain"
)

// DumpFlags are dump's command-line values as cobra parsed them.
type DumpFlags struct {
	Browser     string
	ProfilePath string
	Categories  string
	Output      OutputFlags
}

type DumpOptions struct {
	Search     SearchOptions
	Categories []category.Category
	Output     OutputOptions
	// The caller sets both passwords once ValidateDump passes, so a bad flag never consumes stdin.
	// KeychainPasswordFunc runs when the macOS login keychain first opens; "" leaves it locked. Other systems ignore it.
	KeychainPasswordFunc   keychain.PasswordFunc
	FirefoxPrimaryPassword string
}

// ValidateDump checks every flag before any browser or secret is touched, so a bad flag fails fast.
func ValidateDump(flags DumpFlags) (DumpOptions, error) {
	search, err := parseSearch(flags.Browser, flags.ProfilePath)
	if err != nil {
		return DumpOptions{}, err
	}
	categories, err := parseCategories(flags.Categories)
	if err != nil {
		return DumpOptions{}, err
	}
	output, err := parseOutput(flags.Output)
	if err != nil {
		return DumpOptions{}, err
	}
	return DumpOptions{Search: search, Categories: categories, Output: output}, nil
}

// Dump exports what it finds on this machine, retrieving each dir's master keys here. A Discovery without dirs means
// nothing ran and nothing was created. An error means the run never started; one that ended early sets Summary.Err.
func Dump(ctx context.Context, options DumpOptions) (Discovery, Summary, error) {
	discovery, err := discover(ctx, options.Search)
	if err != nil {
		return Discovery{}, Summary{}, err
	}
	if len(discovery.Dirs) == 0 {
		return discovery, Summary{}, nil
	}
	loginKeychain := newLoginKeychain(options.Search.HomeDir, options.KeychainPasswordFunc)
	fromMachine := runner{
		keySource:              machineKeys{loginKeychain: loginKeychain},
		firefoxPrimaryPassword: options.FirefoxPrimaryPassword,
		loginKeychain:          loginKeychain,
	}
	summary, err := fromMachine.export(ctx, discovery, options.Categories, options.Output)
	if err != nil {
		return Discovery{}, Summary{}, err
	}
	summary.KeychainErr = keychainErr(loginKeychain)
	return discovery, summary, nil
}
