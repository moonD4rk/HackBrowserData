package safari

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/moond4rk/plist/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/moond4rk/hackbrowserdata/internal/browser/browsertest"
	"github.com/moond4rk/hackbrowserdata/internal/record"
)

func buildTestBookmarksPlist(t *testing.T, root bookmarkNode) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "Bookmarks.plist")
	file, err := os.Create(path)
	require.NoError(t, err)
	defer file.Close()
	require.NoError(t, plist.NewEncoder(file, plist.FormatBinary).Encode(root))
	return path
}

func TestExtractBookmarks(t *testing.T) {
	root := bookmarkNode{
		Type: bookmarkTypeList,
		Children: []bookmarkNode{
			{
				Type:  bookmarkTypeList,
				Title: "BookmarksBar",
				Children: []bookmarkNode{
					{
						Type:          bookmarkTypeLeaf,
						URLString:     "https://github.com",
						URIDictionary: uriDictionary{Title: "GitHub"},
					},
					{
						Type:          bookmarkTypeLeaf,
						URLString:     "https://go.dev",
						URIDictionary: uriDictionary{Title: "Go"},
					},
				},
			},
			{
				Type:  bookmarkTypeList,
				Title: "BookmarksMenu",
				Children: []bookmarkNode{
					{
						Type:          bookmarkTypeLeaf,
						URLString:     "https://example.com",
						URIDictionary: uriDictionary{Title: "Example"},
					},
				},
			},
		},
	}

	path := buildTestBookmarksPlist(t, root)
	var out browsertest.Collector
	err := extractBookmarks(context.Background(), path, &out)
	bookmarks := browsertest.Collected[record.Bookmark](t, &out)
	require.NoError(t, err)
	require.Len(t, bookmarks, 3)

	assert.Equal(t, "GitHub", bookmarks[0].Name)
	assert.Equal(t, "https://github.com", bookmarks[0].URL)
	assert.Equal(t, "BookmarksBar", bookmarks[0].Folder)

	assert.Equal(t, "Go", bookmarks[1].Name)
	assert.Equal(t, "BookmarksBar", bookmarks[1].Folder)

	assert.Equal(t, "Example", bookmarks[2].Name)
	assert.Equal(t, "BookmarksMenu", bookmarks[2].Folder)
}

func TestExtractBookmarks_ReadingList(t *testing.T) {
	root := bookmarkNode{
		Type: bookmarkTypeList,
		Children: []bookmarkNode{
			{
				Type:  bookmarkTypeList,
				Title: "com.apple.ReadingList",
				Children: []bookmarkNode{
					{
						Type:          bookmarkTypeLeaf,
						URLString:     "https://blog.example.com/post",
						URIDictionary: uriDictionary{Title: "Blog Post"},
					},
				},
			},
		},
	}

	path := buildTestBookmarksPlist(t, root)
	var out browsertest.Collector
	err := extractBookmarks(context.Background(), path, &out)
	bookmarks := browsertest.Collected[record.Bookmark](t, &out)
	require.NoError(t, err)
	require.Len(t, bookmarks, 1)
	assert.Equal(t, "ReadingList", bookmarks[0].Folder)
}

func TestExtractBookmarks_SkipsEmptyURL(t *testing.T) {
	root := bookmarkNode{
		Type: bookmarkTypeList,
		Children: []bookmarkNode{
			{
				Type:          bookmarkTypeLeaf,
				URLString:     "", // no URL, should be skipped
				URIDictionary: uriDictionary{Title: "Empty"},
			},
			{
				Type:          bookmarkTypeLeaf,
				URLString:     "https://valid.com",
				URIDictionary: uriDictionary{Title: "Valid"},
			},
		},
	}

	path := buildTestBookmarksPlist(t, root)
	var out browsertest.Collector
	err := extractBookmarks(context.Background(), path, &out)
	bookmarks := browsertest.Collected[record.Bookmark](t, &out)
	require.NoError(t, err)
	require.Len(t, bookmarks, 1)
	assert.Equal(t, "Valid", bookmarks[0].Name)
}

func TestExtractBookmarks_NestedFolders(t *testing.T) {
	root := bookmarkNode{
		Type: bookmarkTypeList,
		Children: []bookmarkNode{
			{
				Type:  bookmarkTypeList,
				Title: "Work",
				Children: []bookmarkNode{
					{
						Type:  bookmarkTypeList,
						Title: "Projects",
						Children: []bookmarkNode{
							{Type: bookmarkTypeLeaf, URLString: "https://deep.com", URIDictionary: uriDictionary{Title: "Deep"}},
						},
					},
					{Type: bookmarkTypeLeaf, URLString: "https://shallow.com", URIDictionary: uriDictionary{Title: "Shallow"}},
				},
			},
		},
	}

	path := buildTestBookmarksPlist(t, root)
	var out browsertest.Collector
	err := extractBookmarks(context.Background(), path, &out)
	bookmarks := browsertest.Collected[record.Bookmark](t, &out)
	require.NoError(t, err)
	require.Len(t, bookmarks, 2)

	// Nested leaf gets the immediate parent folder name
	assert.Equal(t, "Deep", bookmarks[0].Name)
	assert.Equal(t, "Projects", bookmarks[0].Folder)

	assert.Equal(t, "Shallow", bookmarks[1].Name)
	assert.Equal(t, "Work", bookmarks[1].Folder)
}

func TestExtractBookmarks_Empty(t *testing.T) {
	root := bookmarkNode{Type: bookmarkTypeList}
	path := buildTestBookmarksPlist(t, root)

	var out browsertest.Collector
	err := extractBookmarks(context.Background(), path, &out)
	bookmarks := browsertest.Collected[record.Bookmark](t, &out)
	require.NoError(t, err)
	assert.Empty(t, bookmarks)
}

// TestExtractBookmarks_IDsAreUniqueAcrossFolders guards a fixed bug: IDs were sibling indexes, so each folder had a 0.
func TestExtractBookmarks_IDsAreUniqueAcrossFolders(t *testing.T) {
	leaf := func(url string) bookmarkNode {
		return bookmarkNode{Type: bookmarkTypeLeaf, URLString: url, URIDictionary: uriDictionary{Title: url}}
	}
	path := buildTestBookmarksPlist(t, bookmarkNode{
		Type: bookmarkTypeList,
		Children: []bookmarkNode{
			{Type: bookmarkTypeList, Title: "BookmarksBar", Children: []bookmarkNode{
				leaf("https://a.test"),
				{Type: bookmarkTypeList, Title: "Nested", Children: []bookmarkNode{leaf("https://b.test")}},
				leaf("https://c.test"),
			}},
			{Type: bookmarkTypeList, Title: "BookmarksMenu", Children: []bookmarkNode{leaf("https://d.test")}},
		},
	})

	var out browsertest.Collector
	require.NoError(t, extractBookmarks(context.Background(), path, &out))
	var ids []int64
	var urls []string
	for _, bookmark := range browsertest.Collected[record.Bookmark](t, &out) {
		ids = append(ids, bookmark.ID)
		urls = append(urls, bookmark.URL)
	}
	assert.Equal(t, []int64{1, 2, 3, 4}, ids)
	assert.Equal(t, []string{"https://a.test", "https://b.test", "https://c.test", "https://d.test"}, urls)
}
