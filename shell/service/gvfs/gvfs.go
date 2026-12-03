// Package gvfs lists the phones and cameras GVfs's MTP and gPhoto2
// volume monitors see, mounts and unmounts them. UDisks2 does not see
// them; gvfs talks MTP and PTP to the device itself, mounts it
// in-process, and gvfsd-fuse exposes the mount as a local path, which
// is where the device's files are then browsed.
package gvfs

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/stubbedev/lys/desktop/vfs"
	"github.com/stubbedev/lys/lib/dbusx"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
)

// The names gvfs's volume monitors and its mount tracker answer to.
// Every monitor exports the one interface at the one path, under the
// bus name of its kind.
const (
	MonitorIface = "org.gtk.Private.RemoteVolumeMonitor"
	MonitorPath  = dbus.ObjectPath("/org/gtk/Private/RemoteVolumeMonitor")

	MTPMonitor     = "org.gtk.vfs.MTPVolumeMonitor"
	GPhoto2Monitor = "org.gtk.vfs.GPhoto2VolumeMonitor"

	// The same monitors as gvfs before its 1.50 rename exported them.
	MTPMonitorLegacy     = "org.gtk.Private.MTPVolumeMonitor"
	GPhoto2MonitorLegacy = "org.gtk.Private.GPhoto2VolumeMonitor"

	TrackerName  = "org.gtk.vfs.MountTracker"
	TrackerPath  = dbus.ObjectPath("/org/gtk/vfs/mounttracker")
	TrackerIface = TrackerName

	// ErrNotFound is a monitor asked about something it does not have.
	ErrNotFound = MonitorIface + ".NotFound"
	// ErrFailed is a monitor whose operation failed.
	ErrFailed = MonitorIface + ".Failed"
)

// Monitor is one kind of gvfs volume monitor and the bus names it is
// exported under, the name current gvfs gives it first.
type Monitor struct {
	BusNames []string
	Camera   bool
}

// Monitors are the monitors this package hears: MTP for phones and MTP
// players, gPhoto2 for cameras.
var Monitors = []Monitor{
	{BusNames: []string{MTPMonitor, MTPMonitorLegacy}},
	{BusNames: []string{GPhoto2Monitor, GPhoto2MonitorLegacy}, Camera: true},
}

// Volume is one phone or camera a monitor lists: its id in the
// monitor, the bus name the monitor answered on, its name, and the URI
// gvfs mounts it as. A mounted volume names the mount, and where
// gvfsd-fuse put it.
type Volume struct {
	Monitor  Monitor
	BusName  string
	ID       string
	Name     string
	URI      string
	Mounted  bool
	MountID  string
	FusePath string
}

// Camera reports a camera, which the gPhoto2 monitor alone lists.
func (v Volume) Camera() bool { return v.Monitor.Camera }

// Server is the mount a volume is connected as: the scheme and host of
// its URI.
func (v Volume) Server() vfs.Server {
	scheme, host := uriHost(v.URI)
	return vfs.Server{Scheme: vfs.Scheme(scheme), Host: host}
}

// uriHost is the scheme and host of a gvfs URI, whose bracketed host
// names a device rather than an address.
func uriHost(uri string) (scheme, host string) {
	scheme, rest, ok := strings.Cut(uri, "://")
	if !ok {
		return "", uri
	}
	host, _, _ = strings.Cut(rest, "/")
	return scheme, strings.TrimSuffix(strings.TrimPrefix(host, "["), "]")
}

// RemoteDrive is a drive as a monitor's List carries it.
type RemoteDrive struct {
	ID, Name, Icon, SymbolicIcon, UUID                                             string
	IsMediaRemovable, IsMediaCheckAutomatic, CanPollForMedia, CanEject, CanUnmount bool
	ActivationRoot                                                                 string
	Identifiers                                                                    map[string]string
	SortKey                                                                        string
	Expansion                                                                      map[string]dbus.Variant
}

// RemoteVolume is a volume as a monitor's List and its VolumeAdded
// signal carry it.
type RemoteVolume struct {
	ID, Name, Icon, SymbolicIcon, UUID, URI string
	CanMount, ShouldAutomount               bool
	DriveID, MountID                        string
	Identifiers                             map[string]string
	SortKey                                 string
	Expansion                               map[string]dbus.Variant
}

// RemoteMount is a mount as a monitor's List and its MountAdded signal
// carry it.
type RemoteMount struct {
	ID, Name, Icon, SymbolicIcon, UUID, RootURI string
	CanUnmount                                  bool
	VolumeID                                    string
	ContentTypes                                []string
	SortKey                                     string
	Expansion                                   map[string]dbus.Variant
}

// MountInfo is one of the mount tracker's mounts: its name, its mount
// spec, where gvfsd-fuse put it, and the location it opens at.
type MountInfo struct {
	DBusID                  string
	Object                  dbus.ObjectPath
	DisplayName, StableName string
	ContentTypes            string
	Icon, SymbolicIcon      string
	PreferredEncoding       string
	UserVisible             bool
	FuseMountPoint          []byte
	Spec                    MountSpec
	DefaultLocation         []byte
}

// MountSpec is what a mount info's mount spec names: the type, host and
// the like of the mount as bytestrings, and its prefix.
type MountSpec struct {
	Prefix []byte
	Items  map[string]dbus.Variant
}

// VolumeSignal is what a monitor's VolumeAdded and VolumeRemoved carry.
type VolumeSignal struct {
	DBusName string       `dbus:"dbus_name"`
	ID       string       `dbus:"id"`
	Volume   RemoteVolume `dbus:"volume"`
}

// MountSignal is what a monitor's MountAdded and MountRemoved carry.
type MountSignal struct {
	DBusName string      `dbus:"dbus_name"`
	ID       string      `dbus:"id"`
	Mount    RemoteMount `dbus:"mount"`
}

// The signals a monitor sends as its devices come and go, and as they
// are mounted and unmounted: the client hears them, the fake sends
// them.
var (
	VolumeAdded   = dbusx.NewSignal[VolumeSignal](MonitorIface, "VolumeAdded")
	VolumeRemoved = dbusx.NewSignal[VolumeSignal](MonitorIface, "VolumeRemoved")
	MountAdded    = dbusx.NewSignal[MountSignal](MonitorIface, "MountAdded")
	MountRemoved  = dbusx.NewSignal[MountSignal](MonitorIface, "MountRemoved")
)

// mountWait is how long a mount gvfs answered for has to appear in its
// mount tracker.
const mountWait = 5 * time.Second

// mountPoll is how often the tracker is asked again meanwhile.
const mountPoll = 25 * time.Millisecond

// Client is a gvfs client on a session bus connection the caller owns.
type Client struct {
	conn *dbus.Conn
}

// New is a client on conn.
func New(conn *dbus.Conn) *Client { return &Client{conn: conn} }

// Volumes lists the phones and cameras the monitors see. A monitor
// nobody runs lists nothing.
func (c *Client) Volumes(ctx context.Context) ([]Volume, error) {
	var vols []Volume
	for _, m := range Monitors {
		name, ok, err := c.busName(ctx, m)
		if err != nil {
			return nil, fmt.Errorf("gvfs: finding %s: %w", m.BusNames[0], err)
		}
		if !ok {
			continue
		}
		list, err := c.list(ctx, m, name)
		if err != nil {
			if dbusx.Unowned(err) {
				continue
			}
			return nil, fmt.Errorf("gvfs: listing %s: %w", name, err)
		}
		vols = append(vols, list...)
	}
	slices.SortFunc(vols, func(a, b Volume) int { return strings.Compare(a.Name, b.Name) })
	c.fusePaths(ctx, vols)
	return vols, nil
}

// busName is the first of a monitor's names the bus has an owner for,
// and whether it has one at all.
func (c *Client) busName(ctx context.Context, m Monitor) (string, bool, error) {
	for _, name := range m.BusNames {
		var owned bool
		if err := c.conn.BusObject().CallWithContext(ctx, "org.freedesktop.DBus.NameHasOwner", 0, name).Store(&owned); err != nil {
			return "", false, err
		}
		if owned {
			return name, true, nil
		}
	}
	return "", false, nil
}

// fusePaths fills where the mounted volumes among vols are in the FUSE
// tree, as the mount tracker knows it.
func (c *Client) fusePaths(ctx context.Context, vols []Volume) {
	if !slices.ContainsFunc(vols, func(v Volume) bool { return v.Mounted }) {
		return
	}
	infos, err := c.mounts(ctx)
	if err != nil {
		log.Printf("gvfs: %v", err)
		return
	}
	for i := range vols {
		if info, ok := findMount(infos, vols[i]); ok {
			vols[i].FusePath = bytestring(info.FuseMountPoint)
		}
	}
}

// list is what the monitor answering on name lists: its volumes, each
// mounted one with its mount.
func (c *Client) list(ctx context.Context, m Monitor, name string) ([]Volume, error) {
	var drives []RemoteDrive
	var remoteVolumes []RemoteVolume
	var mounts []RemoteMount
	if err := c.conn.Object(name, MonitorPath).CallWithContext(ctx, MonitorIface+".List", 0).Store(&drives, &remoteVolumes, &mounts); err != nil {
		return nil, err
	}
	vols := make([]Volume, 0, len(remoteVolumes))
	for _, rv := range remoteVolumes {
		if rv.URI == "" {
			continue
		}
		v := Volume{Monitor: m, BusName: name, ID: rv.ID, Name: rv.Name, URI: rv.URI}
		if i := slices.IndexFunc(mounts, func(rm RemoteMount) bool { return rm.VolumeID == rv.ID }); i >= 0 {
			v.Mounted, v.MountID = true, mounts[i].ID
		}
		vols = append(vols, v)
	}
	return vols, nil
}

// Watch calls changed, from one goroutine, whenever a monitor's
// devices or their mounts may have changed: a phone or a camera
// plugged in or out, mounted or unmounted, until stop.
func (c *Client) Watch(changed func()) (stop func(), err error) {
	var stops []func()
	for _, m := range Monitors {
		name, ok, err := c.busName(context.Background(), m)
		if err != nil {
			for _, stop := range stops {
				stop()
			}
			return nil, fmt.Errorf("gvfs: finding %s: %w", m.BusNames[0], err)
		}
		if !ok {
			name = m.BusNames[0]
		}
		watch, err := c.watch(name, changed)
		if err != nil {
			for _, stop := range stops {
				stop()
			}
			return nil, err
		}
		stops = append(stops, watch)
	}
	return func() {
		for _, stop := range stops {
			stop()
		}
	}, nil
}

// watch hears the monitor answering on name until the returned stop.
func (c *Client) watch(name string, changed func()) (stop func(), err error) {
	watch, err := dbusx.WatchSignals(context.Background(), c.conn, dbusx.FromOwner(name),
		func(err error) { log.Printf("gvfs: %s: %v", name, err) },
		dbusx.On(VolumeAdded, MonitorPath, func(VolumeSignal, dbus.Sequence) error { changed(); return nil }),
		dbusx.On(VolumeRemoved, MonitorPath, func(VolumeSignal, dbus.Sequence) error { changed(); return nil }),
		dbusx.On(MountAdded, MonitorPath, func(MountSignal, dbus.Sequence) error { changed(); return nil }),
		dbusx.On(MountRemoved, MonitorPath, func(MountSignal, dbus.Sequence) error { changed(); return nil }))
	if err != nil {
		return nil, fmt.Errorf("gvfs: watching %s: %w", name, err)
	}
	return func() {
		if err := watch.Stop(); err != nil {
			log.Printf("gvfs: stop watching %s: %v", name, err)
		}
	}, nil
}

// Mount mounts v through its monitor, unless gvfs has it mounted
// already, and reports the path gvfsd-fuse gave it. A phone that keeps
// its files until it is unlocked and allowed access is vfs.ErrLocked.
func (c *Client) Mount(ctx context.Context, v Volume) (string, error) {
	if !v.Mounted {
		err := c.conn.Object(v.BusName, MonitorPath).CallWithContext(ctx, MonitorIface+".VolumeMount", 0, v.ID, "", uint32(0), "").Err
		if err != nil {
			return "", mountError(v, err)
		}
	}
	return c.fusePath(ctx, v)
}

// mountError is err as the caller acts on it: an MTP device gvfs has
// listed but cannot open is a phone whose screen is locked or which has
// not been allowed to share its files.
func mountError(v Volume, err error) error {
	if locked(err) {
		return fmt.Errorf("gvfs: mounting %s: %w: %w", v.Name, vfs.ErrLocked, err)
	}
	return fmt.Errorf("gvfs: mounting %s: %w", v.Name, err)
}

// locked reports gvfs failing to open an MTP device that is there: a
// permission refusal, or libmtp refusing to open or connect to the
// device the monitor listed.
func locked(err error) bool {
	if de, ok := errors.AsType[dbus.Error](err); ok && strings.Contains(de.Name, "PermissionDenied") {
		return true
	}
	msg := err.Error()
	return strings.Contains(msg, "Unable to open MTP device") || strings.Contains(msg, "Unable to connect to MTP device")
}

// fusePath is where the mount tracker says v's mount is in the FUSE
// tree, waiting for gvfs to register a mount it has just made.
func (c *Client) fusePath(ctx context.Context, v Volume) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, mountWait)
	defer cancel()
	for {
		infos, err := c.mounts(ctx)
		if err != nil {
			return "", err
		}
		if info, ok := findMount(infos, v); ok {
			at := bytestring(info.FuseMountPoint)
			if at == "" {
				return "", fmt.Errorf("gvfs: %s is mounted without a FUSE path", v.Name)
			}
			return at, nil
		}
		select {
		case <-ctx.Done():
			return "", fmt.Errorf("gvfs: %s is mounted but its path is not registered: %w", v.Name, ctx.Err())
		case <-time.After(mountPoll):
		}
	}
}

// mounts is every mount the tracker has.
func (c *Client) mounts(ctx context.Context) ([]MountInfo, error) {
	var infos []MountInfo
	if err := c.conn.Object(TrackerName, TrackerPath).CallWithContext(ctx, TrackerIface+".ListMounts", 0).Store(&infos); err != nil {
		return nil, fmt.Errorf("gvfs: listing mounts: %w", err)
	}
	return infos, nil
}

// findMount is the mount of v among infos: the mount spec naming its
// URI's type and host.
func findMount(infos []MountInfo, v Volume) (MountInfo, bool) {
	scheme, host := uriHost(v.URI)
	for _, info := range infos {
		if specValue(info.Spec, "type") == scheme && specValue(info.Spec, "host") == host {
			return info, true
		}
	}
	return MountInfo{}, false
}

// specValue is one bytestring of a mount spec.
func specValue(spec MountSpec, key string) string {
	raw, _ := spec.Items[key].Value().([]byte)
	return bytestring(raw)
}

// bytestring is a D-Bus bytestring as a string.
func bytestring(raw []byte) string {
	s, _, _ := bytes.Cut(raw, []byte{0})
	return string(s)
}

// Unmount unmounts v in gvfs, leaving one it no longer has mounted as
// it is.
func (c *Client) Unmount(ctx context.Context, v Volume) error {
	if !v.Mounted {
		return nil
	}
	err := c.conn.Object(v.BusName, MonitorPath).CallWithContext(ctx, MonitorIface+".MountUnmount", 0, v.MountID, "", uint32(0), "").Err
	if err != nil && !dbusx.Gone(err) {
		return fmt.Errorf("gvfs: unmounting %s: %w", v.Name, err)
	}
	return nil
}

// Open mounts v, unless gvfs has it mounted already, and opens the
// FUSE path gvfsd-fuse gave it.
func (c *Client) Open(ctx context.Context, v Volume) (vfs.Conn, string, error) {
	at, err := c.Mount(ctx, v)
	if err != nil {
		return nil, "", err
	}
	return Fuse{Root: at}, at, nil
}

// Fuse is a gvfs mount's FUSE path as a filesystem: the local disk
// rooted where gvfsd-fuse put the mount, closed by letting it go.
type Fuse struct {
	Root string
}

func (f Fuse) path(p string) string { return filepath.Join(f.Root, filepath.FromSlash(p)) }

// ReadDir lists the folder dir.
func (f Fuse) ReadDir(ctx context.Context, dir string) ([]vfs.Info, error) {
	return (&vfs.LocalFS{}).ReadDir(ctx, f.path(dir))
}

// Stat states path.
func (f Fuse) Stat(ctx context.Context, path string) (vfs.Info, error) {
	return (&vfs.LocalFS{}).Stat(ctx, f.path(path))
}

// Open opens the file path for reading.
func (f Fuse) Open(ctx context.Context, path string) (vfs.File, error) {
	return (&vfs.LocalFS{}).Open(ctx, f.path(path))
}

// Create makes the file path for writing.
func (f Fuse) Create(ctx context.Context, path string) (io.WriteCloser, error) {
	return (&vfs.LocalFS{}).Create(ctx, f.path(path))
}

// Mkdir makes the folder path.
func (f Fuse) Mkdir(ctx context.Context, path string) error {
	return (&vfs.LocalFS{}).Mkdir(ctx, f.path(path))
}

// Rename gives from the name to.
func (f Fuse) Rename(ctx context.Context, from, to string) error {
	return (&vfs.LocalFS{}).Rename(ctx, f.path(from), f.path(to))
}

// Remove removes the file, or the empty folder, path.
func (f Fuse) Remove(ctx context.Context, path string) error {
	return (&vfs.LocalFS{}).Remove(ctx, f.path(path))
}

// Close closes nothing: the mount stays until gvfs unmounts it.
func (Fuse) Close() error { return nil }
