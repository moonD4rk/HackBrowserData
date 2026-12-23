package masterkey

import (
	"context"
	"fmt"
	"testing"

	"github.com/godbus/dbus/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// fakeKWallet answers as a KWallet daemon does, and notes the calls that open or close a wallet.
type fakeKWallet struct {
	open    bool
	handle  int32
	entries map[string]string
	calls   chan string
}

func (w fakeKWallet) NetworkWallet() (string, *dbus.Error) { return "kdewallet", nil }

func (w fakeKWallet) IsOpen(name string) (bool, *dbus.Error) {
	return w.open && name == "kdewallet", nil
}

// Open notes the call's signature, because KWallet answers only the exact one while godbus converts integers.
func (w fakeKWallet) Open(message dbus.Message, name string, _ int64, app string) (int32, *dbus.Error) {
	w.calls <- fmt.Sprintf("open(%v) %s as %s", message.Headers[dbus.FieldSignature].Value(), name, app)
	return w.handle, nil
}

func (w fakeKWallet) Close(handle int32, force bool, app string) (int32, *dbus.Error) {
	w.calls <- fmt.Sprintf("close %d force=%t as %s", handle, force, app)
	return 0, nil
}

func (w fakeKWallet) ReadPassword(_ int32, folder, entry, _ string) (string, *dbus.Error) {
	return w.entries[folder+"/"+entry], nil
}

func (w fakeKWallet) ReadEntry(_ int32, folder, entry, _ string) ([]byte, *dbus.Error) {
	return []byte(w.entries[folder+"/"+entry]), nil
}

// startKWallet runs fake as the only KWallet daemon on a private session bus.
func startKWallet(t *testing.T, fake fakeKWallet) {
	t.Helper()
	startSessionBus(t)
	connection, err := dbus.ConnectSessionBus()
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, connection.Close()) })
	t.Cleanup(CloseKWallet)
	names := map[string]string{
		"NetworkWallet": "networkWallet", "IsOpen": "isOpen", "Open": "open", "Close": "close",
		"ReadPassword": "readPassword", "ReadEntry": "readEntry",
	}
	require.NoError(t, connection.ExportWithMap(fake, names, "/modules/kwalletd5", "org.kde.KWallet"))
	_, err = connection.RequestName("org.kde.kwalletd5", dbus.NameFlagDoNotQueue)
	require.NoError(t, err)
}

func TestKWallet(t *testing.T) {
	chrome := Locator{SecretLabel: "Chrome Safe Storage", PortalAppID: "com.google.Chrome"}
	brave := Locator{SecretLabel: "Brave Safe Storage", PortalAppID: "com.brave.Browser"}
	entries := map[string]string{
		"Chrome Keys/Chrome Safe Storage":      "chrome",
		"Brave Keys/Brave Safe Storage":        "brave",
		"xdg-desktop-portal/com.google.Chrome": "portal",
	}

	t.Run("a run opens the wallet once and gives it back even when interrupted", func(t *testing.T) {
		fake := fakeKWallet{open: true, handle: 7, entries: entries, calls: make(chan string, 9)}
		startKWallet(t, fake)
		ctx, interrupt := context.WithCancel(context.Background())

		key, err := kwalletRetriever{}.Retrieve(ctx, chrome)
		require.NoError(t, err)
		assert.Equal(t, linuxParams.deriveKey([]byte("chrome")), key)
		key, err = kwalletPortalRetriever{}.Retrieve(ctx, chrome)
		require.NoError(t, err)
		assert.Equal(t, portalKey([]byte("portal")), key)
		key, err = kwalletRetriever{}.Retrieve(ctx, brave)
		require.NoError(t, err)
		assert.Equal(t, linuxParams.deriveKey([]byte("brave")), key)
		interrupt()
		CloseKWallet()

		require.Len(t, fake.calls, 2)
		assert.Equal(t, "open(sxs) kdewallet as hack-browser-data", <-fake.calls)
		assert.Equal(t, "close 7 force=false as hack-browser-data", <-fake.calls)
	})

	t.Run("a closed wallet is reported and never opened", func(t *testing.T) {
		fake := fakeKWallet{handle: 7, entries: entries, calls: make(chan string, 9)}
		startKWallet(t, fake)

		_, err := kwalletRetriever{}.Retrieve(context.Background(), chrome)
		require.ErrorIs(t, err, errKeyringLocked)
		assert.Empty(t, fake.calls, "opening a closed wallet would raise a dialog")
	})

	t.Run("a user who refuses is asked once", func(t *testing.T) {
		fake := fakeKWallet{open: true, handle: -1, entries: entries, calls: make(chan string, 9)}
		startKWallet(t, fake)

		for _, locator := range []Locator{chrome, brave} {
			_, err := kwalletRetriever{}.Retrieve(context.Background(), locator)
			require.ErrorIs(t, err, errKWalletRefused)
		}
		assert.Len(t, fake.calls, 1)
	})

	t.Run("a browser without an entry", func(t *testing.T) {
		startKWallet(t, fakeKWallet{open: true, handle: 7, calls: make(chan string, 9)})

		_, err := kwalletRetriever{}.Retrieve(context.Background(), chrome)
		require.ErrorIs(t, err, errStorageNotFound)
		_, err = kwalletPortalRetriever{}.Retrieve(context.Background(), chrome)
		require.ErrorIs(t, err, errNotApplicable)
	})

	t.Run("a desktop without KWallet adds no error", func(t *testing.T) {
		startSessionBus(t)
		t.Cleanup(CloseKWallet)

		_, err := kwalletRetriever{}.Retrieve(context.Background(), chrome)
		require.ErrorIs(t, err, errNotApplicable)
	})
}
