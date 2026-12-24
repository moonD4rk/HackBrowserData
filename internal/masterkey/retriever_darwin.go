//go:build darwin

package masterkey

import "context"

// pbkdf2Iterations follows Chromium's os_crypt_mac.mm:
// https://source.chromium.org/chromium/chromium/src/+/master:components/os_crypt/os_crypt_mac.mm;l=157
const pbkdf2Iterations = 1003

// Retriever finds the master keys of one run's browsers. On macOS the only key is v10, derived from the password the
// login keychain holds; the keychain asks its own sources and remembers their answers, so this keeps no state.
type Retriever struct {
	keychain LoginKeychain
}

// NewRetriever takes the run's login keychain; nil leaves v10 unretrieved.
func NewRetriever(loginKeychain LoginKeychain) *Retriever {
	return &Retriever{keychain: loginKeychain}
}

// Retrieve finds the v10 key, the only one on macOS.
func (r *Retriever) Retrieve(ctx context.Context, keychainAccount string) Retrieval {
	return retrieveAll([]lookup{
		{V10, "login keychain", func() ([]byte, error) {
			if r.keychain == nil {
				return nil, errNotApplicable
			}
			password, err := r.keychain.GenericPassword(ctx, keychainAccount)
			if err != nil {
				return nil, err
			}
			return deriveKey(password), nil
		}},
	})
}
