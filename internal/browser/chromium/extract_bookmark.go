package chromium

import (
	"errors"
	"fmt"
	"io/fs"
	"os"

	"github.com/tidwall/gjson"

	"github.com/moond4rk/hackbrowserdata/internal/browser"
	"github.com/moond4rk/hackbrowserdata/internal/masterkey"
	"github.com/moond4rk/hackbrowserdata/internal/record"
	"github.com/moond4rk/hackbrowserdata/internal/timeconv"
)

// newBookmarkExtractor prefers Bookmarks, which needs no key: Chromium writes both files until it drops the plain one.
func newBookmarkExtractor() extractor {
	return extractor{
		sources:         append([]browser.Source{bookmarks, sealedBookmarks}, KeySources()...),
		needsMasterKeys: hasOnlySealedBookmarks,
		extract: func(captured browser.ProfileSnapshot, masterKeys masterkey.Set, out browser.Collector) error {
			path, err := captured.Path(bookmarks)
			switch {
			case err == nil:
				return extractBookmarks(path, out)
			case !errors.Is(err, fs.ErrNotExist):
				return err
			}
			path, err = captured.Path(sealedBookmarks)
			if err != nil {
				return err
			}
			return extractSealedBookmarks(masterKeys, path, out)
		},
	}
}

func hasOnlySealedBookmarks(captured browser.ProfileSnapshot) bool {
	_, err := captured.Path(bookmarks)
	return errors.Is(err, fs.ErrNotExist)
}

func extractBookmarks(path string, out browser.Collector) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	walkBookmarkRoots(data, out)
	return nil
}

// extractSealedBookmarks reads EncryptedBookmarks2: the JSON of Bookmarks, sealed as one value.
func extractSealedBookmarks(masterKeys masterkey.Set, path string, out browser.Collector) error {
	if len(masterKeys) == 0 {
		return fmt.Errorf("%s: %w", sealedBookmarks.RelativePath, ErrNoMasterKey)
	}
	sealed, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	data, err := decryptValue(masterKeys, sealed)
	if err != nil {
		return fmt.Errorf("decrypt %s: %w", sealedBookmarks.RelativePath, err)
	}
	walkBookmarkRoots(data, out)
	return nil
}

func walkBookmarkRoots(data []byte, out browser.Collector) {
	roots := gjson.GetBytes(data, "roots")
	roots.ForEach(func(_, value gjson.Result) bool {
		walkBookmarks(value, "", out)
		return true
	})
}

func walkBookmarks(node gjson.Result, folder string, out browser.Collector) {
	nodeType := node.Get("type").String()
	if nodeType == "url" {
		out.Add(&record.Bookmark{
			ID:        node.Get("id").Int(),
			Name:      node.Get("name").String(),
			Type:      nodeType,
			URL:       node.Get("url").String(),
			Folder:    folder,
			CreatedAt: timeconv.Chromium(node.Get("date_added").Int()),
		})
	}

	children := node.Get("children")
	if !children.Exists() || !children.IsArray() {
		return
	}
	currentFolder := node.Get("name").String()
	for _, child := range children.Array() {
		walkBookmarks(child, currentFolder, out)
	}
}
