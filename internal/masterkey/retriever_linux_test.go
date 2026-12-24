//go:build linux

package masterkey

import (
	"bufio"
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/godbus/dbus/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestBuiltInKey pins the v10 key to Chromium's kV10Key reference bytes.
func TestBuiltInKey(t *testing.T) {
	assert.Equal(t, []byte{
		0xfd, 0x62, 0x1f, 0xe5, 0xa2, 0xb4, 0x02, 0x53,
		0x9d, 0xfa, 0x14, 0x7c, 0xa9, 0x27, 0x27, 0x78,
	}, BuiltInKey())
}

// TestFindKeyringKey_KeyringAnswers checks that once the keyring has the key, KWallet is never opened, which on a
// real desktop would raise a dialog.
func TestFindKeyringKey_KeyringAnswers(t *testing.T) {
	calls := startKWallet(t, fakeKWallet{open: true, handle: 7, entries: map[string]string{"Chrome Keys/Chrome Safe Storage": "kde"}})
	exportKeyring(t, fakeKeyring{label: "Chrome Safe Storage", secret: "gnome"})

	key, err := FindKeyringKey(context.Background(), "Chrome Safe Storage")
	require.NoError(t, err)
	assert.Equal(t, deriveKey([]byte("gnome")), key, "the keyring's secret is used, not the wallet's")
	assert.Empty(t, calls, "the wallet is never opened once the keyring answers")
}

// TestFindPortalKey_FromKeyring reads the v12 key from the keyring's portal item (GetSecrets), deriving it, no KWallet.
func TestFindPortalKey_FromKeyring(t *testing.T) {
	startSessionBus(t)
	exportKeyring(t, fakeKeyring{secret: "portal"})

	key, err := FindPortalKey(context.Background(), "com.google.Chrome")
	require.NoError(t, err)
	assert.Equal(t, portalKey([]byte("portal")), key, "the portal secret is derived, not used raw")
}

func TestJoinReasons(t *testing.T) {
	first := errors.New("keyring: not found")
	second := errors.New("KWallet: read error")

	t.Run("every reason is reported", func(t *testing.T) {
		err := joinReasons(first, second)
		require.ErrorIs(t, err, first)
		require.ErrorIs(t, err, second)
	})

	t.Run("errNotApplicable is dropped before the join", func(t *testing.T) {
		require.ErrorIs(t, joinReasons(errNotApplicable, errNotApplicable), errNotApplicable, "all step-asides join to one step-aside, never a nil key")
		err := joinReasons(errNotApplicable, second)
		require.ErrorIs(t, err, second)
		require.NotErrorIs(t, err, errNotApplicable, "a step-aside must not make the whole join look not-applicable")
	})
}

// TestFindKeyringKey_ReportsEveryPlace: when neither place has the key, both reasons are reported, not just the last.
// The bus has a closed KWallet and no Secret Service, so the keyring fails to connect and the wallet reads as locked.
func TestFindKeyringKey_ReportsEveryPlace(t *testing.T) {
	startKWallet(t, fakeKWallet{handle: 7}) // open:false, so the wallet stays closed

	_, err := FindKeyringKey(context.Background(), "Chrome Safe Storage")
	require.Error(t, err)
	require.NotErrorIs(t, err, errNotApplicable)
	require.ErrorIs(t, err, errKeyringLocked, "the closed KWallet's reason is reported")
	assert.Contains(t, err.Error(), "secret", "the keyring's reason is reported too")
}

func TestLabelMatches(t *testing.T) {
	assert.True(t, labelMatches("Chrome Safe Storage", "Chrome Safe Storage"), "exact label")
	assert.True(t, labelMatches("Chrome Keys/Chrome Safe Storage", "Chrome Safe Storage"), "KWallet folder/entry form")
	assert.False(t, labelMatches("Chromium Safe Storage", "Chrome Safe Storage"), "a different browser must not match")
	assert.False(t, labelMatches("Chromium Keys/Chromium Safe Storage", "Chrome Safe Storage"), "nor its folder/entry form")
	assert.False(t, labelMatches("", "Chrome Safe Storage"), "an unreadable label must not match")
}

func TestFindStorageSecret(t *testing.T) {
	const storage = "Chrome Safe Storage"
	libsecret := map[string]string{"xdg:schema": "chrome_libsecret_os_crypt_password_v2"}
	kwallet := map[string]string{"xdg:schema": "org.qt.keychain", "user": storage}
	tests := []struct {
		name    string
		store   fakeSecretStore
		want    string
		wantErr error
	}{
		{
			name:  "libsecret item",
			store: fakeSecretStore{{attributes: libsecret, label: storage, secret: "gnome"}},
			want:  "gnome",
		},
		{
			name:  "KWallet folder/entry label",
			store: fakeSecretStore{{attributes: kwallet, label: "Chrome Keys/" + storage, secret: "kde"}},
			want:  "kde",
		},
		{
			name: "KWallet entry under another schema",
			store: fakeSecretStore{
				{attributes: map[string]string{"xdg:schema": "other", "user": storage}, label: "Chrome Keys/" + storage, secret: "kde"},
			},
			want: "kde",
		},
		{
			name:    "another browser's item",
			store:   fakeSecretStore{{attributes: libsecret, label: "Chromium Safe Storage", secret: "chromium"}},
			wantErr: errStorageNotFound,
		},
		{
			name: "stale path is skipped",
			store: fakeSecretStore{
				{attributes: libsecret, label: storage, stale: true},
				{attributes: libsecret, label: storage, secret: "live"},
			},
			want: "live",
		},
		{
			name:  "locked item that opens without a prompt",
			store: fakeSecretStore{{attributes: libsecret, label: storage, secret: "opened", locked: true, unlockable: true}},
			want:  "opened",
		},
		{
			name:    "wallet that stays locked",
			store:   fakeSecretStore{{attributes: libsecret, label: storage, secret: "hidden", locked: true}},
			wantErr: errKeyringLocked,
		},
		{
			name: "a later match wins over a locked wallet",
			store: fakeSecretStore{
				{attributes: libsecret, label: storage, secret: "hidden", locked: true},
				{attributes: kwallet, label: "Chrome Keys/" + storage, secret: "kde"},
			},
			want: "kde",
		},
		{
			name:    "empty store",
			wantErr: errStorageNotFound,
		},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			secret, err := findStorageSecret(context.Background(), testCase.store, storage)
			if testCase.wantErr != nil {
				require.ErrorIs(t, err, testCase.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, testCase.want, string(secret))
		})
	}
}

func TestFindPortalSecret(t *testing.T) {
	const appID = "com.google.Chrome"
	gnome := map[string]string{"xdg:schema": "org.freedesktop.portal.Secret", "app_id": appID}
	kde := map[string]string{"server": "xdg-desktop-portal", "user": appID}
	tests := []struct {
		name    string
		store   fakeSecretStore
		appID   string
		want    string
		wantErr error
	}{
		{
			// gnome-keyring never exports the object, so a per-item read fails (stale); only GetSecrets returns it.
			name:  "gnome portal item read via GetSecrets",
			store: fakeSecretStore{{attributes: gnome, secret: "gnome", stale: true, batchReadable: true}},
			appID: appID,
			want:  "gnome",
		},
		{
			name:  "kde portal item read via GetSecrets",
			store: fakeSecretStore{{attributes: kde, label: "xdg-desktop-portal/" + appID, secret: "kde", batchReadable: true}},
			appID: appID,
			want:  "kde",
		},
		{
			name:    "portal item that stays locked reads as locked",
			store:   fakeSecretStore{{attributes: gnome, secret: "hidden", stale: true, batchReadable: true, locked: true}},
			appID:   appID,
			wantErr: errKeyringLocked,
		},
		{
			name:    "no matching app id is not found",
			store:   fakeSecretStore{{attributes: gnome, secret: "x", stale: true, batchReadable: true}},
			appID:   "org.chromium.Chromium",
			wantErr: errStorageNotFound,
		},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			secret, err := findPortalSecret(context.Background(), testCase.store, testCase.appID)
			if testCase.wantErr != nil {
				require.ErrorIs(t, err, testCase.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, testCase.want, string(secret))
		})
	}
}

// TestPortalKey_Vector pins the v12 key derivation to an independently computed HKDF-SHA256 output.
func TestPortalKey_Vector(t *testing.T) {
	secret := make([]byte, 64)
	for i := range secret {
		secret[i] = byte(i)
	}
	want := "39ba5df998f8f1c032fac27b67d7359f8feda53482637745b35e4778295d32e7"
	assert.Equal(t, want, hex.EncodeToString(portalKey(secret)))
}

func TestLookupKeyringPortal_StepsAside(t *testing.T) {
	_, err := lookupKeyringPortal(context.Background(), "")
	require.ErrorIs(t, err, errNotApplicable, "no portal app id means no v12")
}

func TestFindStorageSecret_Timeout(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 0)
	defer cancel()
	store := fakeSecretStore{{attributes: map[string]string{"user": "Chrome Safe Storage"}, label: "Chrome Safe Storage", secret: "late"}}

	_, err := findStorageSecret(ctx, store, "Chrome Safe Storage")
	require.ErrorIs(t, err, context.DeadlineExceeded)
	assert.NotErrorIs(t, err, errStorageNotFound, "a lookup that ran out of time must not read as not found")
}

// busConfig names no service directory, so the bus starts no program: the system's would launch a real keyring.
const busConfig = `<busconfig>
  <type>session</type>
  <listen>unix:tmpdir=%s</listen>
  <policy context="default">
    <allow send_destination="*" eavesdrop="true"/>
    <allow eavesdrop="true"/>
    <allow own="*"/>
  </policy>
</busconfig>`

// startSessionBus gives the test a private session bus, so no real keyring is ever asked.
func startSessionBus(t *testing.T) {
	t.Helper()
	path, err := exec.LookPath("dbus-daemon")
	if err != nil {
		t.Skip("dbus-daemon is not installed")
	}
	directory, err := os.MkdirTemp("", "hbd-bus-*") // t.TempDir can be longer than a socket's path may be
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, os.RemoveAll(directory)) })
	config := filepath.Join(directory, "bus.conf")
	require.NoError(t, os.WriteFile(config, []byte(fmt.Sprintf(busConfig, directory)), 0o600))
	daemon := exec.Command(path, "--config-file="+config, "--nofork", "--print-address")
	output, err := daemon.StdoutPipe()
	require.NoError(t, err)
	require.NoError(t, daemon.Start())
	t.Cleanup(func() {
		assert.NoError(t, daemon.Process.Kill())
		assert.Error(t, daemon.Wait())
	})
	address, err := bufio.NewReader(output).ReadString('\n')
	require.NoError(t, err)
	t.Setenv("DBUS_SESSION_BUS_ADDRESS", strings.TrimSpace(address))
}

// fakeKeyring stands in for the Secret Service: it answers one storage query with its secret, and when calls is set it
// records the methods it received, so a test can check the order newSecretService asks them in.
type fakeKeyring struct {
	label  string
	secret string
	calls  chan<- string
}

func (k fakeKeyring) record(method string) {
	if k.calls != nil {
		k.calls <- method
	}
}

func (k fakeKeyring) Get(_, property string) (dbus.Variant, *dbus.Error) {
	k.record("Get " + property)
	if property == "Label" {
		return dbus.MakeVariant(k.label), nil
	}
	return dbus.MakeVariant([]dbus.ObjectPath{}), nil
}

func (k fakeKeyring) OpenSession(string, dbus.Variant) (dbus.Variant, dbus.ObjectPath, *dbus.Error) {
	k.record("OpenSession")
	return dbus.MakeVariant(""), "/session", nil
}

func (fakeKeyring) SearchItems(map[string]string) (unlocked, locked []dbus.ObjectPath, _ *dbus.Error) {
	return []dbus.ObjectPath{secretItemPath}, nil, nil
}

func (k fakeKeyring) GetSecret(dbus.ObjectPath) (dbusSecret, *dbus.Error) {
	return dbusSecret{Session: "/session", Value: []byte(k.secret)}, nil
}

func (k fakeKeyring) GetSecrets(items []dbus.ObjectPath, _ dbus.ObjectPath) (map[dbus.ObjectPath]dbusSecret, *dbus.Error) {
	secrets := make(map[dbus.ObjectPath]dbusSecret, len(items))
	for _, item := range items {
		secrets[item] = dbusSecret{Session: "/session", Value: []byte(k.secret)}
	}
	return secrets, nil
}

func TestNewSecretService_NeverOpensTheSessionFirst(t *testing.T) {
	startSessionBus(t)
	calls := make(chan string, 2)
	exportKeyring(t, fakeKeyring{calls: calls})

	service, err := newSecretService(context.Background())
	require.NoError(t, err)
	defer service.Close()
	require.Len(t, calls, 2)
	assert.Equal(t, []string{"Get Collections", "OpenSession"}, []string{<-calls, <-calls})
}

// fakeItem is one Secret Service item: a locked one reads only once unlocked, and a stale one never does. A
// batchReadable item answers GetSecrets but not a per-item read, as gnome-keyring's unexported portal items do.
type fakeItem struct {
	attributes    map[string]string
	label         string
	secret        string
	locked        bool
	unlockable    bool
	stale         bool
	batchReadable bool
}

type fakeSecretStore []fakeItem

func fakeItemPath(index int) dbus.ObjectPath {
	return dbus.ObjectPath("/item/" + strconv.Itoa(index))
}

func (s fakeSecretStore) item(path dbus.ObjectPath) fakeItem {
	for index, item := range s {
		if fakeItemPath(index) == path {
			return item
		}
	}
	return fakeItem{stale: true}
}

func (s fakeSecretStore) searchItems(ctx context.Context, attributes map[string]string) (unlocked, locked []dbus.ObjectPath, err error) {
	if ctx.Err() != nil {
		return nil, nil, ctx.Err()
	}
	for index, item := range s {
		if !hasAttributes(item.attributes, attributes) {
			continue
		}
		if item.locked {
			locked = append(locked, fakeItemPath(index))
		} else {
			unlocked = append(unlocked, fakeItemPath(index))
		}
	}
	return unlocked, locked, nil
}

func (s fakeSecretStore) unlock(_ context.Context, items []dbus.ObjectPath) ([]dbus.ObjectPath, error) {
	var opened []dbus.ObjectPath
	for _, path := range items {
		for index := range s {
			if fakeItemPath(index) == path && s[index].unlockable {
				s[index].locked = false
				opened = append(opened, path)
			}
		}
	}
	return opened, nil
}

func (s fakeSecretStore) itemLabel(_ context.Context, path dbus.ObjectPath) (string, error) {
	item := s.item(path)
	if item.stale {
		return "", errors.New("no such object")
	}
	return item.label, nil
}

func (s fakeSecretStore) itemSecret(_ context.Context, path dbus.ObjectPath) ([]byte, error) {
	item := s.item(path)
	switch {
	case item.stale:
		return nil, errors.New("no such object")
	case item.locked:
		return nil, errors.New("cannot get secret of a locked object")
	}
	return []byte(item.secret), nil
}

func (s fakeSecretStore) itemSecrets(_ context.Context, items []dbus.ObjectPath) (map[dbus.ObjectPath][]byte, error) {
	values := make(map[dbus.ObjectPath][]byte)
	for _, path := range items {
		if item := s.item(path); item.batchReadable && !item.locked {
			values[path] = []byte(item.secret)
		}
	}
	return values, nil
}

func hasAttributes(attributes, query map[string]string) bool {
	for key, value := range query {
		if attributes[key] != value {
			return false
		}
	}
	return true
}

const secretItemPath dbus.ObjectPath = "/item/0"

// exportKeyring runs keyring as the Secret Service on the test's existing session bus, both the service object and its
// one item object, so a lookup finds a key without asking KWallet.
func exportKeyring(t *testing.T, keyring fakeKeyring) {
	t.Helper()
	connection, err := dbus.ConnectSessionBus()
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, connection.Close()) })
	require.NoError(t, connection.Export(keyring, secretServicePath, secretServiceInterface))
	require.NoError(t, connection.Export(keyring, secretServicePath, "org.freedesktop.DBus.Properties"))
	require.NoError(t, connection.Export(keyring, secretItemPath, secretItemInterface))
	require.NoError(t, connection.Export(keyring, secretItemPath, "org.freedesktop.DBus.Properties"))
	_, err = connection.RequestName(secretServiceName, dbus.NameFlagDoNotQueue)
	require.NoError(t, err)
}
