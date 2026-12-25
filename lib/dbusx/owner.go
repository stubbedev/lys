package dbusx

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/stubbedev/lys/lib/intconv"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
)

const (
	// BusName is the message bus's own name and interface.
	BusName = "org.freedesktop.DBus"
	// BusPath is the object the bus announces a name gaining or losing
	// its owner from.
	BusPath = dbus.ObjectPath("/org/freedesktop/DBus")
)

// OwnerChange is what NameOwnerChanged carries: the name, and its old
// and new owners, "" for none.
type OwnerChange struct {
	Name     string `dbus:"name"`
	OldOwner string `dbus:"old_owner"`
	NewOwner string `dbus:"new_owner"`
}

var nameOwnerChanged = NewSignal[OwnerChange](BusName, "NameOwnerChanged")

// OnNameOwnerChanged routes the bus's announcement that a name changed
// owner to handle, with the announcement's sequence: every name's,
// unless WithArg0 or WithArg0Namespace narrows the route. The bus sends
// it whoever the watch's own signals are from, so a watch following the
// owner of a name (FromOwner) learns here, in order with that owner's
// signals, that the owner came, went or was replaced; it is not told of
// a change the bus had already announced when it answered who owns the
// name as the watch began.
func OnNameOwnerChanged(handle func(OwnerChange, dbus.Sequence) error) Route {
	r := On(nameOwnerChanged, BusPath, handle)
	r.fromBus = true
	return r
}

// OnOwnerChange is OnNameOwnerChanged for name alone, handle getting
// its old and new owners ("" for none).
func OnOwnerChange(name string, handle func(old, new string, announced dbus.Sequence) error) Route {
	return OnNameOwnerChanged(func(change OwnerChange, announced dbus.Sequence) error {
		return handle(change.OldOwner, change.NewOwner, announced)
	}).WithArg0(name)
}

// OnNameLost is OnNameOwnerChanged for a name losing its owner: a
// well-known name released, or the unique name of a peer that left the
// bus. The announcement's sequence orders the loss against a reply the
// name's owner sent (dbus.Call.ResponseSequence): an answer sequenced
// before it came from an owner that has left since.
func OnNameLost(lost func(name string, announced dbus.Sequence) error) Route {
	return OnNameOwnerChanged(func(change OwnerChange, announced dbus.Sequence) error {
		if change.NewOwner != "" {
			return nil
		}
		return lost(change.Name, announced)
	})
}

// NameInPath is unique, a unique name, as an element of an object path
// spells it: without its colon, its dots underscores.
func NameInPath(unique string) string {
	return strings.NewReplacer(":", "", ".", "_").Replace(unique)
}

// NameOwner returns the unique name of name's current owner; a name
// nobody owns is an error.
func NameOwner(ctx context.Context, conn *dbus.Conn, name string) (string, error) {
	owner, _, err := NameOwnerAsOf(ctx, conn, name)
	return owner, err
}

// NameOwnerAsOf is NameOwner with the sequence of the bus's answer, error
// or not, which orders it against the owner changes the bus announces.
func NameOwnerAsOf(ctx context.Context, conn *dbus.Conn, name string) (owner string, answered dbus.Sequence, err error) {
	call := conn.BusObject().CallWithContext(ctx, BusName+".GetNameOwner", 0, name)
	if err := call.Store(&owner); err != nil {
		return "", call.ResponseSequence, fmt.Errorf("owner of %s: %w", name, err)
	}
	return owner, call.ResponseSequence, nil
}

// HasOwner reports whether anybody owns name, without having the bus start
// a service for it.
func HasOwner(ctx context.Context, conn *dbus.Conn, name string) (bool, error) {
	var owned bool
	if err := conn.BusObject().CallWithContext(ctx, BusName+".NameHasOwner", 0, name).Store(&owned); err != nil {
		return false, fmt.Errorf("ask whether %s has an owner: %w", name, err)
	}
	return owned, nil
}

// Names returns every name on the bus, unique and well-known.
func Names(ctx context.Context, conn *dbus.Conn) ([]string, error) {
	var names []string
	if err := conn.BusObject().CallWithContext(ctx, BusName+".ListNames", 0).Store(&names); err != nil {
		return nil, fmt.Errorf("list the names on the bus: %w", err)
	}
	return names, nil
}

// UserID returns the uid of the process that owns name.
func UserID(ctx context.Context, conn *dbus.Conn, name string) (uint32, error) {
	var uid uint32
	if err := conn.BusObject().CallWithContext(ctx, BusName+".GetConnectionUnixUser", 0, name).Store(&uid); err != nil {
		return 0, fmt.Errorf("the user of %s: %w", name, err)
	}
	return uid, nil
}

// The credentials Credentials names a process by. A bus that offers no
// pidfd leaves CredentialPIDFD out.
const (
	CredentialUID   = "UnixUserID"
	CredentialPID   = "ProcessID"
	CredentialPIDFD = "ProcessFD"
)

// Credentials returns what the bus knows of the process that owns name. The
// descriptors among them are the caller's to close.
func Credentials(ctx context.Context, conn *dbus.Conn, name string) (map[string]dbus.Variant, error) {
	var creds map[string]dbus.Variant
	if err := conn.BusObject().CallWithContext(ctx, BusName+".GetConnectionCredentials", 0, name).Store(&creds); err != nil {
		return nil, fmt.Errorf("read the credentials of %s: %w", name, err)
	}
	return creds, nil
}

// startedService is StartServiceByName's answer for a service the call
// started; the other one says that it ran already.
const startedService = 1

// StartService has the bus start the service of name, and reports whether
// it did: false for one that ran already.
func StartService(ctx context.Context, conn *dbus.Conn, name string) (started bool, err error) {
	var answer uint32
	if err := conn.BusObject().CallWithContext(ctx, BusName+".StartServiceByName", 0, name, uint32(0)).Store(&answer); err != nil {
		return false, fmt.Errorf("start %s: %w", name, err)
	}
	return answer == startedService, nil
}

// UpdateActivationEnvironment sets env in the environment the bus starts
// services with.
func UpdateActivationEnvironment(ctx context.Context, conn *dbus.Conn, env map[string]string) error {
	if err := conn.BusObject().CallWithContext(ctx, BusName+".UpdateActivationEnvironment", 0, env).Err; err != nil {
		return fmt.Errorf("update the environment the bus starts services with: %w", err)
	}
	return nil
}

// ProcessID returns the pid of the process that owns name; a name nobody
// owns is an error.
func ProcessID(ctx context.Context, conn *dbus.Conn, name string) (int, error) {
	var pid uint32
	err := conn.BusObject().CallWithContext(ctx, BusName+".GetConnectionUnixProcessID", 0, name).Store(&pid)
	if err != nil {
		return 0, fmt.Errorf("the process of %s: %w", name, err)
	}
	id, err := intconv.Exact[int](pid)
	if err != nil {
		return 0, fmt.Errorf("the process of %s: %w", name, err)
	}
	return id, nil
}

// ActivatableNames returns the names the bus can start a service for.
func ActivatableNames(ctx context.Context, conn *dbus.Conn) ([]string, error) {
	var names []string
	if err := conn.BusObject().CallWithContext(ctx, BusName+".ListActivatableNames", 0).Store(&names); err != nil {
		return nil, fmt.Errorf("list the activatable names: %w", err)
	}
	return names, nil
}

// OwnerMatch matches the NameOwnerChanged signals the bus sends about
// name.
func OwnerMatch(name string) []dbus.MatchOption {
	return matches(BusName, []Route{OnOwnerChange(name, nil)})[0]
}

// NameOwnerChange reads a NameOwnerChanged signal the bus sent about
// name: the old and new owners ("" for none), and whether the signal is
// that one. Another peer sending NameOwnerChanged is not the bus, so
// its signal is not that one.
func NameOwnerChange(sig *dbus.Signal, name string) (oldOwner, newOwner string, ok bool) {
	if sig.Sender != BusName || !nameOwnerChanged.named(sig.Name) || len(sig.Body) == 0 || sig.Body[0] != name {
		return "", "", false
	}
	change, err := nameOwnerChanged.Decode(sig)
	if err != nil {
		return "", "", false
	}
	return change.OldOwner, change.NewOwner, true
}

// WatchOwner runs appeared, on the watch's goroutine, each time name
// gains an owner on conn: a service that starts (or restarts) after its
// client did. appeared gets the sequence of the bus's announcement on
// conn, which a caller compares with the sequence of a reply of its own
// (dbus.Call.ResponseSequence) to tell an owner that had already
// answered it from one that has not seen it. The watch holds a match
// rule and a signal channel on conn until ctx ends or stop is called,
// whichever comes first, and then removes both, so a connection shared
// with others is left as it was. stop returns once they are gone, with
// the error removing the rule met (none for a closed connection, whose
// rules the bus dropped); calling it again, or after ctx ended, waits
// for the same removal and reports the same error. stop must not be
// called from appeared.
func WatchOwner(ctx context.Context, conn *dbus.Conn, name string, appeared func(announced dbus.Sequence)) (stop func() error, err error) {
	var undecoded []error
	w, err := WatchSignals(ctx, conn, FromBus(),
		func(err error) { undecoded = append(undecoded, err) },
		OnOwnerChange(name, func(_, owner string, announced dbus.Sequence) error {
			if owner != "" {
				appeared(announced)
			}
			return nil
		}))
	if err != nil {
		return nil, fmt.Errorf("watch the owner of %s: %w", name, err)
	}
	return func() error {
		err := w.Stop()
		if errors.Is(err, ErrDisconnected) {
			err = nil
		}
		if err := errors.Join(append(undecoded, err)...); err != nil {
			return fmt.Errorf("watch the owner of %s: %w", name, err)
		}
		return nil
	}, nil
}
