//go:build darwin && !keychain_gcore

package keychain

import (
	"errors"

	"github.com/moond4rk/keychainbreaker"
)

// dumpRecords steps aside in default builds, which leave out the securityd dump (-tags keychain_gcore).
func dumpRecords(string) ([]keychainbreaker.GenericPassword, error) {
	return nil, errors.New("securityd dump not built in (rebuild with -tags keychain_gcore)")
}
