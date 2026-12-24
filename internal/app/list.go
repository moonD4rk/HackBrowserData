package app

import (
	"context"

	"github.com/moond4rk/hackbrowserdata/internal/category"
	"github.com/moond4rk/hackbrowserdata/internal/keychain"
	"github.com/moond4rk/hackbrowserdata/internal/record"
)

type ListOptions struct {
	Search SearchOptions
	Detail bool
}

// List finds the browsers it is asked for. With Detail it also counts each profile's records, with no key and the
// keychain locked, so counting never prompts; its results say nothing of whether the values can be decrypted.
func List(ctx context.Context, options ListOptions) (Discovery, []Result, error) {
	discovery, err := discover(ctx, options.Search)
	if err != nil {
		return Discovery{}, nil, err
	}
	if !options.Detail || len(discovery.Dirs) == 0 {
		return discovery, nil, nil
	}
	loginKeychain := keychain.New(options.Search.HomeDir, noPassword)
	counter := runner{secrets: secrets{keySource: noKeys{}, loginKeychain: loginKeychain}, writer: discard{}, countOnly: true}
	summary := counter.run(ctx, discovery, category.All())
	if summary.Err != nil {
		return Discovery{}, nil, summary.Err
	}
	return discovery, summary.Results, nil
}

type discard struct{}

func (discard) Write(category.Category, []record.Record) error { return nil }

// noPassword leaves the keychain locked, so counting never prompts.
func noPassword(context.Context) (string, error) { return "", nil }
