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
	localState        = browser.Source{RelativePath: "Local State", FromUserDataDir: true, Shared: true, Optional: true}
	loginData         = browser.Source{RelativePath: "Login Data", Optional: true}
	accountLoginData  = browser.Source{RelativePath: "Login Data For Account", Optional: true} // the signed-in account's logins
	cookies           = browser.Source{RelativePath: "Network/Cookies", Fallbacks: []string{"Cookies"}}
	bookmarks         = browser.Source{RelativePath: "Bookmarks", Optional: true}
	sealedBookmarks   = browser.Source{RelativePath: "EncryptedBookmarks2", Optional: true}
	history           = browser.Source{RelativePath: "History"}
	webData           = browser.Source{RelativePath: "Web Data"}
	securePreferences = browser.Source{RelativePath: "Secure Preferences"}
	preferences       = browser.Source{RelativePath: "Preferences", Optional: true}
	localStorage      = browser.Source{RelativePath: "Local Storage/leveldb", IsDir: true}
	sessionStorage    = browser.Source{RelativePath: "Session Storage", IsDir: true}
	yaPassmanData     = browser.Source{RelativePath: "Ya Passman Data"}
	yaCreditCards     = browser.Source{RelativePath: "Ya Credit Cards"}
)

// extractor is how one category is read: the files it needs, and how it parses them with the dir's master keys.
type extractor struct {
	sources         []browser.Source
	needsMasterKeys func(captured browser.ProfileSnapshot) bool // nil for an extractor that never decrypts
	extract         func(captured browser.ProfileSnapshot, masterKeys masterkey.Set, out browser.Collector) error
}

var defaultExtractors = map[category.Category]extractor{
	category.Password:       newDecryptingExtractor(extractPasswords, loginData, accountLoginData),
	category.Cookie:         newDecryptingExtractor(extractCookies, cookies),
	category.Bookmark:       newBookmarkExtractor(),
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

// NeedsMasterKeys reports whether captured seals dataCategory's data with the dir's master keys, so a run that asks
// only for the other categories never retrieves a key.
func NeedsMasterKeys(captured browser.ProfileSnapshot, dataCategory category.Category) bool {
	needsMasterKeys := dirExtractors(captured.UserDataDir)[dataCategory].needsMasterKeys
	return needsMasterKeys != nil && needsMasterKeys(captured)
}

// ErrNoMasterKey fails a file sealed whole in a run without keys, such as list's count, which learns nothing of it.
var ErrNoMasterKey = errors.New("no master key")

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
func newDecryptingExtractor(extractFile func(masterkey.Set, string, browser.Collector) error, dataSources ...browser.Source) extractor {
	return extractor{
		// The dir's master keys come from KeySources, so a decrypting extraction must find them in the snapshot too.
		sources:         append(dataSources, KeySources()...),
		needsMasterKeys: func(browser.ProfileSnapshot) bool { return true },
		extract: func(captured browser.ProfileSnapshot, masterKeys masterkey.Set, out browser.Collector) error {
			var errs []error
			for _, source := range dataSources {
				path, err := captured.Path(source)
				if source.Optional && errors.Is(err, fs.ErrNotExist) {
					continue
				}
				if err == nil {
					err = extractFile(masterKeys, path, out)
				}
				errs = append(errs, err)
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
