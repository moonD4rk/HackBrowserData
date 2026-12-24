package firefox

import (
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
			assert.NotEmpty(t, extractor.sources, dataCategory)
		}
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
		captured := profileP(snapshotOf(t, map[string]string{"p/" + damaged.name: createTestJSON(t, damaged.name, damaged.content)}))
		var out browsertest.Collector
		require.ErrorContains(t, Extract(captured, "", damaged.dataCategory, &out), damaged.name+": not valid JSON")
		require.NotEmpty(t, out.Records, damaged.name)
		assert.Equal(t, damaged.wantFirst, out.Records[0], damaged.name)
	}
}

// TestExtractors_EachProfileReadsItsOwnFiles reads one snapshot shared by every profile; each must get its own files.
func TestExtractors_EachProfileReadsItsOwnFiles(t *testing.T) {
	dirSnapshot := snapshotOf(t, map[string]string{
		"a.default/places.sqlite": createTestDB(t, "places.sqlite", []string{mozPlacesSchema},
			insertMozPlace(1, "https://home.example", "Home", 1, 1700000000000000)),
		"b.work/places.sqlite": createTestDB(t, "places.sqlite", []string{mozPlacesSchema},
			insertMozPlace(1, "https://work.example", "Work", 1, 1700000000000000)),
	})
	dir := browser.UserDataDir{Browser: testBrowser()}
	want := map[string]string{"a.default": "Home", "b.work": "Work"}
	for _, profile := range []browser.Profile{{Name: "a.default", RelativePath: "a.default"}, {Name: "b.work", RelativePath: "b.work"}} {
		var out browsertest.Collector
		require.NoError(t, Extract(browser.NewProfileSnapshot(dir, profile, dirSnapshot), "", category.History, &out))
		got := browsertest.Collected[record.History](t, &out)
		require.Len(t, got, 1, profile.Name)
		assert.Equal(t, want[profile.Name], got[0].Title, profile.Name)
	}
}
