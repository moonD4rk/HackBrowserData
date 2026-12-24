//go:build darwin

package masterkey

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"time"

	"github.com/moond4rk/keychainbreaker"

	"github.com/moond4rk/hackbrowserdata/internal/keychain"
	"github.com/moond4rk/hackbrowserdata/internal/log"
)

// pbkdf2Iterations follows Chromium's os_crypt_mac.mm:
// https://source.chromium.org/chromium/chromium/src/+/master:components/os_crypt/os_crypt_mac.mm;l=157
const pbkdf2Iterations = 1003

const securityCmdTimeout = 30 * time.Second

// Retriever finds the master keys of one run's browsers. It keeps the answers of the lookups that are slow or prompt,
// so each is asked once, however many user data dirs need the same key.
type Retriever struct {
	keychain LoginKeychain
	dump     *keychainDump // nil until the first lookup
	answers  map[string]commandAnswer
}

type keychainDump struct {
	records []keychainbreaker.GenericPassword
	err     error
}

// commandAnswer is what the security command said about one keychain account.
type commandAnswer struct {
	key []byte
	err error
}

// NewRetriever takes the run's login keychain; nil leaves its keys to the other lookups.
func NewRetriever(loginKeychain LoginKeychain) *Retriever {
	return &Retriever{keychain: loginKeychain, answers: make(map[string]commandAnswer)}
}

// Retrieve finds the v10 key, the only one on macOS. The security command goes last, because it may prompt.
func (r *Retriever) Retrieve(ctx context.Context, keychainAccount string) Retrieval {
	return retrieveAll([]lookup{
		{V10, "securityd dump", func() ([]byte, error) { return r.lookupDump(keychainAccount) }},
		{V10, "login keychain", func() ([]byte, error) { return r.lookupKeychain(ctx, keychainAccount) }},
		{V10, "security command", func() ([]byte, error) { return r.askSecurityCommand(ctx, keychainAccount) }},
	})
}

// lookupDump steps aside on failure: the common "needs root" case isn't warning-worthy and would drown real warnings.
func (r *Retriever) lookupDump(keychainAccount string) ([]byte, error) {
	if r.dump == nil {
		records, err := decryptKeychainRecords()
		r.dump = &keychainDump{records: records, err: err}
	}
	if r.dump.err != nil {
		log.Debugf("gcoredump: %v", r.dump.err)
		return nil, errNotApplicable
	}

	key, err := findStorageKey(r.dump.records, keychainAccount)
	if err != nil {
		log.Debugf("gcoredump: %v", err)
		return nil, errNotApplicable
	}
	return key, nil
}

func findStorageKey(records []keychainbreaker.GenericPassword, keychainAccount string) ([]byte, error) {
	for _, genericPassword := range records {
		if genericPassword.Account == keychainAccount {
			return deriveKey(genericPassword.Password), nil
		}
	}
	return nil, fmt.Errorf("%q: %w", keychainAccount, errStorageNotFound)
}

// lookupKeychain steps aside without a keychain or with a locked one; the keychain reports why once for the run.
func (r *Retriever) lookupKeychain(ctx context.Context, keychainAccount string) ([]byte, error) {
	if r.keychain == nil {
		return nil, errNotApplicable
	}
	secret, err := r.keychain.GenericPassword(ctx, keychainAccount)
	if errors.Is(err, keychain.ErrLocked) {
		return nil, errNotApplicable
	}
	if err != nil {
		return nil, err
	}
	return deriveKey(secret), nil
}

// askSecurityCommand asks once per account: a second dir with the same one would prompt again.
func (r *Retriever) askSecurityCommand(ctx context.Context, keychainAccount string) ([]byte, error) {
	if answer, ok := r.answers[keychainAccount]; ok {
		return answer.key, answer.err
	}
	key, err := runSecurityCommand(ctx, keychainAccount)
	r.answers[keychainAccount] = commandAnswer{key: key, err: err}
	return key, err
}

func runSecurityCommand(ctx context.Context, keychainAccount string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, securityCmdTimeout)
	defer cancel()

	var stdout, stderr bytes.Buffer
	command := exec.CommandContext(ctx, "security", "find-generic-password", "-wa", strings.TrimSpace(keychainAccount)) //nolint:gosec
	command.Stdout = &stdout
	command.Stderr = &stderr

	if err := command.Run(); err != nil {
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return nil, fmt.Errorf("security command timed out after %s", securityCmdTimeout)
		}
		message := strings.TrimSpace(stderr.String())
		var exitErr *exec.ExitError
		switch {
		case message != "":
			return nil, fmt.Errorf("security command: %w (%s)", err, message)
		case errors.As(err, &exitErr):
			// `security` exits non-zero with empty stderr when the prompt is denied; say so instead of a bare exit status.
			return nil, fmt.Errorf("security command: %w (likely keychain access denied or wrong password)", err)
		default:
			return nil, fmt.Errorf("security command: %w", err)
		}
	}
	if stderr.Len() > 0 {
		return nil, fmt.Errorf("keychain: %s", strings.TrimSpace(stderr.String()))
	}

	secret := bytes.TrimSpace(stdout.Bytes())
	if len(secret) == 0 {
		return nil, fmt.Errorf("keychain: empty secret for %s", keychainAccount)
	}

	return deriveKey(secret), nil
}
