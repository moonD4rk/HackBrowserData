package main

import (
	"github.com/spf13/cobra"

	"github.com/moond4rk/hackbrowserdata/internal/app"
	"github.com/moond4rk/hackbrowserdata/internal/log"
)

func newRestoreCommand() *cobra.Command {
	var (
		options app.RestoreOptions
		asJSON  bool
	)

	command := &cobra.Command{
		Use:   "restore",
		Short: "Decrypt copied profile data using exported master keys",
		Example: `  hack-browser-data restore --keys keys.json --data-zip data.zip
  hack-browser-data restore --keys keys.json --data-dir ./data -b chrome -c cookie
  hack-browser-data restore --keys keys.json --data-dir ./chrome-userdata -b chrome
  ssh origin "hack-browser-data dumpkeys" | hack-browser-data restore --keys - --data-zip data.zip`,
		RunE: func(command *cobra.Command, args []string) error {
			summary, err := app.Restore(command.Context(), options, command.InOrStdin())
			if err != nil {
				return err
			}
			giveToSudoUser(summary.Created...)
			if err := reportRun(command, summary, asJSON); err != nil {
				return err
			}
			if summary.DirCount == 0 {
				log.Warnf("no browsers to restore from the supplied keys and data")
			}
			return nil
		},
	}

	command.Flags().StringVar(&options.KeyFilePath, "keys", "", "keys file from dumpkeys (use - for stdin)")
	command.Flags().StringVar(&options.DataDir, "data-dir", "", "copied profile data dir (archive layout, or one browser's User Data with -b)")
	command.Flags().StringVar(&options.DataZip, "data-zip", "", "zip produced by the archive command (alternative to --data-dir)")
	command.Flags().VarP(newParsedFlag(&options.BrowserNames, parseBrowserNames, ""), "browser", "b",
		"restore only these browsers (comma-separated), each a vault in --keys")
	addCategoryFlag(command, &options.Categories)
	addOutputFlags(command, &options.Output)
	command.Flags().BoolVar(&asJSON, "json", false, "print the run summary as JSON on stdout, not as a table")

	_ = command.MarkFlagRequired("keys")
	command.MarkFlagsOneRequired("data-dir", "data-zip")
	command.MarkFlagsMutuallyExclusive("data-dir", "data-zip")

	return command
}
