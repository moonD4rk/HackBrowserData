package firefox

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/moond4rk/hackbrowserdata/internal/browser/browsertest"
	"github.com/moond4rk/hackbrowserdata/internal/record"
)

func setupMozCookieDB(t *testing.T) string {
	t.Helper()
	return createTestDB(t, "cookies.sqlite", []string{mozCookiesSchema},
		insertMozCookie("session", "abc123", ".example.com", "/", 1700000000000000, 1800000000, 1, 1),
		insertMozCookie("token", "xyz789", ".new.com", "/api", 1710000000000000, 1810000000, 1, 0),
	)
}

func TestExtractCookies(t *testing.T) {
	path := setupMozCookieDB(t)

	var out browsertest.Collector
	err := extractCookies(context.Background(), path, &out)
	got := browsertest.Collected[record.Cookie](t, &out)
	require.NoError(t, err)
	require.Len(t, got, 2)

	// Rows keep the database's order; the exporter sorts them.
	assert.Equal(t, ".example.com", got[0].Host)
	assert.Equal(t, ".new.com", got[1].Host)

	assert.Equal(t, "token", got[1].Name)
	assert.Equal(t, "xyz789", got[1].Value)
	assert.Equal(t, "/api", got[1].Path)
	assert.True(t, got[1].IsSecure)
	assert.False(t, got[1].IsHTTPOnly)
	assert.True(t, got[1].HasExpire)    // expiry > 0
	assert.True(t, got[1].IsPersistent) // expiry > 0

	assert.Equal(t, "abc123", got[0].Value)
	assert.True(t, got[0].IsHTTPOnly)
}
