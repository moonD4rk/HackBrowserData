package chromium

import (
	"context"
	"errors"
	"fmt"

	"github.com/moond4rk/hackbrowserdata/internal/browser"
	"github.com/moond4rk/hackbrowserdata/internal/category"
	"github.com/moond4rk/hackbrowserdata/internal/masterkey"
)

const (
	localState       = "Local State"
	accountLoginData = "Login Data For Account" // the signed-in account's logins
)

// What the extractors read.
var (
	logins            = browser.FileSpec{EncryptedPaths: []string{"Login Data"}, Optional: true}
	accountLogins     = browser.FileSpec{EncryptedPaths: []string{accountLoginData}, Optional: true}
	cookies           = browser.FileSpec{EncryptedPaths: []string{"Network/Cookies", "Cookies"}}
	history           = browser.FileSpec{Paths: []string{"History"}}
	webData           = browser.FileSpec{EncryptedPaths: []string{"Web Data"}}
	securePreferences = browser.FileSpec{Paths: []string{"Secure Preferences"}}
	preferences       = browser.FileSpec{Paths: []string{"Preferences"}, Optional: true}
	localStorage      = browser.FileSpec{Paths: []string{"Local Storage/leveldb"}}
	sessionStorage    = browser.FileSpec{Paths: []string{"Session Storage"}}
	yaPassmanData     = browser.FileSpec{EncryptedPaths: []string{"Ya Passman Data"}}
	yaCreditCards     = browser.FileSpec{EncryptedPaths: []string{"Ya Credit Cards"}}
	bookmarks         = browser.FileSpec{
		Paths: []string{"Bookmarks"}, EncryptedPaths: []string{"EncryptedBookmarks2"}, Optional: true,
	}
	accountBookmarks = browser.FileSpec{
		Paths: []string{"AccountBookmarks"}, EncryptedPaths: []string{"EncryptedAccountBookmarks2"}, Optional: true,
	}
)

// extractor is how one category is read: from which files, and how their copies are parsed.
type extractor struct {
	specs   []browser.FileSpec
	extract func(ctx context.Context, files []browser.CopiedFile, masterKeys masterkey.Set, out browser.Collector) error
}

var defaultExtractors = map[category.Category]extractor{
	category.Password:       newDecryptingExtractor(extractPasswords, logins, accountLogins),
	category.Cookie:         newDecryptingExtractor(extractCookies, cookies),
	category.Bookmark:       newDecryptingExtractor(extractBookmarks, bookmarks, accountBookmarks),
	category.History:        newPlainExtractor(extractHistory, history),
	category.Download:       newPlainExtractor(extractDownloads, history),
	category.CreditCard:     newDecryptingExtractor(extractCreditCards, webData),
	category.Extension:      newExtensionExtractor(extensionSettingsKeys...),
	category.LocalStorage:   newPlainExtractor(extractLocalStorage, localStorage),
	category.SessionStorage: newPlainExtractor(extractSessionStorage, sessionStorage),
}

// FileSpecs lists what each category is read from, for the categories that dir's browser supports.
func FileSpecs(dir browser.UserDataDir) map[category.Category][]browser.FileSpec {
	specs := make(map[category.Category][]browser.FileSpec)
	for dataCategory, categoryExtractor := range dirExtractors(dir) {
		specs[dataCategory] = categoryExtractor.specs
	}
	return specs
}

// Extract reads dataCategory from the copies of its files. It decrypts with masterKeys, which lack each key version that
// could not be retrieved.
func Extract(
	ctx context.Context, dir browser.UserDataDir, dataCategory category.Category, files []browser.CopiedFile,
	masterKeys masterkey.Set, out browser.Collector,
) error {
	categoryExtractor, ok := dirExtractors(dir)[dataCategory]
	if !ok {
		return fmt.Errorf("%s has no %s extractor", dir.Browser.Name, dataCategory)
	}
	return categoryExtractor.extract(ctx, files, masterKeys, out)
}

func dirExtractors(dir browser.UserDataDir) map[category.Category]extractor {
	extractors := make(map[category.Category]extractor, len(defaultExtractors))
	for dataCategory, categoryExtractor := range defaultExtractors {
		extractors[dataCategory] = categoryExtractor
	}
	if known, ok := findFork(dir); ok {
		for dataCategory, categoryExtractor := range known.extractors {
			extractors[dataCategory] = categoryExtractor
		}
		for _, dataCategory := range known.unsupported {
			delete(extractors, dataCategory)
		}
	}
	return extractors
}

// newDecryptingExtractor extracts each file in turn, so one that is broken keeps the others' records.
func newDecryptingExtractor(
	extractFile func(context.Context, browser.CopiedFile, masterkey.Set, browser.Collector) error, specs ...browser.FileSpec,
) extractor {
	return extractor{
		specs: specs,
		extract: func(ctx context.Context, files []browser.CopiedFile, masterKeys masterkey.Set, out browser.Collector) error {
			var errs []error
			for _, file := range files {
				err := file.Err
				if err == nil {
					err = extractFile(ctx, file, masterKeys, out)
				}
				errs = append(errs, err)
			}
			return errors.Join(errs...)
		},
	}
}

func newPlainExtractor(extractFile func(context.Context, string, browser.Collector) error, spec browser.FileSpec) extractor {
	return extractor{
		specs: []browser.FileSpec{spec},
		extract: func(ctx context.Context, files []browser.CopiedFile, _ masterkey.Set, out browser.Collector) error {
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
