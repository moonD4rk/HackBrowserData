package main

import (
	"os"

	"github.com/spf13/cobra"

	"github.com/moond4rk/hackbrowserdata/internal/app"
	"github.com/moond4rk/hackbrowserdata/internal/log"
)

func newRestoreCommand() *cobra.Command {
	var (
		flags  app.RestoreFlags
		asJSON bool
	)

	command := &cobra.Command{
		Use:   "restore",
		Short: "Decrypt copied profile data using exported master keys",
		Example: `  hack-browser-data restore --keys keys.json --data-zip data.zip
  hack-browser-data restore --keys keys.json --data-dir ./data -b chrome -c cookie
  hack-browser-data restore --keys keys.json --data-dir ./chrome-userdata -b chrome
  ssh origin "hack-browser-data dumpkeys" | hack-browser-data restore --keys - --data-zip data.zip`,
		RunE: func(command *cobra.Command, args []string) error {
			return runRestore(command, flags, asJSON)
		},
	}

	command.Flags().StringVar(&flags.KeyFile, "keys", "", "keys file from dumpkeys (use - for stdin)")
	command.Flags().StringVar(&flags.DataDir, "data-dir", "", "copied profile data dir (archive layout, or one browser's User Data with -b)")
	command.Flags().StringVar(&flags.DataZip, "data-zip", "", "zip produced by the archive command (alternative to --data-dir)")
	command.Flags().StringVarP(&flags.Browser, "browser", "b", "", "restore only these browsers (comma-separated), each a vault in --keys")
	command.Flags().StringVarP(&flags.Categories, "category", "c", "all", "data categories (comma-separated): all|"+categoryNames())
	addOutputFlags(command, &flags.Output)
	command.Flags().BoolVar(&asJSON, "json", false, "print the run summary as JSON on stdout, not as a table")

	_ = command.MarkFlagRequired("keys")
	command.MarkFlagsMutuallyExclusive("data-dir", "data-zip")

	return command
}

func runRestore(command *cobra.Command, flags app.RestoreFlags, asJSON bool) error {
	ctx, stdout, stderr := command.Context(), command.OutOrStdout(), command.ErrOrStderr()
	options, err := app.ValidateRestore(flags, os.Stdin)
	if err != nil {
		return err
	}
	discovery, summary, err := app.Restore(ctx, options)
	if err != nil {
		return err
	}
	if len(discovery.Dirs) == 0 {
		if err := reportEmptyRun(stdout, stderr, asJSON, discovery.DirFailures); err != nil {
			return err
		}
		log.Warnf("no browsers to restore from the supplied keys and data")
		return nil
	}
	warnRootOwned(summary.OwnerErr)
	printExportedFiles(stderr, summary.Exported)
	return reportRun(ctx, stdout, stderr, asJSON, summary)
}
