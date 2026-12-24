package app

import (
	"github.com/moond4rk/hackbrowserdata/internal/browser"
	"github.com/moond4rk/hackbrowserdata/internal/category"
	"github.com/moond4rk/hackbrowserdata/internal/export"
)

// Extraction is plain data, so a Result prints as it is and list can key record counts by it.
type Extraction struct {
	DirID    browser.UserDataDirID
	Profile  browser.Profile
	Category category.Category
}

// Outcome is how one extraction ended. It starts at 1, so a result whose outcome was never set does not read as ok.
type Outcome int

const (
	OutcomeOK Outcome = iota + 1
	OutcomePartial
	OutcomeAbsent
	OutcomeUnsupported
	OutcomeEncrypted // list only: a file encrypted whole, which cannot be counted without its key
	OutcomeError
)

func (o Outcome) String() string {
	switch o {
	case OutcomeOK:
		return "ok"
	case OutcomePartial:
		return "partial"
	case OutcomeAbsent:
		return "absent"
	case OutcomeUnsupported:
		return "unsupported"
	case OutcomeEncrypted:
		return "encrypted"
	case OutcomeError:
		return "error"
	default:
		return "unset"
	}
}

// Result is one extraction's outcome.
type Result struct {
	Extraction
	Outcome  Outcome
	Records  int   // records emitted
	Failures int   // record-level problems reported
	Err      error // set when Outcome is OutcomeError
}

// DirFailure is a whole user data dir that could not be read, or whose master keys could not be retrieved.
type DirFailure struct {
	DirID browser.UserDataDirID
	Err   error
}

// Summary lists each dir's results in turn, what never ran before what ran, and the dirs that failed as a whole.
type Summary struct {
	Results     []Result
	DirFailures []DirFailure
	Exported    export.Listing // the files the run wrote; empty when nothing was exported
	KeychainErr error          // why the macOS login keychain stayed locked; nil when it opened or was never read
	OwnerErr    error          // why output written under sudo stayed root's; nil when it reached the user who ran sudo
	Err         error          // why the run ended early: it was stopped, or its output could not be written
}
