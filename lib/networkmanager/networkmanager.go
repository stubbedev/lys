// Package networkmanager is NetworkManager on the system bus: its name,
// its manager object, the overall states it reports, and the manager's
// sleep and wake.
package networkmanager

import (
	"context"
	"errors"
	"fmt"

	"github.com/stubbedev/lys/lib/dbusx"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
)

const (
	// BusName is NetworkManager's well-known name on the system bus.
	BusName = "org.freedesktop.NetworkManager"
	// Path is the manager object's path.
	Path = dbus.ObjectPath("/org/freedesktop/NetworkManager")
	// Interface is the manager's interface.
	Interface = "org.freedesktop.NetworkManager"
	// ErrAlreadyAsleepOrAwake is the error Sleep answers when
	// NetworkManager already sleeps, or is already awake, as asked.
	ErrAlreadyAsleepOrAwake = "org.freedesktop.NetworkManager.AlreadyAsleepOrAwake"
)

// ErrUnavailable is NetworkManager not being on the bus.
var ErrUnavailable = errors.New("networkmanager: not on the bus")

// State is NMState, the manager's overall state.
type State uint32

// Manager states.
const (
	StateUnknown         State = 0
	StateAsleep          State = 10
	StateDisconnected    State = 20
	StateDisconnecting   State = 30
	StateConnecting      State = 40
	StateConnectedLocal  State = 50
	StateConnectedSite   State = 60
	StateConnectedGlobal State = 70
)

// Manager is NetworkManager's manager object over one connection.
type Manager struct {
	obj dbus.BusObject
}

// NewManager reaches NetworkManager over conn, which stays the caller's.
func NewManager(conn *dbus.Conn) Manager {
	return Manager{obj: conn.Object(BusName, Path)}
}

// State reads the manager's State. NetworkManager reports StateAsleep
// both while it sleeps and while networking is disabled.
func (m Manager) State(ctx context.Context) (State, error) {
	state, err := dbusx.Get[uint32](ctx, m.obj, Interface, "State")
	if err != nil {
		return StateUnknown, unavailable(err)
	}
	return State(state), nil
}

// NetworkingEnabled reads whether networking is enabled, which
// `nmcli networking off` turns off apart from any sleep.
func (m Manager) NetworkingEnabled(ctx context.Context) (bool, error) {
	enabled, err := dbusx.Get[bool](ctx, m.obj, Interface, "NetworkingEnabled")
	if err != nil {
		return false, unavailable(err)
	}
	return enabled, nil
}

// Sleep puts NetworkManager to sleep, or wakes it. NetworkManager
// answers ErrAlreadyAsleepOrAwake when it already is as asked, and
// polkit's sleep-wake action, which only root passes by default,
// decides who may ask.
func (m Manager) Sleep(ctx context.Context, sleep bool) error {
	if err := m.obj.CallWithContext(ctx, Interface+".Sleep", 0, sleep).Err; err != nil {
		return unavailable(fmt.Errorf("networkmanager: Sleep(%t): %w", sleep, err))
	}
	return nil
}

func unavailable(err error) error {
	if dbusx.Unowned(err) {
		return fmt.Errorf("%w: %w", ErrUnavailable, err)
	}
	return err
}
