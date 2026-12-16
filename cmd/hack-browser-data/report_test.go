package main

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/moond4rk/hackbrowserdata/internal/app"
	"github.com/moond4rk/hackbrowserdata/internal/browser"
	"github.com/moond4rk/hackbrowserdata/internal/category"
)

func TestPrintSummary(t *testing.T) {
	defaultProfile := browser.Profile{Name: "Default", RelativePath: "Default"}
	cookie := app.Extraction{DirID: "chrome", Profile: defaultProfile, Category: category.Cookie}
	var buffer bytes.Buffer
	printSummary(&buffer, app.Summary{
		Results: []app.Result{
			{Extraction: cookie, Outcome: app.OutcomePartial, Records: 224, Failures: 4},
			{
				Extraction: app.Extraction{DirID: "chrome", Profile: defaultProfile, Category: category.Password},
				Outcome:    app.OutcomeError, Failures: 2, Err: errors.New("password not decrypted"),
			},
			{Extraction: app.Extraction{DirID: "edge", Profile: defaultProfile, Category: category.Password}},
		},
		DirFailures: []app.DirFailure{{DirID: "arc-2", Err: errors.Join(errors.New("permission denied"), errors.New("no key"))}},
	})

	lines := strings.Split(strings.TrimSpace(buffer.String()), "\n")
	require.Len(t, lines, 5, "a joined error stays in its row")
	assert.Equal(t, []string{"arc-2", "-", "-", "error", "0", "permission", "denied;", "no", "key"}, strings.Fields(lines[1]),
		"a dir failure leads")
	assert.Equal(t, []string{"chrome", "Default", "cookie", "partial", "224", "4", "not", "recovered"}, strings.Fields(lines[2]))
	assert.Equal(t, []string{"chrome", "Default", "password", "error", "0", "password", "not", "decrypted"}, strings.Fields(lines[3]),
		"an error's message wins over the failure count")
	assert.Equal(t, "unset", strings.Fields(lines[4])[3], "a result whose outcome was never set must not read as ok")
}
