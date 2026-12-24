// Package masterkey retrieves Chromium master keys; Firefox and Safari keep their own key paths.
package masterkey

import (
	"context"
	"errors"
	"fmt"
)

// Version is a Chromium ciphertext's version prefix.
type Version string

const (
	V10 Version = "v10"
	V11 Version = "v11"
	V12 Version = "v12"
	V20 Version = "v20"
)

// Set holds one user data dir's key per version; encoding/json writes it as keys.json's "keys" object.
type Set map[Version][]byte

// errNotApplicable is a lookup's way of stepping aside; it never counts as a failure.
var errNotApplicable = errors.New("not applicable")

// LoginKeychain is what key retrieval reads from the run's login keychain, on macOS.
type LoginKeychain interface {
	GenericPassword(ctx context.Context, account string) ([]byte, error)
}

// ABEElevator identifies a fork's elevation service for the payload, which cannot tell channels apart by exe name.
type ABEElevator struct {
	CLSID string   // braced, e.g. "{708860E0-F641-4611-8895-7D867DD3675B}"
	IIDs  []string // braced, newest first: the payload keeps the first one the service still answers
	Slot  uint8    // DecryptData's vtable index: Chrome/Brave/CocCoc 5, Edge 8, Avast 13
}

// Retrieval keeps the keys that worked beside Err, since one version failing never discards another.
type Retrieval struct {
	Keys Set
	Err  error // the versions whose every lookup failed; nil when none did
}

func (r *Retrieval) Add(version Version, key []byte, err error) {
	switch {
	case errors.Is(err, errNotApplicable):
	case err != nil:
		r.Err = errors.Join(r.Err, fmt.Errorf("%s: %w", version, err))
	default:
		if r.Keys == nil {
			r.Keys = make(Set)
		}
		r.Keys[version] = key
	}
}
