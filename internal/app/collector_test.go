package app

import (
	"errors"
	"fmt"
	"io/fs"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/moond4rk/hackbrowserdata/internal/browser"
	"github.com/moond4rk/hackbrowserdata/internal/browser/chromium"
	"github.com/moond4rk/hackbrowserdata/internal/category"
	"github.com/moond4rk/hackbrowserdata/internal/record"
)

// TestCollectorResult_CountOnly guards a fixed bug: list took a row it could not read for a value it had no key for.
func TestCollectorResult_CountOnly(t *testing.T) {
	noKey := fmt.Errorf("Bookmarks: %w", chromium.ErrNoMasterKey)
	unreadable := errors.New("sql: Scan error")
	recordCollector := &collector{countOnly: true}
	recordCollector.Add(&record.Cookie{}, noKey)
	assert.Equal(t, Result{Outcome: OutcomeOK, Records: 1}, recordCollector.result(Extraction{}, nil))
	assert.Equal(t, Result{Outcome: OutcomeEncrypted, Records: 1}, recordCollector.result(Extraction{}, noKey))

	recordCollector.Fail(unreadable)
	assert.Equal(t, Result{Outcome: OutcomePartial, Records: 1, NotRecovered: 1, Err: unreadable}, recordCollector.result(Extraction{}, nil))
}

func TestCollectorResult(t *testing.T) {
	notDecrypted, otherReason := errors.New("value not decrypted"), errors.New("no key")
	corrupt := errors.New("corrupt")
	gone := fmt.Errorf("History: %w", fs.ErrNotExist)
	extraction := Extraction{DirID: "chrome", Profile: browser.Profile{Name: "Default", RelativePath: "Default"}, Category: category.Cookie}
	tests := []struct {
		name     string
		complete int     // records added whole
		missing  []error // records added with a part missing
		lost     []error // rows without a record
		err      error
		want     Result
	}{
		{name: "an empty file is ok, not absent", want: Result{Outcome: OutcomeOK}},
		{name: "records", complete: 2, want: Result{Outcome: OutcomeOK, Records: 2}},
		{
			name: "a record with a part missing counts once", complete: 1, missing: []error{notDecrypted},
			want: Result{Outcome: OutcomePartial, Records: 2, NotRecovered: 1, Err: notDecrypted},
		},
		{
			name: "a partial result gives its first reason", missing: []error{otherReason, notDecrypted}, lost: []error{notDecrypted},
			want: Result{Outcome: OutcomePartial, Records: 2, NotRecovered: 3, Err: otherReason},
		},
		{
			name: "losses and no record", lost: []error{notDecrypted, notDecrypted},
			want: Result{Outcome: OutcomeError, NotRecovered: 2, Err: notDecrypted},
		},
		{name: "a failed extraction", err: corrupt, want: Result{Outcome: OutcomeError, Err: corrupt}},
		{name: "a failed extraction keeps its records", complete: 1, err: corrupt, want: Result{Outcome: OutcomeError, Records: 1, Err: corrupt}},
		{name: "a file that vanished after planning", err: gone, want: Result{Outcome: OutcomeAbsent}},
		{name: "a file gone after records were read", complete: 1, err: gone, want: Result{Outcome: OutcomeError, Records: 1, Err: gone}},
	}
	for _, testCase := range tests {
		recordCollector := &collector{}
		for i := 0; i < testCase.complete; i++ {
			recordCollector.Add(&record.Cookie{}, nil)
		}
		for _, reason := range testCase.missing {
			recordCollector.Add(&record.Cookie{}, reason)
		}
		for _, reason := range testCase.lost {
			recordCollector.Fail(reason)
		}

		testCase.want.Extraction = extraction
		assert.Equal(t, testCase.want, recordCollector.result(extraction, testCase.err), testCase.name)
	}
}
