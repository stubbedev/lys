package auth

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/kernfs"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/xdg"
	"github.com/stubbedev/lys/secrets/secretbus"
	"github.com/stubbedev/lys/secrets/vault"
)

const (
	keyringBusTimeout = 2 * time.Second

	gnomeKeyringName = "org.gnome.keyring"

	kwalletInterface   = "org.kde.KWallet"
	pamKwalletAdvice   = "KWallet takes a login password only from pam_kwallet in the PAM service"
	onlyProvidersKnown = "lys-login hands the password only to lys-secrets and gnome-keyring"
)

var keyringProviders = []string{vault.ServiceName, secretbus.BusName, gnomeKeyringName}

var kwalletServices = []struct {
	name string
	path dbus.ObjectPath
}{
	{"org.kde.kwalletd6", "/modules/kwalletd6"},
	{"org.kde.kwalletd5", "/modules/kwalletd5"},
}

func sessionBusAddress(env xdg.Env) (string, error) {
	if address := env(dbusx.SessionBusEnv); address != "" {
		return address, nil
	}
	runtime, ok := env.RuntimeHome()
	if !ok {
		return "", errors.New("keyring: neither DBUS_SESSION_BUS_ADDRESS nor an absolute XDG_RUNTIME_DIR names the session bus")
	}
	return "unix:path=" + dbus.EscapeBusAddressValue(filepath.Join(runtime, "bus")), nil
}

type keyringBus struct {
	address    string
	conn       *dbus.Conn
	cancel     context.CancelFunc
	connectErr error
	activated  bool
	started    bool
	refused    []string
}

func (b *keyringBus) close() {
	if b.conn != nil {
		_ = b.conn.Close()
		b.cancel()
	}
}

func (b *keyringBus) connect() bool {
	if b.conn != nil {
		return true
	}
	ctx, cancel := context.WithCancel(context.Background())
	timer := time.AfterFunc(keyringBusTimeout, cancel)
	defer timer.Stop()
	conn, err := dbus.Connect(b.address, dbus.WithContext(ctx))
	if err != nil {
		cancel()
		b.connectErr = err
		return false
	}
	b.conn, b.cancel, b.connectErr = conn, cancel, nil
	return true
}

func (b *keyringBus) activate(ctx context.Context) bool {
	if b.activated {
		return b.started
	}
	if !b.connect() {
		return false
	}
	b.activated = true
	b.started = b.startProvider(ctx)
	return b.started
}

func (b *keyringBus) startProvider(ctx context.Context) bool {
	for _, name := range keyringProviders {
		started, running, err := b.startService(ctx, name)
		if started {
			return true
		}
		if err != nil {
			b.refused = append(b.refused, err.Error())
			continue
		}
		if running && name != vault.ServiceName {
			return false
		}
	}
	return false
}

func (b *keyringBus) startService(ctx context.Context, name string) (started, running bool, err error) {
	ctx, cancel := context.WithTimeout(ctx, keyringBusTimeout)
	defer cancel()
	started, err = dbusx.StartService(ctx, b.conn, name)
	if errors.Is(err, context.DeadlineExceeded) {
		return true, false, nil
	}
	if err != nil {
		return false, false, err
	}
	return started, true, nil
}

// giveUp is what to report when no keyring took the password: a provider
// that is unlocked without it, or why the password went nowhere.
func (b *keyringBus) giveUp(ctx context.Context, absent error) (Handover, error) {
	if cause := context.Cause(ctx); cause != nil {
		absent = fmt.Errorf("%w: %w", absent, cause)
	}
	if b.conn == nil {
		return nil, fmt.Errorf("%w; no session bus at %s: %w", absent, b.address, b.connectErr)
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), keyringBusTimeout)
	defer cancel()
	found, err := b.findProvider(ctx)
	switch {
	case err != nil:
		return nil, fmt.Errorf("%w; asking the session bus who provides secrets: %w", absent, err)
	case found.unlocked != "":
		return UnlockedElsewhere{Provider: found.unlocked}, nil
	case found.locked != "":
		return nil, fmt.Errorf("%w; %s", absent, found.locked)
	}
	return nil, fmt.Errorf("%w; no provider on the session bus: %s", absent, strings.Join(b.refused, "; "))
}

// providerFinding is what the session bus said of the provider of secrets:
// unlocked names one unlocked without the password, locked why the one
// there stays locked.
type providerFinding struct {
	unlocked string
	locked   string
}

func (b *keyringBus) findProvider(ctx context.Context) (providerFinding, error) {
	owner, err := b.owner(ctx, secretbus.BusName)
	if err != nil {
		return providerFinding{}, err
	}
	if owner != "" {
		locked, err := b.defaultCollectionLocked(ctx, owner)
		who := b.describe(ctx, owner)
		if err != nil {
			return providerFinding{locked: fmt.Sprintf("%s is served by %s, whose default collection did not say whether it is locked (%v): %s", secretbus.BusName, who, err, onlyProvidersKnown)}, nil
		}
		if !locked {
			return providerFinding{unlocked: fmt.Sprintf("%s, served by %s", secretbus.BusName, who)}, nil
		}
		return providerFinding{locked: fmt.Sprintf("%s is served by %s, whose default collection is locked: %s; %s", secretbus.BusName, who, onlyProvidersKnown, pamKwalletAdvice)}, nil
	}
	for _, kwallet := range kwalletServices {
		owner, err := b.owner(ctx, kwallet.name)
		if err != nil {
			return providerFinding{}, err
		}
		if owner == "" {
			continue
		}
		open, err := b.kwalletOpen(ctx, owner, kwallet.path)
		if err != nil {
			return providerFinding{}, fmt.Errorf("%s: %w", kwallet.name, err)
		}
		if open {
			return providerFinding{unlocked: fmt.Sprintf("%s, running as %s with its wallet open", kwallet.name, b.describe(ctx, owner))}, nil
		}
		return providerFinding{locked: fmt.Sprintf("%s runs as %s with its wallet closed: %s", kwallet.name, b.describe(ctx, owner), pamKwalletAdvice)}, nil
	}
	activatable, err := dbusx.ActivatableNames(ctx, b.conn)
	if err != nil {
		return providerFinding{}, err
	}
	for _, kwallet := range kwalletServices {
		if slices.Contains(activatable, kwallet.name) {
			return providerFinding{locked: fmt.Sprintf("%s is installed but not running: %s", kwallet.name, pamKwalletAdvice)}, nil
		}
	}
	return providerFinding{}, nil
}

// defaultCollection reads the default alias, twice before calling it absent:
// gnome-keyring answers "/" for a real alias when the read beats the entry it
// schedules for a new client, and that entry exists by the next message.
func (b *keyringBus) defaultCollection(ctx context.Context, owner string) (dbus.ObjectPath, error) {
	service := b.conn.Object(owner, secretbus.ServicePath)
	var collection dbus.ObjectPath
	for range 2 {
		if err := service.CallWithContext(ctx, secretbus.ServiceInterface+".ReadAlias", dbus.FlagNoAutoStart, "default").Store(&collection); err != nil {
			return secretbus.NoObject, fmt.Errorf("read the default alias: %w", err)
		}
		if collection != secretbus.NoObject {
			return collection, nil
		}
	}
	return secretbus.NoObject, errors.New("no default alias")
}

func (b *keyringBus) defaultCollectionLocked(ctx context.Context, owner string) (bool, error) {
	collection, err := b.defaultCollection(ctx, owner)
	if err != nil {
		return false, err
	}
	return dbusx.Get[bool](ctx, b.conn.Object(owner, collection), secretbus.CollectionInterface, "Locked")
}

func (b *keyringBus) owner(ctx context.Context, name string) (string, error) {
	owner, err := dbusx.NameOwner(ctx, b.conn, name)
	var dbusErr dbus.Error
	if errors.As(err, &dbusErr) && dbusErr.Name == dbusx.NameHasNoOwner {
		return "", nil
	}
	return owner, err
}

func (b *keyringBus) kwalletOpen(ctx context.Context, owner string, path dbus.ObjectPath) (bool, error) {
	obj := b.conn.Object(owner, path)
	var wallet string
	if err := obj.CallWithContext(ctx, kwalletInterface+".networkWallet", dbus.FlagNoAutoStart).Store(&wallet); err != nil {
		return false, fmt.Errorf("ask for the network wallet: %w", err)
	}
	var open bool
	if err := obj.CallWithContext(ctx, kwalletInterface+".isOpen", dbus.FlagNoAutoStart, wallet).Store(&open); err != nil {
		return false, fmt.Errorf("ask whether %s is open: %w", wallet, err)
	}
	return open, nil
}

func (b *keyringBus) describe(ctx context.Context, owner string) string {
	pid, err := dbusx.ProcessID(ctx, b.conn, owner)
	if err != nil {
		return owner
	}
	comm, err := os.ReadFile(kernfs.Proc + "/" + strconv.Itoa(pid) + "/comm")
	if err != nil {
		return fmt.Sprintf("%s (pid %d)", owner, pid)
	}
	return fmt.Sprintf("%s (pid %d)", strings.TrimSpace(string(comm)), pid)
}
