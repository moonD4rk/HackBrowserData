package app

import (
	"context"
	"errors"
	"fmt"
	"io/fs"

	"github.com/moond4rk/hackbrowserdata/internal/browser"
	"github.com/moond4rk/hackbrowserdata/internal/browser/chromium"
	"github.com/moond4rk/hackbrowserdata/internal/category"
	"github.com/moond4rk/hackbrowserdata/internal/zipfile"
)

type ArchiveOptions struct {
	Search      SearchOptions // its Browsers from CrossHostBrowsers
	Categories  []category.Category
	ArchivePath string
}

// ArchiveSummary is what Archive found and wrote.
type ArchiveSummary struct {
	DirCount    int // user data dirs found
	EntryCount  int // files in the archive; 0 means none was written
	DirFailures []DirFailure
	Skipped     []Result // the extractions whose files could not be read or copied, which the archive therefore lacks
}

// Archive writes nothing when it finds no browser, or when none of their files could be copied.
func Archive(ctx context.Context, options ArchiveOptions) (ArchiveSummary, error) {
	if err := checkOutputFile(options.ArchivePath); err != nil {
		return ArchiveSummary{}, err
	}
	discovery, err := discover(ctx, options.Search)
	if err != nil {
		return ArchiveSummary{}, err
	}
	summary := ArchiveSummary{DirCount: len(discovery.Dirs), DirFailures: discovery.DirFailures}
	if summary.DirCount == 0 {
		return summary, nil
	}
	archive, err := zipfile.Create(options.ArchivePath)
	if err != nil {
		return ArchiveSummary{}, err
	}
	defer closeOrWarn(archive)
	for _, dir := range discovery.Dirs {
		if err := archiveDir(ctx, archive, dir, options.Categories, &summary); err != nil {
			return ArchiveSummary{}, fmt.Errorf("write archive %s: %w", options.ArchivePath, err)
		}
	}
	summary.EntryCount = archive.Count()
	if summary.EntryCount == 0 {
		return summary, nil
	}
	if err := archive.Commit(ctx); err != nil {
		return ArchiveSummary{}, fmt.Errorf("write archive %s: %w", options.ArchivePath, err)
	}
	return summary, nil
}

// archiveDir adds the dir's files to the archive under its ID, and what could not be read or copied to summary. Its
// copies are gone before the next dir's are made.
func archiveDir(
	ctx context.Context, archive *zipfile.Writer, dir browser.UserDataDir, categories []category.Category, summary *ArchiveSummary,
) error {
	plan := planExtractions(dir, categories)
	shared := findSharedFiles(dir)
	captured, err := captureFiles(ctx, dir, append(plan.files(), shared...))
	if err != nil {
		return err
	}
	defer captured.Close()

	for _, result := range plan.skipped {
		if result.Outcome == OutcomeError {
			summary.Skipped = append(summary.Skipped, result)
		}
	}
	reported := make(map[string]bool)
	for _, planned := range plan.extractions {
		var errs []error
		for _, file := range lookupCopies(captured, planned.files) {
			errs = append(errs, file.Err)
			reported[file.RelativePath] = true
		}
		if err := errors.Join(errs...); err != nil {
			summary.Skipped = append(summary.Skipped, Result{Extraction: planned.Extraction, Outcome: OutcomeError, Err: err})
		}
	}
	for _, file := range shared {
		_, err := captured.Lookup(file.RelativePath)
		if err != nil && !errors.Is(err, fs.ErrNotExist) && !reported[file.RelativePath] {
			summary.DirFailures = append(summary.DirFailures, DirFailure{DirID: dir.ID, Err: err})
		}
		reported[file.RelativePath] = true
	}
	return archive.AddDir(ctx, string(dir.ID), captured.Path)
}

// findSharedFiles returns what belongs to no category: Local State, and the marker by which restore finds each profile.
func findSharedFiles(dir browser.UserDataDir) []browser.FoundFile {
	var shared []browser.FoundFile
	for _, profile := range dir.Profiles {
		if files, err := browser.FindFiles(dir.Path, profile, chromium.SharedFileSpecs()); err == nil {
			shared = append(shared, files...)
		}
	}
	return shared
}
