package firefox

import (
	"context"
	"io/fs"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/moond4rk/hackbrowserdata/internal/browser"
	"github.com/moond4rk/hackbrowserdata/internal/browser/browsertest"
	"github.com/moond4rk/hackbrowserdata/internal/category"
	"github.com/moond4rk/hackbrowserdata/internal/record"
)

func TestExtractors_CoverFirefoxCategories(t *testing.T) {
	for _, dataCategory := range category.All() {
		extractor, ok := extractors[dataCategory]
		if dataCategory == category.CreditCard || dataCategory == category.SessionStorage {
			assert.Falsef(t, ok, "Firefox has no %s extractor", dataCategory)
			continue
		}
		if assert.Truef(t, ok, "no extractor for %s", dataCategory) {
			assert.NotNil(t, extractor.extract, dataCategory)
			assert.NotEmpty(t, extractor.specs, dataCategory)
		}
	}
}

// TestExtractors_FailedCopyIsReported hands each extractor a file without a copy, which must not pass for an empty one.
func TestExtractors_FailedCopyIsReported(t *testing.T) {
	for dataCategory, extractor := range extractors {
		failed := browser.CopiedFile{FoundFile: browser.FoundFile{SpecPath: extractor.specs[0].Paths[0]}, Err: fs.ErrPermission}
		var out browsertest.Collector
		err := Extract(context.Background(), dataCategory, []browser.CopiedFile{failed}, "", &out)
		if dataCategory == category.LocalStorage {
			require.Len(t, out.Failures, 1, "one origin costs only itself")
			err = out.Failures[0]
		}
		assert.ErrorIs(t, err, fs.ErrPermission, dataCategory)
	}
}

// TestExtractors_StopWhenCancelled guards a fixed bug: Ctrl-C had to wait until a large database was read to its end.
func TestExtractors_StopWhenCancelled(t *testing.T) {
	userData := t.TempDir()
	browsertest.WriteFirefoxUserDataDir(t, userData)
	profile := browser.Profile{RelativePath: "abcd1234.default-release"}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	for _, dataCategory := range []category.Category{
		category.Cookie, category.History, category.Bookmark, category.Download, category.LocalStorage,
	} {
		files := browsertest.FindFiles(t, userData, profile, extractors[dataCategory].specs)
		var out browsertest.Collector
		require.ErrorIs(t, Extract(ctx, dataCategory, files, "", &out), context.Canceled, dataCategory)
		assert.Empty(t, out.Records, dataCategory)
	}
}

// TestExtractors_DamagedJSONIsAnError cuts a file short in its second entry, which must not cost the first.
func TestExtractors_DamagedJSONIsAnError(t *testing.T) {
	for _, damaged := range []struct {
		name         string
		dataCategory category.Category
		content      string
		wantFirst    record.Record
	}{
		{
			name: "logins.json", dataCategory: category.Password, wantFirst: &record.Login{URL: "https://a.test", Store: record.StoreLocal},
			content: `{"logins": [{"hostname": "https://a.test"}, {"hostn`,
		},
		{
			name: "extensions.json", dataCategory: category.Extension, wantFirst: &record.Extension{ID: "a@a.test"},
			content: `{"addons": [{"id": "a@a.test", "location": "app-profile"}, {"id": "b@`,
		},
	} {
		fixture := createTestJSON(t, damaged.name, damaged.content)
		out, err := extract(t, profileDir(t, map[string]string{damaged.name: fixture}), damaged.dataCategory)
		require.ErrorContains(t, err, damaged.name+": not valid JSON")
		require.NotEmpty(t, out.Records, damaged.name)
		assert.Equal(t, damaged.wantFirst, out.Records[0], damaged.name)
	}
}
