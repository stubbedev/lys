// Package udisks lists the system's volumes through UDisks2 over the
// system D-Bus, mounted or not, and mounts, unlocks and ejects them as
// the user, as GVfs's udisks2 volume monitor does for GTK's places
// sidebar. Polkit lets an active local session do all of it.
package udisks

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"log"
	"slices"

	"github.com/stubbedev/memory-go"

	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/logutil"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/shell/internal/vardict"
)

// The UDisks2 names a client talks to.
const (
	BusName         = "org.freedesktop.UDisks2"
	ManagerPath     = dbus.ObjectPath("/org/freedesktop/UDisks2")
	BlockIface      = BusName + ".Block"
	FilesystemIface = BusName + ".Filesystem"
	EncryptedIface  = BusName + ".Encrypted"
	DriveIface      = BusName + ".Drive"
	// ErrDeviceBusy is UDisks2's error for a filesystem in use.
	ErrDeviceBusy = BusName + ".Error.DeviceBusy"
)

// noObject is D-Bus's null object path, UDisks2's "none".
const noObject = dbus.ObjectPath("/")

// ErrBusy is an unmount UDisks2 refused because the filesystem is in
// use.
var ErrBusy = errors.New("udisks: the volume is in use")

// Volume is one volume the user may see: a filesystem, or an encrypted
// container still locked. Object is the block device to mount, the
// cleartext device of an unlocked container, and Device its file in /dev;
// MountPoints are where it
// is mounted now; Icon is the icon UDisks2 hints, "" for none.
// Removable volumes can be ejected.
type Volume struct {
	Object      dbus.ObjectPath
	Device      string
	Label       string
	Size        uint64
	Icon        string
	MountPoints []string
	Locked      bool
	Removable   bool
	// container is the encrypted device a cleartext device unlocks,
	// noObject for one that is not; drive is the drive the volume is
	// on, and powerOff whether it is ejected by powering it off (else
	// by ejecting its media).
	container dbus.ObjectPath
	drive     dbus.ObjectPath
	powerOff  bool
}

// Mounted reports a volume mounted somewhere.
func (v Volume) Mounted() bool { return len(v.MountPoints) > 0 }

// Encrypted reports a volume on an encrypted container: the container
// still locked, or the cleartext device unlocking it made.
func (v Volume) Encrypted() bool { return v.Locked || v.container != noObject }

// Client is a UDisks2 client on a system bus connection the caller
// owns.
type Client struct {
	conn    *dbus.Conn
	unnamed func(Volume) string
}

// New is a client on conn. unnamed is the label of a volume that has none.
func New(conn *dbus.Conn, unnamed func(Volume) string) *Client {
	return &Client{conn: conn, unnamed: unnamed}
}

// objects is GetManagedObjects' answer.
type objects = map[dbus.ObjectPath]map[string]map[string]dbus.Variant

// Volumes lists the volumes UDisks2 has, by object path.
func (c *Client) Volumes(ctx context.Context) ([]Volume, error) {
	var objs objects
	if err := c.conn.Object(BusName, ManagerPath).CallWithContext(ctx, dbusx.ObjectManagerInterface+".GetManagedObjects", 0).Store(&objs); err != nil {
		return nil, fmt.Errorf("udisks: listing objects: %w", err)
	}
	return volumesOf(devicesOf(objs, logutil.Logged("udisks")), c.unnamed), nil
}

// device is what an object says of itself through the interfaces a volume
// is read from, nil for one it does not have.
type device struct {
	block     *blockDevice
	mounts    *mountPoints
	encrypted *encryptedDevice
	drive     *driveDevice
}

type blockDevice struct {
	hidden bool
	file   string
	size   uint64
	// backing is the encrypted device this is the cleartext of, and drive
	// the one it is on, noObject for none.
	backing, drive dbus.ObjectPath
	label, icon    string
}

type mountPoints struct{ paths []string }

type encryptedDevice struct{ cleartext dbus.ObjectPath }

type driveDevice struct{ powersOff, ejects, removable bool }

// devicesOf decodes UDisks2's objects. A mistyped property reads as absent
// and is reported to refused.
func devicesOf(objs objects, refused func(error)) map[dbus.ObjectPath]device {
	devices := make(map[dbus.ObjectPath]device, len(objs))
	for path, ifaces := range objs {
		properties := func(iface string) (*vardict.Dict, bool) {
			props, ok := ifaces[iface]
			return vardict.New(props, func(err error) { refused(fmt.Errorf("the %s of %s: %w", iface, path, err)) }), ok
		}
		var d device
		if props, ok := properties(BlockIface); ok {
			d.block = blockOf(props)
		}
		if props, ok := properties(FilesystemIface); ok {
			d.mounts = &mountPoints{paths: mountPathsOf(props)}
		}
		if props, ok := properties(EncryptedIface); ok {
			d.encrypted = &encryptedDevice{cleartext: pathOf(props, "CleartextDevice")}
		}
		if props, ok := properties(DriveIface); ok {
			d.drive = &driveDevice{
				powersOff: vardict.Value[bool](props, "CanPowerOff"),
				ejects:    vardict.Value[bool](props, "Ejectable"),
				removable: vardict.Value[bool](props, "Removable"),
			}
		}
		devices[path] = d
	}
	return devices
}

func blockOf(props *vardict.Dict) *blockDevice {
	ignored, system := vardict.Value[bool](props, "HintIgnore"), vardict.Value[bool](props, "HintSystem")
	return &blockDevice{
		hidden:  ignored || system,
		file:    pathText(vardict.Value[[]byte](props, "Device")),
		size:    vardict.Value[uint64](props, "Size"),
		backing: pathOf(props, "CryptoBackingDevice"),
		drive:   pathOf(props, "Drive"),
		label:   cmp.Or(vardict.Value[string](props, "IdLabel"), vardict.Value[string](props, "HintName")),
		icon:    cmp.Or(vardict.Value[string](props, "HintSymbolicIconName"), vardict.Value[string](props, "HintIconName")),
	}
}

func pathOf(props *vardict.Dict, key string) dbus.ObjectPath {
	return cmp.Or(vardict.Value[dbus.ObjectPath](props, key), noObject)
}

// mountPathsOf reads MountPoints, an aay of NUL-terminated paths.
func mountPathsOf(props *vardict.Dict) []string {
	raw := vardict.Value[[][]byte](props, "MountPoints")
	paths := make([]string, len(raw))
	for i, b := range raw {
		paths[i] = pathText(b)
	}
	return paths
}

// pathText is a path without the NUL that ends it.
func pathText(b []byte) string {
	path, _, _ := bytes.Cut(b, []byte{0})
	return string(path)
}

// volumesOf picks the volumes a user sees from UDisks2's devices: block
// devices with a filesystem or a locked encrypted container, neither
// marked to ignore nor a system device. unnamed labels one without a
// label.
func volumesOf(devices map[dbus.ObjectPath]device, unnamed func(Volume) string) []Volume {
	var vols []Volume
	for path, d := range devices {
		if d.block == nil || d.block.hidden {
			continue
		}
		v := Volume{Object: path, Device: d.block.file, Label: d.block.label, Size: d.block.size, Icon: d.block.icon, container: d.block.backing, drive: d.block.drive}
		switch {
		case d.encrypted != nil && !unlocked(devices, path):
			v.Locked = true
		case d.mounts != nil:
			v.MountPoints = d.mounts.paths
		default:
			continue
		}
		if outer := devices[v.container].block; outer != nil {
			if outer.hidden {
				continue
			}
			v.drive = outer.drive
		}
		if drive := devices[v.drive].drive; drive != nil {
			v.powerOff = drive.powersOff
			v.Removable = drive.removable && (drive.powersOff || drive.ejects)
		}
		if v.Label == "" {
			v.Label = unnamed(v)
		}
		vols = append(vols, v)
	}
	slices.SortFunc(vols, func(a, b Volume) int { return cmp.Compare(a.Object, b.Object) })
	return vols
}

// unlocked reports an encrypted container whose cleartext device is
// there: its CleartextDevice, or, before UDisks2 had that property, a
// block device it backs.
func unlocked(devices map[dbus.ObjectPath]device, container dbus.ObjectPath) bool {
	if devices[container].encrypted.cleartext != noObject {
		return true
	}
	for _, other := range devices {
		if other.block != nil && other.block.backing == container {
			return true
		}
	}
	return false
}

// Watch calls changed, from one goroutine, whenever UDisks2's objects
// may have changed: one added or removed (a hotplug, an unlock), or a
// property changing (a mount), until stop, which returns once the last
// call has. Only UDisks2 is heard.
func (c *Client) Watch(changed func()) (stop func(), err error) {
	return c.watch("objects",
		dbusx.On(dbusx.InterfacesAdded, ManagerPath, func(dbusx.AddedInterfaces, dbus.Sequence) error {
			changed()
			return nil
		}),
		dbusx.On(dbusx.InterfacesRemoved, ManagerPath, func(dbusx.RemovedInterfaces, dbus.Sequence) error {
			changed()
			return nil
		}),
		dbusx.OnUnder(dbusx.PropertiesChanged, ManagerPath, func(dbus.ObjectPath, dbusx.ChangedProperties, dbus.Sequence) error {
			changed()
			return nil
		}))
}

// WatchFilesystems calls added, from one goroutine, with each object
// UDisks2 gives a filesystem: a device plugged in, a container
// unlocked, a partition formatted. It runs until stop, which returns
// once the last call has. Only UDisks2 is heard.
func (c *Client) WatchFilesystems(added func(dbus.ObjectPath)) (stop func(), err error) {
	return c.watch("filesystems",
		dbusx.On(dbusx.InterfacesAdded, ManagerPath, func(a dbusx.AddedInterfaces, _ dbus.Sequence) error {
			if _, ok := a.Interfaces[FilesystemIface]; ok {
				added(a.Object)
			}
			return nil
		}))
}

// watch routes UDisks2's signals to routes until the returned stop.
func (c *Client) watch(what string, routes ...dbusx.Route) (stop func(), err error) {
	watch, err := dbusx.WatchSignals(context.Background(), c.conn, dbusx.FromOwner(BusName),
		logutil.Logged("udisks"), routes...)
	if err != nil {
		return nil, fmt.Errorf("udisks: watching %s: %w", what, err)
	}
	return func() {
		if err := watch.Stop(); err != nil {
			log.Printf("udisks: stop watching %s: %v", what, err)
		}
	}, nil
}

// noOptions is the empty option dictionary UDisks2's methods take.
var noOptions = map[string]dbus.Variant{}

// Mount mounts the filesystem on object as the user and reports where.
func (c *Client) Mount(ctx context.Context, object dbus.ObjectPath) (string, error) {
	var at string
	if err := c.conn.Object(BusName, object).CallWithContext(ctx, FilesystemIface+".Mount", 0, noOptions).Store(&at); err != nil {
		return "", fmt.Errorf("udisks: mounting %s: %w", object, err)
	}
	return at, nil
}

// Unmount unmounts the filesystem on object everywhere it is mounted.
// A filesystem in use is ErrBusy.
func (c *Client) Unmount(ctx context.Context, object dbus.ObjectPath) error {
	err := c.conn.Object(BusName, object).CallWithContext(ctx, FilesystemIface+".Unmount", 0, noOptions).Err
	if dbusErr, ok := errors.AsType[dbus.Error](err); ok && dbusErr.Name == ErrDeviceBusy {
		return fmt.Errorf("udisks: unmounting %s: %w: %w", object, ErrBusy, err)
	}
	if err != nil {
		return fmt.Errorf("udisks: unmounting %s: %w", object, err)
	}
	return nil
}

// Unlock unlocks the encrypted container on object with passphrase and
// reports its cleartext device. The passphrase goes to the bus straight
// from the slice, which is zeroed once the call is answered.
func (c *Client) Unlock(ctx context.Context, object dbus.ObjectPath, passphrase []byte) (dbus.ObjectPath, error) {
	defer clear(passphrase)
	var clearText dbus.ObjectPath
	if err := c.conn.Object(BusName, object).CallWithContext(ctx, EncryptedIface+".Unlock", 0, memory.BorrowString(passphrase), noOptions).Store(&clearText); err != nil {
		return "", fmt.Errorf("udisks: unlocking %s: %w", object, err)
	}
	return clearText, nil
}

// Eject unmounts the volume everywhere, locks the container it was
// unlocked from, and powers its drive off or ejects its media. A
// filesystem in use is ErrBusy and leaves the drive as it is.
func (c *Client) Eject(ctx context.Context, v Volume) error {
	if v.Mounted() {
		if err := c.Unmount(ctx, v.Object); err != nil {
			return err
		}
	}
	if v.container != noObject {
		if err := c.conn.Object(BusName, v.container).CallWithContext(ctx, EncryptedIface+".Lock", 0, noOptions).Err; err != nil {
			return fmt.Errorf("udisks: locking %s: %w", v.container, err)
		}
	}
	if v.drive == noObject {
		return nil
	}
	method := DriveIface + ".Eject"
	if v.powerOff {
		method = DriveIface + ".PowerOff"
	}
	if err := c.conn.Object(BusName, v.drive).CallWithContext(ctx, method, 0, noOptions).Err; err != nil {
		return fmt.Errorf("udisks: ejecting %s: %w", v.drive, err)
	}
	return nil
}
