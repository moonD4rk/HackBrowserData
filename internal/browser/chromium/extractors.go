package chromium

import (
	"errors"
	"fmt"
	"io/fs"

	"github.com/moond4rk/hackbrowserdata/internal/browser"
	"github.com/moond4rk/hackbrowserdata/internal/category"
	"github.com/moond4rk/hackbrowserdata/internal/masterkey"
)

var (
	localState             = browser.Source{RelativePath: "Local State", FromUserDataDir: true}
	loginData              = browser.Source{RelativePath: "Login Data", Optional: true, Sealed: true}
	accountLoginData       = browser.Source{RelativePath: "Login Data For Account", Optional: true, Sealed: true} // the signed-in account's
	legacyCookies          = browser.Source{RelativePath: "Cookies", Sealed: true}
	cookies                = browser.Source{RelativePath: "Network/Cookies", Sealed: true, Fallbacks: []browser.Source{legacyCookies}}
	sealedBookmarks        = browser.Source{RelativePath: "EncryptedBookmarks2", Sealed: true} // the Bookmarks JSON, sealed as one value
	bookmarks              = browser.Source{RelativePath: "Bookmarks", Optional: true, Fallbacks: []browser.Source{sealedBookmarks}}
	sealedAccountBookmarks = browser.Source{RelativePath: "EncryptedAccountBookmarks2", Sealed: true}
	accountBookmarks       = browser.Source{
		RelativePath: "AccountBookmarks", Optional: true, Fallbacks: []browser.Source{sealedAccountBookmarks},
	}
	history           = browser.Source{RelativePath: "History"}
	webData           = browser.Source{RelativePath: "Web Data", Sealed: true}
	securePreferences = browser.Source{RelativePath: "Secure Preferences"}
	preferences       = browser.Source{RelativePath: "Preferences", Optional: true}
	localStorage      = browser.Source{RelativePath: "Local Storage/leveldb", IsDir: true}
	sessionStorage    = browser.Source{RelativePath: "Session Storage", IsDir: true}
	yaPassmanData     = browser.Source{RelativePath: "Ya Passman Data", Sealed: true}
	yaCreditCards     = browser.Source{RelativePath: "Ya Credit Cards", Sealed: true}
)

// extractor is how one category is read: the files it needs, and how it parses them with the dir's master keys.
type extractor struct {
	sources []browser.Source
	extract func(captured browser.ProfileSnapshot, masterKeys masterkey.Set, out browser.Collector) error
}

var defaultExtractors = map[category.Category]extractor{
	category.Password:       newDecryptingExtractor(extractPasswords, loginData, accountLoginData),
	category.Cookie:         newDecryptingExtractor(extractCookies, cookies),
	category.Bookmark:       newDecryptingExtractor(extractBookmarks, bookmarks, accountBookmarks),
	category.History:        newPlainExtractor(extractHistories, history),
	category.Download:       newPlainExtractor(extractDownloads, history),
	category.CreditCard:     newDecryptingExtractor(extractCreditCards, webData),
	category.Extension:      newExtensionExtractor(extensionSettingsKeys...),
	category.LocalStorage:   newPlainExtractor(extractLocalStorage, localStorage),
	category.SessionStorage: newPlainExtractor(extractSessionStorage, sessionStorage),
}

// Sources lists the files dataCategory is read from in any profile of dir; the dir's browser may not support it.
func Sources(dir browser.UserDataDir, dataCategory category.Category) (sources []browser.Source, supported bool) {
	extractor, ok := dirExtractors(dir)[dataCategory]
	return extractor.sources, ok
}

// Extract decrypts with masterKeys, which lack each key version that could not be retrieved.
func Extract(captured browser.ProfileSnapshot, masterKeys masterkey.Set, dataCategory category.Category, out browser.Collector) error {
	extractor, ok := dirExtractors(captured.UserDataDir)[dataCategory]
	if !ok {
		return fmt.Errorf("%s has no %s extractor", captured.UserDataDir.Browser.Name, dataCategory)
	}
	return extractor.extract(captured, masterKeys, out)
}

func dirExtractors(dir browser.UserDataDir) map[category.Category]extractor {
	extractors := make(map[category.Category]extractor, len(defaultExtractors))
	for dataCategory, extractor := range defaultExtractors {
		extractors[dataCategory] = extractor
	}
	if fork, ok := findFork(dir); ok {
		for dataCategory, extractor := range fork.extractors {
			extractors[dataCategory] = extractor
		}
		for _, dataCategory := range fork.unsupported {
			delete(extractors, dataCategory)
		}
	}
	return extractors
}

// newDecryptingExtractor extracts each file in turn, so a store that is missing or broken keeps the others' records.
func newDecryptingExtractor(extractFile func(masterkey.Set, string, browser.Collector) error, sources ...browser.Source) extractor {
	return extractor{
		sources: sources,
		extract: func(captured browser.ProfileSnapshot, masterKeys masterkey.Set, out browser.Collector) error {
			var errs, missing []error
			for _, source := range sources {
				path, err := captured.Path(source)
				if source.Optional && errors.Is(err, fs.ErrNotExist) {
					missing = append(missing, err)
					continue
				}
				if err == nil {
					err = extractFile(masterKeys, path, out)
				}
				errs = append(errs, err)
			}
			if len(missing) == len(sources) {
				return errors.Join(missing...)
			}
			return errors.Join(errs...)
		},
	}
}

func newPlainExtractor(extractFile func(string, browser.Collector) error, source browser.Source) extractor {
	return extractor{
		sources: []browser.Source{source},
		extract: func(captured browser.ProfileSnapshot, _ masterkey.Set, out browser.Collector) error {
			path, err := captured.Path(source)
			if err != nil {
				return err
			}
			return extractFile(path, out)
		},
	}
}
