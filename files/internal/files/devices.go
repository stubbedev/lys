package files

import (
	"context"

	"github.com/stubbedev/lys/desktop/vfs/mtpfs"
	"github.com/stubbedev/lys/shell/shell/filebrowser"
)

// devices are the phones and cameras the file manager lists, from src
// as the shell lists them too. Finding them reads every USB interface in
// sysfs, hundreds of files, which the window's first frame does not
// need: until shown closes, as that frame reached the screen, the list
// is empty, and Watch reports a change then.
func devices(shown <-chan struct{}, src mtpfs.Source) filebrowser.Devices {
	return deferredDevices{shown: shown, devices: filebrowser.MTPDevices(src)}
}

// deferredDevices list the devices they wrap only once the window
// showed its first frame.
type deferredDevices struct {
	shown   <-chan struct{}
	devices filebrowser.Devices
}

// List implements filebrowser.Devices.
func (d deferredDevices) List(ctx context.Context) ([]filebrowser.Device, error) {
	select {
	case <-d.shown:
	default:
		return nil, nil
	}
	return d.devices.List(ctx)
}

// Watch implements filebrowser.Devices.
func (d deferredDevices) Watch(changed func()) (stop func()) {
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		select {
		case <-d.shown:
		case <-ctx.Done():
			return
		}
		changed()
		select {
		case <-ctx.Done():
			return
		default:
		}
		defer d.devices.Watch(changed)()
		<-ctx.Done()
	}()
	return func() {
		cancel()
		<-done
	}
}
