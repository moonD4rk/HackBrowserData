//go:build !darwin

package keychain

import (
	"context"
	"errors"
)

var errNoKeychain = errors.New("only macOS has a login keychain")

// Keychain exists for the build only: no browser outside macOS keeps anything in one.
type Keychain struct{}

func New(string, PasswordFunc) *Keychain { return &Keychain{} }

func (*Keychain) GenericPassword(context.Context, string) ([]byte, error) { return nil, errNoKeychain }

func (*Keychain) InternetPasswords(context.Context) ([]InternetPassword, error) {
	return nil, errNoKeychain
}

func (*Keychain) Err() error { return nil }
