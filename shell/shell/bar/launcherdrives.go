package bar

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/stubbedev/lys/desktop/fileops"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/urischeme"
	"github.com/stubbedev/lys/shell/service/launcher/search"
	"github.com/stubbedev/lys/shell/service/mtp"
	"github.com/stubbedev/lys/shell/service/udisks"
)

// driveClient is UDisks2 as the drives source reaches it
// (*udisks.Client).
type driveClient interface {
	Volumes(ctx context.Context) ([]udisks.Volume, error)
	Mount(ctx context.Context, object dbus.ObjectPath) (string, error)
	Unmount(ctx context.Context, object dbus.ObjectPath) error
	Eject(ctx context.Context, v udisks.Volume) error
}

// launcherDrives is the removable drives' unlocked volumes as the
// launcher's drives source reads them: a busy one names the processes
// in the table at proc that hold it.
type mtpPhoneSource interface {
	Devices(ctx context.Context) ([]mtp.Device, error)
	Mount(ctx context.Context, name string) error
	Unmount(ctx context.Context, name string) error
	Eject(ctx context.Context, name string) error
}

type launcherDrives struct {
	client driveClient
	proc   string
	mtp    mtpPhoneSource
}

func (l launcherDrives) Drives(ctx context.Context) ([]search.Drive, error) {
	if l.client == nil {
		return nil, nil
	}
	vols, err := l.client.Volumes(ctx)
	if err != nil {
		return nil, err
	}
	loader := shelllocale.Desktop()
	var out []search.Drive
	for _, v := range vols {
		if !v.Removable || v.Locked {
			continue
		}
		d := search.Drive{Key: string(v.Object), Label: v.Label, Icon: v.Icon}
		if v.Size > 0 {
			d.Size = loader.DecimalByteSize(v.Size)
		}
		if v.Mounted() {
			d.MountPoint = v.MountPoints[0]
		}
		out = append(out, d)
	}
	return out, nil
}

// volume is the volume key names, still plugged in.
func (l launcherDrives) volume(ctx context.Context, key string) (udisks.Volume, error) {
	vols, err := l.client.Volumes(ctx)
	if err != nil {
		return udisks.Volume{}, err
	}
	i := slices.IndexFunc(vols, func(v udisks.Volume) bool { return string(v.Object) == key })
	if i < 0 {
		return udisks.Volume{}, search.ErrDriveGone
	}
	return vols[i], nil
}

func (l launcherDrives) Phones(ctx context.Context) ([]search.Drive, error) {
	if l.mtp == nil {
		return nil, nil
	}
	devs, err := l.mtp.Devices(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]search.Drive, 0, len(devs))
	for _, d := range devs {
		dr := search.Drive{Key: "mtp:" + d.Name, Label: d.Label, Icon: symbolic.Smartphone}
		if d.Camera {
			dr.Icon = symbolic.Camera
		}
		if d.Mounted {
			dr.MountPoint = urischeme.MTP + d.Name + "/"
		}
		out = append(out, dr)
	}
	return out, nil
}

func mtpDriveError(err error) error {
	if errors.Is(err, mtp.ErrGone) {
		return fmt.Errorf("%w: %w", search.ErrDriveGone, err)
	}
	return err
}

func (l launcherDrives) Mount(ctx context.Context, key string) (string, error) {
	if name, ok := strings.CutPrefix(key, "mtp:"); ok {
		if l.mtp == nil {
			return "", search.ErrDriveGone
		}
		if err := l.mtp.Mount(ctx, name); err != nil {
			return "", mtpDriveError(err)
		}
		return urischeme.MTP + name + "/", nil
	}
	v, err := l.volume(ctx, key)
	if err != nil {
		return "", err
	}
	if v.Mounted() {
		return v.MountPoints[0], nil
	}
	return l.client.Mount(ctx, v.Object)
}

func (l launcherDrives) Unmount(ctx context.Context, key string) error {
	if name, ok := strings.CutPrefix(key, "mtp:"); ok {
		if l.mtp == nil {
			return search.ErrDriveGone
		}
		return mtpDriveError(l.mtp.Unmount(ctx, name))
	}
	v, err := l.volume(ctx, key)
	if err != nil {
		return err
	}
	return l.busy(v, l.client.Unmount(ctx, v.Object))
}

func (l launcherDrives) Eject(ctx context.Context, key string) error {
	if name, ok := strings.CutPrefix(key, "mtp:"); ok {
		if l.mtp == nil {
			return search.ErrDriveGone
		}
		return mtpDriveError(l.mtp.Eject(ctx, name))
	}
	v, err := l.volume(ctx, key)
	if err != nil {
		return err
	}
	return l.busy(v, l.client.Eject(ctx, v))
}

// busy is err, which a busy v refused with, as the processes that hold
// v; any other err as it is.
func (l launcherDrives) busy(v udisks.Volume, err error) error {
	if !errors.Is(err, udisks.ErrBusy) {
		return err
	}
	var names []string
	for _, at := range v.MountPoints {
		holders, herr := udisks.Holders(l.proc, at)
		if herr != nil {
			return &search.DriveBusyError{Err: errors.Join(err, herr)}
		}
		for _, h := range holders {
			if !slices.Contains(names, h) {
				names = append(names, h)
			}
		}
	}
	slices.Sort(names)
	return &search.DriveBusyError{Holders: names, Err: err}
}

// launcherTrash is the trash directories dirs reads: the home trash and
// those of the mounts.
type launcherTrash struct{ dirs func() []string }

func (l launcherTrash) Count(context.Context) (int, error) {
	items, err := fileops.List(l.dirs())
	return len(items), err
}

func (l launcherTrash) Empty(ctx context.Context) error {
	job := fileops.Start(fileops.EmptyTrash{Dirs: l.dirs()}, unobserved{})
	defer context.AfterFunc(ctx, job.Cancel)()
	_, err := job.Wait()
	return err
}

// unobserved follows a job nobody watches: emptying the trash, which
// raises no conflict.
type unobserved struct{}

func (unobserved) Progress(fileops.Progress) {}

func (unobserved) Resolve(fileops.Conflict) fileops.Resolution {
	return fileops.Resolution{Action: fileops.Skip}
}
