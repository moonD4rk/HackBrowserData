package chromium

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/moond4rk/hackbrowserdata/internal/browser/browsertest"
	"github.com/moond4rk/hackbrowserdata/internal/record"
)

func setupExtensionJSON(t *testing.T) string {
	t.Helper()
	return createTestJSON(t, "Secure Preferences", `{
		"extensions": {
			"settings": {
				"abc123": {
					"location": 1,
					"manifest": {
						"name": "React DevTools",
						"description": "React debugging",
						"version": "4.28.0"
					}
				},
				"system-ext": {
					"location": 5,
					"manifest": {"name": "System", "version": "1.0"}
				},
				"component-ext": {
					"location": 10,
					"manifest": {"name": "Component", "version": "1.0"}
				},
				"def456": {
					"location": 1,
					"manifest": {
						"name": "uBlock Origin",
						"description": "Ad blocker",
						"version": "1.52.0"
					}
				}
			}
		}
	}`)
}

func TestExtractExtensions(t *testing.T) {
	path := setupExtensionJSON(t)

	var out browsertest.Collector
	err := extractExtensions(path, extensionSettingsKeys, &out)
	got := browsertest.Collected[record.Extension](t, &out)
	require.NoError(t, err)
	require.Len(t, got, 2) // system (location=5) and component (location=10) skipped

	assert.Equal(t, record.Extension{ID: "abc123", Name: "React DevTools", Description: "React debugging", Version: "4.28.0"}, got[0])
	assert.Equal(t, record.Extension{ID: "def456", Name: "uBlock Origin", Description: "Ad blocker", Version: "1.52.0"}, got[1])
}

func TestExtractExtensions_NoManifestSkipped(t *testing.T) {
	path := createTestJSON(t, "Secure Preferences", `{
		"extensions": {
			"settings": {
				"no-manifest": {"location": 1}
			}
		}
	}`)

	var out browsertest.Collector
	err := extractExtensions(path, extensionSettingsKeys, &out)
	got := browsertest.Collected[record.Extension](t, &out)
	require.NoError(t, err)
	assert.Empty(t, got)
}

func TestExtractExtensions_MissingSettingsPath(t *testing.T) {
	path := createTestJSON(t, "Secure Preferences", `{"something": "else"}`)
	err := extractExtensions(path, extensionSettingsKeys, &browsertest.Collector{})
	require.Error(t, err)
}

func TestExtractExtensions_OperaSettingsKey(t *testing.T) {
	path := createTestJSON(t, "Secure Preferences", `{
		"extensions": {
			"opsettings": {
				"opera-ext-1": {
					"location": 1,
					"manifest": {
						"name": "Opera Ad Blocker",
						"description": "Blocks ads in Opera",
						"version": "2.0.0"
					},
					"state": 1
				},
				"system-ext": {
					"location": 5,
					"manifest": {"name": "System", "version": "1.0"}
				}
			}
		}
	}`)

	var out browsertest.Collector
	err := extractExtensions(path, []string{"extensions.opsettings"}, &out)
	got := browsertest.Collected[record.Extension](t, &out)
	require.NoError(t, err)
	require.Len(t, got, 1) // system extension skipped
	assert.Equal(t, "Opera Ad Blocker", got[0].Name)
	assert.Equal(t, "2.0.0", got[0].Version)
	assert.True(t, got[0].Enabled)
}
