package files

import (
	"context"
	"errors"
	"log"

	"github.com/stubbedev/lys/desktop/vfs"
	"github.com/stubbedev/lys/desktop/vfs/mtpfs"
	"github.com/stubbedev/lys/shell/shell/filebrowser"
)

// usbDevices are the phones and cameras plugged in over USB, through
// mtpfs, as the browser's Locations lists them. Finding them reads
// every USB interface in sysfs, hundreds of files, which the window's
// first frame does not need: until shown closes, as that frame reached
// the screen, the list is empty, and Watch reports a change then.
type usbDevices struct {
	shown <-chan struct{}
}

// List implements filebrowser.Devices.
func (d usbDevices) List(ctx context.Context) ([]filebrowser.Device, error) {
	select {
	case <-d.shown:
	default:
		return nil, nil
	}
	found, err := mtpfs.Devices(ctx)
	devices := make([]filebrowser.Device, len(found))
	for i, d := range found {
		devices[i] = filebrowser.Device{
			Server: d.Server(), Label: d.Label(), Camera: d.Camera(),
			Open: func(ctx context.Context) (vfs.Conn, string, error) {
				conn, err := mtpfs.Open(ctx, d)
				return conn, "", err
			},
		}
	}
	return devices, err
}

// Watch implements filebrowser.Devices.
func (d usbDevices) Watch(changed func()) (stop func()) {
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		select {
		case <-d.shown:
			changed()
		case <-ctx.Done():
			return
		}
		if err := mtpfs.Watch(ctx, changed); err != nil && !errors.Is(err, context.Canceled) {
			log.Printf("files: devices: %v", err)
		}
	}()
	return func() {
		cancel()
		<-done
	}
}
