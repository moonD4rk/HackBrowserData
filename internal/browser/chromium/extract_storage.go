package chromium

import (
	"bytes"
	"context"
	"fmt"
	"strings"

	"github.com/syndtr/goleveldb/leveldb"
	"github.com/syndtr/goleveldb/leveldb/opt"
	"github.com/syndtr/goleveldb/leveldb/util"

	"github.com/moond4rk/hackbrowserdata/internal/browser"
	"github.com/moond4rk/hackbrowserdata/internal/record"
	"github.com/moond4rk/hackbrowserdata/internal/textconv"
)

// Key prefixes and format bytes from Chromium's components/services/storage/dom_storage/local_storage_impl.cc.
const (
	localStorageVersionKey    = "VERSION"
	localStorageMetaPrefix    = "META:"
	localStorageMetaAccessKey = "METAACCESS:"
	localStorageDataPrefix    = '_'
	stringFormatUTF16         = 0
	stringFormatLatin1        = 1
)

// readOnly keeps the open from replaying the journal into new files in the copy, a write that can fail on Windows.
var readOnly = &opt.Options{ReadOnly: true}

func extractLocalStorage(ctx context.Context, path string, out browser.Collector) error {
	database, err := leveldb.OpenFile(path, readOnly)
	if err != nil {
		return err
	}
	defer database.Close()

	cursor := database.NewIterator(nil, nil)
	defer cursor.Release()

	for cursor.Next() {
		if err := ctx.Err(); err != nil {
			return err
		}
		entry, ok := parseLocalStorageEntry(cursor.Key(), cursor.Value())
		if !ok {
			continue
		}
		out.Add(&entry, nil)
	}
	return cursor.Error()
}

// parseLocalStorageEntry drops VERSION and unknown keys and keeps META entries with IsMeta set.
func parseLocalStorageEntry(key, value []byte) (record.LocalStorage, bool) {
	switch {
	case bytes.Equal(key, []byte(localStorageVersionKey)):
		return record.LocalStorage{}, false
	case bytes.HasPrefix(key, []byte(localStorageMetaAccessKey)):
		return record.LocalStorage{
			IsMeta: true,
			URL:    string(bytes.TrimPrefix(key, []byte(localStorageMetaAccessKey))),
			Value:  fmt.Sprintf("meta data, value bytes is %v", value),
		}, true
	case bytes.HasPrefix(key, []byte(localStorageMetaPrefix)):
		return record.LocalStorage{
			IsMeta: true,
			URL:    string(bytes.TrimPrefix(key, []byte(localStorageMetaPrefix))),
			Value:  fmt.Sprintf("meta data, value bytes is %v", value),
		}, true
	case len(key) > 0 && key[0] == localStorageDataPrefix:
		return parseLocalStorageDataEntry(key[1:], value), true
	default:
		return record.LocalStorage{}, false
	}
}

// parseLocalStorageDataEntry decodes a data entry with format: origin\x00<encoded-key>.
func parseLocalStorageDataEntry(key, value []byte) record.LocalStorage {
	entry := record.LocalStorage{
		Value: decodeLocalStorageValue(value),
	}

	separator := bytes.IndexByte(key, 0)
	if separator < 0 {
		return entry
	}

	entry.URL = string(key[:separator])
	scriptKey, err := decodeStorageString(key[separator+1:])
	if err != nil {
		return entry
	}
	entry.Key = scriptKey
	return entry
}

// decodeStorageString switches on the first byte: 0x01 is Latin-1, 0x00 is UTF-16 LE.
func decodeStorageString(encoded []byte) (string, error) {
	if len(encoded) == 0 {
		return "", fmt.Errorf("empty chromium string")
	}
	switch encoded[0] {
	case stringFormatLatin1:
		return textconv.Latin1(encoded[1:]), nil
	case stringFormatUTF16:
		return textconv.UTF16LE(encoded[1:])
	default:
		return "", fmt.Errorf("unknown chromium string format 0x%02x", encoded[0])
	}
}

func decodeLocalStorageValue(value []byte) string {
	decoded, err := decodeStorageString(value)
	if err != nil {
		return fmt.Sprintf("unsupported value encoding: %v", err)
	}
	return decoded
}

// extractSessionStorage joins namespace-<guid>-<origin> -> map_id with map-<map_id>-<key> -> UTF-16 LE value.
func extractSessionStorage(ctx context.Context, path string, out browser.Collector) error {
	database, err := leveldb.OpenFile(path, readOnly)
	if err != nil {
		return err
	}
	defer database.Close()

	originByMapID := make(map[string]string)
	namespaceCursor := database.NewIterator(util.BytesPrefix([]byte("namespace-")), nil)
	defer namespaceCursor.Release()
	for namespaceCursor.Next() {
		// Namespace GUIDs use underscores, so the first -https://, -http://, or -chrome:// starts the origin.
		origin := extractNamespaceOrigin(string(namespaceCursor.Key()))
		if origin == "" {
			continue
		}
		mapID := string(namespaceCursor.Value())
		originByMapID[mapID] = origin
	}
	if err := namespaceCursor.Error(); err != nil {
		return fmt.Errorf("read namespace entries: %w", err)
	}

	mapPrefix := []byte("map-")
	mapCursor := database.NewIterator(util.BytesPrefix(mapPrefix), nil)
	defer mapCursor.Release()
	for mapCursor.Next() {
		if err := ctx.Err(); err != nil {
			return err
		}
		rest := mapCursor.Key()[len(mapPrefix):] // "<map_id>-<key_name>"
		separatorIndex := bytes.IndexByte(rest, '-')
		if separatorIndex < 0 {
			continue
		}
		mapID := string(rest[:separatorIndex])
		keyName := string(rest[separatorIndex+1:])

		origin := originByMapID[mapID]
		if origin == "" {
			origin = mapID
		}

		value := decodeSessionStorageValue(mapCursor.Value())
		out.Add(&record.SessionStorage{
			URL:   origin,
			Key:   keyName,
			Value: value,
		}, nil)
	}
	return mapCursor.Error()
}

func extractNamespaceOrigin(key string) string {
	for _, prefix := range []string{"-https://", "-http://", "-chrome://"} {
		index := strings.Index(key, prefix)
		if index >= 0 {
			return key[index+1:]
		}
	}
	return ""
}

// decodeSessionStorageValue reads raw UTF-16 LE, which has no localStorage format byte; a malformed value stays raw.
func decodeSessionStorageValue(value []byte) string {
	decoded, err := textconv.UTF16LE(value)
	if err != nil {
		return string(value)
	}
	return decoded
}
