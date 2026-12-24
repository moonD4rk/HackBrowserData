package main

import (
	"context"
	"errors"
	"os"

	"github.com/spf13/cobra"

	"github.com/moond4rk/hackbrowserdata/internal/app"
	"github.com/moond4rk/hackbrowserdata/internal/log"
)

func newDumpKeysCommand() *cobra.Command {
	var (
		options       app.DumpKeysOptions
		keychainFlags passwordFlags
	)

	command := &cobra.Command{
		Use:   "dumpkeys",
		Short: "Export Chromium master keys as JSON for cross-host decryption",
		Example: `  hack-browser-data dumpkeys -o keys.json
  hack-browser-data dumpkeys -b chrome`,
		PreRunE: func(*cobra.Command, []string) error { return checkProfilePath(options.Search) },
		RunE: func(command *cobra.Command, args []string) error {
			home, err := homeDir()
			if err != nil {
				return err
			}
			options.Search.HomeDir = home
			options.KeychainPasswordFunc = func(ctx context.Context) (string, error) {
				return readKeychainPassword(ctx, keychainFlags, os.Stdin)
			}
			summary, err := app.DumpKeys(command.Context(), options, command.OutOrStdout())
			if err != nil {
				return err
			}
			printSummary(command.ErrOrStderr(), summary.DirFailures, summary.KeyFailures, nil)
			if summary.DirCount == 0 {
				log.Warnf("%s", nothingFound("Chromium-based browsers", options.Search))
				return nil
			}
			if summary.KeychainErr != nil {
				log.Warnf("%v; keys only it holds are missing from the key file", summary.KeychainErr)
			}
			if summary.VaultCount == 0 {
				return errors.New("no Chromium master keys found to export")
			}
			if options.OutputPath != "" {
				giveToSudoUser(options.OutputPath)
			}
			log.Infof("Exported keys for %d vault(s)", summary.VaultCount)
			return nil
		},
	}

	addBrowserFlags(command, app.CrossHostBrowsers(), &options.Search)
	command.Flags().StringVarP(&options.OutputPath, "output", "o", "", "output file (default: stdout)")
	addPasswordFlags(command, &keychainFlags, "keychain-pw", "macOS keychain password")

	return command
}
