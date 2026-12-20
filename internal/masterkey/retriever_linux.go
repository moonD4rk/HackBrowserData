//go:build linux

package masterkey

import (
	"context"
	"crypto/sha1"
	"crypto/sha256"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/godbus/dbus/v5"

	"github.com/moond4rk/hackbrowserdata/internal/crypto"
	"github.com/moond4rk/hackbrowserdata/internal/log"
)

// linuxParams follow https://source.chromium.org/chromium/chromium/src/+/main:components/os_crypt/os_crypt_linux.cc
var linuxParams = pbkdf2Params{
	salt:       []byte("saltysalt"),
	iterations: 1,
	keySize:    16,
	newHash:    sha1.New,
}

// portalKey derives the v12 key from the XDG portal app secret, matching Chromium's SecretPortalKeyProvider.
func portalKey(secret []byte) []byte {
	return crypto.HKDFKey(secret, []byte("fdo_portal_secret_salt"), []byte("HKDF-SHA-256 AES-256-GCM"), 32, sha256.New)
}

// platformRetrievers run in order: v10 headless, v11 keyring (native KWallet first, then the Secret Service), v12
// XDG portal; a profile can hold values of each.
var platformRetrievers = []keyRetriever{posixRetriever{}, kwalletRetriever{}, dbusRetriever{}, portalRetriever{}}

type dbusRetriever struct{}

func (dbusRetriever) Version() Version { return V11 }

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

func (dbusRetriever) Retrieve(ctx context.Context, locator Locator) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, secretCallTimeout)
	defer cancel()

	service, err := newSecretService(ctx)
	if err != nil {
		return nil, err
	}
	defer service.Close()

	secret, err := findStorageSecret(ctx, service, locator.SecretLabel)
	if err != nil {
		return nil, fmt.Errorf("%q: %w", locator.SecretLabel, err)
	}
	return linuxParams.deriveKey(secret), nil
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

// portalRetriever reads the XDG desktop portal app secret (Chromium's SecretPortalKeyProvider, the v12 scheme). It
// reads only a secret the portal already stored; it never calls RetrieveSecret, which would create one when missing.
type portalRetriever struct{}

func (portalRetriever) Version() Version { return V12 }

func (portalRetriever) Retrieve(ctx context.Context, locator Locator) ([]byte, error) {
	if locator.PortalAppID == "" {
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

	secret, err := findPortalSecret(ctx, service, locator.PortalAppID)
	switch {
	case errors.Is(err, errStorageNotFound):
		return nil, errNotApplicable
	case err != nil:
		return nil, err
	}
	return portalKey(secret), nil
}

// posixRetriever covers hosts without a keyring (headless, Docker, CI), mirroring Chromium's PosixKeyProvider.
type posixRetriever struct{}

func (posixRetriever) Version() Version { return V10 }

func (posixRetriever) Retrieve(context.Context, Locator) ([]byte, error) {
	return linuxParams.deriveKey([]byte("peanuts")), nil
}

// kwalletRetriever reads the v11 password from the native KWallet daemon, the direct store on KDE; a plain KDE session
// runs no Secret Service, so dbusRetriever only reaches the same wallet through its ksecretservice bridge.
type kwalletRetriever struct{}

func (kwalletRetriever) Version() Version { return V11 }

const (
	kwallet5Service  = "org.kde.kwalletd5"
	kwallet5Path     = "/modules/kwalletd5"
	kwallet6Service  = "org.kde.kwalletd6"
	kwallet6Path     = "/modules/kwalletd6"
	kwalletInterface = "org.kde.KWallet"
	kwalletAppID     = "HackBrowserData"
)

// kwalletStore is what the lookup needs from one kwalletd, so tests can stand in for D-Bus; shadowed names keep the
// call surface as small as the lookup needs.
type kwalletStore interface {
	isEnabled(ctx context.Context) (bool, error)
	networkWallet(ctx context.Context) (string, error)
	open(ctx context.Context, wallet, appID string) (int, error)
	close(ctx context.Context, wallet string) error
	hasEntry(ctx context.Context, handle int, folder, key, appID string) (bool, error)
	readPassword(ctx context.Context, handle int, folder, key, appID string) (string, error)
}

func kwalletFolder(storage string) string {
	// Chromium keeps the pair "<Product> Keys" / "<Product> Safe Storage" in the wallet.
	return strings.TrimSuffix(storage, " Safe Storage") + " Keys"
}

// findKWalletPassword gives each daemon a chance, since a host runs one of them; a wallet that stays locked reports
// as locked, and a wallet without the entry steps aside so the Secret Service can still have it.
func findKWalletPassword(ctx context.Context, stores []kwalletStore, storage string) ([]byte, error) {
	locked, reachable := false, false
	for _, store := range stores {
		enabled, err := store.isEnabled(ctx)
		if err != nil {
			log.Debugf("kwallet: %v", err)
			continue
		}
		reachable = true
		if !enabled {
			continue
		}
		password, err := readKWalletPassword(ctx, store, storage)
		switch {
		case err == nil:
			return linuxParams.deriveKey([]byte(password)), nil
		case errors.Is(err, errKeyringLocked):
			locked = true
		case errors.Is(err, errStorageNotFound):
		default:
			log.Debugf("kwallet: %v", err)
		}
	}
	switch {
	case ctx.Err() != nil:
		return nil, fmt.Errorf("kwallet lookup: %w", ctx.Err())
	case locked:
		return nil, errKeyringLocked
	case reachable:
		return nil, errStorageNotFound
	}
	return nil, errNotApplicable
}

// readKWalletPassword mirrors Chromium's kwallet backend: networkWallet names the default wallet, open returns a
// negative handle when the wallet would not unlock without a prompt, and the entry sits under the paired folder. An
// empty password is one the browser never finished writing; reading it back must not invent a key, so it reads as not
// found.
func readKWalletPassword(ctx context.Context, store kwalletStore, storage string) (string, error) {
	wallet, err := store.networkWallet(ctx)
	if err != nil {
		return "", err
	}
	handle, err := store.open(ctx, wallet, kwalletAppID)
	if err != nil {
		return "", err
	}
	if handle < 0 {
		return "", errKeyringLocked
	}
	defer store.close(ctx, wallet) // a read-only walk closes what it opened; a close failure must not fail the lookup
	folder := kwalletFolder(storage)
	has, err := store.hasEntry(ctx, handle, folder, storage, kwalletAppID)
	if err != nil {
		return "", err
	}
	if !has {
		return "", errStorageNotFound
	}
	password, err := store.readPassword(ctx, handle, folder, storage, kwalletAppID)
	switch {
	case err != nil:
		return "", err
	case password == "":
		return "", errStorageNotFound
	}
	return password, nil
}

func (kwalletRetriever) Retrieve(ctx context.Context, locator Locator) ([]byte, error) {
	if locator.SecretLabel == "" {
		return nil, errNotApplicable
	}
	ctx, cancel := context.WithTimeout(ctx, secretCallTimeout)
	defer cancel()
	connection, err := connectSessionBus(ctx)
	if err != nil {
		log.Debugf("kwallet: %v", err)
		return nil, errNotApplicable
	}
	defer connection.Close()
	daemons := []kwalletStore{
		kwalletDaemon{object: connection.Object(kwallet5Service, kwallet5Path)},
		kwalletDaemon{object: connection.Object(kwallet6Service, kwallet6Path)},
	}
	return findKWalletPassword(ctx, daemons, locator.SecretLabel)
}

// kwalletDaemon speaks org.kde.KWallet to one kwalletd on the session bus.
type kwalletDaemon struct{ object dbus.BusObject }

func (d kwalletDaemon) isEnabled(ctx context.Context) (bool, error) {
	var enabled bool
	if err := d.object.CallWithContext(ctx, kwalletInterface+".isEnabled", 0).Store(&enabled); err != nil {
		return false, fmt.Errorf("isEnabled: %w", err)
	}
	return enabled, nil
}

func (d kwalletDaemon) networkWallet(ctx context.Context) (string, error) {
	var wallet string
	if err := d.object.CallWithContext(ctx, kwalletInterface+".networkWallet", 0).Store(&wallet); err != nil {
		return "", fmt.Errorf("network wallet: %w", err)
	}
	return wallet, nil
}

func (d kwalletDaemon) open(ctx context.Context, wallet, appID string) (int, error) {
	var handle int32
	// wId is qlonglong on the wire: int32 makes real kwalletd reject the call as "No such method".
	if err := d.object.CallWithContext(ctx, kwalletInterface+".open", 0, wallet, int64(0), appID).Store(&handle); err != nil {
		return 0, fmt.Errorf("open wallet: %w", err)
	}
	return int(handle), nil
}

func (d kwalletDaemon) close(ctx context.Context, wallet string) error {
	var returnCode int32
	// close(wallet, force) is the only close kwalletd5 has; kwalletd6 takes it too.
	if err := d.object.CallWithContext(ctx, kwalletInterface+".close", 0, wallet, false).Store(&returnCode); err != nil {
		return fmt.Errorf("close wallet: %w", err)
	}
	return nil
}

func (d kwalletDaemon) hasEntry(ctx context.Context, handle int, folder, key, appID string) (bool, error) {
	var has bool
	if err := d.object.CallWithContext(ctx, kwalletInterface+".hasEntry", 0, int32(handle), folder, key, appID).Store(&has); err != nil {
		return false, fmt.Errorf("has entry: %w", err)
	}
	return has, nil
}

func (d kwalletDaemon) readPassword(ctx context.Context, handle int, folder, key, appID string) (string, error) {
	var password string
	call := d.object.CallWithContext(ctx, kwalletInterface+".readPassword", 0, int32(handle), folder, key, appID)
	if err := call.Store(&password); err != nil {
		return "", fmt.Errorf("read password: %w", err)
	}
	return password, nil
}
