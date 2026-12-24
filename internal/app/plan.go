package app

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/moond4rk/hackbrowserdata/internal/browser"
	"github.com/moond4rk/hackbrowserdata/internal/category"
	"github.com/moond4rk/hackbrowserdata/internal/snapshot"
)

// dirPlan is what a run does in one user data dir, decided from which files exist before anything is copied.
type dirPlan struct {
	extractions     []Extraction    // in output order
	files           []snapshot.File // what the extractions read, each listed once, and the key files when needed
	needsMasterKeys bool            // an extraction reads an encrypted file
	skipped         []Result        // one for each requested extraction that cannot run
}

func planExtractions(dir browser.UserDataDir, categories []category.Category) dirPlan {
	var plan dirPlan
	added := make(map[snapshot.File]bool)
	for _, profile := range dir.Profiles {
		for _, dataCategory := range categories {
			extraction := Extraction{DirID: dir.ID, Profile: profile, Category: dataCategory}
			sources, supported := lookupSources(dir, profile, dataCategory)
			if !supported {
				plan.skipped = append(plan.skipped, Result{Extraction: extraction, Outcome: OutcomeUnsupported})
				continue
			}
			located, present, err := locate(dir, profile, sources)
			switch {
			case err != nil:
				plan.skipped = append(plan.skipped, Result{Extraction: extraction, Outcome: OutcomeError, Err: err})
			case !present:
				plan.skipped = append(plan.skipped, Result{Extraction: extraction, Outcome: OutcomeAbsent})
			default:
				plan.extractions = append(plan.extractions, extraction)
				for _, source := range located {
					plan.files = appendNew(plan.files, added, snapshotFile(dir, profile, source))
					plan.needsMasterKeys = plan.needsMasterKeys || source.Encrypted
				}
			}
		}
	}
	if plan.needsMasterKeys {
		plan.files = appendNew(plan.files, added, keyFiles(dir)...)
	}
	return plan
}

func appendNew(files []snapshot.File, added map[snapshot.File]bool, more ...snapshot.File) []snapshot.File {
	for _, file := range more {
		if !added[file] {
			added[file] = true
			files = append(files, file)
		}
	}
	return files
}

// locate returns the candidate on disk of each source, and needs every required one. An extraction that reads no file
// always runs, and a required candidate that cannot be checked is an error, not absence.
func locate(dir browser.UserDataDir, profile browser.Profile, sources []browser.Source) ([]browser.Source, bool, error) {
	var located []browser.Source
	for _, source := range sources {
		expanded, err := source.Expand(dir.Path, profile)
		if err != nil {
			return nil, false, err
		}
		for _, source := range expanded {
			candidate, ok, err := firstOnDisk(dir, profile, source)
			switch {
			case err != nil:
				return nil, false, err
			case ok:
				located = append(located, candidate)
			case !source.Optional:
				return nil, false, nil
			}
		}
	}
	return located, len(located) > 0 || len(sources) == 0, nil
}

// keyFiles are what the dir's master keys are retrieved with; a missing one is left out, as retrieval may not need it.
func keyFiles(dir browser.UserDataDir) []snapshot.File {
	var dirItself browser.Profile // key files are the user data dir's own, so no profile places them
	var files []snapshot.File
	for _, source := range lookupKeySources(dir) {
		if candidate, ok, err := firstOnDisk(dir, dirItself, source); err == nil && ok {
			files = append(files, snapshotFile(dir, dirItself, candidate))
		}
	}
	return files
}

// firstOnDisk takes the source's candidates in the order it tries them. An optional one that cannot be checked counts:
// its copy then fails with the reason, and the extraction still reads its other files.
func firstOnDisk(dir browser.UserDataDir, profile browser.Profile, source browser.Source) (browser.Source, bool, error) {
	for _, candidate := range source.Candidates() {
		info, err := os.Stat(filepath.Join(dir.Path, filepath.FromSlash(candidate.DirRelativePath(profile))))
		switch {
		case err == nil && info.IsDir() == candidate.IsDir:
			return candidate, true, nil
		case err != nil && !errors.Is(err, fs.ErrNotExist):
			if source.Optional {
				return candidate, true, nil
			}
			return browser.Source{}, false, err
		}
	}
	return browser.Source{}, false, nil
}

func snapshotFile(dir browser.UserDataDir, profile browser.Profile, source browser.Source) snapshot.File {
	return snapshot.File{
		UserDataDirID: string(dir.ID), UserDataDirPath: dir.Path, RelativePath: source.DirRelativePath(profile), IsDir: source.IsDir,
	}
}
