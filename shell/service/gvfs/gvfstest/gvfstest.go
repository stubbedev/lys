// Package gvfstest is gvfs's MTP and gPhoto2 volume monitors and its
// mount tracker on a private bus: devices a test plugs in and out,
// mounted into directories the test owns, so nothing on the host is
// ever mounted.
package gvfstest

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/stubbedev/lys/lib/dbustest"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"

	"github.com/stubbedev/lys/shell/service/gvfs"
)

// The calls Calls records, each followed by a space and the volume or
// mount.
const (
	CallMount   = "Mount"
	CallUnmount = "Unmount"
)

// GVfs is the fake.
type GVfs struct {
	// Bus is the private bus the fake owns its names on.
	Bus *dbustest.Bus
	// Calls lists the method calls, "Mount <volume>" and the like, in
	// order.
	Calls dbustest.Var[[]string]
	// FuseRoot is where a mounted device appears, a directory each by
	// its mount spec.
	FuseRoot string
	mu       sync.Mutex
	// monitors are the two fake monitors by bus name, tracker is what
	// gvfsd-fuse registered.
	monitors map[string]*monitor
	tracker  []gvfs.MountInfo
	// refused are the errors a volume's mount fails with, by volume
	// id.
	refused map[string]*dbus.Error
	next    int
}

// monitor is one fake volume monitor.
type monitor struct {
	t      *testing.T
	gvfs   *GVfs
	conn   *dbus.Conn
	bus    string
	vols   []volume
	mounts []mount
}

// volume is a device the fake lists.
type volume struct {
	id, name, uri string
	mountID       string
}

// mount is a device the fake mounted.
type mount struct {
	id, uri string
	volume  string
	fuse    string
}

// Start runs the fake monitors and the mount tracker on a private bus,
// each monitor under the name current gvfs gives it.
func Start(t *testing.T) *GVfs {
	t.Helper()
	exports := make([][]string, len(gvfs.Monitors))
	for i, m := range gvfs.Monitors {
		exports[i] = m.BusNames[:1]
	}
	return start(t, exports)
}

// StartNamed runs the fake monitors under the given bus names instead,
// by kind: a kind answers to the names among them, and a kind with none
// runs no monitor.
func StartNamed(t *testing.T, names ...string) *GVfs {
	t.Helper()
	exports := make([][]string, len(gvfs.Monitors))
	for i, m := range gvfs.Monitors {
		for _, name := range names {
			if slices.Contains(m.BusNames, name) {
				exports[i] = append(exports[i], name)
			}
		}
	}
	return start(t, exports)
}

// start runs the fake monitors under the bus names exports gives each
// kind, and the mount tracker beside them.
func start(t *testing.T, exports [][]string) *GVfs {
	t.Helper()
	g := &GVfs{Bus: dbustest.Start(t), FuseRoot: t.TempDir(), monitors: map[string]*monitor{}, refused: map[string]*dbus.Error{}}
	for _, names := range exports {
		if len(names) == 0 {
			continue
		}
		mon := &monitor{t: t, gvfs: g, conn: g.Bus.Conn(t), bus: names[0]}
		if err := mon.conn.Export(mon, gvfs.MonitorPath, gvfs.MonitorIface); err != nil {
			t.Fatalf("gvfstest: export %s: %v", names[0], err)
		}
		for _, name := range names {
			if reply, err := mon.conn.RequestName(name, dbus.NameFlagDoNotQueue); err != nil || reply != dbus.RequestNameReplyPrimaryOwner {
				t.Fatalf("gvfstest: own %s: %v (%v)", name, reply, err)
			}
			g.monitors[name] = mon
		}
	}
	conn := g.Bus.Conn(t)
	if err := conn.Export(tracker{g}, gvfs.TrackerPath, gvfs.TrackerIface); err != nil {
		t.Fatalf("gvfstest: export the mount tracker: %v", err)
	}
	if reply, err := conn.RequestName(gvfs.TrackerName, dbus.NameFlagDoNotQueue); err != nil || reply != dbus.RequestNameReplyPrimaryOwner {
		t.Fatalf("gvfstest: own %s: %v (%v)", gvfs.TrackerName, reply, err)
	}
	return g
}

// Client is a connection to the fake's bus, for gvfs.New.
func (g *GVfs) Client(t *testing.T) *dbus.Conn { return g.Bus.Conn(t) }

// Add plugs a device into a monitor. uri is what gvfs mounts it as,
// "mtp://[usb:001,002]/" and the like.
func (g *GVfs) Add(t *testing.T, bus, name, uri string) {
	t.Helper()
	mon := g.monitor(t, bus)
	g.mu.Lock()
	g.next++
	v := volume{id: fmt.Sprintf("volume-%d", g.next), name: name, uri: uri}
	mon.vols = append(mon.vols, v)
	g.mu.Unlock()
	emitted(t, mon, gvfs.VolumeAdded, gvfs.VolumeSignal{DBusName: bus, ID: v.id, Volume: remoteVolume(v)})
}

// Remove unplugs the device uri from a monitor.
func (g *GVfs) Remove(t *testing.T, bus, uri string) {
	t.Helper()
	mon := g.monitor(t, bus)
	g.mu.Lock()
	i := slices.IndexFunc(mon.vols, func(v volume) bool { return v.uri == uri })
	if i < 0 {
		g.mu.Unlock()
		t.Fatalf("gvfstest: no device %s", uri)
	}
	v := mon.vols[i]
	mon.vols = slices.Delete(mon.vols, i, i+1)
	g.mu.Unlock()
	emitted(t, mon, gvfs.VolumeRemoved, gvfs.VolumeSignal{DBusName: bus, ID: v.id, Volume: remoteVolume(v)})
}

// Refuse mounts of uri fail with err instead of mounting; nil lets it
// mount again.
func (g *GVfs) Refuse(t *testing.T, bus, uri string, err *dbus.Error) {
	t.Helper()
	g.mu.Lock()
	defer g.mu.Unlock()
	mon := g.monitor(t, bus)
	i := slices.IndexFunc(mon.vols, func(v volume) bool { return v.uri == uri })
	if i < 0 {
		t.Fatalf("gvfstest: no device %s", uri)
	}
	if err == nil {
		delete(g.refused, mon.vols[i].id)
		return
	}
	g.refused[mon.vols[i].id] = err
}

// Volume is the id of the device uri a monitor lists.
func (g *GVfs) Volume(t *testing.T, bus, uri string) string {
	t.Helper()
	g.mu.Lock()
	defer g.mu.Unlock()
	mon := g.monitor(t, bus)
	i := slices.IndexFunc(mon.vols, func(v volume) bool { return v.uri == uri })
	if i < 0 {
		t.Fatalf("gvfstest: no device %s", uri)
	}
	return mon.vols[i].id
}

// MountID is the id of the mount a monitor made of uri.
func (g *GVfs) MountID(t *testing.T, bus, uri string) string {
	t.Helper()
	g.mu.Lock()
	defer g.mu.Unlock()
	mon := g.monitor(t, bus)
	i := slices.IndexFunc(mon.mounts, func(mt mount) bool { return mt.uri == uri })
	if i < 0 {
		t.Fatalf("gvfstest: %s is not mounted", uri)
	}
	return mon.mounts[i].id
}

// Locked is what gvfs answers for an MTP device that is there but
// keeps its files until the phone is unlocked and allowed to share
// them.
func Locked() *dbus.Error {
	return dbus.NewError("org.gtk.GDBus.UnmappedGError.Quark._g_2dio_2derror_2dquark.Code13", []any{"Unable to open MTP device “001,002”"})
}

// Failed is what gvfs answers for a mount that failed for any other
// reason.
func Failed(reason string) *dbus.Error {
	return dbus.NewError(gvfs.ErrFailed, []any{reason})
}

func (g *GVfs) monitor(t *testing.T, bus string) *monitor {
	t.Helper()
	mon, ok := g.monitors[bus]
	if !ok {
		t.Fatalf("gvfstest: no monitor %s", bus)
	}
	return mon
}

// emitted sends a signal of the monitor's from its object and returns
// once the bus has routed it.
func emitted[T any](t *testing.T, mon *monitor, sig dbusxSignal[T], arg T) {
	t.Helper()
	if err := sig.Emit(mon.conn, gvfs.MonitorPath, arg); err != nil {
		t.Fatalf("gvfstest: emit: %v", err)
	}
	if err := mon.conn.BusObject().Call("org.freedesktop.DBus.GetId", 0).Err; err != nil {
		t.Fatalf("gvfstest: wait for the bus to route it: %v", err)
	}
}

// dbusxSignal is a signal the fake can send: one of the monitors'.
type dbusxSignal[T any] interface {
	Emit(*dbus.Conn, dbus.ObjectPath, T) error
}

func remoteVolume(v volume) gvfs.RemoteVolume {
	return gvfs.RemoteVolume{ID: v.id, Name: v.name, URI: v.uri, CanMount: true, MountID: v.mountID}
}

// List is the monitor's devices and the mounts it made.
func (m *monitor) List() ([]gvfs.RemoteDrive, []gvfs.RemoteVolume, []gvfs.RemoteMount, *dbus.Error) {
	m.gvfs.mu.Lock()
	defer m.gvfs.mu.Unlock()
	vols := make([]gvfs.RemoteVolume, 0, len(m.vols))
	for _, v := range m.vols {
		vols = append(vols, remoteVolume(v))
	}
	mounts := make([]gvfs.RemoteMount, 0, len(m.mounts))
	for _, mt := range m.mounts {
		mounts = append(mounts, gvfs.RemoteMount{ID: mt.id, RootURI: mt.uri, VolumeID: mt.volume, CanUnmount: true})
	}
	return nil, vols, mounts, nil
}

// VolumeMount mounts the volume id in a directory under FuseRoot, or
// refuses as Refuse says.
func (m *monitor) VolumeMount(id, _ string, _ uint32, _ string) *dbus.Error {
	m.gvfs.record(CallMount, id)
	m.gvfs.mu.Lock()
	if err := m.gvfs.refused[id]; err != nil {
		m.gvfs.mu.Unlock()
		return err
	}
	i := slices.IndexFunc(m.vols, func(v volume) bool { return v.id == id })
	if i < 0 {
		m.gvfs.mu.Unlock()
		return dbus.NewError(gvfs.ErrNotFound, []any{"The given volume was not found"})
	}
	v := m.vols[i]
	sp := specOf(v.uri)
	at := filepath.Join(m.gvfs.FuseRoot, sp.String())
	if err := os.MkdirAll(at, 0o700); err != nil {
		m.gvfs.mu.Unlock()
		return dbus.MakeFailedError(err)
	}
	if err := os.WriteFile(filepath.Join(at, "IMG_0001.JPG"), []byte("jpeg"), 0o600); err != nil {
		m.gvfs.mu.Unlock()
		return dbus.MakeFailedError(err)
	}
	mt := mount{id: fmt.Sprintf("mount-%d", len(m.mounts)+1), uri: v.uri, volume: v.id, fuse: at}
	m.mounts = append(m.mounts, mt)
	m.vols[i].mountID = mt.id
	m.gvfs.tracker = append(m.gvfs.tracker, gvfs.MountInfo{
		DBusID: v.id, Object: dbus.ObjectPath("/org/gtk/vfs/mount/1"), DisplayName: v.name, StableName: sp.String(), UserVisible: true,
		FuseMountPoint: append([]byte(at), 0), Spec: sp.MountSpec(),
	})
	m.gvfs.mu.Unlock()
	emitted(m.t, m, gvfs.MountAdded, gvfs.MountSignal{DBusName: m.bus, ID: mt.id, Mount: gvfs.RemoteMount{ID: mt.id, Name: v.name, RootURI: v.uri, VolumeID: v.id, CanUnmount: true}})
	return nil
}

// MountUnmount unmounts the mount id.
func (m *monitor) MountUnmount(id, _ string, _ uint32, _ string) *dbus.Error {
	m.gvfs.record(CallUnmount, id)
	m.gvfs.mu.Lock()
	i := slices.IndexFunc(m.mounts, func(mt mount) bool { return mt.id == id })
	if i < 0 {
		m.gvfs.mu.Unlock()
		return dbus.NewError(gvfs.ErrNotFound, []any{"The given mount was not found"})
	}
	mt := m.mounts[i]
	m.mounts = slices.Delete(m.mounts, i, i+1)
	m.gvfs.tracker = slices.DeleteFunc(m.gvfs.tracker, func(info gvfs.MountInfo) bool { return info.StableName == specOf(mt.uri).String() })
	for j := range m.vols {
		if m.vols[j].id == mt.volume {
			m.vols[j].mountID = ""
		}
	}
	m.gvfs.mu.Unlock()
	emitted(m.t, m, gvfs.MountRemoved, gvfs.MountSignal{DBusName: m.bus, ID: mt.id, Mount: gvfs.RemoteMount{ID: mt.id, RootURI: mt.uri, VolumeID: mt.volume}})
	return nil
}

func (g *GVfs) record(call, object string) {
	g.Calls.Update(func(c []string) []string { return append(c, call+" "+object) })
}

// tracker is gvfs's mount tracker, which knows where gvfsd-fuse put
// each mount.
type tracker struct{ g *GVfs }

// ListMounts answers the mounts gvfsd-fuse has.
func (t tracker) ListMounts() ([]gvfs.MountInfo, *dbus.Error) {
	t.g.mu.Lock()
	defer t.g.mu.Unlock()
	return slices.Clone(t.g.tracker), nil
}

// spec is a mount spec: the type and host a mount names, and its
// prefix.
type spec struct {
	Type string
	Host string
}

// String is the string gvfsd-fuse names the mount's directory by.
func (s spec) String() string { return s.Type + ":host=" + escape(s.Host) }

// specOf is the mount spec of the URI gvfs mounts: its scheme, and the
// bracketed host naming the device.
func specOf(uri string) spec {
	scheme, rest, ok := strings.Cut(uri, "://")
	if !ok {
		return spec{}
	}
	host, _, _ := strings.Cut(rest, "/")
	return spec{Type: scheme, Host: strings.TrimSuffix(strings.TrimPrefix(host, "["), "]")}
}

// MountSpec is the spec as the mount tracker carries it: its items as
// bytestrings, and the root as its prefix.
func (s spec) MountSpec() gvfs.MountSpec {
	return gvfs.MountSpec{Prefix: []byte("/\x00"), Items: map[string]dbus.Variant{
		"type": dbus.MakeVariant(append([]byte(s.Type), 0)),
		"host": dbus.MakeVariant(append([]byte(s.Host), 0)),
	}}
}

// escape percent-escapes a mount spec's value as g_mount_spec_to_string
// does.
func escape(s string) string {
	var b strings.Builder
	for i := range len(s) {
		c := s[i]
		if c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || strings.IndexByte("$&'()*+,-._~!", c) >= 0 {
			b.WriteByte(c)
			continue
		}
		fmt.Fprintf(&b, "%%%02X", c)
	}
	return b.String()
}
