package firefox

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/golang/snappy"

	"github.com/moond4rk/hackbrowserdata/internal/browser"
	"github.com/moond4rk/hackbrowserdata/internal/record"
	"github.com/moond4rk/hackbrowserdata/internal/sqlitex"
	"github.com/moond4rk/hackbrowserdata/internal/textconv"
)

const (
	siteQuery        = `SELECT origin, (SELECT user_version FROM pragma_user_version) FROM database`
	siteStorageQuery = `SELECT key, value, conversion_type, compression_type FROM data`
	// oldSiteStorageQuery reads the table of Firefox 92 to 96, which a site not visited since still has.
	oldSiteStorageQuery = `SELECT key, value, 1, compressed FROM data`
	legacyStorageQuery  = `SELECT originKey, key, value FROM webappsstore2`
)

// Values from Firefox's dom/localstorage: kMajorSchemaVersion 5, LSValue::ConversionType and LSValue::CompressionType.
const (
	siteSchemaVersion = 5 << 4
	conversionNone    = 0
	compressionSnappy = 1
)

func extractLocalStorage(captured browser.ProfileSnapshot, _ string, out browser.Collector) error {
	return errors.Join(
		extractSource(captured, siteStorage, extractSiteStorage, out),
		extractSource(captured, legacyStorage, extractLegacyStorage, out),
	)
}

func extractSiteStorage(dir string, out browser.Collector) error {
	databases, err := fs.Glob(os.DirFS(dir), "*/ls/data.sqlite")
	if err != nil {
		return err
	}
	for _, relativePath := range databases {
		if err := extractSite(filepath.Join(dir, filepath.FromSlash(relativePath)), out); err != nil {
			out.Fail(fmt.Errorf("%s: %w", relativePath, err))
		}
	}
	return nil
}

func extractSite(path string, out browser.Collector) error {
	database, err := sqlitex.Open(path, sqlitex.JournalOff)
	if err != nil {
		return err
	}
	defer database.Close()

	var origin string
	var schemaVersion int
	if err := database.QueryRow(siteQuery).Scan(&origin, &schemaVersion); err != nil {
		return fmt.Errorf("read origin: %w", err)
	}
	query := siteStorageQuery
	if schemaVersion < siteSchemaVersion {
		query = oldSiteStorageQuery
	}
	rows, err := database.Query(query)
	if err != nil {
		return err
	}
	defer rows.Close()

	// Firefox appends the container or the embedding site after a ^, which would leave no valid URL.
	url, _, _ := strings.Cut(origin, "^")
	for rows.Next() {
		var key string
		var encoded []byte
		var conversion, compression int
		if err := rows.Scan(&key, &encoded, &conversion, &compression); err != nil {
			out.Fail(err)
			continue
		}
		value, err := decodeSiteValue(encoded, conversion, compression)
		if err != nil {
			out.Fail(fmt.Errorf("%s %s: %w", origin, key, err))
			continue
		}
		out.Add(&record.LocalStorage{URL: url, Key: key, Value: value})
	}
	return rows.Err()
}

func decodeSiteValue(encoded []byte, conversion, compression int) (string, error) {
	if compression == compressionSnappy {
		decompressed, err := snappy.Decode(nil, encoded)
		if err != nil {
			return "", err
		}
		encoded = decompressed
	}
	if conversion == conversionNone {
		return textconv.UTF16LE(encoded)
	}
	return string(encoded), nil
}

func extractLegacyStorage(path string, out browser.Collector) error {
	database, err := sqlitex.Open(path, sqlitex.JournalOff)
	if err != nil {
		return err
	}
	defer database.Close()

	rows, err := database.Query(legacyStorageQuery)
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
