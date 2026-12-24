package chromium

import (
	"context"
	"fmt"

	"github.com/moond4rk/hackbrowserdata/internal/browser"
	"github.com/moond4rk/hackbrowserdata/internal/masterkey"
	"github.com/moond4rk/hackbrowserdata/internal/record"
	"github.com/moond4rk/hackbrowserdata/internal/sqlitex"
	"github.com/moond4rk/hackbrowserdata/internal/timeconv"
)

const loginQuery = `SELECT origin_url, username_value, password_value, date_created FROM logins`

func extractPasswords(ctx context.Context, file browser.CopiedFile, masterKeys masterkey.Set, out browser.Collector) error {
	store := record.StoreLocal
	if file.SpecPath == accountLoginData {
		store = record.StoreAccount
	}
	database, err := sqlitex.Open(file.Path)
	if err != nil {
		return err
	}
	defer database.Close()

	rows, err := database.QueryContext(ctx, loginQuery)
	if err != nil {
		return err
	}
	defer rows.Close()

	for rows.Next() {
		var url, username string
		var encryptedPassword []byte
		var created int64
		if err := rows.Scan(&url, &username, &encryptedPassword, &created); err != nil {
			out.Fail(err)
			continue
		}
		password, err := decryptValue(masterKeys, encryptedPassword)
		if err != nil {
			out.Fail(fmt.Errorf("decrypt password for %s: %w", url, err))
		}
		out.Add(&record.Login{
			URL:       url,
			Username:  username,
			Password:  string(password),
			CreatedAt: timeconv.Chromium(created),
			Store:     store,
		})
	}
	return rows.Err()
}
