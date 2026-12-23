package device

import (
	"context"

	"github.com/stubbedev/lys/lib/dbusx"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/power/powerbus"
)

var address = dbusx.Address{Name: powerbus.Name, Path: ServicePath, Interface: Interface}

type wireKnob struct {
	Kind, Subject, Current, Want, Reason string
}

type wireKnobs struct {
	Mode   string
	Rivals []string
	Knobs  []wireKnob
}

func knobsToWire(k Knobs) wireKnobs {
	w := wireKnobs{Mode: k.Mode.String(), Rivals: make([]string, len(k.Rivals)), Knobs: make([]wireKnob, len(k.Knobs))}
	for i, r := range k.Rivals {
		w.Rivals[i] = r.String()
	}
	for i, knob := range k.Knobs {
		w.Knobs[i] = wireKnob{Kind: knob.Kind.String(), Subject: knob.Subject, Current: knob.Current, Want: knob.Want, Reason: knob.Reason.String()}
	}
	return w
}

func knobsFromWire(w wireKnobs) (Knobs, error) {
	mode, err := ParseMode(w.Mode)
	if err != nil {
		return Knobs{}, err
	}
	k := Knobs{Mode: mode, Rivals: make([]Rival, len(w.Rivals)), Knobs: make([]Knob, len(w.Knobs))}
	for i, name := range w.Rivals {
		if k.Rivals[i], err = ParseRival(name); err != nil {
			return Knobs{}, err
		}
	}
	for i, knob := range w.Knobs {
		kind, err := ParseKind(knob.Kind)
		if err != nil {
			return Knobs{}, err
		}
		reason, err := ParseReason(knob.Reason)
		if err != nil {
			return Knobs{}, err
		}
		k.Knobs[i] = Knob{Kind: kind, Subject: knob.Subject, Current: knob.Current, Want: knob.Want, Reason: reason}
	}
	return k, nil
}

type wireWakeSource struct {
	Kind, Name, Product, Deepest string
	Nodes                        []string
}

type wireWakeSources struct {
	USB     string
	Sources []wireWakeSource
}

func wakeSourcesToWire(s WakeSources) wireWakeSources {
	w := wireWakeSources{USB: s.USB.String(), Sources: make([]wireWakeSource, len(s.Sources))}
	for i, src := range s.Sources {
		w.Sources[i] = wireWakeSource{Kind: src.Kind.String(), Name: src.Name, Product: src.Product, Deepest: src.Deepest, Nodes: src.Nodes}
	}
	return w
}

func wakeSourcesFromWire(w wireWakeSources) (WakeSources, error) {
	usb, err := ParseWakeMode(w.USB)
	if err != nil {
		return WakeSources{}, err
	}
	s := WakeSources{USB: usb, Sources: make([]WakeSource, len(w.Sources))}
	for i, src := range w.Sources {
		kind, err := ParseWakeKind(src.Kind)
		if err != nil {
			return WakeSources{}, err
		}
		s.Sources[i] = WakeSource{Kind: kind, Name: src.Name, Product: src.Product, Deepest: src.Deepest, Nodes: src.Nodes}
	}
	return s, nil
}

// Surveyor reads the hardware.
type Surveyor interface {
	Knobs(ctx context.Context) (Knobs, error)
	WakeSources(ctx context.Context) (WakeSources, error)
}

// Export puts the interface on conn, answering its methods through s.
func Export(conn *dbus.Conn, s Surveyor) (unexport func(), err error) {
	return dbusx.Service{
		Name:      powerbus.Name,
		Path:      ServicePath,
		Interface: Interface,
		Methods:   methods{s},
	}.Export(conn)
}

type methods struct{ surveyor Surveyor }

func (m methods) ListKnobs() (wireKnobs, *dbus.Error) {
	k, err := m.surveyor.Knobs(context.Background())
	if err != nil {
		return wireKnobs{}, dbusx.Refuse(err)
	}
	return knobsToWire(k), nil
}

func (m methods) ListWakeSources() (wireWakeSources, *dbus.Error) {
	s, err := m.surveyor.WakeSources(context.Background())
	if err != nil {
		return wireWakeSources{}, dbusx.Refuse(err)
	}
	return wakeSourcesToWire(s), nil
}

// Client calls the service.
type Client struct{ remote dbusx.Remote }

// NewClient calls the service over conn, which stays the caller's.
func NewClient(conn *dbus.Conn) *Client {
	return &Client{remote: dbusx.NewRemote(conn, address)}
}

// Knobs is what powers each device down, and why.
func (c *Client) Knobs(ctx context.Context) (Knobs, error) {
	w, err := dbusx.Ask[wireKnobs](ctx, c.remote, ListKnobsMethod)
	if err != nil {
		return Knobs{}, err
	}
	return knobsFromWire(w)
}

// WakeSources is every device that may wake the machine.
func (c *Client) WakeSources(ctx context.Context) (WakeSources, error) {
	w, err := dbusx.Ask[wireWakeSources](ctx, c.remote, ListWakeSourcesMethod)
	if err != nil {
		return WakeSources{}, err
	}
	return wakeSourcesFromWire(w)
}
