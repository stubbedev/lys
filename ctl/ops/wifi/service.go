package wifi

import (
	"context"
	"errors"
	"fmt"
	"iter"
	"time"

	"github.com/stubbedev/lys/ctl/dial"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/ctl/ops/internal/nm"
	"github.com/stubbedev/lys/desktop/service/network"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
)

// State is the radio and every network it knows of.
type State struct {
	Enabled  bool
	Networks []Network
}

func (s State) status() Status {
	status := Status{Enabled: s.Enabled}
	for _, n := range s.Networks {
		if n.Connected {
			status.Network = &n
		}
	}
	return status
}

// radio is what the operations need of Wi-Fi. A network goes by its name.
type radio interface {
	State(context.Context) (State, error)
	// Follow is the state now and after each change, until ctx ends.
	Follow(context.Context) iter.Seq2[State, error]
	SetEnabled(context.Context, bool) error
	// Scan returns once the radio has listened.
	Scan(context.Context) error
	// Join and JoinHidden return once the network is connected. The
	// passphrase is empty for a saved network and an open one.
	Join(ctx context.Context, name, passphrase string) error
	JoinHidden(ctx context.Context, name string, security network.SecurityType, passphrase string) error
	Disconnect(context.Context) error
	Forget(ctx context.Context, name string) error
}

func onNetworkManager(c *dial.Connections) op.Service[radio] {
	return nm.Service(c, func(conn *dbus.Conn) radio { return service{conn} })
}

// service is the wireless device of NetworkManager.
type service struct{ conn *dbus.Conn }

func (s service) device(ctx context.Context) (*network.Wifi, error) {
	if err := nm.Running(ctx, s.conn); err != nil {
		return nil, err
	}
	device, ok, err := network.NewClient(s.conn).Wifi(ctx)
	if err == nil && !ok {
		err = errors.New("this computer has no Wi-Fi")
	}
	return device, err
}

// ready is the device while its radio is on.
func (s service) ready(ctx context.Context) (*network.Wifi, error) {
	device, err := s.device(ctx)
	if err != nil {
		return nil, err
	}
	enabled, err := device.Enabled(ctx)
	if err == nil && !enabled {
		err = errors.New("Wi-Fi is off; lysctl wifi power on turns it on")
	}
	return device, err
}

func (s service) State(ctx context.Context) (State, error) {
	device, err := s.device(ctx)
	if err != nil {
		return State{}, err
	}
	enabled, err := device.Enabled(ctx)
	if err != nil {
		return State{}, err
	}
	known, err := device.Networks(ctx)
	if err != nil {
		return State{}, err
	}
	state := State{Enabled: enabled, Networks: make([]Network, len(known))}
	for i, n := range known {
		state.Networks[i] = networkOf(n)
	}
	return state, nil
}

func networkOf(n network.WifiNetwork) Network {
	of := Network{
		Name: n.Name, Connected: n.Connected, Saved: n.Saved, InRange: n.InRange,
		Signal: int(n.Strength), FrequencyMHz: int(n.Frequency),
	}
	if n.InRange {
		of.Security = wordFor(n.Security)
	}
	return of
}

func (s service) Follow(ctx context.Context) iter.Seq2[State, error] {
	return nm.Follow(ctx, s.conn, (*network.System).Subscribe, s.State)
}

func (s service) SetEnabled(ctx context.Context, on bool) error {
	device, err := s.device(ctx)
	if err != nil {
		return err
	}
	return device.SetEnabled(ctx, on)
}

// longestScan is how long a scan may go without NetworkManager saying that
// it is over; it says nothing of one it refused because it just made one.
const longestScan = 10 * time.Second

func (s service) Scan(ctx context.Context) error {
	device, err := s.ready(ctx)
	if err != nil {
		return err
	}
	device.ScanAndWait(ctx, longestScan)
	return ctx.Err()
}

func (s service) Join(ctx context.Context, name, passphrase string) error {
	device, err := s.ready(ctx)
	if err != nil {
		return err
	}
	return said(device.Join(ctx, name, passphrase))
}

func (s service) JoinHidden(ctx context.Context, name string, security network.SecurityType, passphrase string) error {
	hidden, err := network.NewHiddenNetwork(name, security)
	if err != nil {
		return err
	}
	device, err := s.ready(ctx)
	if err != nil {
		return err
	}
	return said(device.JoinHiddenAndWait(ctx, hidden, passphrase, nil))
}

// said adds to err what a person does about it.
func said(err error) error {
	switch {
	case errors.Is(err, network.ErrPasswordNeeded):
		return op.Errorf(op.Misused, "%w; give --passphrase -", err)
	case errors.Is(err, network.ErrOpen):
		return op.Errorf(op.Misused, "--passphrase: %w", err)
	case errors.Is(err, network.ErrEnterpriseSignIn), errors.Is(err, network.ErrEnterprisePassword):
		return fmt.Errorf("%w; join it from the network menu", err)
	}
	return err
}

func (s service) Disconnect(ctx context.Context) error {
	device, err := s.device(ctx)
	if err != nil {
		return err
	}
	return device.Disconnect(ctx)
}

func (s service) Forget(ctx context.Context, name string) error {
	device, err := s.device(ctx)
	if err != nil {
		return err
	}
	return device.Forget(ctx, name)
}
