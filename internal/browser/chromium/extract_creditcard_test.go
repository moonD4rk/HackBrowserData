package chromium

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/moond4rk/hackbrowserdata/internal/browser"
	"github.com/moond4rk/hackbrowserdata/internal/browser/browsertest"
	"github.com/moond4rk/hackbrowserdata/internal/record"

	"github.com/moond4rk/hackbrowserdata/internal/masterkey"
)

func setupCreditCardDB(t *testing.T) string {
	t.Helper()
	return createTestDB(t, "Web Data", creditCardsSchema,
		insertCreditCard("John Doe", 12, 2025, "", "Johnny", "addr-1"),
		insertCreditCard("Jane Smith", 6, 2027, "", "", ""),
	)
}

func TestExtractCreditCards(t *testing.T) {
	path := setupCreditCardDB(t)

	var out browsertest.Collector
	err := extractCreditCards(context.Background(), browser.CopiedFile{Path: path}, masterkey.Set{}, &out)
	got := browsertest.Collected[record.CreditCard](t, &out)
	require.NoError(t, err)
	require.Len(t, got, 2)

	assert.Equal(t, "John Doe-12-2025", got[0].GUID)
	assert.Equal(t, "John Doe", got[0].Name)
	assert.Equal(t, "12", got[0].ExpMonth)
	assert.Equal(t, "2025", got[0].ExpYear)
	assert.Empty(t, got[0].Number)
	assert.Equal(t, "Johnny", got[0].NickName)
	assert.Equal(t, "addr-1", got[0].Address)

	assert.Equal(t, "Jane Smith", got[1].Name)
	assert.Equal(t, "6", got[1].ExpMonth)
	assert.Equal(t, "2027", got[1].ExpYear)
	assert.Empty(t, out.Failures, "an empty stored number is not a failure")
}
