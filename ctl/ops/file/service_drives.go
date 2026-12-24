package file

import (
	"context"
	"errors"
	"iter"
	"slices"
	"strings"

	"github.com/stubbedev/lys/ctl/dial"
	"github.com/stubbedev/lys/ctl/locale"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/desktop/vfs"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/kernfs"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/shell/service/mtp"
	"github.com/stubbedev/lys/shell/service/udisks"
)

// drives is what the operations need of what is plugged in.
type drives interface {
	Drives(context.Context) ([]Drive, error)
	// Follow is the drives now and after each change, until ctx ends.
	Follow(context.Context) iter.Seq2[[]Drive, error]
	// Mount is the drive once it is mounted; passphrase unlocks a locked
	// one.
	Mount(ctx context.Context, d Drive, passphrase string) (Drive, error)
	Unmount(context.Context, Drive) error
	Eject(context.Context, Drive) error
}

func onUDisks(c *dial.Connections) op.Service[drives] {
	session := sessionBus(c)
	return dial.System(c, dial.Identity{Name: locale.Key("file-service-drives"), Provider: "udisksd"}, func(conn *dbus.Conn) drives {
		return drivesService{conn: conn, volumes: udisks.New(conn, sizeName), session: session.Dial}
	})
}

func sessionBus(c *dial.Connections) op.Service[*dbus.Conn] {
	return dial.Session(c, dial.Identity{}, func(conn *dbus.Conn) *dbus.Conn { return conn })
}

// sizeName names a volume without a label.
func sizeName(v udisks.Volume) string {
	if v.Size == 0 {
		return string(Volume)
	}
	return op.Bytes(v.Size).Text + " " + string(Volume)
}

// drivesService is the volumes of UDisks, and the phones and cameras that
// the shell reaches.
type drivesService struct {
	conn    *dbus.Conn
	volumes *udisks.Client
	session func(context.Context) (*dbus.Conn, error)
}

// phones is the shell's service for them, nil without a session or without
// the shell in it. A shell that serves no phones answers ErrUnavailable.
func (s drivesService) phones(ctx context.Context) *mtp.Client {
	conn, err := s.session(ctx)
	if err != nil {
		return nil
	}
	if _, err := dbusx.NameOwner(ctx, conn, mtp.Address.Name); err != nil {
		return nil
	}
	return mtp.NewClient(conn)
}

func (s drivesService) Drives(ctx context.Context) ([]Drive, error) {
	if _, err := dbusx.NameOwner(ctx, s.conn, udisks.BusName); err != nil {
		return nil, err
	}
	volumes, err := s.volumes.Volumes(ctx)
	if err != nil {
		return nil, err
	}
	all := make([]Drive, len(volumes))
	for i, v := range volumes {
		all[i] = driveOf(v)
	}
	phones := s.phones(ctx)
	if phones == nil {
		return all, nil
	}
	devices, err := phones.Devices(ctx)
	if errors.Is(err, dbusx.ErrUnavailable) {
		return all, nil
	}
	for _, device := range devices {
		all = append(all, phoneOf(device))
	}
	return all, err
}

func driveOf(v udisks.Volume) Drive {
	drive := Drive{Name: v.Label, Device: v.Device, Kind: Volume, State: Unmounted, MountedAt: v.MountPoints, Size: v.Size, Removable: v.Removable}
	switch {
	case v.Locked:
		drive.State = Locked
	case v.Mounted():
		drive.State = Mounted
	}
	return drive
}

func phoneOf(d mtp.Device) Drive {
	drive := Drive{Name: d.Label, Device: phoneServer(d.Name).String() + "/", Kind: Phone, State: Unmounted, Removable: true}
	if d.Camera {
		drive.Kind = Camera
	}
	if d.Mounted {
		drive.State, drive.MountedAt = Mounted, []string{drive.Device}
	}
	return drive
}

func phoneServer(name string) vfs.Server { return vfs.Server{Scheme: vfs.MTP, Host: name} }

func (s drivesService) Follow(ctx context.Context) iter.Seq2[[]Drive, error] {
	return func(yield func([]Drive, error) bool) {
		changes := make(chan struct{}, 1)
		changed := func() {
			select {
			case changes <- struct{}{}:
			default:
			}
		}
		stop, err := s.volumes.Watch(changed)
		if err != nil {
			yield(nil, err)
			return
		}
		defer stop()
		ctx, cancel := context.WithCancel(ctx)
		defer cancel()
		failed := make(chan error, 1)
		if conn, err := s.session(ctx); err == nil {
			go func() { failed <- mtp.NewClient(conn).Watch(ctx, changed) }()
		}
		for {
			all, err := s.Drives(ctx)
			if ctx.Err() != nil || !yield(all, err) || err != nil {
				return
			}
			select {
			case <-ctx.Done():
				return
			case err := <-failed:
				if ctx.Err() == nil {
					yield(nil, err)
				}
				return
			case <-changes:
			}
		}
	}
}

// onDrive runs phone on the name of a phone or a camera, and volume on the
// volume of any other drive.
func (s drivesService) onDrive(ctx context.Context, d Drive, phone func(*mtp.Client, string) error, volume func(udisks.Volume) error) error {
	if name, ok := strings.CutPrefix(d.Device, phoneServer("").String()); ok {
		phones := s.phones(ctx)
		if phones == nil {
			return op.Fail(op.NotRunning, "file-error-no-shell", locale.Str("drive", d.Name))
		}
		return phone(phones, strings.TrimSuffix(name, "/"))
	}
	volumes, err := s.volumes.Volumes(ctx)
	if err != nil {
		return err
	}
	i := slices.IndexFunc(volumes, func(v udisks.Volume) bool { return v.Device == d.Device })
	if i < 0 {
		return locale.Fail("file-error-drive-gone", locale.Str("drive", d.Name))
	}
	return s.busy(volumes[i], volume(volumes[i]))
}

// busy says what keeps a volume from being unmounted.
func (s drivesService) busy(v udisks.Volume, err error) error {
	if !errors.Is(err, udisks.ErrBusy) {
		return err
	}
	var by []string
	for _, at := range v.MountPoints {
		holders, listErr := udisks.Holders(kernfs.Proc, at)
		if listErr != nil {
			return errors.Join(err, listErr)
		}
		by = append(by, holders...)
	}
	if len(by) == 0 {
		return err
	}
	slices.Sort(by)
	return advised(err, "file-error-busy", locale.Str("holders", strings.Join(slices.Compact(by), ", ")))
}

func (s drivesService) Mount(ctx context.Context, d Drive, passphrase string) (Drive, error) {
	d.State = Mounted
	err := s.onDrive(ctx, d,
		func(phones *mtp.Client, name string) error {
			d.MountedAt = []string{d.Device}
			return phones.Mount(ctx, name)
		},
		func(v udisks.Volume) error {
			object := v.Object
			if v.Locked {
				var err error
				if object, err = s.volumes.Unlock(ctx, object, []byte(passphrase)); err != nil {
					return err
				}
			}
			at, err := s.volumes.Mount(ctx, object)
			d.MountedAt = []string{at}
			return err
		})
	return d, err
}

func (s drivesService) Unmount(ctx context.Context, d Drive) error {
	return s.onDrive(ctx, d,
		func(phones *mtp.Client, name string) error { return phones.Unmount(ctx, name) },
		func(v udisks.Volume) error { return s.volumes.Unmount(ctx, v.Object) })
}

func (s drivesService) Eject(ctx context.Context, d Drive) error {
	return s.onDrive(ctx, d,
		func(phones *mtp.Client, name string) error { return phones.Eject(ctx, name) },
		func(v udisks.Volume) error { return s.volumes.Eject(ctx, v) })
}
