package safari

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/moond4rk/hackbrowserdata/internal/browser/browsertest"
	"github.com/moond4rk/hackbrowserdata/internal/record"
)

func setupSafariHistoryDB(t *testing.T) string {
	t.Helper()
	return createTestDB(t, "History.db",
		[]string{safariHistoryItemsSchema, safariHistoryVisitsSchema},
		insertHistoryItem(1, "https://github.com", "github.com", 100),
		insertHistoryItem(2, "https://go.dev", "go.dev", 50),
		insertHistoryItem(3, "https://example.com", "example.com", 200),
		// Item 1 has two visits — extractHistory must deduplicate.
		insertHistoryVisit(1, 1, 704067600.0, "GitHub"),
		insertHistoryVisit(2, 1, 705067600.0, "GitHub - Latest"),
		insertHistoryVisit(3, 2, 703067600.0, "The Go Programming Language"),
		insertHistoryVisit(4, 3, 700067600.0, "Example Domain"),
	)
}

func TestExtractHistory(t *testing.T) {
	path := setupSafariHistoryDB(t)

	var out browsertest.Collector
	err := extractHistory(context.Background(), path, &out)
	got := browsertest.Collected[record.History](t, &out)
	require.NoError(t, err)
	require.Len(t, got, 3)

	// Rows keep the database's order; the exporter sorts them.
	assert.Equal(t, 100, got[0].VisitCount)
	assert.Equal(t, 50, got[1].VisitCount)
	assert.Equal(t, 200, got[2].VisitCount)

	assert.Equal(t, "https://github.com", got[0].URL)
	assert.Equal(t, "https://go.dev", got[1].URL)
	assert.Equal(t, "https://example.com", got[2].URL)
	assert.False(t, got[2].LastVisit.IsZero())
}

func TestExtractHistory_Dedup(t *testing.T) {
	path := setupSafariHistoryDB(t)

	var out browsertest.Collector
	err := extractHistory(context.Background(), path, &out)
	got := browsertest.Collected[record.History](t, &out)
	require.NoError(t, err)
	// 3 history_items, not 4 visits.
	require.Len(t, got, 3)

	// GitHub (item 1) should have the later visit_time and its title.
	for _, history := range got {
		if history.URL == "https://github.com" {
			// 705067600 + 978307200 = 1683374800 (unix)
			assert.Equal(t, int64(1683374800), history.LastVisit.Unix())
			// Title must come from the latest visit row, not an arbitrary one.
			assert.Equal(t, "GitHub - Latest", history.Title)
			return
		}
	}
	t.Fatal("expected https://github.com in results")
}

func TestExtractHistory_NullTitle(t *testing.T) {
	path := createTestDB(t, "History.db",
		[]string{safariHistoryItemsSchema, safariHistoryVisitsSchema},
		insertHistoryItem(1, "https://null.test", "null.test", 1),
		// Visit with NULL title — COALESCE should return empty string.
		`INSERT INTO history_visits (id, history_item, visit_time) VALUES (1, 1, 700000000.0)`,
	)

	var out browsertest.Collector
	err := extractHistory(context.Background(), path, &out)
	got := browsertest.Collected[record.History](t, &out)
	require.NoError(t, err)
	require.Len(t, got, 1)
	assert.Equal(t, "https://null.test", got[0].URL)
	assert.Empty(t, got[0].Title)
}
