// Package mpristest serves a fake MPRIS media player on a test's own bus.
package mpristest

import (
	"fmt"
	"maps"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/dbusx/dbusxtest"
	"github.com/stubbedev/lys/lib/mpris2"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/third_party/godbus/prop"
)

// Properties are properties of a player by their names on either of its
// interfaces. The player does not have one that is nil.
type Properties map[string]any

// Metadata is the value of the property Metadata with those fields.
func Metadata(fields map[string]any) map[string]dbus.Variant {
	metadata := make(map[string]dbus.Variant, len(fields))
	for name, value := range fields {
		metadata[name] = dbus.MakeVariant(value)
	}
	return metadata
}

// Player is a player that records what it is asked. It obeys a Stop, a
// SetPosition and the writes of its properties; what else it plays is up to
// the test (Set).
type Player struct {
	Conn  *dbus.Conn
	props *prop.Properties

	mu    sync.Mutex
	calls []string
	fails *dbus.Error
}

func interfaceOf(property string) string {
	switch property {
	case "Identity", "DesktopEntry":
		return mpris2.RootInterface
	}
	return mpris2.PlayerInterface
}

// Start serves a player on conn that owns the name id: one that plays
// nothing and can do everything, but for the properties given.
func Start(t testing.TB, conn *dbus.Conn, id string, but ...Properties) *Player {
	t.Helper()
	properties := Properties{
		"Identity": id, "DesktopEntry": "fake",
		"PlaybackStatus": "Stopped", "LoopStatus": "None", "Shuffle": false, "Volume": 0.5,
		"Position": int64(0), "Metadata": Metadata(nil),
		"CanControl": true, "CanPlay": true, "CanPause": true, "CanSeek": true, "CanGoNext": true, "CanGoPrevious": true,
	}
	for _, changes := range but {
		maps.Copy(properties, changes)
	}
	p := &Player{Conn: conn}
	served := prop.Map{mpris2.RootInterface: {}, mpris2.PlayerInterface: {}}
	for name, value := range properties {
		if value != nil {
			served[interfaceOf(name)][name] = p.serve(name, value)
		}
	}
	var err error
	if p.props, err = prop.Export(conn, mpris2.Path, served); err != nil {
		t.Fatalf("serve the properties of the player %s: %v", id, err)
	}
	if err := conn.Export(methods{p}, mpris2.Path, mpris2.PlayerInterface); err != nil {
		t.Fatalf("serve the player %s: %v", id, err)
	}
	dbusxtest.Own(t, conn, id)
	return p
}

func (p *Player) serve(name string, value any) *prop.Prop {
	served := &prop.Prop{Value: value, Emit: prop.EmitTrue}
	switch name {
	case "Position":
		served.Emit = prop.EmitFalse
	case "LoopStatus", "Shuffle":
		served.Writable = true
		served.Callback = func(c *prop.Change) *dbus.Error { return p.record(fmt.Sprintf("Set %s %v", c.Name, c.Value)) }
	}
	return served
}

// Set changes a property the player has, and announces it as a player does:
// every one but Position.
func (p *Player) Set(property string, value any) {
	p.props.SetMust(interfaceOf(property), property, value)
}

// FailWith has the player answer everything it is asked with failure, nil
// for no failure.
func (p *Player) FailWith(failure *dbus.Error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.fails = failure
}

// Calls is what the player was asked, in order: "Next", "SetPosition /t/1
// 30s", "Set Shuffle true".
func (p *Player) Calls() []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return slices.Clone(p.calls)
}

func (p *Player) record(call string) *dbus.Error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.calls = append(p.calls, call)
	return p.fails
}

func (p *Player) obey(call, property string, value any) *dbus.Error {
	if err := p.record(call); err != nil {
		return err
	}
	p.Set(property, value)
	return nil
}

type methods struct{ p *Player }

func (m methods) Play() *dbus.Error      { return m.p.record("Play") }
func (m methods) Pause() *dbus.Error     { return m.p.record("Pause") }
func (m methods) PlayPause() *dbus.Error { return m.p.record("PlayPause") }
func (m methods) Next() *dbus.Error      { return m.p.record("Next") }
func (m methods) Previous() *dbus.Error  { return m.p.record("Previous") }
func (m methods) Stop() *dbus.Error      { return m.p.obey("Stop", "PlaybackStatus", "Stopped") }

func (m methods) SetPosition(track dbus.ObjectPath, micros int64) *dbus.Error {
	at := time.Duration(micros) * time.Microsecond
	return m.p.obey(fmt.Sprintf("SetPosition %s %v", track, at), "Position", micros)
}
