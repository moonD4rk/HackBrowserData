package safari

import (
	"context"
	"fmt"
	"os"
	"time"

	"github.com/moond4rk/plist/v2"

	"github.com/moond4rk/hackbrowserdata/internal/browser"
	"github.com/moond4rk/hackbrowserdata/internal/record"
)

type bookmarkNode struct {
	Type          string         `plist:"WebBookmarkType"`
	Title         string         `plist:"Title"`
	URLString     string         `plist:"URLString"`
	URIDictionary uriDictionary  `plist:"URIDictionary"`
	Children      []bookmarkNode `plist:"Children"`
}

type uriDictionary struct {
	Title string `plist:"title"`
}

const (
	bookmarkTypeLeaf = "WebBookmarkTypeLeaf"
	bookmarkTypeList = "WebBookmarkTypeList"
)

func extractBookmarks(_ context.Context, path string, out browser.Collector) error {
	file, err := os.Open(path)
	if err != nil {
		return fmt.Errorf("open bookmarks: %w", err)
	}
	defer file.Close()

	var root bookmarkNode
	if err := plist.NewDecoder(file).Decode(&root); err != nil {
		return fmt.Errorf("decode bookmarks: %w", err)
	}

	var leaves int64
	walkBookmarks(root.Children, "", &leaves, out)
	return nil
}

// walkBookmarks numbers leaves from 1 across all folders: the plist stores no number, and per-folder indexes repeat.
func walkBookmarks(nodes []bookmarkNode, folder string, leaves *int64, out browser.Collector) {
	for _, node := range nodes {
		switch node.Type {
		case bookmarkTypeLeaf:
			title := node.URIDictionary.Title
			if title == "" {
				title = node.Title
			}
			if node.URLString == "" {
				continue
			}
			*leaves++
			out.Add(&record.Bookmark{
				ID:        *leaves,
				Name:      title,
				URL:       node.URLString,
				Folder:    folder,
				Type:      "bookmark",
				CreatedAt: time.Time{},
			}, nil)
		case bookmarkTypeList:
			name := node.Title
			if name == "com.apple.ReadingList" {
				name = "ReadingList"
			}
			walkBookmarks(node.Children, name, leaves, out)
		}
	}
}
