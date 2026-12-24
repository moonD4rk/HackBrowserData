package main

import (
	"errors"

	"github.com/spf13/cobra"

	"github.com/moond4rk/hackbrowserdata/internal/app"
	"github.com/moond4rk/hackbrowserdata/internal/log"
)

func newArchiveCommand() *cobra.Command {
	var options app.ArchiveOptions

	command := &cobra.Command{
		Use:   "archive",
		Short: "Pack Chromium profile files into a zip for cross-host restore",
		Example: `  hack-browser-data archive
  hack-browser-data archive -b chrome -c cookie -o chrome-cookies.zip`,
		PreRunE: func(*cobra.Command, []string) error { return checkProfilePath(options.Search) },
		RunE: func(command *cobra.Command, args []string) error {
			home, err := homeDir()
			if err != nil {
				return err
			}
			options.Search.HomeDir = home
			summary, err := app.Archive(command.Context(), options)
			if err != nil {
				return err
			}
			printSummary(command.ErrOrStderr(), summary.DirFailures, nil, summary.Skipped)
			if summary.DirCount == 0 {
				log.Warnf("%s", nothingFound("Chromium-based browsers", options.Search))
				return nil
			}
			if summary.EntryCount == 0 {
				return errors.New("no files found to archive")
			}
			giveToSudoUser(options.ArchivePath)
			log.Infof("Archived %d entries to %s", summary.EntryCount, options.ArchivePath)
			return nil
		},
	}

	addBrowserFlags(command, app.CrossHostBrowsers(), &options.Search)
	addCategoryFlag(command, &options.Categories)
	command.Flags().StringVarP(&options.ArchivePath, "output", "o", "browser-data.zip", "output archive")

	return command
}
