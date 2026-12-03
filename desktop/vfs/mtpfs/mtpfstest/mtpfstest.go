// Package mtpfstest is desktop/mtp's USB devices as a test's fake: a
// bus a test plugs a phone or a camera into and out of, each with its
// files in memory, and a locked one's refusal to open.
package mtpfstest

import (
	"context"
	"fmt"
	"slices"
	"sync"

	"github.com/stubbedev/lys/desktop/mtp/usb"
	"github.com/stubbedev/lys/desktop/vfs"
	"github.com/stubbedev/lys/desktop/vfs/mtpfs"
	"github.com/stubbedev/lys/desktop/vfs/vfstest"
)

// Bus is a fake USB bus: the devices plugged in, and the watches that
// hear it change.
type Bus struct {
	mu       sync.Mutex
	devices  []Device
	watchers []func()
}

// Device is a phone or a camera a test plugs in: its USB identity, the
// files it lists, and whether it keeps them until it is unlocked and
// allowed access.
type Device struct {
	USB    usb.Device
	Files  map[string]string
	Locked bool
	// Fail is what opening it fails with, other than a locked one's
	// vfs.ErrLocked.
	Fail error
}

// New is a bus with nothing plugged in.
func New() *Bus { return &Bus{} }

// Source is the bus as mtpfs's source of devices.
func (b *Bus) Source() mtpfs.Source {
	return mtpfs.Source{Find: b.find, Watch: b.watch, Open: b.open}
}

// Plug plugs d in and tells the watches.
func (b *Bus) Plug(d Device) {
	b.mu.Lock()
	b.devices = append(b.devices, d)
	watchers := slices.Clone(b.watchers)
	b.mu.Unlock()
	for _, changed := range watchers {
		changed()
	}
}

// Unplug plugs out the device named name and tells the watches.
func (b *Bus) Unplug(name string) {
	b.mu.Lock()
	b.devices = slices.DeleteFunc(b.devices, func(d Device) bool { return d.USB.Name == name })
	watchers := slices.Clone(b.watchers)
	b.mu.Unlock()
	for _, changed := range watchers {
		changed()
	}
}

// Lock locks or unlocks the device named name, as its screen shows.
func (b *Bus) Lock(name string, locked bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	for i := range b.devices {
		if b.devices[i].USB.Name == name {
			b.devices[i].Locked = locked
		}
	}
}

func (b *Bus) find(context.Context) ([]mtpfs.Device, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	found := make([]mtpfs.Device, len(b.devices))
	for i, d := range b.devices {
		found[i] = mtpfs.NewDevice(d.USB)
	}
	return found, nil
}

// watch reports the devices plugged in when it starts, as the real one
// does, then each change, until ctx ends.
func (b *Bus) watch(ctx context.Context, changed func()) error {
	b.mu.Lock()
	b.watchers = append(b.watchers, changed)
	b.mu.Unlock()
	changed()
	<-ctx.Done()
	return ctx.Err()
}

func (b *Bus) open(_ context.Context, d mtpfs.Device) (vfs.Conn, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	i := slices.IndexFunc(b.devices, func(dev Device) bool {
		return mtpfs.NewDevice(dev.USB).Server() == d.Server()
	})
	if i < 0 {
		return nil, fmt.Errorf("open %s: device not found", d.Label())
	}
	dev := b.devices[i]
	if dev.Locked {
		return nil, fmt.Errorf("open %s: %w", d.Label(), vfs.ErrLocked)
	}
	if dev.Fail != nil {
		return nil, fmt.Errorf("open %s: %w", d.Label(), dev.Fail)
	}
	mem := vfstest.NewMemFS()
	for path, data := range dev.Files {
		mem.WriteFile(path, []byte(data))
	}
	return mem, nil
}
