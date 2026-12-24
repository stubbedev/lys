package search

import (
	"context"
	"errors"
	"strings"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/shell/service/launcher"
)

// Drive is a removable drive's volume as its row shows it.
type Drive struct {
	// Key names the volume to the service.
	Key   string
	Label string
	// Size is its size in the units drives are sold in, "" when unknown.
	Size string
	Icon string
	// MountPoint is where it is mounted, "" while it is not.
	MountPoint string
}

// Drives is the removable drives' volumes and what mounts and ejects
// them. A volume no longer plugged in is ErrDriveGone; one that cannot
// be unmounted because something holds it is a *DriveBusyError.
type Drives interface {
	Drives(ctx context.Context) ([]Drive, error)
	// Mount mounts the volume and reports where.
	Mount(ctx context.Context, key string) (string, error)
	Unmount(ctx context.Context, key string) error
	// Eject unmounts the volume and powers its drive off.
	Eject(ctx context.Context, key string) error
}

// ErrDriveGone is a volume no longer plugged in.
var ErrDriveGone = errors.New("the drive is no longer plugged in")

// DriveBusyError is an unmount refused because programs hold files on
// the volume open: Holders names them, none when they cannot be seen.
type DriveBusyError struct {
	Holders []string
	Err     error
}

func (e *DriveBusyError) Error() string {
	if len(e.Holders) == 0 {
		return "the drive is in use: " + e.Err.Error()
	}
	return "the drive is in use by " + strings.Join(e.Holders, ", ") + ": " + e.Err.Error()
}

func (e *DriveBusyError) Unwrap() error { return e.Err }

// DrivesSource offers the removable drives from two typed letters:
// Enter opens one in Files, mounting it first; Mount, Unmount and
// Eject. It reads the drives once as the panel opens.
type DrivesSource struct {
	drives Drives
	env    Env
}

// NewDrives offers drives, opened through env.
func NewDrives(drives Drives, env Env) *DrivesSource {
	return &DrivesSource{drives: drives, env: env}
}

// Spec implements Provider.
func (*DrivesSource) Spec() Spec { return Spec{Section: SectionDrives, MinQuery: 2} }

// Phones lists MTP devices the drives source shows.
type Phones interface {
	Phones(ctx context.Context) ([]Drive, error)
}

// Load implements Loader: no rows when the drives cannot be read,
// which is logged.
func (s *DrivesSource) Load(ctx context.Context, publish func([]Entry)) {
	var all []Drive
	drives, derr := s.drives.Drives(ctx)
	if derr != nil {
		logRead(ctx, "the drives", derr)
	} else {
		all = append(all, drives...)
	}
	if phones, ok := s.drives.(Phones); ok {
		found, perr := phones.Phones(ctx)
		if perr != nil {
			logRead(ctx, "the phones", perr)
		} else {
			all = append(all, found...)
		}
	}
	entries := make([]Entry, len(all))
	for i, d := range all {
		key := "drive:" + d.Key
		subtitle := d.MountPoint
		if subtitle == "" {
			subtitle = shelllocale.T("launcher-drive-not-mounted")
		}
		if d.Size != "" {
			subtitle = shelllocale.T("launcher-drive-subtitle", i18n.Str("size", d.Size), i18n.Str("where", subtitle))
		}
		icon := d.Icon
		if icon == "" {
			icon = symbolic.USB
		}
		entries[i] = Entry{
			ID: key, Learn: key, Title: d.Label, Subtitle: subtitle, Keywords: "drive disk usb volume mount eject removable phone mtp",
			Icon: launcher.IconName(icon), Data: d,
		}
	}
	publish(entries)
}

// Actions implements Provider: Open in Files, mounting first while the
// drive is not mounted; Mount or Unmount; Eject.
func (s *DrivesSource) Actions(e Entry) []Action {
	d, ok := e.Data.(Drive)
	if !ok {
		return nil
	}
	open := Action{Title: shelllocale.T("launcher-action-open-in-files"), Icon: symbolic.FolderOpen, Run: func(ctx context.Context) Outcome {
		at := d.MountPoint
		if at == "" {
			mounted, err := s.drives.Mount(ctx, d.Key)
			if err != nil {
				return driveFailed(d, shelllocale.T("launcher-action-mount"), err)
			}
			at = mounted
		}
		return s.env.open(shelllocale.T("launcher-action-open-in-files"), at)
	}}
	act := func(titleKey, icon string, do func(ctx context.Context) error) Action {
		title := shelllocale.T(titleKey)
		return Action{Title: title, Icon: icon, Run: func(ctx context.Context) Outcome {
			if err := do(ctx); err != nil {
				return driveFailed(d, title, err)
			}
			return Close{}
		}}
	}
	mount := act("launcher-action-mount", symbolic.HardDrive, func(ctx context.Context) error {
		_, err := s.drives.Mount(ctx, d.Key)
		return err
	})
	if d.MountPoint != "" {
		mount = act("launcher-action-unmount", symbolic.HardDrive, func(ctx context.Context) error { return s.drives.Unmount(ctx, d.Key) })
	}
	eject := act("launcher-action-eject", symbolic.Eject, func(ctx context.Context) error { return s.drives.Eject(ctx, d.Key) })
	return []Action{open, mount, eject}
}

// driveFailed says why what failed on d: the drive gone, or the
// programs that hold it.
func driveFailed(d Drive, what string, err error) Outcome {
	if errors.Is(err, ErrDriveGone) {
		return Failed{Summary: shelllocale.T("launcher-drive-gone", i18n.Str("drive", d.Label)), Err: err}
	}
	if busy, ok := errors.AsType[*DriveBusyError](err); ok {
		if len(busy.Holders) == 0 {
			return Failed{Summary: shelllocale.T("launcher-drive-busy-unseen", i18n.Str("drive", d.Label)), Err: err}
		}
		return Failed{Summary: shelllocale.T("launcher-drive-busy", i18n.Str("drive", d.Label), i18n.Str("holders", strings.Join(busy.Holders, ", "))), Err: err}
	}
	return failed(what, err)
}
