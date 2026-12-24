package app

import (
	"context"
	"errors"
	"fmt"
	"io/fs"

	"github.com/moond4rk/hackbrowserdata/internal/browser"
	"github.com/moond4rk/hackbrowserdata/internal/browser/chromium"
	"github.com/moond4rk/hackbrowserdata/internal/category"
	"github.com/moond4rk/hackbrowserdata/internal/sudo"
	"github.com/moond4rk/hackbrowserdata/internal/zipfile"
)

// ArchiveFlags are archive's command-line values as cobra parsed them.
type ArchiveFlags struct {
	Browser     string
	ProfilePath string
	Categories  string
	OutputPath  string
}

type ArchiveOptions struct {
	Search      SearchOptions
	Categories  []category.Category
	ArchivePath string
	Owner       *sudo.User // who ran sudo and is given the archive; nil outside sudo
}

// ValidateArchive takes no keychain password: an archive copies files and reads no secret.
func ValidateArchive(flags ArchiveFlags) (ArchiveOptions, error) {
	search, err := parseSearch(flags.Browser, flags.ProfilePath)
	if err != nil {
		return ArchiveOptions{}, err
	}
	categories, err := parseCategories(flags.Categories)
	if err != nil {
		return ArchiveOptions{}, err
	}
	if err := checkOutputFile(flags.OutputPath); err != nil {
		return ArchiveOptions{}, err
	}
	return ArchiveOptions{Search: search, Categories: categories, ArchivePath: flags.OutputPath, Owner: sudo.Invoker()}, nil
}

// ArchiveSummary is what Archive reports about the archive it wrote.
type ArchiveSummary struct {
	Entries     int // files in the archive; 0 means no archive was written
	DirFailures []DirFailure
	Skipped     []Result // the extractions whose files could not be read or copied, which the archive therefore lacks
	OwnerErr    error    // why an archive written under sudo stayed root's; nil when it reached the user who ran sudo
}

// Archive writes nothing when its Discovery has no dirs, or when none of their files could be copied.
func Archive(ctx context.Context, options ArchiveOptions) (Discovery, ArchiveSummary, error) {
	discovery, err := discover(ctx, options.Search)
	if err != nil {
		return Discovery{}, ArchiveSummary{}, err
	}
	summary := ArchiveSummary{DirFailures: discovery.DirFailures}
	if len(discovery.Dirs) == 0 {
		return discovery, summary, nil
	}
	archive, err := zipfile.Create(options.ArchivePath)
	if err != nil {
		return Discovery{}, ArchiveSummary{}, err
	}
	defer closeOrWarn(archive)
	for _, dir := range discovery.Dirs {
		if dir.Browser.Base != browser.Chromium {
			continue
		}
		if err := archiveDir(ctx, archive, dir, options.Categories, &summary); err != nil {
			return Discovery{}, ArchiveSummary{}, fmt.Errorf("write archive %s: %w", options.ArchivePath, err)
		}
	}
	summary.Entries = archive.Count()
	if summary.Entries == 0 {
		return discovery, summary, nil
	}
	if err := archive.Commit(ctx); err != nil {
		return Discovery{}, ArchiveSummary{}, fmt.Errorf("write archive %s: %w", options.ArchivePath, err)
	}
	summary.OwnerErr = options.Owner.Chown(options.ArchivePath)
	return discovery, summary, nil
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
