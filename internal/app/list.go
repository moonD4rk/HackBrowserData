package app

import (
	"context"
	"errors"

	"github.com/moond4rk/hackbrowserdata/internal/browser/chromium"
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
	Search SearchOptions
	Detail bool
}

func ValidateList(flags ListFlags) (ListOptions, error) {
	search, err := parseSearch(flags.Browser, flags.ProfilePath)
	if err != nil {
		return ListOptions{}, err
	}
	return ListOptions{Search: search, Detail: flags.Detail}, nil
}

// RecordCount is how many records one profile holds in one category. It is counted with no key, so it says nothing of
// whether their values can be decrypted.
type RecordCount struct {
	Extraction
	Outcome Outcome // never OutcomePartial
	Records int     // leaves out what an encrypted file holds
	Err     error   // set when Outcome is OutcomeError
}

// List finds the browsers it is asked for. With Detail it also counts each profile's records, running every category
// with no key and the keychain locked, so counting never prompts.
func List(ctx context.Context, options ListOptions) (Discovery, []RecordCount, error) {
	discovery, err := discover(ctx, options.Search)
	if err != nil {
		return Discovery{}, nil, err
	}
	if !options.Detail || len(discovery.Dirs) == 0 {
		return discovery, nil, nil
	}
	loginKeychain := newLoginKeychain(options.Search.HomeDir, noPassword)
	counter := runner{keySource: noKeys{}, loginKeychain: loginKeychain, writer: discard{}}
	summary := counter.run(ctx, discovery, category.All())
	if summary.Err != nil {
		return Discovery{}, nil, summary.Err
	}
	return discovery, newRecordCounts(summary.Results), nil
}

// newRecordCounts drops what a keyless run reports about decryption: every encrypted value fails in it by design, and
// so does a file encrypted whole.
func newRecordCounts(results []Result) []RecordCount {
	counts := make([]RecordCount, len(results))
	for i, result := range results {
		outcome, err := result.Outcome, result.Err
		switch {
		case outcome == OutcomePartial:
			outcome = OutcomeOK
		case errors.Is(err, chromium.ErrNoMasterKey):
			outcome, err = OutcomeEncrypted, nil
		}
		counts[i] = RecordCount{Extraction: result.Extraction, Outcome: outcome, Records: result.Records, Err: err}
	}
	return counts
}

type discard struct{}

func (discard) Write(category.Category, []record.Record) error { return nil }

// noPassword leaves the keychain locked, so counting never prompts.
func noPassword(context.Context) (string, error) { return "", nil }
