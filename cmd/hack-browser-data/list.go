package main

import (
	"strings"

	"github.com/spf13/cobra"

	"github.com/moond4rk/hackbrowserdata/internal/app"
	"github.com/moond4rk/hackbrowserdata/internal/browser"
	"github.com/moond4rk/hackbrowserdata/internal/log"
)

func newListCommand() *cobra.Command {
	var (
		options app.ListOptions
		asJSON  bool
	)

	command := &cobra.Command{
		Use:   "list",
		Short: "List detected browsers and profiles",
		Example: `  hack-browser-data list
  hack-browser-data list --detail
  hack-browser-data list -b chrome,firefox
  hack-browser-data list --detail --json`,
		PreRunE: func(*cobra.Command, []string) error { return checkProfilePath(options.Search) },
		RunE: func(command *cobra.Command, args []string) error {
			home, err := homeDir()
			if err != nil {
				return err
			}
			options.Search.HomeDir = home
			discovery, results, err := app.List(command.Context(), options)
			if err != nil {
				return err
			}
			for _, failure := range discovery.DirFailures {
				log.Warnf("%s: %s", failure.DirID, oneLine(failure.Err))
			}
			if asJSON {
				return writeJSON(command.OutOrStdout(), newListJSON(discovery, results))
			}
			if len(discovery.Dirs) == 0 {
				sentence := nothingFound("browsers", options.Search)
				command.Println(strings.ToUpper(sentence[:1]) + sentence[1:] + ".")
				return nil
			}
			if !options.Detail {
				return printProfiles(command.OutOrStdout(), discovery)
			}
			for _, result := range results {
				if result.Err != nil {
					log.Warnf("%s %s %s: %s", result.DirID, result.Profile.Name, result.Category, resultDetail(result))
				}
			}
			return printRecordCounts(command.OutOrStdout(), discovery, results)
		},
	}

	addBrowserFlags(command, browser.Supported(), &options.Search)
	command.Flags().BoolVar(&options.Detail, "detail", false, "show per-category entry counts")
	command.Flags().BoolVar(&asJSON, "json", false, "print the list as JSON, not as a table")
	return command
}
