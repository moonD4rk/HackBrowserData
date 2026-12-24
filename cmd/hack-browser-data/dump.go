package main

import (
	"os"

	"github.com/spf13/cobra"

	"github.com/moond4rk/hackbrowserdata/internal/app"
	"github.com/moond4rk/hackbrowserdata/internal/log"
)

func newDumpCommand() *cobra.Command {
	var (
		flags         app.DumpFlags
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
		RunE: func(command *cobra.Command, args []string) error {
			return runDump(command, flags, keychainFlags, firefoxFlags, asJSON)
		},
	}

	addBrowserFlags(command, &flags.Browser, &flags.ProfilePath)
	command.Flags().StringVarP(&flags.Categories, "category", "c", "all", "data categories (comma-separated): all|"+categoryNames())
	addOutputFlags(command, &flags.Output)
	command.Flags().BoolVar(&asJSON, "json", false, "print the run summary as JSON on stdout, not as a table")
	addPasswordFlags(command, &keychainFlags, "keychain-pw", "macOS keychain password")
	addPasswordFlags(command, &firefoxFlags, "firefox-pw", "Firefox primary password")
	command.MarkFlagsMutuallyExclusive("keychain-pw-stdin", "firefox-pw-stdin")

	return command
}

func runDump(command *cobra.Command, flags app.DumpFlags, keychainFlags, firefoxFlags passwordFlags, asJSON bool) error {
	ctx, stdout, stderr := command.Context(), command.OutOrStdout(), command.ErrOrStderr()
	options, err := app.ValidateDump(flags)
	if err != nil {
		return err
	}
	options.KeychainPasswordFunc = keychainPasswordFunc(keychainFlags, os.Stdin)
	if options.FirefoxPrimaryPassword, err = readFirefoxPassword(ctx, firefoxFlags, os.Stdin); err != nil {
		return err
	}
	discovery, summary, err := app.Dump(ctx, options)
	if err != nil {
		return err
	}
	if len(discovery.Dirs) == 0 {
		if err := reportEmptyRun(stdout, stderr, asJSON, discovery.DirFailures); err != nil {
			return err
		}
		log.Warnf("%s", nothingFound(options.Search.Browsers, options.Search.ProfilePath))
		return nil
	}
	// A stopped run says nothing of the keychain: the stop itself may be what left it locked.
	if summary.KeychainErr != nil && ctx.Err() == nil {
		log.Warnf("%v; values only it holds are listed as not recovered", summary.KeychainErr)
	}
	warnRootOwned(summary.OwnerErr)
	printExportedFiles(stderr, summary.Exported)
	return reportRun(ctx, stdout, stderr, asJSON, summary)
}
