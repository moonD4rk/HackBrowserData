package app

import (
	"context"
	"errors"

	"github.com/moond4rk/hackbrowserdata/internal/browser"
	"github.com/moond4rk/hackbrowserdata/internal/browser/safari"
	"github.com/moond4rk/hackbrowserdata/internal/category"
	"github.com/moond4rk/hackbrowserdata/internal/export"
	"github.com/moond4rk/hackbrowserdata/internal/log"
	"github.com/moond4rk/hackbrowserdata/internal/masterkey"
	"github.com/moond4rk/hackbrowserdata/internal/record"
	"github.com/moond4rk/hackbrowserdata/internal/snapshot"
)

type recordWriter interface {
	Write(dataCategory category.Category, records []record.Record) error
}

// secrets are what a run decrypts with, one for each base.
type secrets struct {
	keySource              keySource            // Chromium: each dir's master keys
	firefoxPrimaryPassword string               // Firefox
	loginKeychain          safari.LoginKeychain // Safari
}

// runner is what every user data dir of one run shares.
type runner struct {
	secrets
	writer          recordWriter
	maxStorageValue int
	countOnly       bool // for list, which prints no progress and leaves encrypted values as they are
}

// runExport writes what the run extracts to the output dir.
func runExport(
	ctx context.Context, discovery Discovery, categories []category.Category, runSecrets secrets, output OutputOptions,
) Summary {
	writer := export.NewWriter(output.Dir, output.Format)
	exporter := runner{secrets: runSecrets, writer: writer, maxStorageValue: output.MaxStorageValue}
	summary := exporter.run(ctx, discovery, categories)
	summary.Err = errors.Join(summary.Err, writer.Close())
	if output.Zip && summary.Err == nil {
		summary.Err = writer.Zip(ctx)
	}
	summary.Exported, summary.Created = writer.Listing(), writer.Created()
	return summary
}

// run handles one user data dir at a time, so at most one dir's copies are on disk. It ends at the first error, keeping
// what ran before it.
func (r runner) run(ctx context.Context, discovery Discovery, categories []category.Category) Summary {
	summary := Summary{DirCount: len(discovery.Dirs), DirFailures: discovery.DirFailures}
	for _, dir := range discovery.Dirs {
		if err := r.runDir(ctx, dir, categories, &summary); err != nil {
			summary.Err = err
			break
		}
	}
	return summary
}

// runDir adds what came of the dir to summary. Its error ends the run.
func (r runner) runDir(ctx context.Context, dir browser.UserDataDir, categories []category.Category, summary *Summary) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	plan := planExtractions(dir, categories)
	summary.Results = append(summary.Results, plan.skipped...)
	if len(plan.extractions) == 0 {
		return nil
	}
	if !r.countOnly {
		log.Infof("Extracting %s...", dir.Browser.DisplayName)
	}

	captured, err := captureFiles(ctx, dir, plan.files())
	if err != nil {
		if ctx.Err() != nil {
			return err
		}
		summary.Results = append(summary.Results, errorResults(plan.extractions, err)...)
		return nil
	}
	defer captured.Close()

	var masterKeys masterkey.Set
	if plan.needsMasterKeys() {
		retrieval := r.keySource.MasterKeys(ctx, dir)
		masterKeys = retrieval.Keys
		if retrieval.Err != nil {
			summary.KeyFailures = append(summary.KeyFailures, DirFailure{DirID: dir.ID, Err: retrieval.Err})
		}
	}
	for _, planned := range plan.extractions {
		if err := ctx.Err(); err != nil {
			return err
		}
		result, err := r.runExtraction(ctx, dir, planned, captured, masterKeys)
		if err != nil {
			summary.Results = append(summary.Results, Result{Extraction: planned.Extraction, Outcome: OutcomeError, Err: err})
			return err
		}
		summary.Results = append(summary.Results, result)
	}
	return nil
}

// runExtraction exports the records emitted before an extraction failed, but none of one that was stopped. Its error
// stops the run.
func (r runner) runExtraction(
	ctx context.Context, dir browser.UserDataDir, planned plannedExtraction, captured *snapshot.Snapshot, masterKeys masterkey.Set,
) (Result, error) {
	files := lookupCopies(captured, planned.files)
	if len(files) == 0 && len(planned.files) > 0 {
		return Result{Extraction: planned.Extraction, Outcome: OutcomeAbsent}, nil
	}
	recordCollector := &collector{
		browserName: dir.Browser.DisplayName, profileName: planned.Profile.Name,
		maxStorageValue: r.maxStorageValue, countOnly: r.countOnly,
	}
	err := r.extract(ctx, dir, planned.Extraction, files, masterKeys, recordCollector)
	if ctxErr := ctx.Err(); ctxErr != nil {
		return Result{}, ctxErr
	}
	if writeErr := r.writer.Write(planned.Category, recordCollector.records); writeErr != nil {
		return Result{}, writeErr
	}
	return recordCollector.result(planned.Extraction, err), nil
}

func errorResults(extractions []plannedExtraction, err error) []Result {
	results := make([]Result, len(extractions))
	for i, planned := range extractions {
		results[i] = Result{Extraction: planned.Extraction, Outcome: OutcomeError, Err: err}
	}
	return results
}
