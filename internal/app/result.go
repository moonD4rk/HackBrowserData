package app

import (
	"github.com/moond4rk/hackbrowserdata/internal/browser"
	"github.com/moond4rk/hackbrowserdata/internal/browser/firefox"
	"github.com/moond4rk/hackbrowserdata/internal/category"
	"github.com/moond4rk/hackbrowserdata/internal/export"
)

// Extraction is one category from one profile of one user data dir, the unit that a run plans, reads and reports.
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
	Outcome      Outcome
	Records      int   // records emitted
	NotRecovered int   // rows, or whole files, lost or missing a part; each counts once, and list counts only the lost
	Err          error // why it failed, or the first reason a partial one lost something
}

// DirFailure is why a user data dir could not be read, or its master keys not retrieved.
type DirFailure struct {
	DirID browser.UserDataDirID
	Err   error
}

// ErrFirefoxPasswordRequired is in the Err of a result whose Firefox profile is protected when no password was given.
var ErrFirefoxPasswordRequired = firefox.ErrPrimaryPasswordRequired

// Summary lists each dir's results in turn, what never ran before what ran.
type Summary struct {
	DirCount    int // user data dirs found; 0 means nothing ran and nothing was created
	Results     []Result
	DirFailures []DirFailure   // the dirs that could not be read
	KeyFailures []DirFailure   // the dirs with a master key that could not be retrieved; what needs none still exports
	Exported    export.Listing // the files the run wrote; empty when nothing was exported
	Created     []string       // every path the run made and left: the output files, the zip, and the directories for them
	KeychainErr error          // why the macOS login keychain stayed locked; nil when it opened or was never read
	Err         error          // why the run ended early: it was stopped, or its output could not be written
}
