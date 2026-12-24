package main

import (
	"errors"

	"github.com/spf13/cobra"

	"github.com/moond4rk/hackbrowserdata/internal/app"
	"github.com/moond4rk/hackbrowserdata/internal/log"
)

func newArchiveCommand() *cobra.Command {
	var flags app.ArchiveFlags

	command := &cobra.Command{
		Use:   "archive",
		Short: "Pack decryption-relevant profile files into a zip for cross-host restore",
		Example: `  hack-browser-data archive
  hack-browser-data archive -b chrome -c cookie -o chrome-cookies.zip`,
		RunE: func(command *cobra.Command, args []string) error {
			options, err := app.ValidateArchive(flags)
			if err != nil {
				return err
			}
			discovery, summary, err := app.Archive(command.Context(), options)
			if err != nil {
				return err
			}
			printFailures(command.ErrOrStderr(), summary.DirFailures, summary.Skipped)
			if len(discovery.Dirs) == 0 {
				log.Warnf("%s", nothingFound(options.Search.Browsers, options.Search.ProfilePath))
				return nil
			}
			if summary.Entries == 0 {
				return errors.New("no decryption-relevant files found to archive")
			}
			warnRootOwned(summary.OwnerErr)
			log.Infof("Archived %d entries to %s", summary.Entries, options.ArchivePath)
			return nil
		},
	}

	addBrowserFlags(command, &flags.Browser, &flags.ProfilePath)
	command.Flags().StringVarP(&flags.Categories, "category", "c", "all", "data categories (comma-separated): all|"+categoryNames())
	command.Flags().StringVarP(&flags.OutputPath, "output", "o", "browser-data.zip", "output archive of decryption-relevant browser files")

	return command
}
