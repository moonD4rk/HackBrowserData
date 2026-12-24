package main

import (
	"fmt"
	"io"
	"path/filepath"
	"strconv"
	"strings"
	"text/tabwriter"

	"github.com/spf13/cobra"

	"github.com/moond4rk/hackbrowserdata/internal/app"
	"github.com/moond4rk/hackbrowserdata/internal/category"
	"github.com/moond4rk/hackbrowserdata/internal/export"
	"github.com/moond4rk/hackbrowserdata/internal/log"
	"github.com/moond4rk/hackbrowserdata/internal/sudo"
)

// reportRun prints what a dump or a restore did. A stopped run only lists the files it left: its summary is incomplete,
// and the stop itself may be what left the keychain locked.
func reportRun(command *cobra.Command, summary app.Summary, asJSON bool) error {
	stderr := command.ErrOrStderr()
	printExportedFiles(stderr, summary.Exported)
	if command.Context().Err() != nil {
		return summary.Err
	}
	if summary.KeychainErr != nil {
		log.Warnf("%v; values only it holds are listed as not recovered", summary.KeychainErr)
	}
	if asJSON {
		if err := writeJSON(command.OutOrStdout(), newSummaryJSON(summary)); err != nil {
			return err
		}
	} else {
		printSummary(stderr, summary.DirFailures, summary.KeyFailures, summary.Results)
	}
	return summary.Err
}

// printSummary prints nothing when there is nothing to list. It is not part of the output, so failing to print it never
// fails the run.
func printSummary(stderr io.Writer, dirFailures, keyFailures []app.DirFailure, results []app.Result) {
	if len(dirFailures)+len(keyFailures)+len(results) == 0 {
		return
	}
	table := tabwriter.NewWriter(stderr, 0, 0, 2, ' ', 0)
	fmt.Fprintln(table, "Browser\tProfile\tCategory\tResult\tRecords\tDetail")
	for _, failure := range dirFailures {
		fmt.Fprintf(table, "%s\t-\t-\t%s\t0\t%s\n", failure.DirID, app.OutcomeError, oneLine(failure.Err))
	}
	for _, failure := range keyFailures {
		fmt.Fprintf(table, "%s\t-\t-\t%s\t0\tmaster key retrieval: %s\n", failure.DirID, app.OutcomeError, oneLine(failure.Err))
	}
	for _, result := range results {
		fmt.Fprintf(table, "%s\t%s\t%s\t%s\t%d\t%s\n",
			result.DirID, result.Profile.Name, result.Category, result.Outcome, result.Records, resultDetail(result))
	}
	if err := table.Flush(); err != nil {
		log.Warnf("print summary: %v", err)
	}
}

func resultDetail(result app.Result) string {
	switch {
	case result.Outcome == app.OutcomePartial:
		return fmt.Sprintf("%d not recovered: %s", result.NotRecovered, oneLine(result.Err))
	case result.Err != nil:
		return oneLine(result.Err)
	default:
		return ""
	}
}

// oneLine keeps a joined error in its table cell: a line break would end the row and the columns after it.
func oneLine(err error) string {
	return strings.ReplaceAll(err.Error(), "\n", "; ")
}

// giveToSudoUser gives what a run under sudo created to the user who ran sudo. The output is complete either way.
func giveToSudoUser(created ...string) {
	if err := sudo.GiveBack(created...); err != nil {
		log.Warnf("%v; the output stays owned by root", err)
	}
}

// nothingFound names the -p directory when one was given, because then nowhere else was looked in.
func nothingFound(sought string, search app.SearchOptions) string {
	if search.ProfilePath != "" {
		return fmt.Sprintf("no %s profile data found in %s", search.Browsers[0].DisplayName, search.ProfilePath)
	}
	return "no " + sought + " found"
}

// printExportedFiles lists the files a run wrote, even when it stopped early, so the user finds what it left.
func printExportedFiles(stderr io.Writer, exported export.Listing) {
	if len(exported.Files) == 0 {
		return
	}
	fmt.Fprintln(stderr)
	log.Infof("Exported to %s/", exported.Dir)
	for _, file := range exported.Files {
		log.Infof("  %-24s %d entries", file.Name, file.Count)
	}
	if exported.ZipName != "" {
		log.Infof("Compressed: %s/%s", exported.Dir, exported.ZipName)
	}
}

func printProfiles(out io.Writer, discovery app.Discovery) error {
	table := tabwriter.NewWriter(out, 0, 0, 3, ' ', 0)
	fmt.Fprintln(table, "Browser\tProfile\tPath")
	for _, dir := range discovery.Dirs {
		for _, profile := range dir.Profiles {
			profilePath := filepath.Join(dir.Path, filepath.FromSlash(profile.RelativePath))
			fmt.Fprintf(table, "%s\t%s\t%s\n", dir.Browser.DisplayName, profile.Name, profilePath)
		}
	}
	return table.Flush()
}

// recordCount keeps 0 for a category that was read and holds nothing; the other outcomes have no count to show.
func recordCount(result app.Result) string {
	switch result.Outcome {
	case app.OutcomeOK, app.OutcomePartial:
		return strconv.Itoa(result.Records)
	case app.OutcomeEncrypted:
		return "?"
	case app.OutcomeUnsupported:
		return "n/a"
	case app.OutcomeError:
		return "error"
	default:
		return "-"
	}
}

func printRecordCounts(out io.Writer, discovery app.Discovery, results []app.Result) error {
	counted := make(map[app.Extraction]app.Result, len(results))
	for _, result := range results {
		counted[result.Extraction] = result
	}

	table := tabwriter.NewWriter(out, 0, 0, 3, ' ', 0)
	fmt.Fprint(table, "Browser\tProfile")
	for _, dataCategory := range category.All() {
		fmt.Fprintf(table, "\t%s", dataCategory.String())
	}
	fmt.Fprintln(table)
	for _, dir := range discovery.Dirs {
		for _, profile := range dir.Profiles {
			fmt.Fprintf(table, "%s\t%s", dir.Browser.DisplayName, profile.Name)
			for _, dataCategory := range category.All() {
				fmt.Fprintf(table, "\t%s", recordCount(counted[app.Extraction{DirID: dir.ID, Profile: profile, Category: dataCategory}]))
			}
			fmt.Fprintln(table)
		}
	}
	return table.Flush()
}
