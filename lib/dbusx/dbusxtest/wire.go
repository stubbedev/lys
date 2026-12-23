package dbusxtest

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"slices"
	"sync"
	"sync/atomic"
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
	path     dbus.ObjectPath
	property string
	mu       sync.Mutex
	seen     []string
}

// DialWire connects to bus and records what from sends it of property,
// announced at path.
func DialWire(t testing.TB, bus *dbustest.Bus, from string, path dbus.ObjectPath, property string) *Wire {
	t.Helper()
	w := &Wire{from: from, path: path, property: property}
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

// Held is a property getter whose first read is held once it has taken
// its value, until the Wire that made the read releases it.
type Held struct {
	get              func() any
	taken            atomic.Bool
	reading, release chan struct{}
}

// Hold holds the first read of get.
func Hold(get func() any) *Held {
	return &Held{get: get, reading: make(chan struct{}), release: make(chan struct{})}
}

// Get is the getter to export in place of the one held.
func (h *Held) Get() any {
	v := h.get()
	if h.taken.CompareAndSwap(false, true) {
		close(h.reading)
		<-h.release
	}
	return v
}

// AwaitRead returns once a read has taken its value and is held.
func (h *Held) AwaitRead(t testing.TB) {
	t.Helper()
	waittest.For(t, h.reading, "a read to take its value and be held")
}

// Release lets the held read return.
func (h *Held) Release() { close(h.release) }

// ReadHeld reads the property of iface, whose getter is held, and
// returns once the read has taken its value and is held.
func (w *Wire) ReadHeld(t testing.TB, held *Held, iface string) *dbus.Call {
	t.Helper()
	read := w.Conn.Object(w.from, w.path).Go(dbusx.PropertiesInterface+".Get", 0, make(chan *dbus.Call, 1), iface, w.property)
	held.AwaitRead(t)
	return read
}

// RequireReadAnsweredFirst reads the property of iface, whose getter is
// held, and once the read holds the older value has change apply newer,
// which applied reports. change must return while the read is still
// held: announcing never waits on the bus. It then releases the read
// and requires its reply, carrying older, to reach the client before
// the signal announcing newer.
func (w *Wire) RequireReadAnsweredFirst(t testing.TB, held *Held, iface string, change func() error, applied func() bool, older, newer any) {
	t.Helper()
	read := w.ReadHeld(t, held, iface)
	changed := make(chan error, 1)
	go func() { changed <- change() }()
	if err := waittest.For(t, changed, "the change to return while the older read is held"); err != nil {
		t.Fatalf("change %s.%s: %v", iface, w.property, err)
	}
	waittest.Until(t, applied, "the change to apply")
	held.Release()
	if done := waittest.For(t, read.Done, "the read's reply"); done.Err != nil {
		t.Fatalf("read %s.%s: %v", iface, w.property, done.Err)
	}
	w.Require(t, "reply "+onTheWire(t, older), "signal "+onTheWire(t, newer))
}

// onTheWire is v as a Wire records it: a variant as a peer decodes it.
func onTheWire(t testing.TB, v any) string {
	t.Helper()
	sent := &dbus.Message{Type: dbus.TypeSignal, Headers: map[dbus.HeaderField]dbus.Variant{
		dbus.FieldPath:      dbus.MakeVariant(dbus.ObjectPath("/")),
		dbus.FieldInterface: dbus.MakeVariant(dbusx.PropertiesInterface),
		dbus.FieldMember:    dbus.MakeVariant("Get"),
		dbus.FieldSignature: dbus.MakeVariant(dbus.SignatureOf(dbus.MakeVariant(v))),
	}, Body: []any{dbus.MakeVariant(v)}}
	var buf bytes.Buffer
	if err := sent.EncodeTo(&buf, binary.LittleEndian); err != nil {
		t.Fatalf("encode %v: %v", v, err)
	}
	received, err := dbus.DecodeMessage(&buf)
	if err != nil {
		t.Fatalf("decode %v: %v", v, err)
	}
	return fmt.Sprint(received.Body[0])
}

// EmitPropertiesChanged sends c from the object at path on conn as it
// is, unordered against the replies of conn: a fake of a service outside
// lys, or a peer forging the signal.
func EmitPropertiesChanged(conn *dbus.Conn, path dbus.ObjectPath, c dbusx.ChangedProperties) error {
	if err := conn.Emit(path, dbusx.PropertiesChanged.Name(), c.Interface, c.Changed, c.Invalidated); err != nil {
		return fmt.Errorf("emit %s at %s: %w", dbusx.PropertiesChanged.Name(), path, err)
	}
	return nil
}

// ServeHolding serves s on conn, a connection to bus, through serve with
// the first read of its property name held, and dials a Wire recording
// what conn sends of name.
func ServeHolding(t testing.TB, bus *dbustest.Bus, conn *dbus.Conn, s dbusx.Service, name string, serve func(*dbus.Conn, dbusx.Service) (func(), error)) (*Wire, *Held) {
	t.Helper()
	held := holdIn(t, s.Name, &s.Published, s.Properties, name)
	release, err := serve(conn, s)
	if err != nil {
		t.Fatalf("serve %s: %v", s.Name, err)
	}
	t.Cleanup(release)
	return DialWire(t, bus, conn.Names()[0], s.Path, name), held
}

// ExportHolding is ServeHolding for an interface that shares its
// connection's name with others: export puts iface at path on conn, and
// takes no name.
func ExportHolding(t testing.TB, bus *dbustest.Bus, conn *dbus.Conn, path dbus.ObjectPath, iface dbusx.Interface, name string, export func(*dbus.Conn, dbusx.Interface) (func(), error)) (*Wire, *Held) {
	t.Helper()
	held := holdIn(t, iface.Name, &iface.Published, iface.Properties, name)
	unexport, err := export(conn, iface)
	if err != nil {
		t.Fatalf("export %s: %v", iface.Name, err)
	}
	t.Cleanup(unexport)
	return DialWire(t, bus, conn.Names()[0], path, name), held
}

func holdIn(t testing.TB, server string, published *[]dbusx.PublishedProperty, properties dbusx.Getters, name string) *Held {
	t.Helper()
	for i, p := range *published {
		if p.Name() == name {
			held := Hold(p.Wire)
			*published = slices.Clone(*published)
			(*published)[i] = heldProperty{PublishedProperty: p, held: held}
			return held
		}
	}
	get, ok := properties[name]
	if !ok {
		t.Fatalf("%s serves no property %s to hold", server, name)
	}
	held := Hold(get)
	properties[name] = held.Get
	return held
}

type heldProperty struct {
	dbusx.PublishedProperty
	held *Held
}

func (p heldProperty) Wire() any { return p.held.Get() }
