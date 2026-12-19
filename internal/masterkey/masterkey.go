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

// keyRetriever obtains one version's key from one OS secret store.
type keyRetriever interface {
	Version() Version
	Retrieve(ctx context.Context, loc Locator) ([]byte, error)
}

// errNotApplicable is a retriever's way of stepping aside; it never counts as a failure.
var errNotApplicable = errors.New("retriever not applicable")

var errStorageNotFound = errors.New("not found in credential store") //nolint:unused // only used on darwin and linux

// Locator is where one user data dir's keys are found; each retriever reads only the fields of its OS.
type Locator struct {
	LocalState          string // the copied Local State; "" when the user data dir has none
	SecretLabel         string // macOS Keychain account / Linux D-Bus Secret Service label
	PortalAppID         string // Linux: the XDG portal app id whose v12 secret decrypts this dir; "" = no v12
	Executable          string
	ExecutableFallbacks []string
	ABE                 *ABEElevator  // Windows ABE identity; nil leaves a browser on DPAPI alone
	Keychain            LoginKeychain // macOS: the run's login keychain; nil elsewhere
}

// LoginKeychain is the one method the macOS v10 retriever reads from the run's login keychain.
type LoginKeychain interface {
	GenericPassword(ctx context.Context, account string) ([]byte, error)
}

// ABEElevator names a Chromium fork's elevation-service COM object: the class to
// create, its IElevator IIDs, and the vtable slot of DecryptData. The Go browser
// table is the sole source of these; the payload is handed them and never guesses.
type ABEElevator struct {
	CLSID string   // elevation service CLSID, braced, e.g. "{708860E0-F641-4611-8895-7D867DD3675B}"
	IIDs  []string // IElevator IIDs, braced; newest first, as the payload tries them
	Slot  uint8    // DecryptData's vtable index: Chrome/Brave/CocCoc 5, Edge 8, Avast 13
}

// Retrieval keeps the keys that worked beside Err, since one version failing never discards another.
type Retrieval struct {
	Keys Set
	Err  error // the versions whose every retriever failed; nil when none did
}

// RetrieveAll keeps the first key per version; a version fails only when every one of its retrievers fails.
func RetrieveAll(ctx context.Context, locator Locator) Retrieval {
	return retrieveAll(ctx, locator, platformRetrievers)
}

func retrieveAll(ctx context.Context, locator Locator, retrievers []keyRetriever) Retrieval {
	keys := make(Set)
	var versions []Version
	failures := make(map[Version][]error)
	for _, retriever := range retrievers {
		version := retriever.Version()
		if _, ok := keys[version]; ok {
			continue
		}
		if _, ok := failures[version]; !ok {
			versions = append(versions, version)
			failures[version] = nil
		}
		key, err := retriever.Retrieve(ctx, locator)
		switch {
		case errors.Is(err, errNotApplicable):
		case err != nil:
			log.Debugf("%s retriever %T failed: %v", version, retriever, err)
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
