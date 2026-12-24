package main

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/moond4rk/hackbrowserdata/internal/app"
	"github.com/moond4rk/hackbrowserdata/internal/browser"
	"github.com/moond4rk/hackbrowserdata/internal/category"
	"github.com/moond4rk/hackbrowserdata/internal/export"
)

func TestParseBrowsers(t *testing.T) {
	supported := browser.Supported()
	for _, text := range []string{"", " ", "all", " ALL "} {
		browsers, err := parseBrowsers(text, supported)
		require.NoError(t, err, text)
		assert.Equal(t, supported, browsers, text)
	}

	browsers, err := parseBrowsers("firefox, Chrome,firefox", supported)
	require.NoError(t, err)
	assert.Equal(t, "chrome,firefox", browserNames(browsers), "a repeated browser runs once")
	assert.Equal(t, "chrome", browsers[0].Name, "table order, which is output order")
}

func TestParseBrowsers_RejectsAnotherOSsBrowser(t *testing.T) {
	name := ""
	for _, candidate := range []string{"sogou", "safari"} {
		listed, ok := browser.Lookup(candidate)
		require.True(t, ok, candidate)
		if len(listed.UserDataDirPaths()) == 0 {
			name = candidate
		}
	}
	require.NotEmpty(t, name, "every candidate is supported here")
	_, err := parseBrowsers(name, browser.Supported())
	require.ErrorContains(t, err, "unknown browser")
}

// TestParseBrowsers_NamesWhatACommandCannotRead: archive -b firefox used to drop Firefox without a word.
func TestParseBrowsers_NamesWhatACommandCannotRead(t *testing.T) {
	_, err := parseBrowsers("chrome,firefox", app.CrossHostBrowsers())
	require.ErrorContains(t, err, `"firefox" is not a Chromium-based browser`)
}

func TestParseCategories(t *testing.T) {
	categories, err := parseCategories(" ALL ")
	require.NoError(t, err)
	assert.Equal(t, category.All(), categories)

	categories, err = parseCategories("Cookie, password,cookie")
	require.NoError(t, err)
	assert.Equal(t, []category.Category{category.Cookie, category.Password}, categories, "a repeated category runs once")
}

func TestParseFormat_IgnoresCase(t *testing.T) {
	format, err := parseFormat(" Cookie-Editor ")
	require.NoError(t, err)
	assert.Equal(t, export.CookieEditor, format)
}
