package file

import (
	"context"
	"iter"
	"slices"
	"strings"

	"github.com/stubbedev/lys/ctl/locale"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/ctl/ops/internal/changed"
	"github.com/stubbedev/lys/ctl/ops/internal/named"
)

// Drive is a volume of a disk, or a phone or a camera that is plugged in.
type Drive struct {
	Name string `json:"name"`
	// Device is its file in /dev, or its location for a phone or a camera.
	Device string `json:"device"`
	Kind   Kind   `json:"kind"`
	State  State  `json:"state"`
	// MountedAt are the folders that show what is on it.
	MountedAt []string `json:"mounted_at"`
	Size      uint64   `json:"size,omitzero"`
	Removable bool     `json:"removable"`
}

// Kind is what a drive is.
type Kind string

// The kinds.
const (
	Volume Kind = "volume"
	Phone  Kind = "phone"
	Camera Kind = "camera"
)

// State is whether a drive can be used.
type State string

// The states.
const (
	Mounted   State = "mounted"
	Unmounted State = "unmounted"
	// Locked waits for its passphrase.
	Locked State = "locked"
	// Removed is a drive that was there before.
	Removed State = "removed"
)

func (d Drive) isMounted() bool { return d.State == Mounted }

func (d Drive) called(name string) bool {
	return d.Device == name || strings.EqualFold(d.Name, name) || slices.Contains(d.MountedAt, name)
}

func (d Drive) candidate() op.Candidate {
	return op.Candidate{Value: d.Device, Help: locale.Verbatim(d.Name)}
}

func (d Drive) state() op.Value {
	value := op.Text(string(d.State))
	switch d.State {
	case Mounted:
		return value.In(op.Good)
	case Locked:
		return value.In(op.Warn)
	default:
		return value.In(op.Muted)
	}
}

func (d Drive) at() op.Value { return op.Text(strings.Join(d.MountedAt, ", ")) }

func (d Drive) size() op.Value {
	if d.Size == 0 {
		return op.Value{Number: true}
	}
	return op.Bytes(d.Size)
}

func (d Drive) answer() op.Document { return op.Answer(op.Text(d.Name), d.state(), d.at()) }

var driveFields = op.Fields[Drive]{
	{Label: "file-label-drive", Value: func(d Drive) op.Value { return op.Text(d.Name) }},
	{Label: "ctl-label-state", Value: Drive.state},
	{Label: "ctl-label-size", Value: Drive.size},
	{Label: "file-label-mounted-at", Value: Drive.at},
	{Label: "ctl-label-device", Value: func(d Drive) op.Value { return op.Text(d.Device).In(op.Muted) }},
}

func listDrives(on op.Service[drives]) op.Operation {
	return op.New(on, op.Spec[drives, op.None, []Drive]{
		Verb: "list-drives", Effect: op.Read,
		Summary: locale.Key("file-list-drives"),
		Run:     func(ctx context.Context, d drives, _ op.None) ([]Drive, error) { return d.Drives(ctx) },
		View:    driveFields.Table(locale.Key("file-list-drives-empty"), Drive.isMounted),
	})
}

func driveParam(on op.Service[drives], into *string, fits func(Drive) bool) op.Param {
	return op.Arg("drive", into, locale.Key("file-param-drive")).
		Completing(named.Completing(on, func(ctx context.Context, d drives) ([]Drive, error) {
			all, err := d.Drives(ctx)
			return slices.DeleteFunc(all, func(d Drive) bool { return !fits(d) }), err
		}, Drive.candidate))
}

func findDrive(ctx context.Context, d drives, name string) (Drive, error) {
	all, err := d.Drives(ctx)
	if err != nil {
		return Drive{}, err
	}
	return named.One(named.Kind{NoneCalled: "file-error-no-drive", SeveralCalled: "file-error-several-drives"}, all, name, Drive.called)
}

type mountParams struct {
	Drive      string
	Passphrase op.Secret
}

func mount(on op.Service[drives]) op.Operation {
	return op.New(on, op.Spec[drives, mountParams, Drive]{
		Verb: "mount", Effect: op.Write,
		Summary: locale.Key("file-mount"),
		Examples: []op.Example{
			{Args: "STICK", Does: locale.Key("file-mount-example-1")},
			{Args: "/dev/sdb1 --passphrase -", Does: locale.Key("file-mount-example-2")},
		},
		WaitsForUser: true,
		Params: func(p *mountParams) []op.Param {
			return []op.Param{
				driveParam(on, &p.Drive, func(d Drive) bool { return !d.isMounted() }),
				op.Flag("passphrase", &p.Passphrase, locale.Key("file-mount-passphrase")).Short('p'),
			}
		},
		Run: func(ctx context.Context, d drives, p mountParams) (Drive, error) {
			drive, err := findDrive(ctx, d, p.Drive)
			switch {
			case err != nil || drive.isMounted():
				return drive, err
			case drive.State == Locked && p.Passphrase == "":
				return Drive{}, op.Fail(op.Misused, "file-error-encrypted", locale.Str("drive", drive.Name))
			}
			return d.Mount(ctx, drive, string(p.Passphrase))
		},
		View: Drive.answer,
	})
}

func unmount(on op.Service[drives]) op.Operation {
	return op.New(on, op.Spec[drives, string, Drive]{
		Verb: "unmount", Effect: op.Write,
		Summary:      locale.Key("file-unmount"),
		WaitsForUser: true,
		Params:       func(name *string) []op.Param { return []op.Param{driveParam(on, name, Drive.isMounted)} },
		Run: func(ctx context.Context, d drives, name string) (Drive, error) {
			drive, err := findDrive(ctx, d, name)
			if err != nil || !drive.isMounted() {
				return drive, err
			}
			was := drive
			drive.State, drive.MountedAt = Unmounted, nil
			return drive, d.Unmount(ctx, was)
		},
		View: Drive.answer,
	})
}

func eject(on op.Service[drives]) op.Operation {
	return op.New(on, op.Spec[drives, string, Drive]{
		Verb: "eject", Effect: op.Write,
		Summary:      locale.Key("file-eject"),
		WaitsForUser: true,
		Params: func(name *string) []op.Param {
			return []op.Param{driveParam(on, name, func(d Drive) bool { return d.Removable })}
		},
		Run: func(ctx context.Context, d drives, name string) (Drive, error) {
			drive, err := findDrive(ctx, d, name)
			switch {
			case err != nil:
				return Drive{}, err
			case !drive.Removable:
				return Drive{}, op.Fail(op.Misused, "file-error-not-removable", locale.Str("drive", drive.Name))
			}
			was := drive
			drive.State, drive.MountedAt = Removed, nil
			return drive, d.Eject(ctx, was)
		},
		View: Drive.answer,
	})
}

func watch(on op.Service[drives]) op.Operation {
	return op.Watch(on, op.WatchSpec[drives, op.None, Drive]{
		Verb:    "watch",
		Summary: locale.Key("file-watch"),
		Run: func(ctx context.Context, d drives, _ op.None) iter.Seq2[Drive, error] {
			return changedDrives(d.Follow(ctx))
		},
		View: Drive.answer,
	})
}

// changedDrives is each drive of lists that is another than in the list
// before, and as removed each that is no longer there.
func changedDrives(lists iter.Seq2[[]Drive, error]) iter.Seq2[Drive, error] {
	return func(yield func(Drive, error) bool) {
		for change, err := range changed.Of(lists, Drive.isSame, Drive.isUsedAs) {
			drive := change.Item
			if change.Gone {
				drive.State, drive.MountedAt = Removed, nil
			}
			if !yield(drive, err) {
				return
			}
		}
	}
}

func (d Drive) isSame(other Drive) bool { return d.Device == other.Device }

func (d Drive) isUsedAs(other Drive) bool {
	return d.State == other.State && slices.Equal(d.MountedAt, other.MountedAt)
}
