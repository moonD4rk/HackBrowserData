package keychain

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"time"
)

const securityCommandTimeout = 30 * time.Second

// commandAnswer is what the security command said about one account.
type commandAnswer struct {
	password []byte
	err      error
}

// askSecurityCommand runs the security command once per account; a second browser with the same account would
// otherwise prompt the user again.
func (k *Keychain) askSecurityCommand(ctx context.Context, account string) ([]byte, error) {
	if answer, ok := k.commandAnswers[account]; ok {
		return answer.password, answer.err
	}
	password, err := runSecurityCommand(ctx, account)
	k.commandAnswers[account] = commandAnswer{password: password, err: err}
	return password, err
}

func runSecurityCommand(ctx context.Context, account string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, securityCommandTimeout)
	defer cancel()

	var stdout, stderr bytes.Buffer
	command := exec.CommandContext(ctx, "security", "find-generic-password", "-wa", strings.TrimSpace(account)) //nolint:gosec
	command.Stdout = &stdout
	command.Stderr = &stderr

	if err := command.Run(); err != nil {
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return nil, fmt.Errorf("security command timed out after %s", securityCommandTimeout)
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
		return nil, fmt.Errorf("security command: %s", strings.TrimSpace(stderr.String()))
	}

	secret := bytes.TrimSpace(stdout.Bytes())
	if len(secret) == 0 {
		return nil, fmt.Errorf("security command: empty secret for %s", account)
	}
	return secret, nil
}
