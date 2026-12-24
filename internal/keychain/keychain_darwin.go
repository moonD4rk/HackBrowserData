package keychain

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/moond4rk/keychainbreaker"
)

// ErrLocked reports that no usable password was supplied, so the keychain yields metadata only.
var ErrLocked = errors.New("login keychain is locked")

var errNotFound = errors.New("not found in login keychain")

var errWrongPassword = errors.New("wrong login password")

// errEntropyUnreadable cannot tell a wrong password from a right one: on macOS 26.4+ only the entropy file can, and
// it is readable only as root with SIP disabled.
var errEntropyUnreadable = errors.New("the password alone did not unlock it and the entropy file is unreadable")

type Keychain struct {
	path         string
	passwordFunc PasswordFunc
	opened       *keychainbreaker.Keychain // nil until the first query, and when the file cannot be read
	err          error                     // why it is locked or unreadable
}

// New does no I/O, so building a handle never prompts; the first query opens the login keychain in homeDir.
func New(homeDir string, passwordFunc PasswordFunc) *Keychain {
	return &Keychain{path: filepath.Join(homeDir, "Library", "Keychains", "login.keychain-db"), passwordFunc: passwordFunc}
}

func (k *Keychain) GenericPassword(ctx context.Context, account string) ([]byte, error) {
	if err := k.open(ctx); err != nil {
		return nil, err
	}
	if k.err != nil {
		return nil, k.err
	}
	items, err := k.opened.GenericPasswords()
	if err != nil {
		return nil, fmt.Errorf("read generic passwords: %w", err)
	}
	for _, item := range items {
		if item.Account == account {
			return item.Password, nil
		}
	}
	return nil, fmt.Errorf("%q: %w", account, errNotFound)
}

// InternetPasswords leaves the secrets empty when the keychain is locked.
func (k *Keychain) InternetPasswords(ctx context.Context) ([]InternetPassword, error) {
	if err := k.open(ctx); err != nil {
		return nil, err
	}
	items, err := k.opened.InternetPasswords()
	if err != nil {
		return nil, fmt.Errorf("read internet passwords: %w", err)
	}
	passwords := make([]InternetPassword, 0, len(items))
	for _, item := range items {
		passwords = append(passwords, InternetPassword{
			Protocol: item.Protocol,
			Server:   item.Server,
			Port:     item.Port,
			Path:     item.Path,
			Account:  item.Account,
			Password: string(item.Password),
			Created:  item.Created,
		})
	}
	return passwords, nil
}

// Err is why the keychain is locked or unreadable; nil when it is open or was never used.
func (k *Keychain) Err() error {
	return k.err
}

// open acts on the first query only, so it asks for the password at most once. It fails when the file cannot be read;
// a keychain that stays locked is open, and err keeps why.
func (k *Keychain) open(ctx context.Context) error {
	if k.opened != nil {
		return nil
	}
	if k.err != nil {
		return k.err
	}
	opened, err := keychainbreaker.Open(k.path)
	if err != nil {
		k.err = fmt.Errorf("open login keychain: %w", err)
		return k.err
	}
	k.opened = opened
	k.err = k.unlock(ctx)
	return nil
}

// unlock tries the login password, then the entropy file that macOS 26.4+ keychains also need. A failed unlock
// leaves the keychain open, so it still yields metadata.
func (k *Keychain) unlock(ctx context.Context) error {
	password, err := k.passwordFunc(ctx)
	if err != nil {
		return fmt.Errorf("%w: read password: %w", ErrLocked, err)
	}
	if password == "" {
		return ErrLocked
	}
	err = k.opened.UnlockWithPassword(password)
	if errors.Is(err, keychainbreaker.ErrWrongKey) {
		err = k.unlockWithEntropy(password)
	}
	if err != nil {
		return fmt.Errorf("%w: %w", ErrLocked, err)
	}
	return nil
}

// unlockWithEntropy covers a macOS 26.4+ login keychain, whose master key is derived from the password and the
// entropy file at EntropyPath. An absent file means the keychain is not entropy-protected, so the password was wrong.
func (k *Keychain) unlockWithEntropy(password string) error {
	data, err := os.ReadFile(k.opened.EntropyPath())
	if errors.Is(err, os.ErrNotExist) {
		return errWrongPassword
	}
	if err != nil {
		return fmt.Errorf("%w: %w", errEntropyUnreadable, err)
	}
	entropy, err := keychainbreaker.DecodeEntropy(data)
	if err != nil {
		return fmt.Errorf("decode entropy: %w", err)
	}
	err = k.opened.UnlockWithEntropy(password, entropy)
	if errors.Is(err, keychainbreaker.ErrWrongKey) {
		return errWrongPassword
	}
	return err
}
