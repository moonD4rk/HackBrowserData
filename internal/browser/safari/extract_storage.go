package safari

import (
	"context"
	"database/sql"
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/moond4rk/hackbrowserdata/internal/browser"
	"github.com/moond4rk/hackbrowserdata/internal/record"
	"github.com/moond4rk/hackbrowserdata/internal/sqlitex"
	"github.com/moond4rk/hackbrowserdata/internal/textconv"
)

// Safari 17+ keeps one directory per site, named <top-hash>/<frame-hash>, which differ for third-party storage. The old
// flat layout is no longer read.
const (
	originFile       = "origin"
	localStorageFile = "LocalStorage/localstorage.sqlite3"
)

// origin file encoding-byte constants (WebCore SecurityOrigin serialization).
const (
	originEncodingASCII = 0x01 // Latin-1 / ASCII
	originEncodingUTF16 = 0x00 // UTF-16 LE
)

// After scheme and host, 0x00 means the default port and 0x01 a uint16 LE port in the next two bytes.
const (
	originPortDefaultMarker = 0x00
	originPortExplicitFlag  = 0x01
)

// newLocalStorageExtractor leaves out the IndexedDB and caches beside each site's localStorage, which can be gigabytes.
func newLocalStorageExtractor(storeDir string) extractor {
	return extractor{
		specs: []browser.FileSpec{
			{Paths: []string{storeDir + "/*/*/" + originFile}, FromUserDataDir: true, Optional: true},
			{Paths: []string{storeDir + "/*/*/" + localStorageFile}, FromUserDataDir: true, Optional: true},
		},
		extract: extractLocalStorage,
	}
}

// extractLocalStorage counts a site it cannot read as one loss, which must not cost the others.
func extractLocalStorage(ctx context.Context, files []browser.CopiedFile, _ LoginKeychain, out browser.Collector) error {
	origins := make(map[string]browser.CopiedFile)
	for _, file := range files {
		if siteDir, ok := strings.CutSuffix(file.RelativePath, "/"+originFile); ok {
			origins[siteDir] = file
		}
	}
	for _, file := range files {
		if err := ctx.Err(); err != nil {
			return err
		}
		siteDir, ok := strings.CutSuffix(file.RelativePath, "/"+localStorageFile)
		if !ok {
			continue
		}
		origin, ok := origins[siteDir]
		if !ok {
			continue
		}
		if err := extractSiteStorage(ctx, origin, file, out); err != nil {
			out.Fail(browser.StripPath(err))
		}
	}
	return nil
}

// extractSiteStorage reports the frame's origin, because window.localStorage exposes that one.
func extractSiteStorage(ctx context.Context, origin, database browser.CopiedFile, out browser.Collector) error {
	if err := errors.Join(origin.Err, database.Err); err != nil {
		return err
	}
	url, err := readOriginFile(origin.Path)
	if err != nil {
		return err
	}
	return extractOriginStorage(ctx, database.Path, url, out)
}

// originEndpoint leaves port 0, the scheme's default, out of the URL.
type originEndpoint struct {
	scheme string
	host   string
	port   uint16
}

// readOriginFile reads the top-frame block, then the frame block; without a readable frame the top frame is reported.
func readOriginFile(path string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("read origin file: %w", err)
	}
	top, position, topErr := readOriginBlock(data, 0)
	if topErr != nil {
		return "", fmt.Errorf("parse top-frame origin: %w", topErr)
	}
	frame, _, frameErr := readOriginBlock(data, position)
	if frameErr != nil {
		frame = top
	}
	if frame.scheme == "" || frame.host == "" {
		return "", fmt.Errorf("origin file missing scheme/host")
	}
	return formatOriginURL(frame), nil
}

func readOriginBlock(data []byte, position int) (originEndpoint, int, error) {
	var endpoint originEndpoint
	var err error
	endpoint.scheme, position, err = readOriginString(data, position)
	if err != nil {
		return endpoint, position, err
	}
	endpoint.host, position, err = readOriginString(data, position)
	if err != nil {
		return endpoint, position, err
	}
	if position >= len(data) {
		return endpoint, position, fmt.Errorf("unexpected EOF before port marker")
	}
	marker := data[position]
	position++
	switch marker {
	case originPortDefaultMarker:
		endpoint.port = 0
	case originPortExplicitFlag:
		if position+2 > len(data) {
			return endpoint, position, fmt.Errorf("truncated port value at offset %d", position)
		}
		endpoint.port = binary.LittleEndian.Uint16(data[position : position+2])
		position += 2
	default:
		return endpoint, position, fmt.Errorf("unexpected port marker 0x%02x at offset %d", marker, position-1)
	}
	return endpoint, position, nil
}

// readOriginString consumes one length-prefixed record (uint32_le length + encoding byte + data).
func readOriginString(data []byte, position int) (string, int, error) {
	if position+5 > len(data) {
		return "", position, fmt.Errorf("truncated string record at offset %d", position)
	}
	length := int(binary.LittleEndian.Uint32(data[position : position+4]))
	encoding := data[position+4]
	position += 5
	if length < 0 || position+length > len(data) {
		return "", position, fmt.Errorf("string record overruns buffer: length %d at offset %d", length, position-5)
	}
	chunk := data[position : position+length]
	position += length
	switch encoding {
	case originEncodingASCII:
		return textconv.Latin1(chunk), position, nil
	case originEncodingUTF16:
		return decodeUTF16LE(chunk), position, nil
	default:
		return textconv.Latin1(chunk), position, nil
	}
}

func formatOriginURL(endpoint originEndpoint) string {
	url := endpoint.scheme + "://" + endpoint.host
	if endpoint.port != 0 {
		url += fmt.Sprintf(":%d", endpoint.port)
	}
	return url
}

var errNullKey = errors.New("row with NULL key")

func extractOriginStorage(ctx context.Context, path, origin string, out browser.Collector) error {
	database, err := sqlitex.Open(path)
	if err != nil {
		return err
	}
	defer database.Close()

	// ORDER BY key, rowid keeps exports stable across runs and SQLite versions.
	rows, err := database.QueryContext(ctx, `SELECT key, value FROM ItemTable ORDER BY key, rowid`)
	if err != nil {
		return fmt.Errorf("query ItemTable: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var key sql.NullString
		var value []byte
		if err := rows.Scan(&key, &value); err != nil {
			out.Fail(err)
			continue
		}
		if !key.Valid {
			// NULL keys would collide with empty-string keys in the output, and ItemTable's UNIQUE still allows several.
			out.Fail(errNullKey)
			continue
		}
		out.Add(&record.LocalStorage{URL: origin, Key: key.String, Value: decodeUTF16LE(value)}, nil)
	}
	return rows.Err()
}

// decodeUTF16LE returns an odd-length value as is, so a stray byte does not drop the row.
func decodeUTF16LE(encoded []byte) string {
	decoded, err := textconv.UTF16LE(encoded)
	if err != nil {
		return string(encoded)
	}
	return decoded
}
