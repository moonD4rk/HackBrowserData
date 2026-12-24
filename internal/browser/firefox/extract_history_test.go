package firefox

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/moond4rk/hackbrowserdata/internal/browser/browsertest"
	"github.com/moond4rk/hackbrowserdata/internal/record"
)

func setupMozHistoryDB(t *testing.T) string {
	t.Helper()
	return createTestDB(t, "places.sqlite", []string{mozPlacesSchema},
		insertMozPlace(1, "https://github.com", "GitHub", 100, 1700000000000000),
		insertMozPlace(2, "https://go.dev", "Go", 50, 1710000000000000),
		insertMozPlace(3, "https://example.com", "Example", 200, 1690000000000000),
	)
}

func TestExtractHistory(t *testing.T) {
	path := setupMozHistoryDB(t)

	var out browsertest.Collector
	err := extractHistory(context.Background(), path, &out)
	got := browsertest.Collected[record.History](t, &out)
	require.NoError(t, err)
	require.Len(t, got, 3)

	// Rows keep the database's order; the exporter sorts them.
	assert.Equal(t, 100, got[0].VisitCount)
	assert.Equal(t, 50, got[1].VisitCount)
	assert.Equal(t, 200, got[2].VisitCount)

	assert.Equal(t, "https://go.dev", got[1].URL)
	assert.Equal(t, "Go", got[1].Title)
	assert.False(t, got[1].LastVisit.IsZero())
}

func TestExtractHistory_NullFields(t *testing.T) {
	path := createTestDB(t, "places.sqlite", []string{mozPlacesSchema},
		// last_visit_date=NULL, title=NULL — COALESCE should handle
		`INSERT INTO moz_places (id, url, visit_count, rev_host, guid, url_hash)
		 VALUES (1, 'https://null.test', 1, '', 'g1', 0)`,
	)

	var out browsertest.Collector
	err := extractHistory(context.Background(), path, &out)
	got := browsertest.Collected[record.History](t, &out)
	require.NoError(t, err)
	require.Len(t, got, 1)
	assert.Equal(t, "https://null.test", got[0].URL)
	assert.Empty(t, got[0].Title)
}
