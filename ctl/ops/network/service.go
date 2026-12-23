package network

import (
	"context"
	"errors"
	"fmt"
	"iter"
	"slices"

	"github.com/stubbedev/lys/ctl/dial"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/ctl/ops/internal/nm"
	"github.com/stubbedev/lys/desktop/service/network"
	"github.com/stubbedev/lys/desktop/service/rfkill"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
)

// manager is what the operations need of the network. A connection goes by
// its UUID.
type manager interface {
	Status(context.Context) (Status, error)
	// Follow is the status now and after each change, until ctx ends.
	Follow(context.Context) iter.Seq2[Status, error]
	Airplane(context.Context) (bool, error)
	SetAirplane(context.Context, bool) error
	Connections(context.Context) ([]Connection, error)
	// Connect returns once the connection is up.
	Connect(ctx context.Context, uuid string) error
	Disconnect(ctx context.Context, uuid string) error
	SetAutoconnect(ctx context.Context, uuid string, on bool) error
	Proxy(ctx context.Context, uuid string) (network.Proxy, error)
	SetProxy(ctx context.Context, uuid string, to network.Proxy) error
	Forget(ctx context.Context, uuid string) error
}

func onNetworkManager(c *dial.Connections, radios *rfkill.Switch) op.Service[manager] {
	return nm.Service(c, func(conn *dbus.Conn) manager { return service{conn: conn, radios: radios} })
}

// service is NetworkManager, and the kernel's switch for the radios.
type service struct {
	conn   *dbus.Conn
	radios *rfkill.Switch
}

func (s service) Status(ctx context.Context) (Status, error) {
	if err := nm.Running(ctx, s.conn); err != nil {
		return Status{}, err
	}
	system := network.NewOn(s.conn)
	now, err := system.Read(ctx)
	if err != nil {
		return Status{}, err
	}
	status := Status{Connectivity: now.Connectivity.String(), Primary: now.Primary.String(), WifiEnabled: now.WifiEnabled}
	if now.HasWired {
		status.Wired = &Link{State: now.Wired.String(), SpeedMbps: int(now.WiredSpeed), Address: now.WiredIP4}
	}
	if now.HasWifi {
		status.Wifi = &Link{
			State: now.Wifi.String(), Network: now.WifiSSID, Signal: int(now.WifiStrength),
			FrequencyMHz: int(now.WifiFrequency), Address: now.WifiIP4,
		}
	}
	return status, errors.Join(
		detail(ctx, system, network.LinkWired, status.Wired),
		detail(ctx, system, network.LinkWifi, status.Wifi))
}

// detail adds to link what a status leaves out.
func detail(ctx context.Context, system *network.System, kind network.Link, link *Link) error {
	if !link.isConnected() {
		return nil
	}
	more, _, err := system.Details(ctx, kind)
	link.HardwareAddress, link.Gateway, link.DNS, link.IPv6 = more.HardwareAddress, more.Gateway, more.DNS, more.IP6
	return err
}

func (s service) Follow(ctx context.Context) iter.Seq2[Status, error] {
	return nm.Follow(ctx, s.conn, s.Status)
}

func (s service) Airplane(ctx context.Context) (bool, error) {
	radios, err := s.readRadios(ctx)
	return radios.Airplane(), err
}

func (s service) SetAirplane(ctx context.Context, on bool) error {
	if _, err := s.readRadios(ctx); err != nil {
		return err
	}
	return s.radios.SetAirplane(ctx, on)
}

func (s service) readRadios(ctx context.Context) (rfkill.Snapshot, error) {
	radios, err := s.radios.Read(ctx)
	if err == nil && !radios.Available() {
		err = errors.New("this computer has no radio to turn off")
	}
	return radios, err
}

func (s service) settings(ctx context.Context) (*network.Settings, error) {
	if err := nm.Running(ctx, s.conn); err != nil {
		return nil, err
	}
	return network.NewClient(s.conn).Settings(ctx)
}

func (s service) Connections(ctx context.Context) ([]Connection, error) {
	settings, err := s.settings(ctx)
	if err != nil {
		return nil, err
	}
	states, err := settings.ActiveStates(ctx)
	if err != nil {
		return nil, err
	}
	profiles := settings.Profiles()
	connections := make([]Connection, len(profiles))
	for i, p := range profiles {
		connections[i] = Connection{
			Name: p.ID, UUID: p.UUID, Kind: kindOf(p), Network: p.NetworkName(),
			State: states[p.UUID].String(), Autoconnect: p.Autoconnect,
		}
	}
	return connections, nil
}

// kindOf is NetworkManager's own word for a kind that has no other.
func kindOf(p network.Profile) string {
	if kind := p.Kind(); kind != network.ConnectionOther {
		return kind.String()
	}
	return p.Type
}

func (s service) onProfile(ctx context.Context, uuid string, do func(*network.Settings, network.Profile) error) error {
	settings, err := s.settings(ctx)
	if err != nil {
		return err
	}
	profiles := settings.Profiles()
	i := slices.IndexFunc(profiles, func(p network.Profile) bool { return p.UUID == uuid })
	if i < 0 {
		return fmt.Errorf("the connection %s is gone", uuid)
	}
	return do(settings, profiles[i])
}

func (s service) Connect(ctx context.Context, uuid string) error {
	return s.onProfile(ctx, uuid, func(settings *network.Settings, p network.Profile) error {
		return settings.ActivateAndWait(ctx, p.Path)
	})
}

func (s service) Disconnect(ctx context.Context, uuid string) error {
	settings, err := s.settings(ctx)
	if err != nil {
		return err
	}
	return settings.Deactivate(ctx, uuid)
}

func (s service) SetAutoconnect(ctx context.Context, uuid string, on bool) error {
	return s.onProfile(ctx, uuid, func(settings *network.Settings, p network.Profile) error {
		return settings.SetAutoconnect(ctx, p.Path, on)
	})
}

func (s service) Proxy(ctx context.Context, uuid string) (network.Proxy, error) {
	var used network.Proxy
	err := s.onProfile(ctx, uuid, func(settings *network.Settings, p network.Profile) error {
		var err error
		used, err = settings.Proxy(ctx, p.Path)
		return err
	})
	return used, err
}

func (s service) SetProxy(ctx context.Context, uuid string, to network.Proxy) error {
	return s.onProfile(ctx, uuid, func(settings *network.Settings, p network.Profile) error {
		return settings.SetProxy(ctx, p.Path, to)
	})
}

func (s service) Forget(ctx context.Context, uuid string) error {
	return s.onProfile(ctx, uuid, func(settings *network.Settings, p network.Profile) error {
		return settings.Delete(ctx, p.Path)
	})
}
