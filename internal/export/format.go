package export

import (
	"fmt"
	"io"

	"github.com/moond4rk/hackbrowserdata/internal/category"
	"github.com/moond4rk/hackbrowserdata/internal/record"
)

// Format defaults to JSON at its zero value, as -f does.
type Format int

const (
	JSON Format = iota
	CSV
	CookieEditor
)

// formats is in the order the -f help lists them.
var formats = []Format{CSV, JSON, CookieEditor}

// String gives the -f values, so its values cannot change.
func (f Format) String() string {
	switch f {
	case JSON:
		return "json"
	case CSV:
		return "csv"
	case CookieEditor:
		return "cookie-editor"
	default:
		return "unknown"
	}
}

func FormatNames() []string {
	names := make([]string, len(formats))
	for i, format := range formats {
		names[i] = format.String()
	}
	return names
}

func ParseFormat(value string) (Format, error) {
	for _, format := range formats {
		if format.String() == value {
			return format, nil
		}
	}
	return 0, fmt.Errorf("unsupported format: %s", value)
}

func (f Format) ext() string {
	if f == CSV {
		return "csv"
	}
	return "json"
}

// encoder writes one category's file; it frames the document itself so that every Write can append to it.
type encoder interface {
	encode(row record.Record) error
	end() error
}

func newEncoder(writer io.Writer, format Format, dataCategory category.Category) encoder {
	switch {
	case format == CSV:
		return newCSVEncoder(writer)
	case format == CookieEditor && dataCategory == category.Cookie:
		return &jsonEncoder{writer: writer, convert: toCookieEditor}
	default:
		return &jsonEncoder{writer: writer, escapeHTML: true}
	}
}
