package firefox

import (
	"context"
	"fmt"
	"strings"

	"github.com/golang/snappy"

	"github.com/moond4rk/hackbrowserdata/internal/browser"
	"github.com/moond4rk/hackbrowserdata/internal/record"
	"github.com/moond4rk/hackbrowserdata/internal/sqlitex"
	"github.com/moond4rk/hackbrowserdata/internal/textconv"
)

const (
	originQuery    = `SELECT origin, user_version FROM database, pragma_user_version`
	storageQueryV5 = `SELECT key, value, conversion_type, compression_type FROM data`
	// storageQueryV4 reads the table of Firefox 92 to 96, always UTF-8, which an origin not visited since still has.
	storageQueryV4     = `SELECT key, value, 1, compressed FROM data`
	legacyStorageQuery = `SELECT originKey, key, value FROM webappsstore2`
)

// Values from Firefox's dom/localstorage, in ActorsParent.cpp and LSValue.h.
const (
	schemaV5          = 5 << 4 // user_version is the major version << 4, plus the minor one
	conversionNone    = 0
	conversionUTF8    = 1
	compressionNone   = 0
	compressionSnappy = 1
)

// extractLocalStorage reports an origin whose file is unreadable, which must not cost the others.
func extractLocalStorage(ctx context.Context, files []browser.CopiedFile, _ string, out browser.Collector) error {
	for _, file := range files {
		if err := ctx.Err(); err != nil {
			return err
		}
		err := file.Err
		if err == nil {
			err = extractStorageFile(ctx, file, out)
		}
		if err != nil {
			out.Fail(fmt.Errorf("%s: %w", file.RelativePath, err))
		}
	}
	return nil
}

func extractStorageFile(ctx context.Context, file browser.CopiedFile, out browser.Collector) error {
	if file.SpecPath == originStorage {
		return extractOriginStorage(ctx, file.Path, out)
	}
	return extractLegacyStorage(ctx, file.Path, out)
}

func extractOriginStorage(ctx context.Context, path string, out browser.Collector) error {
	database, err := sqlitex.Open(path)
	if err != nil {
		return err
	}
	defer database.Close()

	var origin string
	var schemaVersion int
	if err := database.QueryRowContext(ctx, originQuery).Scan(&origin, &schemaVersion); err != nil {
		return fmt.Errorf("read origin: %w", err)
	}
	query := storageQueryV5
	if schemaVersion < schemaV5 {
		query = storageQueryV4
	}
	rows, err := database.QueryContext(ctx, query)
	if err != nil {
		return err
	}
	defer rows.Close()

	// Firefox appends the container or the embedding site after a ^, which would leave no valid URL.
	url, _, _ := strings.Cut(origin, "^")
	for rows.Next() {
		var key string
		var stored []byte
		var conversion, compression int
		if err := rows.Scan(&key, &stored, &conversion, &compression); err != nil {
			out.Fail(err)
			continue
		}
		value, err := decodeStoredValue(stored, conversion, compression)
		if err != nil {
			out.Fail(fmt.Errorf("%s %s: %w", origin, key, err))
			continue
		}
		out.Add(&record.LocalStorage{URL: url, Key: key, Value: value})
	}
	return rows.Err()
}

func decodeStoredValue(stored []byte, conversion, compression int) (string, error) {
	switch compression {
	case compressionNone:
	case compressionSnappy:
		decompressed, err := snappy.Decode(nil, stored)
		if err != nil {
			return "", err
		}
		stored = decompressed
	default:
		return "", fmt.Errorf("unknown compression type %d", compression)
	}
	switch conversion {
	case conversionNone:
		return textconv.UTF16LE(stored)
	case conversionUTF8:
		return string(stored), nil
	default:
		return "", fmt.Errorf("unknown conversion type %d", conversion)
	}
}

func extractLegacyStorage(ctx context.Context, path string, out browser.Collector) error {
	database, err := sqlitex.Open(path)
	if err != nil {
		return err
	}
	defer database.Close()

	rows, err := database.QueryContext(ctx, legacyStorageQuery)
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
