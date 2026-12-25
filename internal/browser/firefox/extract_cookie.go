package firefox

import (
	"context"

	"github.com/moond4rk/hackbrowserdata/internal/browser"
	"github.com/moond4rk/hackbrowserdata/internal/record"
	"github.com/moond4rk/hackbrowserdata/internal/sqlitex"
	"github.com/moond4rk/hackbrowserdata/internal/timeconv"
)

const cookieQuery = `SELECT name, value, host, path,
	creationTime, expiry, isSecure, isHttpOnly, sameSite, user_version FROM moz_cookies, pragma_user_version`

// millisecondSchema is the first user_version that keeps expiry in milliseconds; Firefox 141 and older keep seconds.
const millisecondSchema = 16

func extractCookies(ctx context.Context, path string, out browser.Collector) error {
	database, err := sqlitex.Open(path)
	if err != nil {
		return err
	}
	defer database.Close()

	rows, err := database.QueryContext(ctx, cookieQuery)
	if err != nil {
		return err
	}
	defer rows.Close()

	for rows.Next() {
		var (
			name, value, host, cookiePath string
			isSecure, isHTTPOnly          int
			createdAt, expiry             int64
			sameSite, schemaVersion       int
		)
		if err := rows.Scan(&name, &value, &host, &cookiePath,
			&createdAt, &expiry, &isSecure, &isHTTPOnly, &sameSite, &schemaVersion); err != nil {
			out.Fail(err)
			continue
		}
		hasExpire := expiry > 0
		expireAt := timeconv.Unix(expiry)
		if schemaVersion >= millisecondSchema {
			expireAt = timeconv.UnixMilli(expiry)
		}
		sameSiteName := "unspecified"
		switch sameSite {
		case 0:
			sameSiteName = "none"
		case 1:
			sameSiteName = "lax"
		case 2:
			sameSiteName = "strict"
		case 256:
			// not specified by Set-Cookie
		}
		out.Add(&record.Cookie{
			Name:         name,
			Host:         host,
			Path:         cookiePath,
			Value:        value, // Firefox cookies are not encrypted
			IsSecure:     isSecure != 0,
			IsHTTPOnly:   isHTTPOnly != 0,
			HasExpire:    hasExpire,
			IsPersistent: hasExpire,
			ExpireAt:     expireAt,
			CreatedAt:    timeconv.UnixMicro(createdAt),
			SameSite:     sameSiteName,
		}, nil)
	}
	return rows.Err()
}
