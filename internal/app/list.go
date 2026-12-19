package app

import (
	"context"

	"github.com/moond4rk/hackbrowserdata/internal/browser"
	"github.com/moond4rk/hackbrowserdata/internal/category"
	"github.com/moond4rk/hackbrowserdata/internal/record"
)

// ListFlags are list's command-line values as cobra parsed them.
type ListFlags struct {
	Browser     string
	ProfilePath string
	Detail      bool
}

type ListOptions struct {
	Browsers    []browser.Browser
	ProfilePath string // -p, for the one browser in Browsers; "" when not given
	HomeDir     string
	Detail      bool
}

func ValidateList(flags ListFlags) (ListOptions, error) {
	browsers, err := parseBrowsers(flags.Browser)
	if err != nil {
		return ListOptions{}, err
	}
	profilePath, err := parseProfilePath(browsers, flags.ProfilePath)
	if err != nil {
		return ListOptions{}, err
	}
	home, err := homeDir()
	if err != nil {
		return ListOptions{}, err
	}
	return ListOptions{Browsers: browsers, ProfilePath: profilePath, HomeDir: home, Detail: flags.Detail}, nil
}

// List finds the browsers it is asked for. With Detail it also counts each profile's records, running every category
// with no key and the keychain locked, so counting never prompts.
func List(ctx context.Context, options ListOptions) (Discovery, Summary, error) {
	discovery := discover(ctx, options.Browsers, browser.DiscoverOptions{HomeDir: options.HomeDir, ProfilePath: options.ProfilePath})
	if !options.Detail || len(discovery.Dirs) == 0 {
		return discovery, Summary{}, nil
	}
	loginKeychain := newLoginKeychain(options.HomeDir, noPassword)
	counter := runner{keySource: noKeys{}, loginKeychain: loginKeychain, writer: discard{}}
	summary := counter.run(ctx, discovery, category.All())
	if summary.Err != nil {
		return Discovery{}, Summary{}, summary.Err
	}
	return discovery, summary, nil
}

type discard struct{}

func (discard) Write(category.Category, []record.Record) error { return nil }

// noPassword leaves the keychain locked, so counting never prompts.
func noPassword(context.Context) (string, error) { return "", nil }
