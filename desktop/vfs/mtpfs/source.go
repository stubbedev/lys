package mtpfs

import (
	"context"

	"github.com/stubbedev/lys/desktop/mtp/usb"
	"github.com/stubbedev/lys/desktop/vfs"
)

// Source is where the phones and cameras plugged in come from: the USB
// bus, or a test's fake.
type Source struct {
	// Find is the devices plugged in now.
	Find func(ctx context.Context) ([]Device, error)
	// Watch calls changed each time a device is plugged in or out, until
	// ctx ends.
	Watch func(ctx context.Context, changed func()) error
	// Open opens d's filesystem, which the caller closes; a locked phone
	// is vfs.ErrLocked.
	Open func(ctx context.Context, d Device) (vfs.Conn, error)
}

// USB is the phones and cameras plugged in over USB now.
var USB = Source{Find: Devices, Watch: Watch, Open: Open}

// NewDevice is d, a USB device, as the devices plugged in have it.
func NewDevice(d usb.Device) Device { return Device{usb: d} }
