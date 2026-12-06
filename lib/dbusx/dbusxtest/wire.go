package dbusxtest

import (
	"fmt"
	"slices"
	"sync"
	"testing"

	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/dbusx"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/waittest"
)

// Wire is a connection to a bus that records, in the order they reach
// it, the method replies a peer sends it and the PropertiesChanged
// signals of one property the peer sends: "reply <first value>" and
// "signal <new value>".
type Wire struct {
	Conn     *dbus.Conn
	from     string
	property string
	mu       sync.Mutex
	seen     []string
}

// DialWire connects to bus and records what from sends it of property,
// announced at path.
func DialWire(t testing.TB, bus *dbustest.Bus, from string, path dbus.ObjectPath, property string) *Wire {
	t.Helper()
	w := &Wire{from: from, property: property}
	conn, err := dbus.Connect(bus.Address, dbus.WithIncomingInterceptor(w.intercept))
	if err != nil {
		t.Fatalf("connect %s: %v", bus.Address, err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	if err := conn.AddMatchSignal(dbus.WithMatchObjectPath(path), dbus.WithMatchInterface(dbusx.PropertiesInterface), dbus.WithMatchMember("PropertiesChanged")); err != nil {
		t.Fatalf("match the PropertiesChanged at %s: %v", path, err)
	}
	w.Conn = conn
	return w
}

func (w *Wire) intercept(msg *dbus.Message) {
	if sender, _ := msg.Headers[dbus.FieldSender].Value().(string); sender != w.from {
		return
	}
	var seen string
	switch msg.Type {
	case dbus.TypeMethodReply:
		seen = fmt.Sprintf("reply %v", msg.Body[0])
	case dbus.TypeSignal:
		changed, _ := msg.Body[1].(map[string]dbus.Variant)
		v, ok := changed[w.property]
		if !ok {
			return
		}
		seen = fmt.Sprintf("signal %v", v)
	default:
		return
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	w.seen = append(w.seen, seen)
}

func (w *Wire) read() []string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return slices.Clone(w.seen)
}

// Require waits for as many records as want holds and fails t unless
// they are want, in order.
func (w *Wire) Require(t testing.TB, want ...string) {
	t.Helper()
	waittest.Until(t, func() bool { return len(w.read()) >= len(want) }, fmt.Sprintf("the client to receive %q", want))
	if got := w.read(); !slices.Equal(got, want) {
		t.Errorf("the client received %q, want %q", got, want)
	}
}
