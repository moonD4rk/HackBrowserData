//go:build linux

package masterkey

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/godbus/dbus/v5"

	"github.com/moond4rk/hackbrowserdata/internal/crypto"
	"github.com/moond4rk/hackbrowserdata/internal/log"
)

// pbkdf2Iterations follows https://source.chromium.org/chromium/chromium/src/+/main:components/os_crypt/os_crypt_linux.cc
const pbkdf2Iterations = 1

// portalKey derives the v12 key from the XDG portal app secret, matching Chromium's SecretPortalKeyProvider.
func portalKey(secret []byte) []byte {
	return crypto.HKDFKey(secret, []byte("fdo_portal_secret_salt"), []byte("HKDF-SHA-256 AES-256-GCM"), 32, sha256.New)
}

// Retriever finds the master keys of one run's browsers. It holds nothing, as each lookup opens and closes its own
// D-Bus connection.
type Retriever struct{}

// NewRetriever needs no login keychain, which only macOS has.
func NewRetriever(LoginKeychain) *Retriever { return &Retriever{} }

// Retrieve finds a key per version, because one profile can hold them all: v10 needs no keyring, v11 is in the keyring
// or KWallet, and v12 comes from the XDG portal's secret, kept in either one.
func (*Retriever) Retrieve(ctx context.Context, keyringLabel, portalAppID string) Retrieval {
	return retrieveAll([]lookup{
		{V10, "browser's own password", func() ([]byte, error) { return builtInKey(), nil }},
		{V11, "keyring", func() ([]byte, error) { return lookupKeyring(ctx, keyringLabel) }},
		{V11, "KWallet", func() ([]byte, error) { return lookupKWallet(ctx, keyringLabel) }},
		{V12, "keyring", func() ([]byte, error) { return lookupKeyringPortal(ctx, portalAppID) }},
		{V12, "KWallet", func() ([]byte, error) { return lookupKWalletPortal(ctx, portalAppID) }},
	})
}

// builtInKey covers hosts without a keyring (headless, Docker, CI), mirroring Chromium's PosixKeyProvider.
func builtInKey() []byte {
	return deriveKey([]byte("peanuts"))
}

const (
	secretServiceName      = "org.freedesktop.secrets"
	secretServicePath      = "/org/freedesktop/secrets"
	secretServiceInterface = "org.freedesktop.Secret.Service"
	secretItemInterface    = "org.freedesktop.Secret.Item"
	secretSessionInterface = "org.freedesktop.Secret.Session"
	propertiesGet          = "org.freedesktop.DBus.Properties.Get"
	secretCallTimeout      = 10 * time.Second
)

var errKeyringLocked = errors.New("keyring or wallet is locked")

func lookupKeyring(ctx context.Context, keyringLabel string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, secretCallTimeout)
	defer cancel()

	service, err := newSecretService(ctx)
	if err != nil {
		return nil, err
	}
	defer service.Close()

	secret, err := findStorageSecret(ctx, service, keyringLabel)
	if err != nil {
		return nil, fmt.Errorf("%q: %w", keyringLabel, err)
	}
	return deriveKey(secret), nil
}

// secretStore is what the lookups need from the Secret Service, so tests can stand in for D-Bus. itemSecrets reads a
// batch in one call, the only way to read gnome-keyring's portal items, whose D-Bus objects it never exports.
type secretStore interface {
	searchItems(ctx context.Context, attributes map[string]string) (unlocked, locked []dbus.ObjectPath, err error)
	unlock(ctx context.Context, items []dbus.ObjectPath) ([]dbus.ObjectPath, error)
	itemLabel(ctx context.Context, item dbus.ObjectPath) (string, error)
	itemSecret(ctx context.Context, item dbus.ObjectPath) ([]byte, error)
	itemSecrets(ctx context.Context, items []dbus.ObjectPath) (map[dbus.ObjectPath][]byte, error)
}

// searchQueries find the storage item by libsecret's schema (GNOME), KWallet's schema, and KWallet's entry-name
// attribute, the last independent of the schema label, which KWallet versions set inconsistently.
func searchQueries(storage string) []map[string]string {
	return []map[string]string{
		{"xdg:schema": "chrome_libsecret_os_crypt_password_v2"},
		{"xdg:schema": "org.qt.keychain"},
		{"user": storage},
	}
}

// findStorageSecret tries each query; a match behind a wallet that stays locked reads as locked, not as not found.
func findStorageSecret(ctx context.Context, store secretStore, storage string) ([]byte, error) {
	locked := false
	for _, attributes := range searchQueries(storage) {
		secret, err := searchStorageSecret(ctx, store, attributes, storage)
		switch {
		case err == nil:
			return secret, nil
		case errors.Is(err, errKeyringLocked):
			locked = true
		case !errors.Is(err, errStorageNotFound):
			log.Debugf("secret service %v: %v", attributes, err)
		}
	}
	switch {
	case ctx.Err() != nil:
		return nil, fmt.Errorf("secret service lookup: %w", ctx.Err())
	case locked:
		return nil, errKeyringLocked
	}
	return nil, errStorageNotFound
}

// searchStorageSecret relies on SearchItems, which resolves only live items, and reads each match on its own, so a
// stale path that fails is skipped (a whole-collection read aborts on it instead).
func searchStorageSecret(ctx context.Context, store secretStore, attributes map[string]string, storage string) ([]byte, error) {
	items, stillLocked, err := searchAndUnlock(ctx, store, attributes)
	if err != nil {
		return nil, err
	}
	for _, item := range items {
		label, err := store.itemLabel(ctx, item)
		if err != nil {
			log.Debugf("secret item %s: %v", item, err)
			continue
		}
		if !labelMatches(label, storage) {
			continue
		}
		secret, err := store.itemSecret(ctx, item)
		if err != nil {
			log.Debugf("secret item %s: %v", item, err)
			continue
		}
		if len(secret) > 0 {
			return secret, nil
		}
	}
	if stillLocked {
		return nil, errKeyringLocked
	}
	return nil, errStorageNotFound
}

// searchAndUnlock resolves a query to live item paths, unlocking any that open without a prompt; stillLocked is set
// when a locked item stayed locked, which the callers report as errKeyringLocked rather than as not found.
func searchAndUnlock(ctx context.Context, store secretStore, attributes map[string]string) ([]dbus.ObjectPath, bool, error) {
	unlocked, locked, err := store.searchItems(ctx, attributes)
	if err != nil {
		return nil, false, err
	}
	if len(locked) == 0 {
		return unlocked, false, nil
	}
	opened, err := store.unlock(ctx, locked)
	if err != nil {
		log.Debugf("secret service: %v", err)
	}
	return append(unlocked, opened...), len(opened) < len(locked), nil
}

// findPortalSecret looks up the XDG portal app secret by its app id; a secret behind a wallet that stays locked reads
// as locked, and no match steps aside so a profile whose browser never wrote a v12 value gets no error row.
func findPortalSecret(ctx context.Context, store secretStore, appID string) ([]byte, error) {
	locked := false
	for _, attributes := range portalQueries(appID) {
		secret, err := searchPortalSecret(ctx, store, attributes)
		switch {
		case err == nil:
			return secret, nil
		case errors.Is(err, errKeyringLocked):
			locked = true
		case !errors.Is(err, errStorageNotFound):
			log.Debugf("portal secret %v: %v", attributes, err)
		}
	}
	switch {
	case ctx.Err() != nil:
		return nil, fmt.Errorf("portal secret lookup: %w", ctx.Err())
	case locked:
		return nil, errKeyringLocked
	}
	return nil, errStorageNotFound
}

// portalQueries find the app secret by gnome-keyring's portal schema and app_id, then by ksecretd's synthesized
// folder and entry, which carry no schema.
func portalQueries(appID string) []map[string]string {
	return []map[string]string{
		{"xdg:schema": "org.freedesktop.portal.Secret", "app_id": appID},
		{"server": "xdg-desktop-portal", "user": appID},
	}
}

// searchPortalSecret reads matches with GetSecrets, the one call both gnome-keyring (whose portal item objects are
// never exported) and ksecretd answer; GetSecrets is mandatory in the Secret Service API, so there is no fallback.
func searchPortalSecret(ctx context.Context, store secretStore, attributes map[string]string) ([]byte, error) {
	items, stillLocked, err := searchAndUnlock(ctx, store, attributes)
	if err != nil {
		return nil, err
	}
	secrets, err := store.itemSecrets(ctx, items)
	if err != nil {
		return nil, err
	}
	for _, item := range items {
		if secret := secrets[item]; len(secret) > 0 {
			return secret, nil
		}
	}
	if stillLocked {
		return nil, errKeyringLocked
	}
	return nil, errStorageNotFound
}

// labelMatches accepts the exact Secret Service label and KWallet's "<folder>/<storage>" form.
func labelMatches(label, storage string) bool {
	return label == storage || strings.HasSuffix(label, "/"+storage)
}

type secretService struct {
	connection *dbus.Conn
	object     dbus.BusObject
	session    dbus.ObjectPath
}

func newSecretService(ctx context.Context) (*secretService, error) {
	connection, err := connectSessionBus(ctx)
	if err != nil {
		return nil, fmt.Errorf("dbus session: %w", err)
	}
	service := &secretService{connection: connection, object: connection.Object(secretServiceName, secretServicePath)}
	// gnome-keyring can crash when a connection's first call is OpenSession, so a harmless read goes first.
	if err := service.object.CallWithContext(ctx, propertiesGet, 0, secretServiceInterface, "Collections").Err; err != nil {
		return nil, errors.Join(fmt.Errorf("open secret session: %w", err), connection.Close())
	}
	call := service.object.CallWithContext(ctx, secretServiceInterface+".OpenSession", 0, "plain", dbus.MakeVariant(""))
	var output dbus.Variant
	if err := call.Store(&output, &service.session); err != nil {
		return nil, errors.Join(fmt.Errorf("open secret session: %w", err), connection.Close())
	}
	return service, nil
}

// connectSessionBus never launches a bus, unlike dbus.SessionBus, and ties the connection to ctx, so the deadline
// bounds connecting and every later call, Close included.
func connectSessionBus(ctx context.Context) (*dbus.Conn, error) {
	connection, err := dbus.SessionBusPrivateNoAutoStartup(dbus.WithContext(ctx))
	if err != nil {
		return nil, err
	}
	if err := connection.Auth(nil); err != nil {
		return nil, errors.Join(err, connection.Close())
	}
	if err := connection.Hello(); err != nil {
		return nil, errors.Join(err, connection.Close())
	}
	return connection, nil
}

func (s *secretService) Close() error {
	call := s.connection.Object(secretServiceName, s.session).Call(secretSessionInterface+".Close", 0)
	return errors.Join(call.Err, s.connection.Close())
}

func (s *secretService) searchItems(ctx context.Context, attributes map[string]string) (unlocked, locked []dbus.ObjectPath, err error) {
	call := s.object.CallWithContext(ctx, secretServiceInterface+".SearchItems", 0, attributes)
	if err = call.Store(&unlocked, &locked); err != nil {
		return nil, nil, fmt.Errorf("search items: %w", err)
	}
	return unlocked, locked, nil
}

// unlock keeps only what opens without a prompt; a returned prompt path (not "/") means a GUI dialog is needed,
// which a non-interactive extraction skips rather than block on.
func (s *secretService) unlock(ctx context.Context, items []dbus.ObjectPath) ([]dbus.ObjectPath, error) {
	call := s.object.CallWithContext(ctx, secretServiceInterface+".Unlock", 0, items)
	var unlocked []dbus.ObjectPath
	var prompt dbus.ObjectPath
	if err := call.Store(&unlocked, &prompt); err != nil {
		return nil, fmt.Errorf("unlock items: %w", err)
	}
	return unlocked, nil
}

func (s *secretService) itemLabel(ctx context.Context, item dbus.ObjectPath) (string, error) {
	call := s.connection.Object(secretServiceName, item).CallWithContext(ctx, propertiesGet, 0, secretItemInterface, "Label")
	var label string
	if err := call.Store(&label); err != nil {
		return "", fmt.Errorf("read label: %w", err)
	}
	return label, nil
}

func (s *secretService) itemSecret(ctx context.Context, item dbus.ObjectPath) ([]byte, error) {
	call := s.connection.Object(secretServiceName, item).CallWithContext(ctx, secretItemInterface+".GetSecret", 0, s.session)
	var reply dbusSecret
	if err := call.Store(&reply); err != nil {
		return nil, fmt.Errorf("get secret: %w", err)
	}
	return reply.Value, nil
}

// itemSecrets reads several items in one call; gnome-keyring answers here for portal items it never exports as objects.
func (s *secretService) itemSecrets(ctx context.Context, items []dbus.ObjectPath) (map[dbus.ObjectPath][]byte, error) {
	if len(items) == 0 {
		return nil, nil
	}
	call := s.object.CallWithContext(ctx, secretServiceInterface+".GetSecrets", 0, items, s.session)
	var replies map[dbus.ObjectPath]dbusSecret
	if err := call.Store(&replies); err != nil {
		return nil, fmt.Errorf("get secrets: %w", err)
	}
	values := make(map[dbus.ObjectPath][]byte, len(replies))
	for path, reply := range replies {
		values[path] = reply.Value
	}
	return values, nil
}

// dbusSecret is the org.freedesktop.Secret.Item.GetSecret reply; a plain session leaves Value unencrypted.
type dbusSecret struct {
	Session     dbus.ObjectPath
	Parameters  []byte
	Value       []byte
	ContentType string
}

// lookupKeyringPortal reads the XDG desktop portal app secret (Chromium's SecretPortalKeyProvider, the v12 scheme). It
// reads only a secret the portal already stored; it never calls RetrieveSecret, which would create one when missing.
func lookupKeyringPortal(ctx context.Context, portalAppID string) ([]byte, error) {
	if portalAppID == "" {
		return nil, errNotApplicable
	}
	ctx, cancel := context.WithTimeout(ctx, secretCallTimeout)
	defer cancel()

	service, err := newSecretService(ctx)
	if err != nil {
		log.Debugf("portal secret: %v", err)
		return nil, errNotApplicable
	}
	defer service.Close()

	secret, err := findPortalSecret(ctx, service, portalAppID)
	switch {
	case errors.Is(err, errStorageNotFound):
		return nil, errNotApplicable
	case err != nil:
		return nil, err
	}
	return portalKey(secret), nil
}
