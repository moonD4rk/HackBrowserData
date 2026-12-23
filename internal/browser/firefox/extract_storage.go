package firefox

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf16"

	"github.com/golang/snappy"

	"github.com/moond4rk/hackbrowserdata/internal/browser"
	"github.com/moond4rk/hackbrowserdata/internal/record"
	"github.com/moond4rk/hackbrowserdata/internal/sqlitex"
)

// extractLocalStorage reads the per-origin data.sqlite files Firefox 2024+ writes, and the legacy webappsstore.sqlite;
// a profile may have either, so both are optional and whichever was captured is read.
func extractLocalStorage(captured browser.ProfileSnapshot, _ string, out browser.Collector) error {
	read := false
	if dir, err := captured.Path(localStorageDir); err == nil {
		if err := readStorageDir(dir, out); err != nil {
			return err
		}
		read = true
	} else if !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if legacy, err := captured.Path(webappsStore); err == nil {
		if err := readWebappsStore(legacy, out); err != nil {
			return err
		}
		read = true
	} else if !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if !read {
		return fs.ErrNotExist
	}
	return nil
}

// readStorageDir reads every storage/default/<origin>/ls/data.sqlite captured under dir, one origin failing on its own.
func readStorageDir(dir string, out browser.Collector) error {
	origins, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	for _, origin := range origins {
		if !origin.IsDir() {
			continue
		}
		dataPath := filepath.Join(dir, origin.Name(), "ls", "data.sqlite")
		if _, err := os.Stat(dataPath); err != nil {
			continue
		}
		if err := readLocalStorageDB(dataPath, out); err != nil {
			out.Fail(fmt.Errorf("%s: %w", origin.Name(), err))
		}
	}
	return nil
}

const (
	localStorageOriginQuery = `SELECT origin FROM database LIMIT 1`
	localStorageDataQuery   = `SELECT key, value, conversion_type, compression_type FROM data`
	localStorageSnappy      = 1 // compression_type: the value is a Snappy block, otherwise it is stored as is
	localStorageRawUTF16    = 0 // conversion_type: the value is raw UTF-16, otherwise it was converted to UTF-8
)

func readLocalStorageDB(path string, out browser.Collector) error {
	database, err := sqlitex.Open(path, sqlitex.JournalOff)
	if err != nil {
		return err
	}
	defer database.Close()

	var origin string
	_ = database.QueryRow(localStorageOriginQuery).Scan(&origin)

	rows, err := database.Query(localStorageDataQuery)
	if err != nil {
		return err
	}
	defer rows.Close()

	for rows.Next() {
		var key string
		var value []byte
		var conversion, compression int64
		if err := rows.Scan(&key, &value, &conversion, &compression); err != nil {
			out.Fail(err)
			continue
		}
		text, err := decodeLocalStorageValue(value, conversion, compression)
		if err != nil {
			out.Fail(fmt.Errorf("%s %s: %w", origin, key, err))
			continue
		}
		out.Add(&record.LocalStorage{URL: origin, Key: key, Value: text})
	}
	return rows.Err()
}

// decodeLocalStorageValue undoes Firefox's Snappy compression and, when the value was kept as raw UTF-16, its
// little-endian encoding; a value Firefox already converted to UTF-8 at write time is returned unchanged.
func decodeLocalStorageValue(value []byte, conversion, compression int64) (string, error) {
	if compression == localStorageSnappy {
		decoded, err := snappy.Decode(nil, value)
		if err != nil {
			return "", fmt.Errorf("snappy decode: %w", err)
		}
		value = decoded
	}
	if conversion == localStorageRawUTF16 {
		return decodeUTF16LE(value), nil
	}
	return string(value), nil
}

func decodeUTF16LE(value []byte) string {
	units := make([]uint16, len(value)/2)
	for i := range units {
		units[i] = binary.LittleEndian.Uint16(value[2*i:])
	}
	return string(utf16.Decode(units))
}

const webappsStoreQuery = `SELECT originKey, key, value FROM webappsstore2`

func readWebappsStore(path string, out browser.Collector) error {
	database, err := sqlitex.Open(path, sqlitex.JournalOff)
	if err != nil {
		return err
	}
	defer database.Close()

	rows, err := database.Query(webappsStoreQuery)
	if err != nil {
		return err
	}
	defer rows.Close()

	for rows.Next() {
		var originKey, key, value string
		if err := rows.Scan(&originKey, &key, &value); err != nil {
			out.Fail(err)
			continue
		}
		out.Add(&record.LocalStorage{
			URL:   parseOriginKey(originKey),
			Key:   key,
			Value: value,
		})
	}
	return rows.Err()
}

func reverseString(text string) string {
	reversed := []byte(text)
	for i, j := 0, len(reversed)-1; i < j; i, j = i+1, j-1 {
		reversed[i], reversed[j] = reversed[j], reversed[i]
	}
	return string(reversed)
}

// parseOriginKey undoes Firefox's reversed host: "moc.buhtig.:https:443" is https://github.com:443.
func parseOriginKey(originKey string) string {
	parts := strings.SplitN(originKey, ":", 3)
	if len(parts) < 2 {
		return originKey
	}
	host := reverseString(parts[0])
	host = strings.TrimPrefix(host, ".")
	scheme := parts[1]
	if len(parts) == 3 {
		return fmt.Sprintf("%s://%s:%s", scheme, host, parts[2])
	}
	return fmt.Sprintf("%s://%s", scheme, host)
}
