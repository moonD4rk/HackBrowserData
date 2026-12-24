package safari

import (
	"context"
	"fmt"
	"strings"

	"github.com/moond4rk/hackbrowserdata/internal/browser"
	"github.com/moond4rk/hackbrowserdata/internal/category"
	"github.com/moond4rk/hackbrowserdata/internal/keychain"
)

// LoginKeychain is what Safari's password extraction reads from the run's macOS login keychain.
type LoginKeychain interface {
	InternetPasswords(ctx context.Context) ([]keychain.InternetPassword, error)
	Err() error
}

// extractor is how one category is read: from which files, and how their copies are parsed.
type extractor struct {
	specs   []browser.FileSpec
	extract func(ctx context.Context, files []browser.CopiedFile, loginKeychain LoginKeychain, out browser.Collector) error
}

// FileSpecs lists what each category is read from; a named profile supports fewer categories than the default one.
func FileSpecs(dir browser.UserDataDir, profile browser.Profile) map[category.Category][]browser.FileSpec {
	specs := make(map[category.Category][]browser.FileSpec)
	for dataCategory, categoryExtractor := range profileExtractors(dir, profile) {
		specs[dataCategory] = categoryExtractor.specs
	}
	return specs
}

// Extract reads dataCategory from the copies of its files; passwords come from loginKeychain, which may be locked.
func Extract(
	ctx context.Context, dir browser.UserDataDir, profile browser.Profile, dataCategory category.Category, files []browser.CopiedFile,
	loginKeychain LoginKeychain, out browser.Collector,
) error {
	categoryExtractor, ok := profileExtractors(dir, profile)[dataCategory]
	if !ok {
		return fmt.Errorf("%s profile %s has no %s extractor", dir.Browser.Name, profile.Name, dataCategory)
	}
	return categoryExtractor.extract(ctx, files, loginKeychain, out)
}

// profileExtractors leaves the keychain, Bookmarks.plist, and the extension plists, which carry no profile tag, to the
// default profile.
func profileExtractors(dir browser.UserDataDir, profile browser.Profile) map[category.Category]extractor {
	if profile.UUID != "" {
		return namedProfileExtractors(dir, profile.UUID)
	}
	return defaultProfileExtractors()
}

func defaultProfileExtractors() map[category.Category]extractor {
	var (
		history   = browser.FileSpec{Paths: []string{"History.db"}}
		bookmarks = browser.FileSpec{Paths: []string{"Bookmarks.plist"}}
		downloads = browser.FileSpec{Paths: []string{"Downloads.plist"}}
		cookies   = browser.FileSpec{FromUserDataDir: true, Paths: []string{
			containerDir + "/Cookies/Cookies.binarycookies",
			"Cookies/Cookies.binarycookies",
		}}
		appExtensions = browser.FileSpec{
			Paths: []string{containerDir + "/Safari/AppExtensions/Extensions.plist"}, FromUserDataDir: true, Optional: true,
		}
		webExtensions = browser.FileSpec{
			Paths: []string{containerDir + "/Safari/WebExtensions/Extensions.plist"}, FromUserDataDir: true, Optional: true,
		}
	)
	return map[category.Category]extractor{
		category.Password:     {extract: extractPasswords},
		category.History:      newPlainExtractor(extractHistory, history),
		category.Cookie:       newPlainExtractor(extractCookies, cookies),
		category.Bookmark:     newPlainExtractor(extractBookmarks, bookmarks),
		category.Download:     newDownloadExtractor(downloads, defaultProfileSentinel),
		category.LocalStorage: newLocalStorageExtractor(containerDir + "/WebKit/WebsiteData/Default"),
		category.Extension:    newExtensionExtractor(appExtensions, webExtensions),
	}
}

func namedProfileExtractors(dir browser.UserDataDir, uuid string) map[category.Category]extractor {
	store := containerDir + "/WebKit/WebsiteDataStore/" + strings.ToLower(uuid)
	var (
		history   = browser.FileSpec{Paths: []string{"History.db"}}
		cookies   = browser.FileSpec{Paths: []string{store + "/Cookies/Cookies.binarycookies"}, FromUserDataDir: true}
		downloads = browser.FileSpec{Paths: []string{sharedDownloadsDir(dir) + "/Downloads.plist"}, FromUserDataDir: true}
	)
	return map[category.Category]extractor{
		category.History:      newPlainExtractor(extractHistory, history),
		category.Cookie:       newPlainExtractor(extractCookies, cookies),
		category.Download:     newDownloadExtractor(downloads, uuid),
		category.LocalStorage: newLocalStorageExtractor(store + "/Origins"),
	}
}

// sharedDownloadsDir is the default profile's: its Downloads.plist holds every profile's entries.
func sharedDownloadsDir(dir browser.UserDataDir) string {
	for _, profile := range dir.Profiles {
		if profile.UUID == "" {
			return profile.RelativePath
		}
	}
	return defaultProfileDir
}

func newPlainExtractor(extractFile func(context.Context, string, browser.Collector) error, spec browser.FileSpec) extractor {
	return extractor{
		specs: []browser.FileSpec{spec},
		extract: func(ctx context.Context, files []browser.CopiedFile, _ LoginKeychain, out browser.Collector) error {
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

// newDownloadExtractor keeps one profile's entries, because Downloads.plist holds every profile's.
func newDownloadExtractor(spec browser.FileSpec, profileUUID string) extractor {
	return newPlainExtractor(func(_ context.Context, path string, out browser.Collector) error {
		return extractDownloads(path, profileUUID, out)
	}, spec)
}

// newExtensionExtractor merges every plist, so the extensions come out sorted across both stores.
func newExtensionExtractor(specs ...browser.FileSpec) extractor {
	return extractor{
		specs: specs,
		extract: func(_ context.Context, files []browser.CopiedFile, _ LoginKeychain, out browser.Collector) error {
			paths := make([]string, len(files))
			for i, file := range files {
				if file.Err != nil {
					return file.Err
				}
				paths[i] = file.Path
			}
			return extractExtensions(paths, out)
		},
	}
}
