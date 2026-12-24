package browsertest

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/moond4rk/hackbrowserdata/internal/record"
)

// Collector keeps what an extraction emits, so a test can read back its records and its record-level failures.
type Collector struct {
	Records  []record.Record
	Failures []error
}

func (c *Collector) Add(row record.Record, missing error) {
	c.Records = append(c.Records, row)
	if missing != nil {
		c.Fail(missing)
	}
}

func (c *Collector) Fail(err error) { c.Failures = append(c.Failures, err) }

// Collected fails the test on a record that is not a *T, so one extractor's output never passes for another's.
func Collected[T any](t testing.TB, collector *Collector) []T {
	t.Helper()
	got := make([]T, 0, len(collector.Records))
	for _, row := range collector.Records {
		value, ok := any(row).(*T)
		require.Truef(t, ok, "collected a %T, want *%T", row, *new(T))
		got = append(got, *value)
	}
	return got
}
