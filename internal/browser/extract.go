package browser

import (
	"encoding/json"
	"fmt"
	"path/filepath"

	"github.com/moond4rk/hackbrowserdata/internal/record"
)

// Collector sets every record's Browser and Profile; Fail reports a bad record and the extraction goes on.
type Collector interface {
	Add(row record.Record)
	Fail(err error)
}

// CheckJSON reports a damaged file once its records are out: gjson reads up to the damage and returns no error.
func CheckJSON(path string, data []byte) error {
	if !json.Valid(data) {
		return fmt.Errorf("%s: not valid JSON", filepath.Base(path))
	}
	return nil
}
