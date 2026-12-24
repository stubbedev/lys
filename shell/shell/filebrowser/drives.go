package filebrowser

import (
	"context"
	"errors"
	"log"
	"slices"
	"strings"
	"time"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/shell/widgets"
	"github.com/stubbedev/lys/desktop/styling"
	"github.com/stubbedev/lys/desktop/vfs"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/shell/service/udisks"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

// How long the drives may take: a listing, and a mount, unlock or
// eject, which may wait on a polkit prompt or a filesystem check.
const (
	drivesListTimeout   = 5 * time.Second
	drivesActionTimeout = 2 * time.Minute
)

// locations is what the Locations section lists: the places (/, the
// mounts, the network shares) and the drives' volumes.
type locations struct {
	places  []Place
	volumes []udisks.Volume
	mounted []vfs.Mount
	devices []Device
}

// drives is the drives' client, nil without one (no system bus yet).
func (c *Browser) drives() *udisks.Client {
	if c.d.Drives == nil {
		return nil
	}
	return c.d.Drives()
}

// readLocations reads the places and the volumes; safe off the loop. A
// listing UDisks2 refuses lists the places alone.
func (c *Browser) readLocations() locations {
	l := locations{places: c.d.Locations(), devices: c.readDevices()}
	l.mounted = c.mounts.List()
	drives := c.drives()
	if drives == nil {
		return l
	}
	ctx, cancel := context.WithTimeout(context.Background(), drivesListTimeout)
	defer cancel()
	vols, err := drives.Volumes(ctx)
	if err != nil {
		log.Printf("file browser: drives: %v", err)
	}
	l.volumes = vols
	return l
}

// watchLocations rereads Locations whenever a mount or a drive comes,
// goes or changes, until the returned stop.
func (c *Browser) watchLocations() (stop func()) {
	var stops []func()
	changed := func() {
		l := c.readLocations()
		c.d.Invoke(func() { c.refreshLocations(l) })
	}
	if c.d.WatchLocations != nil {
		stops = append(stops, c.d.WatchLocations(changed))
	}
	stops = append(stops, c.mounts.Watch(func() { c.offLoop.Go(changed) }))
	if c.d.Devices != nil {
		stops = append(stops, c.d.Devices.Watch(changed))
	}
	if drives := c.drives(); drives != nil {
		stop, err := drives.Watch(changed)
		if err != nil {
			log.Printf("file browser: %v", err)
		} else {
			stops = append(stops, stop)
		}
	}
	return func() {
		for _, stop := range stops {
			stop()
		}
	}
}

// refreshLocations rebuilds Locations: a mount or a drive came or went.
func (c *Browser) refreshLocations(l locations) {
	if c.active && c.ui != nil {
		c.fillLocations(l)
	}
}

// fillLocations lists the places, a mounted volume in place of the
// mount it is, and then the volumes not mounted, to mount on a click.
func (c *Browser) fillLocations(l locations) {
	list := c.ui.locations
	list.Clear()
	byMount := map[string]udisks.Volume{}
	for _, v := range l.volumes {
		for _, mp := range v.MountPoints {
			byMount[mp] = v
		}
	}
	shown := map[dbus.ObjectPath]bool{}
	for _, p := range l.places {
		v, ok := byMount[p.Path]
		if !ok {
			list.Append(c.placeRow(p, func() { c.goTo(p.Path) }), false)
			continue
		}
		shown[v.Object] = true
		list.Append(c.volumeRow(v, Place{Label: p.Label, Path: p.Path, Icon: volumeIcon(v)}), false)
	}
	for _, v := range l.volumes {
		if shown[v.Object] {
			continue
		}
		at := ""
		if v.Mounted() {
			at = v.MountPoints[0]
		}
		list.Append(c.volumeRow(v, Place{Label: v.Label, Path: at, Icon: volumeIcon(v)}), false)
	}
	for _, row := range c.deviceRows(l.devices) {
		list.Append(row, false)
	}
	for _, row := range c.networkRows(l.mounted) {
		list.Append(row, false)
	}
}

// volumeIcon is the icon UDisks2 hints for v, else the drive's kind.
func volumeIcon(v udisks.Volume) string {
	switch {
	case v.Icon != "":
		return v.Icon
	case v.Locked:
		return symbolic.Lock
	case v.Removable:
		return symbolic.USB
	}
	return symbolic.HardDrive
}

// volumeRow is a volume's sidebar row: mounted, it opens where and, on
// a removable drive, has an eject button; not mounted, it mounts it,
// asking for the passphrase of a locked one first.
func (c *Browser) volumeRow(v udisks.Volume, p Place) widget.Widget {
	var open func()
	switch {
	case v.Mounted():
		open = func() { c.goTo(p.Path) }
	case v.Locked:
		open = func() { c.askPassphrase(v) }
	default:
		open = func() { c.mountVolume(v.Object, v.Label) }
	}
	if !v.Mounted() || !v.Removable {
		return c.placeRow(p, open)
	}
	return c.placeRow(p, open, placeAction{icon: symbolic.Eject, item: widget.MenuItem{Label: shelllocale.T("file-chooser-eject", i18n.Str("volume", p.Label)), OnClick: func() { c.ejectVolume(v, p.Label) }}})
}

// mountVolume mounts the filesystem on object off the loop and opens
// where it was mounted; a refusal is a warning.
func (c *Browser) mountVolume(object dbus.ObjectPath, label string) {
	drives := c.drives()
	if drives == nil {
		return
	}
	type mounted struct {
		at  string
		err error
	}
	OffLoop(c, func() mounted {
		ctx, cancel := context.WithTimeout(context.Background(), drivesActionTimeout)
		defer cancel()
		at, err := drives.Mount(ctx, object)
		return mounted{at, err}
	}, func(m mounted) {
		if m.err != nil {
			c.failed(shelllocale.T("file-chooser-mount-failed", i18n.Str("volume", label)), m.err)
			return
		}
		c.ClearNotice()
		c.goTo(m.at)
	})
}

// ejectVolume ejects v off the loop, leaving its folder first when it
// is shown; a volume in use says so.
func (c *Browser) ejectVolume(v udisks.Volume, label string) {
	drives := c.drives()
	if drives == nil {
		return
	}
	OffLoop(c, func() error {
		ctx, cancel := context.WithTimeout(context.Background(), drivesActionTimeout)
		defer cancel()
		return drives.Eject(ctx, v)
	}, func(err error) {
		switch {
		case errors.Is(err, udisks.ErrBusy):
			c.Warn(shelllocale.T("file-chooser-eject-busy", i18n.Str("volume", label)))
		case err != nil:
			c.failed(shelllocale.T("file-chooser-eject-failed", i18n.Str("volume", label)), err)
		default:
			c.ClearNotice()
			if slices.ContainsFunc(v.MountPoints, func(mp string) bool { return underRoot(c.s.dir, mp) }) {
				c.goTo(c.d.Home)
			}
		}
	})
}

// underRoot reports dir at or below root.
func underRoot(dir, root string) bool {
	return dir == root || strings.HasPrefix(dir, strings.TrimSuffix(root, "/")+"/")
}

// unlockRow is the sidebar's passphrase prompt for a locked volume:
// the volume asked about, the passphrase entry, and what went wrong.
type unlockRow struct {
	box    *widget.Box
	title  *widget.Label
	entry  *widget.Entry
	err    *widget.Label
	volume udisks.Volume
}

func (c *Browser) newUnlockRow() *unlockRow {
	th := widget.Current()
	u := &unlockRow{box: widget.NewBox(widget.Column, th.Spacing/2, th.Padding/2)}
	u.box.AddClass("file-chooser-unlock")
	u.title = c.Label("", "file-chooser-unlock-title", css.Caption)
	u.title.SetWrap(true)
	u.entry = widget.NewEntry(widget.TextFace{Font: c.d.Font, Px: widgets.TextPx(styling.Body, 1)}, 0)
	u.entry.AddClass("file-chooser-passphrase")
	u.entry.SetEcho(widget.EchoPassword)
	u.entry.SetPlaceholder(shelllocale.T("file-chooser-placeholder-passphrase"))
	u.entry.OnActivate = func(string) { c.unlockVolume() }
	u.entry.OnEscape = func() bool { c.closeUnlock(); return true }
	u.err = c.Label("", "file-chooser-unlock-error", css.Caption, css.Warning)
	u.err.SetWrap(true)
	u.err.SetVisible(false)
	unlock, _ := c.TextButton(shelllocale.T("file-chooser-button-unlock"), "file-chooser-unlock-button", css.SuggestedAction, c.unlockVolume)
	u.box.Append(u.title, false)
	u.box.Append(u.entry, false)
	u.box.Append(u.err, false)
	u.box.Append(unlock, false)
	u.box.SetVisible(false)
	return u
}

// askPassphrase opens the passphrase prompt for a locked volume.
func (c *Browser) askPassphrase(v udisks.Volume) {
	u := c.ui.unlock
	u.volume = v
	u.title.SetText(shelllocale.T("file-chooser-unlock-volume", i18n.Str("volume", v.Label)))
	u.entry.SetText("")
	u.err.SetVisible(false)
	u.box.SetVisible(true)
	c.Focus(u.entry)
}

func (c *Browser) closeUnlock() {
	c.ui.unlock.entry.SetText("")
	c.ui.unlock.box.SetVisible(false)
	c.Focus(c.focusView())
}

// unlockVolume unlocks the volume asked about with the passphrase
// typed, off the loop, then mounts it and opens it. The passphrase
// leaves the entry at once and lives in a slice zeroed after the call;
// a wrong one keeps the prompt open saying so.
func (c *Browser) unlockVolume() {
	u, drives := c.ui.unlock, c.drives()
	if drives == nil || u.entry.Text() == "" {
		return
	}
	passphrase := []byte(u.entry.Text())
	u.entry.SetText("")
	v := u.volume
	type unlocked struct {
		object dbus.ObjectPath
		err    error
	}
	OffLoop(c, func() unlocked {
		ctx, cancel := context.WithTimeout(context.Background(), drivesActionTimeout)
		defer cancel()
		object, err := drives.Unlock(ctx, v.Object, passphrase)
		return unlocked{object, err}
	}, func(r unlocked) {
		if r.err != nil {
			log.Printf("file browser: unlock %s: %v", v.Label, r.err)
			u.err.SetText(shelllocale.T("file-chooser-unlock-failed", i18n.Str("volume", v.Label)))
			u.err.SetVisible(true)
			c.Focus(u.entry)
			return
		}
		c.closeUnlock()
		c.mountVolume(r.object, v.Label)
	})
}
