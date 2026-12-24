package browser

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"

	"github.com/moond4rk/hackbrowserdata/internal/record"
)

// Collector counts each row once: Add takes its record, and the reason when part of it is missing; Fail takes a row,
// or a whole file, that yields no record. No reason names a website, because users paste summaries and logs in issues.
type Collector interface {
	Add(row record.Record, missing error)
	Fail(err error)
}

// CheckJSON reports a damaged file once its records are out: gjson reads up to the damage and returns no error.
func CheckJSON(path string, data []byte) error {
	if !json.Valid(data) {
		return fmt.Errorf("%s: not valid JSON", filepath.Base(path))
	}
	return nil
}

// StripPath keeps a file error's cause alone, because the path to one website's data can name the website.
func StripPath(err error) error {
	var pathErr *fs.PathError
	if errors.As(err, &pathErr) {
		return pathErr.Err
	}
	return err
}
