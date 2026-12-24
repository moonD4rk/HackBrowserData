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

// startKWallet runs fake as the only KWallet daemon on a private session bus and returns the calls it notes.
func startKWallet(t *testing.T, fake fakeKWallet) <-chan string {
	t.Helper()
	fake.calls = make(chan string, 4)
	startSessionBus(t)
	connection, err := dbus.ConnectSessionBus()
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, connection.Close()) })
	names := map[string]string{
		"NetworkWallet": "networkWallet", "IsOpen": "isOpen", "Open": "open", "Close": "close",
		"ReadPassword": "readPassword", "ReadEntry": "readEntry",
	}
	require.NoError(t, connection.ExportWithMap(fake, names, "/modules/kwalletd5", "org.kde.KWallet"))
	_, err = connection.RequestName("org.kde.kwalletd5", dbus.NameFlagDoNotQueue)
	require.NoError(t, err)
	return fake.calls
}

func TestLookupKWallet(t *testing.T) {
	const opened, closed = "open(sxs) kdewallet as hack-browser-data", "close 7 force=false as hack-browser-data"
	entries := map[string]string{"Chrome Keys/Chrome Safe Storage": "kde"}
	tests := []struct {
		name      string
		wallet    fakeKWallet
		wantErr   error
		wantCalls []string
	}{
		{
			name:      "open wallet",
			wallet:    fakeKWallet{open: true, handle: 7, entries: entries},
			wantCalls: []string{opened, closed},
		},
		{
			name:    "closed wallet is not opened, which would raise a dialog",
			wallet:  fakeKWallet{handle: 7, entries: entries},
			wantErr: errKeyringLocked,
		},
		{
			name:      "user refuses",
			wallet:    fakeKWallet{open: true, handle: -1, entries: entries},
			wantErr:   errKWalletRefused,
			wantCalls: []string{opened},
		},
		{
			name:      "browser without an entry",
			wallet:    fakeKWallet{open: true, handle: 7},
			wantErr:   errStorageNotFound,
			wantCalls: []string{opened, closed},
		},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			calls := startKWallet(t, testCase.wallet)

			key, err := lookupKWallet(context.Background(), "Chrome Safe Storage")
			var gotCalls []string
			for len(calls) > 0 {
				gotCalls = append(gotCalls, <-calls)
			}
			assert.Equal(t, testCase.wantCalls, gotCalls)
			if testCase.wantErr != nil {
				require.ErrorIs(t, err, testCase.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, deriveKey([]byte("kde")), key)
		})
	}
}

func TestLookupKWallet_StepsAside(t *testing.T) {
	startSessionBus(t)

	_, err := lookupKWallet(context.Background(), "Chrome Safe Storage")
	require.ErrorIs(t, err, errNotApplicable, "a desktop without KWallet must get no extra error")
}

func TestLookupKWalletPortal(t *testing.T) {
	startKWallet(t, fakeKWallet{open: true, handle: 7, entries: map[string]string{"xdg-desktop-portal/com.google.Chrome": "portal"}})

	key, err := lookupKWalletPortal(context.Background(), "com.google.Chrome")
	require.NoError(t, err)
	assert.Equal(t, portalKey([]byte("portal")), key)

	_, err = lookupKWalletPortal(context.Background(), "org.chromium.Chromium")
	require.ErrorIs(t, err, errNotApplicable, "a browser that never wrote a v12 value must not fail")
}

// TestRetriever_OnKDE reads all three versions of a profile whose v11 and v12 keys only KWallet answers for.
func TestRetriever_OnKDE(t *testing.T) {
	startKWallet(t, fakeKWallet{open: true, handle: 7, entries: map[string]string{
		"Chrome Keys/Chrome Safe Storage": "kde", "xdg-desktop-portal/com.google.Chrome": "portal",
	}})

	retrieval := NewRetriever(nil).Retrieve(context.Background(), "Chrome Safe Storage", "com.google.Chrome")
	require.NoError(t, retrieval.Err)
	assert.Equal(t, Set{
		V10: builtInKey(), V11: deriveKey([]byte("kde")), V12: portalKey([]byte("portal")),
	}, retrieval.Keys)
}
