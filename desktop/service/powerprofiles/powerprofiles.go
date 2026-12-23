// Package powerprofiles is the client of the power profile lys-power
// sets: the active profile, the available set and property-change ticks.
package powerprofiles

import (
	"context"
	"fmt"

	"github.com/stubbedev/lys/lib/dbusx"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/power/powerbus"
	"github.com/stubbedev/lys/power/profile"
)

// Profile names as lys-power spells them.
const (
	ProfilePowerSaver  = string(profile.PowerSaver)
	ProfileBalanced    = string(profile.Balanced)
	ProfilePerformance = string(profile.Performance)
)

// Snapshot is the profile as lys-power last published it.
type Snapshot struct {
	// Available is lys-power publishing a profile.
	Available bool
	Active    string
	Profiles  []string
}

// Source is the module's seam.
type Source interface {
	// Read collects the snapshot.
	Read(ctx context.Context) (Snapshot, error)
	// SetActive switches the profile.
	SetActive(ctx context.Context, profile string) error
	// Subscribe ticks on each change of the active profile. The channel
	// closes when ctx completes; stop terminates the listener and reports
	// what releasing its match met.
	Subscribe(ctx context.Context) (<-chan struct{}, func() error, error)
}

// System reads lys-power's profile over the system bus.
type System struct {
	conn   *dbus.Conn
	client *profile.Client
}

// NewOn reads lys-power over conn, which stays the caller's.
func NewOn(conn *dbus.Conn) *System { return &System{conn: conn, client: profile.NewClient(conn)} }

// Read collects the snapshot; lys-power not publishing a profile reads
// as unavailable with balanced active.
func (s *System) Read(ctx context.Context) (Snapshot, error) {
	active, err := s.client.Active(ctx)
	if powerbus.Absent(err) {
		return Snapshot{Active: ProfileBalanced}, nil
	}
	if err != nil {
		return Snapshot{}, fmt.Errorf("powerprofiles: %w", err)
	}
	all := profile.All()
	names := make([]string, len(all))
	for i, p := range all {
		names[i] = string(p)
	}
	return Snapshot{Available: true, Active: string(active), Profiles: names}, nil
}

// SetActive asks lys-power to switch to the profile named name.
func (s *System) SetActive(ctx context.Context, name string) error {
	p, err := profile.Parse(name)
	if err != nil {
		return fmt.Errorf("powerprofiles: %w", err)
	}
	if err := s.client.SetActive(ctx, p); err != nil {
		return fmt.Errorf("powerprofiles: %w", err)
	}
	return nil
}

// Subscribe ticks on lys-power's PropertiesChanged.
func (s *System) Subscribe(ctx context.Context) (<-chan struct{}, func() error, error) {
	ticks, stop, err := dbusx.Ticks(ctx, s.conn, dbusx.FromOwner(powerbus.Name), "powerprofiles", routes)
	if err != nil {
		return nil, nil, fmt.Errorf("powerprofiles: %w", err)
	}
	return ticks, stop, nil
}

// routes call changed for a change of lys-power's profile.
func routes(changed func()) []dbusx.Route {
	return []dbusx.Route{
		dbusx.On(dbusx.PropertiesChanged, profile.ServicePath, func(dbusx.ChangedProperties, dbus.Sequence) error {
			changed()
			return nil
		}).WithArg0(profile.Interface),
	}
}
