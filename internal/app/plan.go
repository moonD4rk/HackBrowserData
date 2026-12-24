package app

import (
	"errors"
	"io/fs"

	"github.com/moond4rk/hackbrowserdata/internal/browser"
	"github.com/moond4rk/hackbrowserdata/internal/category"
)

// dirPlan is what a run does in one user data dir, decided from which files exist before anything is copied.
type dirPlan struct {
	extractions []plannedExtraction // in output order
	skipped     []Result            // one for each requested extraction that cannot run
}

type plannedExtraction struct {
	Extraction
	files []browser.FoundFile
}

func planExtractions(dir browser.UserDataDir, categories []category.Category) dirPlan {
	var plan dirPlan
	for _, profile := range dir.Profiles {
		profileSpecs := lookupFileSpecs(dir, profile)
		for _, dataCategory := range categories {
			extraction := Extraction{DirID: dir.ID, Profile: profile, Category: dataCategory}
			specs, supported := profileSpecs[dataCategory]
			if !supported {
				plan.skipped = append(plan.skipped, Result{Extraction: extraction, Outcome: OutcomeUnsupported})
				continue
			}
			files, err := browser.FindFiles(dir.Path, profile, specs)
			switch {
			case errors.Is(err, fs.ErrNotExist):
				plan.skipped = append(plan.skipped, Result{Extraction: extraction, Outcome: OutcomeAbsent})
			case err != nil:
				plan.skipped = append(plan.skipped, Result{Extraction: extraction, Outcome: OutcomeError, Err: err})
			default:
				plan.extractions = append(plan.extractions, plannedExtraction{Extraction: extraction, files: files})
			}
		}
	}
	return plan
}

// files lists what the plan needs copied. A file that several extractions read is listed for each of them.
func (p dirPlan) files() []browser.FoundFile {
	var files []browser.FoundFile
	for _, planned := range p.extractions {
		files = append(files, planned.files...)
	}
	return files
}

func (p dirPlan) needsMasterKeys() bool {
	for _, file := range p.files() {
		if file.Encrypted {
			return true
		}
	}
	return false
}
