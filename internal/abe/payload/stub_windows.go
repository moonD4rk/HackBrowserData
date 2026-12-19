//go:build windows && !(amd64 && abe_embed)

package payload

import "errors"

const Embedded = false

// Get fails in a build without the payload: the windows/amd64 release embeds it, every other build links this stub.
func Get() ([]byte, error) {
	return nil, errors.New("payload not embedded in this build; the windows 64-bit release has it (from source: make build-windows)")
}
