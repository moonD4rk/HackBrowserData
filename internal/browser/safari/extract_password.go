package safari

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/moond4rk/hackbrowserdata/internal/browser"
	"github.com/moond4rk/hackbrowserdata/internal/record"
)

var errNoKeychain = errors.New("no login keychain")

// extractPasswords reads no file, so it always runs; a locked keychain's logins lack a password and count as failures.
func extractPasswords(ctx context.Context, _ browser.ProfileSnapshot, loginKeychain LoginKeychain, out browser.Collector) error {
	if loginKeychain == nil {
		return errNoKeychain
	}
	passwords, err := loginKeychain.InternetPasswords(ctx)
	if err != nil {
		return err
	}

	lockedErr := loginKeychain.Err()
	for _, internetPassword := range passwords {
		url := buildURL(internetPassword.Protocol, internetPassword.Server, internetPassword.Port, internetPassword.Path)
		if url == "" || internetPassword.Account == "" {
			continue
		}
		if lockedErr != nil {
			out.Fail(fmt.Errorf("password for %s: %w", url, lockedErr))
		}
		out.Add(&record.Login{
			URL:       url,
			Username:  internetPassword.Account,
			Password:  internetPassword.Password,
			CreatedAt: internetPassword.Created.UTC(),
			Store:     record.StoreLocal,
		})
	}
	return nil
}

func buildURL(protocol, server string, port uint32, path string) string {
	if server == "" {
		return ""
	}

	// macOS Keychain stores the protocol as a FourCC code; only "htps" needs remapping, others just trim padding.
	scheme := strings.TrimRight(protocol, " ")
	if scheme == "" || scheme == "htps" {
		scheme = "https"
	}

	url := scheme + "://" + server

	defaultPorts := map[string]uint32{"https": 443, "http": 80, "ftp": 21}
	if port > 0 && port != defaultPorts[scheme] {
		url += fmt.Sprintf(":%d", port)
	}

	if path != "" && path != "/" {
		url += path
	}
	return url
}
