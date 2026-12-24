package main

import (
	"strings"

	"github.com/spf13/cobra"

	"github.com/moond4rk/hackbrowserdata/internal/app"
	"github.com/moond4rk/hackbrowserdata/internal/log"
)

func newListCommand() *cobra.Command {
	var (
		flags  app.ListFlags
		asJSON bool
	)

	command := &cobra.Command{
		Use:   "list",
		Short: "List detected browsers and profiles",
		Example: `  hack-browser-data list
  hack-browser-data list --detail
  hack-browser-data list -b chrome,firefox
  hack-browser-data list --detail --json`,
		RunE: func(command *cobra.Command, args []string) error {
			options, err := app.ValidateList(flags)
			if err != nil {
				return err
			}
			discovery, counts, err := app.List(command.Context(), options)
			if err != nil {
				return err
			}
			for _, failure := range discovery.DirFailures {
				log.Warnf("%s: %v", failure.DirID, failure.Err)
			}
			if asJSON {
				return writeJSON(command.OutOrStdout(), newListJSON(discovery, counts))
			}
			if len(discovery.Dirs) == 0 {
				sentence := nothingFound(options.Search.Browsers, options.Search.ProfilePath)
				command.Println(strings.ToUpper(sentence[:1]) + sentence[1:] + ".")
				return nil
			}
			if !options.Detail {
				return printProfiles(command.OutOrStdout(), discovery)
			}
			for _, count := range counts {
				if count.Err != nil {
					log.Warnf("%s %s %s: %s", count.DirID, count.Profile.Name, count.Category, oneLine(count.Err))
				}
			}
			return printRecordCounts(command.OutOrStdout(), discovery, counts)
		},
	}

	addBrowserFlags(command, &flags.Browser, &flags.ProfilePath)
	command.Flags().BoolVar(&flags.Detail, "detail", false, "show per-category entry counts")
	command.Flags().BoolVar(&asJSON, "json", false, "print the list as JSON, not as a table")
	return command
}
