package masterkey

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/godbus/dbus/v5"

	"github.com/moond4rk/hackbrowserdata/internal/log"
)

// kwalletRetriever asks KWallet itself, as Chromium does on KDE: Plasma 5 does not show these entries in the Secret
// Service, and Plasma 6 only after another program has unlocked the wallet through it.
type kwalletRetriever struct{}

func (kwalletRetriever) Version() Version { return V11 }

func (kwalletRetriever) Retrieve(ctx context.Context, locator Locator) ([]byte, error) {
	folder := strings.TrimSuffix(locator.SecretLabel, " Safe Storage") + " Keys"
	var password string
	if err := wallet.read(ctx, &password, "readPassword", folder, locator.SecretLabel); err != nil {
		return nil, err
	}
	if password == "" {
		return nil, fmt.Errorf("KWallet: %q: %w", locator.SecretLabel, errStorageNotFound)
	}
	return linuxParams.deriveKey([]byte(password)), nil
}

// kwalletPortalRetriever reads the v12 app secret, which KDE's portal keeps in the same wallet.
type kwalletPortalRetriever struct{}

func (kwalletPortalRetriever) Version() Version { return V12 }

func (kwalletPortalRetriever) Retrieve(ctx context.Context, locator Locator) ([]byte, error) {
	if locator.PortalAppID == "" {
		return nil, errNotApplicable
	}
	var secret []byte
	if err := wallet.read(ctx, &secret, "readEntry", "xdg-desktop-portal", locator.PortalAppID); err != nil {
		log.Debugf("portal secret: %v", err)
		return nil, errNotApplicable
	}
	if len(secret) == 0 {
		return nil, errNotApplicable
	}
	return portalKey(secret), nil
}

const (
	kwalletAppID       = "hack-browser-data" // shown to a user who has KWallet confirm each program
	kwalletOpenTimeout = 30 * time.Second    // long enough for that user to answer
)

var errKWalletRefused = errors.New("KWallet did not allow access")

// kwalletDaemons can hold an open wallet: ksecretd since late Plasma 6, kwalletd6 before that, kwalletd5 in Plasma 5.
var kwalletDaemons = []struct {
	name string
	path dbus.ObjectPath
}{
	{"org.kde.ksecretd", "/ksecretd"},
	{"org.kde.kwalletd6", "/modules/kwalletd6"},
	{"org.kde.kwalletd5", "/modules/kwalletd5"},
}

// kwallet is opened at most once per run: KWallet may have the user confirm each opening, and may close the wallet
// as soon as its last program is done with it.
type kwallet struct {
	tried      bool
	err        error
	connection *dbus.Conn
	object     dbus.BusObject
	handle     int32
}

var wallet kwallet

// CloseKWallet ends the run's use of the wallet; KWallet does not notice when a program just exits.
func CloseKWallet() {
	if wallet.connection != nil {
		ctx, cancel := context.WithTimeout(context.Background(), secretCallTimeout)
		defer cancel()
		call := wallet.call(ctx, "close", wallet.handle, false, kwalletAppID)
		if err := errors.Join(call.Err, wallet.connection.Close()); err != nil {
			log.Debugf("close KWallet: %v", err)
		}
	}
	wallet = kwallet{}
}

// call never starts a daemon: one that is not running holds no open wallet.
func (w *kwallet) call(ctx context.Context, method string, args ...any) *dbus.Call {
	return w.object.CallWithContext(ctx, "org.kde.KWallet."+method, dbus.FlagNoAutoStart, args...)
}

// read stores an entry in value; one that does not exist reads as empty.
func (w *kwallet) read(ctx context.Context, value any, method, folder, entry string) error {
	if !w.tried {
		w.tried = true
		w.err = w.open(ctx)
	}
	if w.err != nil {
		return w.err
	}
	ctx, cancel := context.WithTimeout(ctx, secretCallTimeout)
	defer cancel()
	if err := w.call(ctx, method, w.handle, folder, entry, kwalletAppID).Store(value); err != nil {
		return fmt.Errorf("KWallet: %w", err)
	}
	return nil
}

// open connects apart from ctx, so that an interrupted run can still close the wallet.
func (w *kwallet) open(ctx context.Context) error {
	connectionContext, disconnect := context.WithCancel(context.Background())
	timer := time.AfterFunc(secretCallTimeout, disconnect)
	connection, err := connectSessionBus(connectionContext)
	timer.Stop()
	if err != nil {
		return errNotApplicable
	}

	ctx, cancel := context.WithTimeout(ctx, kwalletOpenTimeout)
	defer cancel()
	for _, daemon := range kwalletDaemons {
		w.object = connection.Object(daemon.name, daemon.path)
		var name string
		if err := w.call(ctx, "networkWallet").Store(&name); err != nil {
			continue
		}
		if err := w.openNamed(ctx, name); err != nil {
			return errors.Join(err, connection.Close())
		}
		w.connection = connection
		return nil
	}
	return errors.Join(errNotApplicable, connection.Close())
}

// openNamed leaves a closed wallet closed, because opening it raises a dialog.
func (w *kwallet) openNamed(ctx context.Context, name string) error {
	var open bool
	if err := w.call(ctx, "isOpen", name).Store(&open); err != nil {
		return fmt.Errorf("KWallet: %w", err)
	}
	if !open {
		return fmt.Errorf("KWallet: %w", errKeyringLocked)
	}
	if err := w.call(ctx, "open", name, int64(0), kwalletAppID).Store(&w.handle); err != nil || w.handle < 0 {
		return errKWalletRefused
	}
	return nil
}
