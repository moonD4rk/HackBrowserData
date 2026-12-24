package firefox

import (
	"fmt"

	"github.com/moond4rk/hackbrowserdata/internal/browser"
	"github.com/moond4rk/hackbrowserdata/internal/category"
)

var (
	loginsJSON     = browser.Source{RelativePath: "logins.json"}
	keyStore       = browser.Source{RelativePath: "key4.db", Optional: true}
	placesDB       = browser.Source{RelativePath: "places.sqlite"}
	cookiesDB      = browser.Source{RelativePath: "cookies.sqlite"}
	extensionsJSON = browser.Source{RelativePath: "extensions.json"}
	originStorage  = browser.Source{RelativePath: "storage/default/*/ls/data.sqlite", Optional: true}
	// legacyStorage prefers the archive; webappsstore.sqlite beside it is only a copy, not updated since Firefox 102.
	legacyStorage = browser.Source{
		RelativePath: "storage/ls-archive.sqlite", Optional: true, Fallbacks: []browser.Source{{RelativePath: "webappsstore.sqlite"}},
	}
)

// extractor is how one category is read: the files it needs, and how it parses them with the user's primary password.
type extractor struct {
	sources []browser.Source
	extract func(captured browser.ProfileSnapshot, primaryPassword string, out browser.Collector) error
}

// extractors has no credit card or session storage extractor, because Firefox keeps none that HBD reads.
var extractors = map[category.Category]extractor{
	category.Password:     {sources: []browser.Source{loginsJSON, keyStore}, extract: extractPasswords},
	category.Cookie:       newPlainExtractor(extractCookies, cookiesDB),
	category.Bookmark:     newPlainExtractor(extractBookmarks, placesDB),
	category.History:      newPlainExtractor(extractHistory, placesDB),
	category.Download:     newPlainExtractor(extractDownloads, placesDB),
	category.Extension:    newPlainExtractor(extractExtensions, extensionsJSON),
	category.LocalStorage: {sources: []browser.Source{originStorage, legacyStorage}, extract: extractLocalStorage},
}

// Sources lists the files dataCategory is read from in any profile; Firefox may not support it.
func Sources(dataCategory category.Category) (sources []browser.Source, supported bool) {
	categoryExtractor, ok := extractors[dataCategory]
	return categoryExtractor.sources, ok
}

// Extract opens a protected profile's key store with primaryPassword, "" when the user gave none.
func Extract(captured browser.ProfileSnapshot, primaryPassword string, dataCategory category.Category, out browser.Collector) error {
	categoryExtractor, ok := extractors[dataCategory]
	if !ok {
		return fmt.Errorf("%s has no %s extractor", captured.UserDataDir.Browser.Name, dataCategory)
	}
	return categoryExtractor.extract(captured, primaryPassword, out)
}

func newPlainExtractor(extractFile func(string, browser.Collector) error, source browser.Source) extractor {
	return extractor{
		sources: []browser.Source{source},
		extract: func(captured browser.ProfileSnapshot, _ string, out browser.Collector) error {
			path, err := captured.Path(source)
			if err != nil {
				return err
			}
			return extractFile(path, out)
		},
	}
}
