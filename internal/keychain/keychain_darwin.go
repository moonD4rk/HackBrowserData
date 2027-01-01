package keychain

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/moond4rk/keychainbreaker"

	"github.com/moond4rk/hackbrowserdata/internal/log"
)

// errLocked reports that no usable password was supplied, so the keychain file yields metadata only. GenericPassword
// leaves it out of the reasons it returns, because Err() already carries it once and need not repeat it per browser.
var errLocked = errors.New("login keychain is locked")

var errNotFound = errors.New("not found in login keychain")

var errWrongPassword = errors.New("wrong login password")

// errEntropyUnreadable cannot tell a wrong password from a right one: on macOS 26.4+ only the entropy file can, and
// only root can read it.
var errEntropyUnreadable = errors.New("the password alone did not unlock it and the entropy file is unreadable")

// Keychain owns the user's login keychain for one run and caches what each source answers.
type Keychain struct {
	path           string
	passwordFunc   PasswordFunc
	opened         *keychainbreaker.Keychain // nil until the first query, and when the file cannot be read
	err            error                     // why the file is locked or unreadable
	dump           *securitydDump            // nil until the first query; the securityd dump, scanned once
	commandAnswers map[string]commandAnswer  // the security command's answer per account
}

// securitydDump is the one securityd memory dump of the run, shared by every account.
type securitydDump struct {
	records []keychainbreaker.GenericPassword
	err     error
}

// New does no I/O, so building a handle never prompts; the first query opens the login keychain in homeDir.
func New(homeDir string, passwordFunc PasswordFunc) *Keychain {
	return &Keychain{
		path:           filepath.Join(homeDir, "Library", "Keychains", "login.keychain-db"),
		passwordFunc:   passwordFunc,
		commandAnswers: make(map[string]commandAnswer),
	}
}

// GenericPassword returns a browser's Safe Storage password from the first source that has it: the securityd dump
// (built only with -tags keychain_gcore), then the login keychain file, then the security command, which comes last
// because it may prompt the user.
func (k *Keychain) GenericPassword(ctx context.Context, account string) ([]byte, error) {
	if password, ok := k.searchDump(account); ok {
		return password, nil
	}
	password, fileErr := k.searchFile(ctx, account)
	if fileErr == nil {
		return password, nil
	}
	if errors.Is(fileErr, errLocked) {
		// A locked file's reason reaches the user through Err(), so the result is the security command's alone.
		return k.askSecurityCommand(ctx, account)
	}
	log.Debugf("keychain file: %v", fileErr)
	password, commandErr := k.askSecurityCommand(ctx, account)
	if commandErr == nil {
		return password, nil
	}
	return nil, errors.Join(fileErr, commandErr)
}

// searchDump scans the securityd memory dump once per run; any failure (commonly "needs root") steps aside with a -v
// line, so it never drowns out the reasons the other sources report.
func (k *Keychain) searchDump(account string) ([]byte, bool) {
	if k.dump == nil {
		records, err := dumpRecords(k.path)
		k.dump = &securitydDump{records: records, err: err}
	}
	if k.dump.err != nil {
		log.Debugf("keychain securityd dump: %v", k.dump.err)
		return nil, false
	}
	password, err := findAccountPassword(k.dump.records, account)
	if err != nil {
		log.Debugf("keychain securityd dump: %v", err)
		return nil, false
	}
	return password, true
}

func (k *Keychain) searchFile(ctx context.Context, account string) ([]byte, error) {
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
	return findAccountPassword(items, account)
}

// findAccountPassword returns the first matching record whose password decrypted; a nil Password means the record
// failed to decrypt, so it counts as not found and the caller tries the next source.
func findAccountPassword(records []keychainbreaker.GenericPassword, account string) ([]byte, error) {
	for _, record := range records {
		if record.Account != account || record.Password == nil {
			continue
		}
		return record.Password, nil
	}
	return nil, fmt.Errorf("%q: %w", account, errNotFound)
}

// InternetPasswords leaves the secrets empty when the keychain is locked. It never runs the security command, so
// listing never prompts.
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
		return fmt.Errorf("%w: read password: %w", errLocked, err)
	}
	if password == "" {
		return errLocked
	}
	err = k.opened.UnlockWithPassword(password)
	if errors.Is(err, keychainbreaker.ErrWrongKey) {
		err = k.unlockWithEntropy(password)
	}
	if err != nil {
		return fmt.Errorf("%w: %w", errLocked, err)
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
