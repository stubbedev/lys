package network

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
)

// Strongest is the networks of aps by name, each once, at its strongest
// access point: the strongest network first, then by name. A network that
// hides its name is left out.
func Strongest(aps []AccessPoint) []AccessPoint {
	best := make(map[string]AccessPoint, len(aps))
	for _, ap := range aps {
		name := ap.Name()
		if seen, ok := best[name]; name != "" && (!ok || ap.Strength > seen.Strength) {
			best[name] = ap
		}
	}
	networks := make([]AccessPoint, 0, len(best))
	for _, ap := range best {
		networks = append(networks, ap)
	}
	slices.SortFunc(networks, func(a, b AccessPoint) int {
		return cmp.Or(cmp.Compare(b.Strength, a.Strength), cmp.Compare(a.Name(), b.Name()))
	})
	return networks
}

// WifiNetwork is a wireless network in range or one that is saved.
type WifiNetwork struct {
	// Name is the SSID as text.
	Name string
	// InRange says that an access point of it is heard, which the fields
	// below are of.
	InRange   bool
	Security  SecurityType
	Strength  uint8
	Frequency uint32
	Connected bool
	Saved     bool
}

// Networks is every network in range and every saved one: the connected
// one first, then the strongest.
func (w *Wifi) Networks(ctx context.Context) ([]WifiNetwork, error) {
	aps, err := w.AccessPoints(ctx)
	if err != nil {
		return nil, err
	}
	active, err := w.ActiveSSID(ctx)
	if err != nil {
		return nil, err
	}
	saved := w.KnownSSIDs()
	networks := make([]WifiNetwork, 0, len(aps)+len(saved))
	for _, ap := range Strongest(aps) {
		name := ap.Name()
		networks = append(networks, WifiNetwork{
			Name: name, InRange: true,
			Security: ap.Security, Strength: ap.Strength, Frequency: ap.Frequency,
			Connected: name == active, Saved: saved[name],
		})
		delete(saved, name)
	}
	for name := range saved {
		networks = append(networks, WifiNetwork{Name: name, Saved: true})
	}
	slices.SortFunc(networks, func(a, b WifiNetwork) int {
		switch {
		case a.Connected != b.Connected && a.Connected:
			return -1
		case a.Connected != b.Connected:
			return 1
		}
		return cmp.Or(cmp.Compare(b.Strength, a.Strength), cmp.Compare(a.Name, b.Name))
	})
	return networks, nil
}

// What keeps a network from being joined.
var (
	ErrNotInRange       = errors.New("the network is not in range")
	ErrOpen             = errors.New("an open network takes no password")
	ErrPasswordNeeded   = errors.New("a secured network needs a password")
	ErrEnterpriseSignIn = errors.New("an unsaved enterprise network signs in with EAP settings")
)

// Join connects to the network called name by its strongest access point
// and waits as ConnectAndWait does. A saved network that is not heard is
// joined as one that hides its name, which does not tell how a new password
// is to be kept.
func (w *Wifi) Join(ctx context.Context, name, password string) error {
	aps, err := w.AccessPoints(ctx)
	if err != nil {
		return err
	}
	saved := w.KnownSSIDs()[name]
	heard := Strongest(aps)
	i := slices.IndexFunc(heard, func(ap AccessPoint) bool { return ap.Name() == name })
	switch {
	case i < 0 && (!saved || password != ""):
		return fmt.Errorf("%w: %q", ErrNotInRange, name)
	case i < 0:
		hidden, err := NewHiddenNetwork(name, SecurityNone)
		if err != nil {
			return err
		}
		return w.JoinHiddenAndWait(ctx, hidden, password, nil)
	case password != "" && heard[i].Security == SecurityNone:
		return fmt.Errorf("%w: %q", ErrOpen, name)
	case !saved && password == "" && heard[i].Security.RequiresPassword():
		return fmt.Errorf("%w: %q", ErrPasswordNeeded, name)
	case !saved && heard[i].Security == SecurityEnterprise:
		return fmt.Errorf("%w: %q", ErrEnterpriseSignIn, name)
	}
	return w.ConnectAndWait(ctx, heard[i].Path, password, nil)
}
