package app

import (
	"context"
	"fmt"

	"github.com/moond4rk/hackbrowserdata/internal/browser"
	"github.com/moond4rk/hackbrowserdata/internal/browser/chromium"
	"github.com/moond4rk/hackbrowserdata/internal/category"
	"github.com/moond4rk/hackbrowserdata/internal/log"
	"github.com/moond4rk/hackbrowserdata/internal/snapshot"
	"github.com/moond4rk/hackbrowserdata/internal/sudo"
)

// ArchiveFlags are archive's command-line values as cobra parsed them.
type ArchiveFlags struct {
	Browser     string
	ProfilePath string
	Categories  string
	OutputPath  string
}

type ArchiveOptions struct {
	Browsers    []browser.Browser
	ProfilePath string // -p, for the one browser in Browsers; "" when not given
	HomeDir     string
	Categories  []category.Category
	ArchivePath string
	Owner       *sudo.User // who ran sudo and is given the archive; nil outside sudo
}

// ValidateArchive takes no keychain password: an archive copies files and reads no secret.
func ValidateArchive(flags ArchiveFlags) (ArchiveOptions, error) {
	browsers, err := parseBrowsers(flags.Browser)
	if err != nil {
		return ArchiveOptions{}, err
	}
	profilePath, err := parseProfilePath(browsers, flags.ProfilePath)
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
	home, err := homeDir()
	if err != nil {
		return ArchiveOptions{}, err
	}
	return ArchiveOptions{
		Browsers: browsers, ProfilePath: profilePath, HomeDir: home, Categories: categories,
		ArchivePath: flags.OutputPath, Owner: sudo.Invoker(),
	}, nil
}

// ArchiveSummary is what Archive reports about the archive it wrote.
type ArchiveSummary struct {
	Entries  int      // files and directories captured; 0 means no archive was written
	Skipped  []Result // the extractions whose files could not be read, which the archive therefore lacks
	OwnerErr error    // why an archive written under sudo stayed root's; nil when it reached the user who ran sudo
}

// Archive writes nothing when its Discovery has no dirs, or when none of their files could be captured.
func Archive(ctx context.Context, options ArchiveOptions) (Discovery, ArchiveSummary, error) {
	discovery := discover(ctx, options.Browsers, browser.DiscoverOptions{HomeDir: options.HomeDir, ProfilePath: options.ProfilePath})
	if len(discovery.Dirs) == 0 {
		return discovery, ArchiveSummary{}, nil
	}
	var dirs []browser.UserDataDir
	for _, dir := range discovery.Dirs {
		if dir.Browser.Base == browser.Chromium {
			dirs = append(dirs, dir)
		}
	}
	files, skipped := archiveFiles(dirs, options.Categories)

	root, err := snapshot.NewRoot()
	if err != nil {
		return Discovery{}, ArchiveSummary{}, err
	}
	defer closeRoot(root)
	if err := root.Capture(ctx, files); err != nil {
		return Discovery{}, ArchiveSummary{}, err
	}
	summary := ArchiveSummary{Entries: countCaptured(root, files), Skipped: skipped}
	if summary.Entries == 0 {
		return discovery, summary, nil
	}
	if err := root.Zip(options.ArchivePath); err != nil {
		return Discovery{}, ArchiveSummary{}, fmt.Errorf("write archive %s: %w", options.ArchivePath, err)
	}
	summary.OwnerErr = options.Owner.Chown(options.ArchivePath)
	return discovery, summary, nil
}

func archiveFiles(dirs []browser.UserDataDir, categories []category.Category) (files []snapshot.File, skipped []Result) {
	added := make(map[snapshot.File]bool)
	for _, dir := range dirs {
		for _, profile := range dir.Profiles {
			for _, source := range chromium.ArchiveSources() {
				if file, ok, err := firstOnDisk(dir, source.DirRelativePaths(profile), source.IsDir); err == nil && ok {
					files = appendNew(files, added, file)
				}
			}
		}
		_, categoryFiles, unplanned := planExtractions(dir, categories)
		files = appendNew(files, added, categoryFiles...)
		for _, result := range unplanned {
			if result.Outcome == OutcomeError {
				skipped = append(skipped, result)
			}
		}
	}
	return files, skipped
}

// countCaptured counts the files that reached the snapshot, reporting each one whose copy failed.
func countCaptured(root *snapshot.Root, files []snapshot.File) int {
	fileCount := 0
	for _, file := range files {
		if _, err := root.Snapshot(file.UserDataDirID).Path(file.RelativePath); err != nil {
			log.Warnf("archive: acquire %s/%s: %v", file.UserDataDirID, file.RelativePath, err)
			continue
		}
		fileCount++
	}
	return fileCount
}
