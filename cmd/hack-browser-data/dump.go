package main

import (
	"context"
	"errors"
	"os"

	"github.com/spf13/cobra"

	"github.com/moond4rk/hackbrowserdata/internal/app"
	"github.com/moond4rk/hackbrowserdata/internal/browser"
	"github.com/moond4rk/hackbrowserdata/internal/log"
)

func newDumpCommand() *cobra.Command {
	var (
		options       app.DumpOptions
		keychainFlags passwordFlags
		firefoxFlags  passwordFlags
		asJSON        bool
	)

	command := &cobra.Command{
		Use:   "dump",
		Short: "Extract and decrypt browser data (default command)",
		Example: `  hack-browser-data dump
  hack-browser-data dump -b chrome -c password,cookie
  hack-browser-data dump -b chrome,edge -f json -d output
  hack-browser-data dump -b chrome -p "/path/to/User Data/Profile 1"
  hack-browser-data dump -f cookie-editor
  hack-browser-data dump --zip
  hack-browser-data dump --json > summary.json`,
		PreRunE: func(*cobra.Command, []string) error { return checkProfilePath(options.Search) },
		RunE: func(command *cobra.Command, args []string) error {
			home, err := homeDir()
			if err != nil {
				return err
			}
			options.Search.HomeDir = home
			options.FirefoxPrimaryPassword, err = readFirefoxPassword(command.Context(), firefoxFlags, os.Stdin)
			if err != nil {
				return err
			}
			options.KeychainPasswordFunc = func(ctx context.Context) (string, error) {
				return readKeychainPassword(ctx, keychainFlags, os.Stdin)
			}
			summary, err := app.Dump(command.Context(), options)
			if err != nil {
				return err
			}
			giveToSudoUser(summary.Created...)
			if err := reportRun(command, summary, asJSON); err != nil {
				return err
			}
			if summary.DirCount == 0 {
				log.Warnf("%s", nothingFound("browsers", options.Search))
			}
			if needsFirefoxPassword(summary.Results) {
				log.Warnf("give Firefox's primary password with --firefox-pw or --firefox-pw-stdin to decrypt its logins")
			}
			return nil
		},
	}

	addBrowserFlags(command, browser.Supported(), &options.Search)
	addCategoryFlag(command, &options.Categories)
	addOutputFlags(command, &options.Output)
	command.Flags().BoolVar(&asJSON, "json", false, "print the run summary as JSON on stdout, not as a table")
	addPasswordFlags(command, &keychainFlags, "keychain-pw", "macOS keychain password")
	addPasswordFlags(command, &firefoxFlags, "firefox-pw", "Firefox primary password")
	command.MarkFlagsMutuallyExclusive("keychain-pw-stdin", "firefox-pw-stdin")

	return command
}

func needsFirefoxPassword(results []app.Result) bool {
	for _, result := range results {
		if errors.Is(result.Err, app.ErrFirefoxPasswordRequired) {
			return true
		}
	}
	return false
}
