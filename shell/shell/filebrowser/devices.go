package filebrowser

import (
	"context"
	"errors"
	"log"
	"slices"
	"time"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/vfs"
	"github.com/stubbedev/lys/desktop/vfs/mtpfs"
	"github.com/stubbedev/lys/ui/widget"
)

// Device is a phone or a camera plugged in: the server it mounts as,
// its name, whether it is a camera, where its files are, and how it is
// opened and let go.
type Device struct {
	Server vfs.Server
	Label  string
	Camera bool
	// Home is where its files are while it is mounted, "" for its
	// server's root.
	Home string
	// Open mounts the device and opens its filesystem at home; a
	// locked phone is vfs.ErrLocked.
	Open func(ctx context.Context) (conn vfs.Conn, home string, err error)
	// Eject unmounts the device where it is mounted before the
	// browser disconnects it; nil disconnects it alone.
	Eject func(ctx context.Context) error
}

// root is where the device is browsed while it is opened without a
// home of its own.
func (d Device) root() string {
	if d.Home != "" {
		return d.Home
	}
	return d.Server.String() + "/"
}

// Devices are the phones and cameras plugged in, which Locations lists
// (MTPDevices, mtpfs over desktop/mtp).
type Devices interface {
	// List is the devices plugged in now; safe off the loop.
	List(ctx context.Context) ([]Device, error)
	// Watch calls changed (off the loop) each time one is plugged in
	// or out, until stop.
	Watch(changed func()) (stop func())
}

// MTPDevices are the phones and cameras src finds, browsed through
// mtpfs as their own filesystem: desktop/mtp's USB enumeration, the one
// source of devices the shell's and lys-files' Locations list.
func MTPDevices(src mtpfs.Source) Devices { return mtpDevices{src} }

type mtpDevices struct{ src mtpfs.Source }

func (m mtpDevices) List(ctx context.Context) ([]Device, error) {
	found, err := m.src.Find(ctx)
	if err != nil {
		return nil, err
	}
	devices := make([]Device, len(found))
	for i, d := range found {
		devices[i] = Device{
			Server: d.Server(), Label: d.Label(), Camera: d.Camera(),
			Open: func(ctx context.Context) (vfs.Conn, string, error) {
				conn, err := m.src.Open(ctx, d)
				return conn, "", err
			},
		}
	}
	return devices, nil
}

func (m mtpDevices) Watch(changed func()) func() {
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		if err := m.src.Watch(ctx, changed); err != nil && !errors.Is(err, context.Canceled) {
			log.Printf("file browser: devices: %v", err)
		}
	}()
	return func() {
		cancel()
		<-done
	}
}

// DeviceTimeout bounds listing the devices and opening one, which may
// wait on its session.
const DeviceTimeout = 30 * time.Second

// readDevices lists the devices plugged in, disconnecting the mounted
// ones that are gone; safe off the loop.
func (c *Browser) readDevices() []Device {
	if c.d.Devices == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), DeviceTimeout)
	defer cancel()
	devices, err := c.d.Devices.List(ctx)
	if err != nil {
		log.Printf("file browser: devices: %v", err)
	}
	for _, m := range c.mounts.List() {
		if m.Server.Scheme == vfs.MTP && !slices.ContainsFunc(devices, func(d Device) bool { return d.Server == m.Server }) {
			if err := c.mounts.Remove(m.Server); err != nil {
				log.Printf("file browser: %s unplugged: %v", m.Label, err)
			}
		}
	}
	return devices
}

// deviceIcon is a camera's or a phone's icon.
func deviceIcon(d Device) string {
	if d.Camera {
		return symbolic.Camera
	}
	return symbolic.Smartphone
}

// deviceRows are the Locations rows of the devices plugged in: open
// on a click, with an eject button while open.
func (c *Browser) deviceRows(devices []Device) []widget.Widget {
	rows := make([]widget.Widget, 0, len(devices))
	for _, d := range devices {
		home := d.root()
		p, open := Place{Label: d.Label, Path: home, Icon: deviceIcon(d)}, func() { c.openDevice(d) }
		if !c.mounts.Mounted(d.Server) {
			rows = append(rows, c.placeRow(p, open))
			continue
		}
		rows = append(rows, c.placeRow(p, open, placeAction{icon: symbolic.Eject, item: widget.MenuItem{Label: shelllocale.T("file-chooser-eject", i18n.Str("volume", d.Label)), OnClick: func() { c.ejectDevice(d, home) }}}))
	}
	return rows
}

// ejectDevice unmounts the device where it is mounted, then
// disconnects it; a refusal is a warning.
func (c *Browser) ejectDevice(d Device, home string) {
	disconnect := func() { c.disconnect(vfs.Mount{Server: d.Server, Label: d.Label, Home: home}) }
	if d.Eject == nil {
		disconnect()
		return
	}
	OffLoop(c, func() error {
		ctx, cancel := context.WithTimeout(context.Background(), DeviceTimeout)
		defer cancel()
		return d.Eject(ctx)
	}, func(err error) {
		if err != nil {
			c.failed(shelllocale.T("file-chooser-eject-failed", i18n.Str("volume", d.Label)), err)
			return
		}
		if underRoot(c.s.dir, home) {
			c.goTo(c.d.Home)
		}
		disconnect()
	})
}

// openDevice opens the device's files, opening its session first off
// the loop when it has none; a locked phone says to unlock it and
// allow access.
func (c *Browser) openDevice(d Device) {
	home := d.root()
	if c.mounts.Mounted(d.Server) {
		c.goTo(home)
		return
	}
	type opened struct {
		conn vfs.Conn
		home string
		err  error
	}
	offLoopOr(c, func() opened {
		ctx, cancel := context.WithTimeout(context.Background(), DeviceTimeout)
		defer cancel()
		conn, at, err := d.Open(ctx)
		return opened{conn, at, err}
	}, func(o opened) {
		switch {
		case errors.Is(o.err, vfs.ErrLocked):
			log.Printf("file browser: %v", o.err)
			c.Warn(shelllocale.T("file-chooser-device-locked", i18n.Str("device", d.Label)))
			return
		case o.err != nil:
			c.failed(shelllocale.T("file-chooser-device-failed", i18n.Str("device", d.Label)), o.err)
			return
		}
		if o.home != "" {
			home = o.home
		}
		if err := c.mounts.Add(vfs.Mount{Server: d.Server, Label: d.Label, Home: home, Conn: o.conn}); err != nil {
			_ = o.conn.Close()
		}
		c.ClearNotice()
		c.goTo(home)
	}, func(o opened) {
		if o.conn != nil {
			_ = o.conn.Close()
		}
	})
}
