package bar

import (
	"context"
	"log"
	"os"
	"slices"
	"strconv"
	"strings"
	"syscall"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/shell/widgets"
	"github.com/stubbedev/lys/lib/intconv"
	"github.com/stubbedev/lys/lib/render"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/shell/service/privacy"
	"github.com/stubbedev/lys/shell/service/screenshare"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

// cameraSource is the processes holding a camera (*privacy.Cameras).
type cameraSource interface {
	Users() []privacy.CameraUser
	Subscribe() (<-chan struct{}, func())
}

// shareSource is the portal's screen shares (*screenshare.Shares).
type shareSource interface {
	List() []screenshare.Share
	Subscribe() (<-chan struct{}, func())
	Stop(ctx context.Context, session dbus.ObjectPath) error
}

// captureState is what captures the user now: the apps recording a
// microphone, the processes holding a camera, the screen shares.
type captureState struct {
	mics    []privacy.MicUser
	cameras []privacy.CameraUser
	shares  []screenshare.Share
}

// idle reports that nothing captures the user.
func (s captureState) idle() bool { return len(s.mics)+len(s.cameras)+len(s.shares) == 0 }

// selfPID is lys-shell's own process, whose recorder and visualizer
// record without counting as an app listening in.
func selfPID() uint32 { return intconv.Clamp[uint32](os.Getpid()) }

// readCapture reads the state from the sources there are.
func readCapture(ctx ModuleContext) captureState {
	var s captureState
	if ctx.Pulse != nil {
		s.mics = privacy.MicUsers(ctx.Pulse.RecordingStreams(), ctx.Pulse.InputDevices(), selfPID())
	}
	if ctx.Cameras != nil {
		s.cameras = ctx.Cameras.Users()
	}
	if ctx.ScreenShares != nil {
		s.shares = ctx.ScreenShares.List()
	}
	return s
}

// captureFeeds are the change feeds of the camera and screen-share
// sources there are; the recording streams change with the audio
// source, which its reader follows already.
func captureFeeds(ctx ModuleContext) []subscription {
	var subs []subscription
	if ctx.Cameras != nil {
		subs = append(subs, ctx.Cameras.Subscribe)
	}
	if ctx.ScreenShares != nil {
		subs = append(subs, ctx.ScreenShares.Subscribe)
	}
	return subs
}

// captureSection is the audio dropdown's capture card: a row per app
// recording the microphone, with a button that mutes that stream alone;
// per process holding a camera, with a button that ends it once the row
// confirms; and per screen share, with its Stop. Hidden while nothing
// captures.
type captureSection struct {
	*widget.Box
	ctx    ModuleContext
	font   render.Font
	px     float64
	list   *widget.ItemGroup
	mics   *widgets.KeptRows[privacy.MicUser, privacy.MicUser]
	cams   *widgets.KeptRows[cameraRow, cameraRow]
	shares *widgets.KeptRows[shareRow, shareRow]
	// signal ends a camera's process (syscall.Kill; a test seam).
	signal func(pid int, sig syscall.Signal) error

	last       captureState
	prompt     *cameraPrompt
	shareStops *stopButtons[dbus.ObjectPath]
}

type cameraPrompt struct {
	pid    int
	failed bool
}

// cameraStage is how far ending a camera's process is.
type cameraStage int

const (
	cameraListed cameraStage = iota
	cameraAsks
	cameraFailed
)

// cameraRow is a camera's user and how far ending it is.
type cameraRow struct {
	privacy.CameraUser
	stage cameraStage
}

// shareRow is a screen share as its row shows it.
type shareRow struct {
	session      dbus.ObjectPath
	app, targets string
}

func newCaptureSection(ctx ModuleContext, font render.Font, px float64, refresh func()) *captureSection {
	c := &captureSection{ctx: ctx, font: font, px: px, signal: syscall.Kill, shareStops: newStopButtons[dbus.ObjectPath](ctx, "audio", "audio-capture-action", refresh)}
	card, list := itemCard()
	card.AddClass("audio-capture-list")
	c.list = list
	c.mics = widgets.NewKeptRows(micRowKey, c.micRow)
	c.cams = widgets.WholeRows(c.cameraRow)
	c.shares = widgets.NewKeptRows(func(s shareRow) shareRow { return s }, c.shareRow)
	c.Box = dropdownSection(sectionLabel(font, shelllocale.T("dropdown-audio-capture")), card)
	c.AddClass("audio-capture")
	c.SetVisible(false)
	return c
}

// apply lists what captures now; a camera's prompt ends with its row.
func (c *captureSection) apply(s captureState) {
	c.last = s
	if c.prompt != nil && !slices.ContainsFunc(s.cameras, func(cam privacy.CameraUser) bool { return cam.PID == c.prompt.pid }) {
		c.prompt = nil
	}
	c.render()
}

func (c *captureSection) render() {
	s := c.last
	c.SetVisible(!s.idle())
	cams := make([]cameraRow, len(s.cameras))
	for i, cam := range s.cameras {
		cams[i] = cameraRow{CameraUser: cam, stage: c.stage(cam.PID)}
	}
	shares := make([]shareRow, len(s.shares))
	for i, sh := range s.shares {
		shares[i] = shareRow{session: sh.Session, app: shareApp(sh), targets: shareTargets(sh)}
	}
	c.list.SetItems(slices.Concat(c.mics.Of(s.mics), c.cams.Of(cams), c.shares.Of(shares))...)
}

func (c *captureSection) stage(pid int) cameraStage {
	switch {
	case c.prompt == nil || c.prompt.pid != pid:
		return cameraListed
	case c.prompt.failed:
		return cameraFailed
	}
	return cameraAsks
}

// micRowKey is u without whether it is muted, which its row sets in
// place.
func micRowKey(u privacy.MicUser) privacy.MicUser {
	u.Muted = false
	return u
}

func (c *captureSection) micRow(u privacy.MicUser) widgets.KeptRow[privacy.MicUser] {
	label := c.label("")
	mute := dropdownButton(label, func() {
		stream, muted, name := u.Stream, !u.Muted, u.Name
		c.ctx.Go(func() {
			if err := c.ctx.Pulse.SetStreamMute(context.Background(), stream, muted); err != nil {
				log.Printf("audio: mute %s: %v", name, err)
			}
		})
	}, "audio-capture-action", css.Outline, css.Small)
	source := shelllocale.T("dropdown-privacy-mic", i18n.Str("source", u.Source))
	return widgets.KeptRow[privacy.MicUser]{
		Root: c.withButtons(c.row(u.Name, source, c.ctx.Config.Microphone.IconLive), mute),
		Show: func(now privacy.MicUser) {
			u = now
			if u.Muted {
				label.SetText(shelllocale.T("dropdown-privacy-unmute"))
			} else {
				label.SetText(shelllocale.T("dropdown-privacy-mute"))
			}
		},
	}
}

func (c *captureSection) shareRow(s shareRow) widgets.KeptRow[shareRow] {
	stop := c.shareStops.button(shelllocale.T("dropdown-screen-share-stop"), s.session,
		shelllocale.T("dropdown-screen-share-stop-failed", i18n.Str("app", s.app)),
		func(ctx context.Context) error { return c.ctx.ScreenShares.Stop(ctx, s.session) })
	return widgets.KeptRow[shareRow]{
		Root: c.withButtons(c.row(s.app, s.targets, c.ctx.Config.Microphone.CaptureScreenIcon), stop),
		Show: func(shareRow) { c.shareStops.follow(stop, s.session) },
	}
}

// withButtons is row with buttons at its end, which its context menu
// offers.
func (c *captureSection) withButtons(row *widget.Item, buttons ...*widget.Button) widget.Widget {
	for _, b := range buttons {
		row.AddAction(b)
	}
	return widget.NewContextMenuFunc(c.font, row, func() []widget.MenuItem { return buttonItems(buttons...) })
}

// cameraRow is the app using cam: its End button, which asks first.
func (c *captureSection) cameraRow(cam cameraRow) widget.Widget {
	icon := c.ctx.Config.Microphone.CaptureCameraIcon
	app := i18n.Str("app", cam.Name)
	end := func(run func(), class string) *widget.Button {
		return c.button(shelllocale.T("dropdown-privacy-end"), run, class, css.DestructiveAction)
	}
	ask := func() { c.setPrompt(&cameraPrompt{pid: cam.PID}) }
	switch cam.stage {
	case cameraFailed:
		row := c.row(cam.Name, shelllocale.T("dropdown-privacy-end-failed", app), icon)
		row.AddClass("audio-capture-failed", css.Error)
		return c.withButtons(row, end(ask, "audio-capture-action"))
	case cameraAsks:
		row := c.row(cam.Name, shelllocale.T("dropdown-privacy-end-confirm", app), icon)
		row.AddClass("audio-capture-confirming")
		return c.withButtons(row,
			c.button(shelllocale.T("dropdown-privacy-cancel"), func() { c.setPrompt(nil) }, "audio-capture-cancel", css.Outline),
			end(func() { c.end(cam.CameraUser) }, "audio-capture-confirm"))
	case cameraListed:
	}
	return c.withButtons(c.row(cam.Name, cameraUse(cam.CameraUser), icon), end(ask, "audio-capture-action"))
}

func (c *captureSection) setPrompt(p *cameraPrompt) {
	c.prompt = p
	c.render()
}

// end ends cam's process; a failure stands on its row.
func (c *captureSection) end(cam privacy.CameraUser) {
	if err := c.signal(cam.PID, syscall.SIGTERM); err != nil {
		log.Printf("audio: end %s (pid %d): %v", cam.Name, cam.PID, err)
		c.setPrompt(&cameraPrompt{pid: cam.PID, failed: true})
		return
	}
	c.setPrompt(nil)
}

func cameraUse(cam privacy.CameraUser) string {
	return shelllocale.T("dropdown-privacy-camera", i18n.Str("device", cam.Device), i18n.Str("pid", strconv.Itoa(cam.PID)))
}

// row is one app: its name over what it uses.
func (c *captureSection) row(title, subtitle, icon string) *widget.Item {
	row := widget.NewItem(c.font, title, subtitle)
	row.SetSmall(true)
	row.SetEllipsize(true)
	row.AddClass("audio-capture-row")
	row.SetMedia(widget.NewThemeIcon(icon, itemIconPx), widget.MediaTile)
	return row
}

func (c *captureSection) label(text string) *widget.Label {
	return widget.NewLabel(widget.TextFace{Font: c.font, Px: c.px}, text, 0)
}

func (c *captureSection) button(label string, run func(), classes ...string) *widget.Button {
	return dropdownButton(c.label(label), run, append(classes, css.Small)...)
}

// shareApp names the app sharing: its id, or "An app" for one outside a
// sandbox, which the portal knows no id of.
func shareApp(s screenshare.Share) string {
	app := s.App
	if app == "" {
		app = shelllocale.T("dropdown-screen-share-unknown-app")
	}
	if s.Kind == screenshare.KindRemoteDesktop {
		return shelllocale.T("dropdown-screen-share-remote", i18n.Str("app", app))
	}
	return app
}

// shareTargets says what a share streams: each screen by its connector,
// each window by its title.
func shareTargets(s screenshare.Share) string {
	parts := make([]string, 0, len(s.Targets))
	for _, t := range s.Targets {
		switch t.Kind {
		case screenshare.TargetWindow:
			title := t.Title
			if title == "" {
				title = t.Name
			}
			parts = append(parts, shelllocale.T("dropdown-screen-share-window", i18n.Str("title", title)))
		case screenshare.TargetRegion:
			parts = append(parts, shelllocale.T("dropdown-screen-share-region", i18n.Str("name", t.Name)))
		case screenshare.TargetDynamic:
			parts = append(parts, shelllocale.T("dropdown-screen-share-dynamic"))
		default:
			parts = append(parts, shelllocale.T("dropdown-screen-share-output", i18n.Str("name", t.Name)))
		}
	}
	return strings.Join(parts, ", ")
}
