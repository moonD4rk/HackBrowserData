package app

import (
	"errors"
	"fmt"
	"io/fs"
	"unicode/utf8"

	"github.com/moond4rk/hackbrowserdata/internal/browser/chromium"
	"github.com/moond4rk/hackbrowserdata/internal/log"
	"github.com/moond4rk/hackbrowserdata/internal/record"
)

type collector struct {
	browserName, profileName string
	records                  []record.Record
	losses                   []loss
	maxStorageValue          int
	countOnly                bool // no key was asked for, so a value that stays encrypted is no loss
}

// loss is one reason rows were not fully recovered, and how many it holds for: a missing key loses every row alike.
type loss struct {
	reason error
	rows   int
}

func (c *collector) Add(row record.Record, missing error) {
	row.SetBrowserAndProfile(c.browserName, c.profileName)
	capStorageValue(row, c.maxStorageValue)
	c.records = append(c.records, row)
	if missing != nil && !c.countOnly {
		c.countLoss(missing)
	}
}

func (c *collector) Fail(err error) { c.countLoss(err) }

func (c *collector) countLoss(reason error) {
	for i := range c.losses {
		if c.losses[i].reason.Error() == reason.Error() {
			c.losses[i].rows++
			return
		}
	}
	c.losses = append(c.losses, loss{reason: reason, rows: 1})
}

// capStorageValue replaces an over-long localStorage/sessionStorage value with a size marker; limit <= 0 keeps it whole.
func capStorageValue(row record.Record, limit int) {
	if limit <= 0 {
		return
	}
	switch stored := row.(type) {
	case *record.LocalStorage:
		if !stored.IsMeta {
			stored.Value = cappedValue(stored.Value, limit)
		}
	case *record.SessionStorage:
		if !stored.IsMeta {
			stored.Value = cappedValue(stored.Value, limit)
		}
	}
}

func cappedValue(value string, limit int) string {
	if count := utf8.RuneCountInString(value); count > limit {
		return fmt.Sprintf("value too long: %d chars (max %d, raise with --max-storage-value)", count, limit)
	}
	return value
}

// result takes data that turns out not to be there, as in an empty LevelDB directory, for absent. Losses alone are an
// error, and losses beside records partial.
func (c *collector) result(extraction Extraction, err error) Result {
	result := Result{Extraction: extraction, Records: len(c.records)}
	for _, current := range c.losses {
		result.NotRecovered += current.rows
		log.Debugf("%s/%s %s: %d not recovered: %v", c.browserName, c.profileName, extraction.Category, current.rows, current.reason)
	}
	switch {
	case err != nil && errors.Is(err, fs.ErrNotExist) && result.Records == 0:
		result.Outcome = OutcomeAbsent
	case c.countOnly && errors.Is(err, chromium.ErrNoMasterKey):
		result.Outcome = OutcomeEncrypted
	case err != nil:
		result.Outcome, result.Err = OutcomeError, err
	case result.NotRecovered > 0 && result.Records == 0:
		result.Outcome, result.Err = OutcomeError, c.losses[0].reason
	case result.NotRecovered > 0:
		result.Outcome, result.Err = OutcomePartial, c.losses[0].reason
	default:
		result.Outcome = OutcomeOK
	}
	return result
}
