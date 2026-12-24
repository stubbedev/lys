package nm

import (
	"context"
	"slices"

	"github.com/stubbedev/lys/ctl/locale"
	"github.com/stubbedev/lys/desktop/service/network"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
)

// Saved is the connections NetworkManager keeps, of those Select picks:
// (*network.Settings).Profiles or (*network.Settings).VPNs. A connection
// goes by its UUID.
type Saved struct {
	Conn   *dbus.Conn
	Select func(*network.Settings) []network.Profile
}

// Connections is each connection and its state.
func (s Saved) Connections(ctx context.Context) ([]Connection, error) {
	settings, err := s.settings(ctx)
	if err != nil {
		return nil, err
	}
	states, err := settings.ActiveStates(ctx)
	if err != nil {
		return nil, err
	}
	profiles := s.Select(settings)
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

// Connect returns once the connection is up.
func (s Saved) Connect(ctx context.Context, uuid string) error {
	return s.OnProfile(ctx, uuid, func(settings *network.Settings, p network.Profile) error {
		return settings.ActivateAndWait(ctx, p.Path)
	})
}

// Disconnect takes the connection down.
func (s Saved) Disconnect(ctx context.Context, uuid string) error {
	settings, err := s.settings(ctx)
	if err != nil {
		return err
	}
	return settings.Deactivate(ctx, uuid)
}

// OnProfile gives do the connection as NetworkManager keeps it.
func (s Saved) OnProfile(ctx context.Context, uuid string, do func(*network.Settings, network.Profile) error) error {
	settings, err := s.settings(ctx)
	if err != nil {
		return err
	}
	profiles := s.Select(settings)
	i := slices.IndexFunc(profiles, func(p network.Profile) bool { return p.UUID == uuid })
	if i < 0 {
		return locale.Fail("ctl-error-connection-gone", locale.Str("uuid", uuid))
	}
	return do(settings, profiles[i])
}

func (s Saved) settings(ctx context.Context) (*network.Settings, error) {
	if err := Running(ctx, s.Conn); err != nil {
		return nil, err
	}
	return network.NewClient(s.Conn).Settings(ctx)
}
