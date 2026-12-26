package firefox

import (
	"context"
	"fmt"

	"github.com/moond4rk/hackbrowserdata/internal/browser"
	"github.com/moond4rk/hackbrowserdata/internal/category"
)

const (
	loginsDB       = "logins.db"
	loginsJSON     = "logins.json"
	prefsJS        = "prefs.js"
	keyStore       = "key4.db"
	placesDB       = "places.sqlite"
	cookiesDB      = "cookies.sqlite"
	extensionsJSON = "extensions.json"
	originStorage  = "storage/default/*/ls/data.sqlite"
	storageArchive = "storage/ls-archive.sqlite"
	webappsStore   = "webappsstore.sqlite"
)

// extractor is how one category is read: from which files, and how their copies are parsed.
type extractor struct {
	specs   []browser.FileSpec
	extract func(ctx context.Context, files []browser.CopiedFile, primaryPassword string, out browser.Collector) error
}

// extractors has no credit card or session storage extractor, because Firefox keeps none that HBD reads.
var extractors = map[category.Category]extractor{
	category.Password: {
		specs: []browser.FileSpec{
			{Paths: []string{loginsDB, loginsJSON}},
			{Paths: []string{loginsJSON}, Optional: true},
			{Paths: []string{prefsJS}, Optional: true}, // says which of the two is in use
			{Paths: []string{keyStore}, Optional: true},
		},
		extract: extractPasswords,
	},
	category.Cookie:    newPlainExtractor(extractCookies, cookiesDB),
	category.Bookmark:  newPlainExtractor(extractBookmarks, placesDB),
	category.History:   newPlainExtractor(extractHistory, placesDB),
	category.Download:  newPlainExtractor(extractDownloads, placesDB),
	category.Extension: newPlainExtractor(extractExtensions, extensionsJSON),
	category.LocalStorage: {
		specs: []browser.FileSpec{
			{Paths: []string{originStorage}, Optional: true},
			// The archive comes first: webappsstore.sqlite beside it is only a copy, not updated since Firefox 102.
			{Paths: []string{storageArchive, webappsStore}, Optional: true},
		},
		extract: extractLocalStorage,
	},
}

// FileSpecs lists what each category that Firefox supports is read from.
func FileSpecs() map[category.Category][]browser.FileSpec {
	specs := make(map[category.Category][]browser.FileSpec)
	for dataCategory, categoryExtractor := range extractors {
		specs[dataCategory] = categoryExtractor.specs
	}
	return specs
}

// Extract reads dataCategory from the copies of its files, and opens a protected profile's key store with primaryPassword,
// "" when the user gave none.
func Extract(
	ctx context.Context, dataCategory category.Category, files []browser.CopiedFile, primaryPassword string, out browser.Collector,
) error {
	categoryExtractor, ok := extractors[dataCategory]
	if !ok {
		return fmt.Errorf("firefox has no %s extractor", dataCategory)
	}
	return categoryExtractor.extract(ctx, files, primaryPassword, out)
}

func newPlainExtractor(extractFile func(context.Context, string, browser.Collector) error, path string) extractor {
	return extractor{
		specs: []browser.FileSpec{{Paths: []string{path}}},
		extract: func(ctx context.Context, files []browser.CopiedFile, _ string, out browser.Collector) error {
			for _, file := range files {
				if file.Err != nil {
					return file.Err
				}
				if err := extractFile(ctx, file.Path, out); err != nil {
					return err
				}
			}
			return nil
		},
	}
}
