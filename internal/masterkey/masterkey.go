// Package masterkey retrieves Chromium master keys; Firefox and Safari keep their own key paths.
package masterkey

import (
	"context"
	"errors"
	"fmt"

	"github.com/moond4rk/hackbrowserdata/internal/log"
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

// lookup finds one version's key in one place.
type lookup struct {
	version Version
	place   string // for the log
	find    func() ([]byte, error)
}

// errNotApplicable is a lookup's way of stepping aside; it never counts as a failure.
var errNotApplicable = errors.New("retriever not applicable")

var errStorageNotFound = errors.New("not found in credential store") //nolint:unused // only used on darwin and linux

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

// retrieveAll runs the lookups in order and keeps the first key per version; a version fails only when every one of its
// lookups does.
func retrieveAll(lookups []lookup) Retrieval {
	keys := make(Set)
	var versions []Version
	failures := make(map[Version][]error)
	for _, current := range lookups {
		version := current.version
		if _, ok := keys[version]; ok {
			continue
		}
		if _, ok := failures[version]; !ok {
			versions = append(versions, version)
			failures[version] = nil
		}
		key, err := current.find()
		switch {
		case errors.Is(err, errNotApplicable):
		case err != nil:
			log.Debugf("%s key from the %s: %v", version, current.place, err)
			failures[version] = append(failures[version], err)
		case len(key) > 0:
			keys[version] = key
		}
	}

	var errs []error
	for _, version := range versions {
		if _, ok := keys[version]; !ok && len(failures[version]) > 0 {
			errs = append(errs, fmt.Errorf("%s: %w", version, errors.Join(failures[version]...)))
		}
	}
	return Retrieval{Keys: keys, Err: errors.Join(errs...)}
}
