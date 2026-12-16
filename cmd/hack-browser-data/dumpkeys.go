package main

import (
	"os"

	"github.com/spf13/cobra"

	"github.com/moond4rk/hackbrowserdata/internal/app"
	"github.com/moond4rk/hackbrowserdata/internal/log"
)

func newDumpKeysCommand() *cobra.Command {
	var (
		flags         app.DumpKeysFlags
		keychainFlags passwordFlags
	)

	command := &cobra.Command{
		Use:   "dumpkeys",
		Short: "Export Chromium master keys as JSON for cross-host decryption",
		Example: `  hack-browser-data dumpkeys -o keys.json
  hack-browser-data dumpkeys -b chrome`,
		RunE: func(command *cobra.Command, args []string) error {
			options, err := app.ValidateDumpKeys(flags)
			if err != nil {
				return err
			}
			options.KeychainPasswordFunc = keychainPasswordFunc(keychainFlags, os.Stdin)
			summary, err := app.DumpKeys(command.Context(), options, command.OutOrStdout())
			if err != nil {
				return err
			}
			if summary.KeychainErr != nil {
				log.Warnf("%v; keys only it holds are missing from the key file", summary.KeychainErr)
			}
			warnRootOwned(summary.OwnerErr)
			log.Infof("Exported keys for %d vault(s)", summary.Vaults)
			return nil
		},
	}

	command.Flags().StringVarP(&flags.Browser, "browser", "b", "all", "target browser: all|"+browserNames())
	command.Flags().StringVarP(&flags.OutputPath, "output", "o", "", "output file (default: stdout)")
	addPasswordFlags(command, &keychainFlags, "keychain-pw", "macOS keychain password")

	return command
}
