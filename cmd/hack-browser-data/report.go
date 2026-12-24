package main

import (
	"context"
	"fmt"
	"io"
	"path/filepath"
	"strconv"
	"strings"
	"text/tabwriter"

	"github.com/moond4rk/hackbrowserdata/internal/app"
	"github.com/moond4rk/hackbrowserdata/internal/browser"
	"github.com/moond4rk/hackbrowserdata/internal/category"
	"github.com/moond4rk/hackbrowserdata/internal/export"
	"github.com/moond4rk/hackbrowserdata/internal/log"
)

// reportEmptyRun reports a run that found nothing to read, which leaves only the browsers that could not be read to show.
func reportEmptyRun(stdout, stderr io.Writer, asJSON bool, dirFailures []app.DirFailure) error {
	if asJSON {
		return writeJSON(stdout, newSummaryJSON(app.Summary{DirFailures: dirFailures}))
	}
	printFailures(stderr, dirFailures, nil)
	return nil
}

// reportRun reports a run that read at least one browser. A stopped run prints no summary: what it holds is incomplete.
func reportRun(ctx context.Context, stdout, stderr io.Writer, asJSON bool, summary app.Summary) error {
	if ctx.Err() == nil {
		if asJSON {
			if err := writeJSON(stdout, newSummaryJSON(summary)); err != nil {
				return err
			}
		} else {
			printSummary(stderr, summary)
		}
	}
	return summary.Err
}

// printSummary is not part of the output, so failing to print it never fails the run.
func printSummary(stderr io.Writer, summary app.Summary) {
	table := tabwriter.NewWriter(stderr, 0, 0, 2, ' ', 0)
	fmt.Fprintln(table, "Browser\tProfile\tCategory\tResult\tRecords\tDetail")
	for _, failure := range summary.DirFailures {
		fmt.Fprintf(table, "%s\t-\t-\t%s\t0\t%s\n", failure.DirID, app.OutcomeError, oneLine(failure.Err))
	}
	for _, result := range summary.Results {
		fmt.Fprintf(table, "%s\t%s\t%s\t%s\t%d\t%s\n",
			result.DirID, result.Profile.Name, result.Category, result.Outcome, result.Records, resultDetail(result))
	}
	if err := table.Flush(); err != nil {
		log.Warnf("print summary: %v", err)
	}
}

func resultDetail(result app.Result) string {
	switch {
	case result.Err != nil:
		return oneLine(result.Err)
	case result.Failures > 0:
		return fmt.Sprintf("%d not recovered", result.Failures)
	default:
		return ""
	}
}

// oneLine keeps a joined error in its table cell: a line break would end the row and the columns after it.
func oneLine(err error) string {
	return strings.ReplaceAll(err.Error(), "\n", "; ")
}

// warnRootOwned says why a run under sudo could not give its output to the user who ran sudo; the output is complete.
func warnRootOwned(err error) {
	if err != nil {
		log.Warnf("%v; the output stays owned by root", err)
	}
}

// nothingFound names the -p directory when one was given, because then nowhere else was looked in.
func nothingFound(browsers []browser.Browser, profilePath string) string {
	if profilePath != "" {
		return fmt.Sprintf("no %s profile data found in %s", browsers[0].DisplayName, profilePath)
	}
	return "no browsers found"
}

// printFailures lists what a run could not read in the summary's own rows, and prints nothing when it read everything.
func printFailures(stderr io.Writer, dirFailures []app.DirFailure, skipped []app.Result) {
	if len(dirFailures)+len(skipped) > 0 {
		printSummary(stderr, app.Summary{DirFailures: dirFailures, Results: skipped})
	}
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
func recordCount(count app.RecordCount) string {
	switch count.Outcome {
	case app.OutcomeOK:
		return strconv.Itoa(count.Records)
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

func printRecordCounts(out io.Writer, discovery app.Discovery, counts []app.RecordCount) error {
	counted := make(map[app.Extraction]app.RecordCount, len(counts))
	for _, count := range counts {
		counted[count.Extraction] = count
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
