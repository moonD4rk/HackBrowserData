package masterkey

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/godbus/dbus/v5"

	"github.com/moond4rk/hackbrowserdata/internal/log"
)

// kwalletRetriever asks KWallet itself, as Chromium does on KDE: Plasma 5 does not show these entries in the Secret
// Service, and Plasma 6 only after another program has unlocked the wallet through it.
type kwalletRetriever struct{}

func (kwalletRetriever) Version() Version { return V11 }

func (kwalletRetriever) Retrieve(ctx context.Context, locator Locator) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, secretCallTimeout)
	defer cancel()

	wallet, err := openKWallet(ctx)
	if err != nil {
		return nil, err
	}
	defer wallet.Close()

	folder := strings.TrimSuffix(locator.SecretLabel, " Safe Storage") + " Keys" // such as "Chrome Keys"
	var password string
	call := wallet.call(ctx, "readPassword", wallet.handle, folder, locator.SecretLabel, kwalletAppID)
	if err := call.Store(&password); err != nil {
		return nil, fmt.Errorf("read KWallet: %w", err)
	}
	if password == "" {
		return nil, fmt.Errorf("read KWallet: %q: %w", locator.SecretLabel, errStorageNotFound)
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
	ctx, cancel := context.WithTimeout(ctx, secretCallTimeout)
	defer cancel()

	wallet, err := openKWallet(ctx)
	if err != nil {
		log.Debugf("portal secret: %v", err)
		return nil, errNotApplicable
	}
	defer wallet.Close()

	var secret []byte
	call := wallet.call(ctx, "readEntry", wallet.handle, "xdg-desktop-portal", locator.PortalAppID, kwalletAppID)
	if err := call.Store(&secret); err != nil {
		return nil, fmt.Errorf("read KWallet: %w", err)
	}
	if len(secret) == 0 {
		return nil, errNotApplicable
	}
	return portalKey(secret), nil
}

// kwalletAppID is the name KWallet shows to a user who has it confirm each program.
const kwalletAppID = "hack-browser-data"

var errKWalletRefused = errors.New("access refused")

// kwalletDaemons can hold an open wallet: ksecretd since late Plasma 6, kwalletd6 before that, kwalletd5 in Plasma 5.
var kwalletDaemons = []struct {
	name string
	path dbus.ObjectPath
}{
	{"org.kde.ksecretd", "/ksecretd"},
	{"org.kde.kwalletd6", "/modules/kwalletd6"},
	{"org.kde.kwalletd5", "/modules/kwalletd5"},
}

// kwallet is an open wallet: the daemon that holds it, and our handle to it.
type kwallet struct {
	connection *dbus.Conn
	object     dbus.BusObject
	handle     int32
}

func openKWallet(ctx context.Context) (*kwallet, error) {
	connection, err := connectSessionBus(ctx)
	if err != nil {
		return nil, errNotApplicable // dbusRetriever reports it
	}
	for _, daemon := range kwalletDaemons {
		wallet := &kwallet{connection: connection, object: connection.Object(daemon.name, daemon.path)}
		var name string
		if err := wallet.call(ctx, "networkWallet").Store(&name); err != nil {
			continue
		}
		if err := wallet.open(ctx, name); err != nil {
			return nil, errors.Join(fmt.Errorf("open KWallet: %w", err), connection.Close())
		}
		return wallet, nil
	}
	return nil, errors.Join(errNotApplicable, connection.Close())
}

// open leaves a closed wallet closed, because opening it raises a dialog.
func (w *kwallet) open(ctx context.Context, name string) error {
	var open bool
	if err := w.call(ctx, "isOpen", name).Store(&open); err != nil {
		return err
	}
	if !open {
		return errKeyringLocked
	}
	const parentWindow = int64(0) // none; KWallet accepts no other integer type
	if err := w.call(ctx, "open", name, parentWindow, kwalletAppID).Store(&w.handle); err != nil {
		return err
	}
	if w.handle < 0 {
		return errKWalletRefused
	}
	return nil
}

// Close gives back our handle; the wallet itself stays open for other programs.
func (w *kwallet) Close() error {
	const force = false
	call := w.call(context.Background(), "close", w.handle, force, kwalletAppID)
	return errors.Join(call.Err, w.connection.Close())
}

// call never starts a daemon: one that is not running holds no open wallet.
func (w *kwallet) call(ctx context.Context, method string, args ...any) *dbus.Call {
	return w.object.CallWithContext(ctx, "org.kde.KWallet."+method, dbus.FlagNoAutoStart, args...)
}
