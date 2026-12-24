package chromium

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/tidwall/gjson"

	"github.com/moond4rk/hackbrowserdata/internal/browser"
	"github.com/moond4rk/hackbrowserdata/internal/masterkey"
	"github.com/moond4rk/hackbrowserdata/internal/record"
	"github.com/moond4rk/hackbrowserdata/internal/timeconv"
)

// extractBookmarks reads a plain file, which needs no key, or the encrypted one of a profile that keeps only that.
func extractBookmarks(masterKeys masterkey.Set, path string, out browser.Collector) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	name := filepath.Base(path)
	if name == encryptedBookmarks.RelativePath || name == encryptedAccountBookmarks.RelativePath {
		// With no key, decryptValue still tries the empty password, whose rare garbage would read as a damaged file.
		if len(masterKeys) == 0 {
			return fmt.Errorf("%s: %w", name, ErrNoMasterKey)
		}
		if data, err = decryptValue(masterKeys, data); err != nil {
			return fmt.Errorf("decrypt %s: %w", name, err)
		}
	}
	walkBookmarkRoots(data, out)
	return browser.CheckJSON(path, data)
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
