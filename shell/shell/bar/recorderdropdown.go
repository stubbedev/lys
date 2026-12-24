package bar

import (
	"context"
	"log"
	"slices"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/service/pulse"
	"github.com/stubbedev/lys/desktop/service/recorder/devicechoice"
	"github.com/stubbedev/lys/desktop/service/recorder/webcamframe"
	"github.com/stubbedev/lys/lib/intconv"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/xcursor"
	timeclock "github.com/stubbedev/lys/shell/internal/clock"
	"github.com/stubbedev/lys/shell/service/recorder"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

// Recorder config paths the dropdown writes.
const (
	recorderPathMic       = "modules.recorder.microphone"
	recorderPathMicDevice = "modules.recorder.microphone-device"
	recorderPathSystem    = "modules.recorder.system-audio"
	recorderPathWebcam    = "modules.recorder.webcam-enabled"
	recorderPathCamDevice = "modules.recorder.webcam-device"
	recorderPathReplay    = "modules.recorder.replay.enable"
)

// previewGeometry is the 16:9 screen frame across the
// width the preview is given and the webcam frame at its configured
// size.
func previewGeometry(width int32, sizePct uint8) (pw, ph, cw, ch int32) {
	pw = width
	ph = pw * 9 / 16
	cw = max(pw*int32(sizePct)/100, 24)
	ch = max(cw*9/16, 14)
	return pw, ph, cw, ch
}

func pctFromPx(px, margin, travel int32) uint8 {
	if travel <= 0 {
		return 0
	}
	return intconv.Clamp[uint8](min(max(px-margin, 0), travel) * 100 / travel)
}

// webcamPreview is the draggable position preview: the outer frame is
// the screen, the inner one the webcam picture-in-picture, inset by the
// recording's margin. Both are classed boxes the stylesheet
// paints (recorder-position-preview, recorder-position-cam). The frame
// spans the width its row gives it at 16:9, so it never outgrows the
// card. A drag tracks the pointer from where it grabbed the frame, and
// the release reports the position as percentages.
type webcamPreview struct {
	widget.Base
	sizePct uint8
	// x and y are the frame's position as percentages of its travel.
	x, y           uint8
	pw, ph, cw, ch int32
	// camX and camY are the frame's offset inside the preview.
	camX, camY int32
	frame, cam *widget.Box

	pointer  widget.Point
	grabX    int32
	grabY    int32
	dragging bool
	onMove   func(x, y uint8)
}

func newWebcamPreview(sizePct, x, y uint8) *webcamPreview {
	p := &webcamPreview{sizePct: sizePct}
	p.frame = widget.NewBox(widget.Row, 0, 0)
	p.frame.AddClass("recorder-position-preview")
	p.cam = widget.NewBox(widget.Row, 0, 0)
	p.cam.AddClass("recorder-position-cam")
	p.place(x, y)
	return p
}

func (p *webcamPreview) travel() (margin, w, h int32) {
	margin = webcamframe.Margin(p.pw, p.ph)
	return margin, max(p.pw-p.cw-2*margin, 0), max(p.ph-p.ch-2*margin, 0)
}

func (p *webcamPreview) place(x, y uint8) {
	p.x, p.y = min(x, 100), min(y, 100)
	p.reposition()
	p.layOut()
	p.Invalidate()
}

// reposition puts the frame at its percentages inside the current
// geometry.
func (p *webcamPreview) reposition() {
	margin, tw, th := p.travel()
	p.camX = margin + tw*int32(p.x)/100
	p.camY = margin + th*int32(p.y)/100
}

// percent is the frame's position as the config stores it.
func (p *webcamPreview) percent() (uint8, uint8) {
	margin, tw, th := p.travel()
	return pctFromPx(p.camX, margin, tw), pctFromPx(p.camY, margin, th)
}

// Arrange fits the geometry to the arranged width, then lays the frame
// over the whole preview and the cam at its offset; the boxes paint
// from their cascades.
func (p *webcamPreview) Arrange(rect render.Rect) {
	p.Base.Arrange(rect)
	p.pw, p.ph, p.cw, p.ch = previewGeometry(intconv.Clamp[int32](rect.W), p.sizePct)
	if !p.dragging {
		p.reposition()
	}
	p.layOut()
	widget.SetParents(p, p.frame, p.cam)
}

// layOut positions both boxes against the current bounds.
func (p *webcamPreview) layOut() {
	b := p.Bounds()
	if b.Empty() {
		return
	}
	widget.ArrangeOwn(p.frame, render.Rect{X: b.X, Y: b.Y, W: int(p.pw), H: int(p.ph)})
	widget.ArrangeOwn(p.cam, render.Rect{X: b.X + int(p.camX), Y: b.Y + int(p.camY), W: int(p.cw), H: int(p.ch)})
}

// Measure asks for no width of its own, taking the width it is given,
// and the 16:9 height for that width.
func (p *webcamPreview) Measure(axis widget.Axis, forSize int) widget.Sizes {
	if axis == widget.Row || forSize == widget.Unknown {
		return widget.Sizes{}
	}
	_, ph, _, _ := previewGeometry(intconv.Clamp[int32](forSize), p.sizePct)
	return widget.FixedSizes(int(ph))
}

func (p *webcamPreview) Paint(cv *render.Canvas) {
	widget.PaintChild(cv, p.frame)
	widget.PaintChild(cv, p.cam)
}

// Children exposes the boxes to the tree walks.
func (p *webcamPreview) Children() []widget.Widget { return p.AppendChildren(nil) }

// AppendChildren appends the children onto buf, the buffered tree walks' form.
func (p *webcamPreview) AppendChildren(buf []widget.Widget) []widget.Widget {
	return append(buf, p.frame, p.cam)
}

func (p *webcamPreview) HitTest(pt widget.Point) widget.Widget { return p.HitLeaf(p, pt) }

// HoverMove tracks the pointer, so a press knows where it grabbed.
func (p *webcamPreview) HoverMove(pt widget.Point) { p.pointer = pt }

// SetPressed is drag begin and end.
func (p *webcamPreview) SetPressed(on bool) {
	b := p.Bounds()
	switch {
	case on && !p.dragging:
		p.dragging = true
		p.grabX = intconv.Clamp[int32](p.pointer.X-b.X) - p.camX
		p.grabY = intconv.Clamp[int32](p.pointer.Y-b.Y) - p.camY
	case !on && p.dragging:
		p.dragging = false
		p.place(p.percent())
		if p.onMove != nil {
			p.onMove(p.x, p.y)
		}
	}
	p.Invalidate()
}

// DragMove is drag update: the frame follows the pointer, clamped to
// the inset travel.
func (p *webcamPreview) DragMove(pt widget.Point) {
	p.pointer = pt
	if !p.dragging {
		return
	}
	b := p.Bounds()
	margin, tw, th := p.travel()
	p.camX = min(max(intconv.Clamp[int32](pt.X-b.X)-p.grabX, margin), margin+tw)
	p.camY = min(max(intconv.Clamp[int32](pt.Y-b.Y)-p.grabY, margin), margin+th)
	p.layOut()
	p.Invalidate()
}

// CursorName is the grab and grabbing cursors.
func (p *webcamPreview) CursorName() string {
	if p.dragging {
		return xcursor.ShapeGrabbing
	}
	return xcursor.ShapeGrab
}

// recorderView is the recorder dropdown: the live status in the
// header, the record and pause buttons, the audio card, and the webcam
// card (hidden without a camera).
type recorderView struct {
	ctx  ModuleContext
	font render.Font
	px   float64

	*widget.Box
	status     *widget.Box
	statusDot  *widget.Box
	time       *widget.Label
	record     *widget.Button
	recordFace *widget.ButtonContent
	pause      *widget.Button
	pauseIcon  *widget.Icon
	mic, cam   *captureDevicePicker
	mics, cams []devicechoice.DeviceChoice
	webcam     *widget.Box
	preview    *webcamPreview

	*openFollow
	micReads     *refresher[[]pulse.InputDevice]
	camReads     *refresher[cameraList]
	camsFailed   bool
	replayMemory *widget.Label
	replaySave   *widget.Button
	failure      *widget.Alert
	reverting    bool
}

func recorderDropdown(ctx ModuleContext) widget.Widget {
	font, px := dropdownFont(ctx)
	v := &recorderView{ctx: ctx, font: font, px: px}
	v.openFollow = newOpenFollow(ctx, v.follow)
	v.camReads = newRefresher(ctx, v.life, func(context.Context) cameraList {
		cams, err := ctx.CameraChoices()
		return cameraList{cams: cams, err: err}
	}, v.syncCams)
	v.Box = widget.NewBox(widget.Column, 0, 0)
	v.AddClass("dropdown", "recorder-dropdown")
	cfg := ctx.Config.Recorder

	th := widget.Current()
	v.status = widget.NewBox(widget.Row, th.Spacing, 0)
	v.status.AddClass("recorder-status")
	v.statusDot = statusDot("recorder-status-dot")
	v.time = widget.NewLabel(widget.TextFace{Font: font, Px: px}, "", 0)
	v.time.AddClass("recorder-status-time", css.Heading, css.Numeric)
	v.status.AppendAligned(v.statusDot, false, widget.AlignCenter)
	v.status.AppendAligned(v.time, false, widget.AlignCenter)
	v.Append(dropdownHeader(font, symbolic.Video, shelllocale.T("dropdown-recorder-title"), v.status), false)

	// The content: everything below the header; its class lets the
	// stylesheet's `.recorder-dropdown-content` rules reach the rows,
	// cards, and section headers.
	content := dropdownContent("recorder-dropdown-content")
	v.Append(content, true)

	content.Append(v.controls(), false)

	audioCard, audio := itemCard()
	audioCard.AddClass("recorder-card")
	v.mics = microphoneSources(nil, "")
	v.mic = newCaptureDevicePicker(v.picker(v.mics, cfg.MicrophoneDevice, recorderPathMicDevice, func() []devicechoice.DeviceChoice { return v.mics }), cfg.Microphone)
	audio.Append(v.switchRow(shelllocale.T("dropdown-recorder-microphone"), cfg.Microphone, recorderPathMic, v.mic.setOn))
	micRow := v.row(shelllocale.T("dropdown-recorder-microphone-device"))
	micRow.AddAction(v.mic.slot)
	audio.Append(micRow)
	audio.Append(v.switchRow(shelllocale.T("dropdown-recorder-system-audio"), cfg.SystemAudio, recorderPathSystem, nil))
	content.Append(dropdownGroup(v.sectionHeader(symbolic.Mic, shelllocale.T("dropdown-recorder-section-audio")), audioCard), false)

	v.cams = devicechoice.NoCameras()
	webcamCard, webcam := itemCard()
	webcamCard.AddClass("recorder-card")
	v.cam = newCaptureDevicePicker(v.picker(v.cams, cfg.WebcamDevice, recorderPathCamDevice, func() []devicechoice.DeviceChoice { return v.cams }), cfg.WebcamEnabled)
	webcam.Append(v.switchRow(shelllocale.T("dropdown-recorder-webcam"), cfg.WebcamEnabled, recorderPathWebcam, v.cam.setOn))
	camRow := v.row(shelllocale.T("dropdown-recorder-webcam-device"))
	camRow.AddAction(v.cam.slot)
	webcam.Append(camRow)
	position := v.row(shelllocale.T("dropdown-recorder-position"))
	position.AddClass("recorder-position")
	webcam.Append(position)
	v.preview = newWebcamPreview(uint8(cfg.WebcamSize), uint8(cfg.WebcamX), uint8(cfg.WebcamY))
	v.preview.onMove = v.webcamMoved
	webcam.Append(v.positionPicker())
	v.webcam = dropdownGroup(v.sectionHeader(symbolic.Camera, shelllocale.T("dropdown-recorder-section-webcam")), webcamCard)
	v.webcam.SetVisible(len(v.cams) > 1)
	content.Append(v.webcam, false)

	replayCard, replay := itemCard()
	replayCard.AddClass("recorder-card")
	replay.Append(v.switchRow(shelllocale.T("dropdown-recorder-replay"), cfg.Replay.Enable, recorderPathReplay, nil))
	memory := v.row(shelllocale.T("dropdown-recorder-replay-memory"))
	v.replayMemory = widget.NewLabel(widget.TextFace{Font: font, Px: px}, "", 0)
	v.replayMemory.AddClass("recorder-replay-memory", css.Numeric)
	memory.AddAction(v.replayMemory)
	replay.Append(memory)
	content.Append(dropdownGroup(v.sectionHeader(symbolic.History, shelllocale.T("dropdown-recorder-section-replay")), replayCard), false)
	v.replaySave = dropdownButton(widget.NewButtonContent(widget.TextFace{Font: font, Px: px}, symbolic.History, shelllocale.T("dropdown-recorder-replay-save")), v.saveReplay, "recorder-replay-save-button")
	content.Append(v.replaySave, false)
	v.failure = writeAlert(font, "recorder-error")
	content.Append(v.failure, false)
	v.applyState(v.snapshot())
	return v
}

// positionPicker is the preview's row in the webcam card: lys-ui's
// small item element, so the theme's item rule insets it exactly as it
// insets the setting rows.
func (v *recorderView) positionPicker() *widget.Box {
	row := widget.NewBox(widget.Column, 0, 0)
	row.SetElement("item")
	row.AddClass(css.Small, "recorder-position-picker")
	row.Append(v.preview, false)
	return row
}

// controls is the record/stop toggle and the pause button, whose
// context menu offers them and the replay's save.
func (v *recorderView) controls() widget.Widget {
	row := widget.NewBox(widget.Row, widget.Current().Spacing, 0)
	row.AddClass("recorder-controls")
	v.recordFace = widget.NewButtonContent(widget.TextFace{Font: v.font, Px: v.px}, symbolic.CircleDot, "")
	v.record = dropdownButton(v.recordFace, func() {
		if v.ctx.Recorder != nil {
			v.ctx.Recorder.Toggle()
		}
	}, "recorder-record-button")
	row.Append(v.record, true)
	v.pauseIcon = widget.NewThemeIcon(symbolic.Pause, int(v.px))
	v.pause = iconButton(v.pauseIcon, shelllocale.T("dropdown-recorder-pause"), func() {
		if r := v.ctx.Recorder; r != nil {
			togglePause(r)
		}
	}, "recorder-pause-button", css.Secondary, css.Icon)
	row.Append(v.pause, false)
	return widget.NewContextMenuFunc(v.font, row, func() []widget.MenuItem { return buttonItems(v.record, v.pause, v.replaySave) })
}

func togglePause(r *recorder.State) {
	change := r.Pause
	if r.Snapshot().Paused {
		change = r.Resume
	}
	if err := change(); err != nil {
		log.Printf("recorder: pause or resume the recording: %v", err)
	}
}

// saveReplay saves the instant replay off the loop: the service reports
// the file or the failure through the OSD and a notification. The button
// stays disabled until the service reports the save returned.
func (v *recorderView) saveReplay() {
	r := v.ctx.Recorder
	if r == nil {
		return
	}
	v.replaySave.SetEnabled(false)
	v.ctx.Go(func() {
		if _, err := r.SaveReplay(); err != nil {
			log.Printf("recorder: %v", err)
		}
	})
}

// sectionHeader is the recorder's icon-led section label.
func (v *recorderView) sectionHeader(icon, title string) *widget.Box {
	row := iconSectionLabel(v.font, icon, title)
	row.AddClass("recorder-section-header")
	return row
}

// row is a setting row on lys-ui's Item: the title, the control added
// as its action.
func (v *recorderView) row(title string) *widget.Item {
	r := widget.NewItem(v.font, title, "")
	r.SetSmall(true)
	r.AddClass("recorder-row")
	return r
}

// switchRow is a labeled switch writing a boolean config key, which its
// context menu flips too; follow, when not nil, hears every value the
// switch takes, a reverted one too.
func (v *recorderView) switchRow(title string, on bool, path string, follow func(on bool)) widget.Widget {
	r := v.row(title)
	sw := namedSwitch(title, on)
	sw.OnChanged = func(on bool) {
		if follow != nil {
			follow(on)
		}
		if v.reverting {
			return
		}
		v.writeConfig(path, on, func() { sw.SetOn(!on) })
	}
	r.AddAction(sw)
	return widget.NewContextMenuFunc(v.font, r, func() []widget.MenuItem { return []widget.MenuItem{switchItem(sw)} })
}

// captureDevicePicker is a device selector in its row's slot, enabled only
// while the capture it picks for is on; a changed device list swaps the
// selector, which keeps that.
type captureDevicePicker struct {
	slot     *widget.Box
	dropdown *widget.Dropdown
	on       bool
}

func newCaptureDevicePicker(d *widget.Dropdown, on bool) *captureDevicePicker {
	p := &captureDevicePicker{slot: widget.NewBox(widget.Row, 0, 0), on: on}
	p.replace(d)
	return p
}

func (p *captureDevicePicker) replace(d *widget.Dropdown) {
	d.SetEnabled(p.on)
	p.slot.Clear()
	p.slot.Append(d, false)
	p.dropdown = d
}

func (p *captureDevicePicker) setOn(on bool) {
	p.on = on
	p.dropdown.SetEnabled(on)
}

// picker is a device selector writing the chosen id; choices reads the
// list current at selection time.
func (v *recorderView) picker(list []devicechoice.DeviceChoice, saved, path string, choices func() []devicechoice.DeviceChoice) *widget.Dropdown {
	d := widget.NewDropdown(widget.TextFace{Font: v.font, Px: v.px}, devicechoice.ChoiceLabels(list), devicechoice.ChoiceIndex(list, saved))
	shown := d.Selected()
	d.OnSelect = func(i int) {
		if v.reverting {
			return
		}
		if c := choices(); i >= 0 && i < len(c) {
			prev := shown
			shown = i
			v.writeConfig(path, c[i].ID, func() { shown = prev; d.SetSelected(prev) })
		}
	}
	return d
}

func (v *recorderView) webcamMoved(x, y uint8) {
	v.writeConfig(config.RecorderWebcamXPath, int64(x), func() {})
	v.writeConfig(config.RecorderWebcamYPath, int64(y), func() {})
}

// writeConfig saves a capture setting; a failed save shows why under the
// dropdown and revert puts the control back on the saved value.
func (v *recorderView) writeConfig(path string, value any, revert func()) {
	v.ctx.changeConfig(config.Set(path, value), func(err error) {
		reportWrite(v.failure, "recorder", shelllocale.T("recorder-setting-not-saved"), err)
		if err == nil {
			return
		}
		v.reverting = true
		revert()
		v.reverting = false
	})
}

func (v *recorderView) snapshot() recorder.Change {
	if v.ctx.Recorder == nil {
		return recorder.Change{}
	}
	return v.ctx.Recorder.Snapshot()
}

// applyState follows a state change. The record
// button's `primary`/`danger` classes and the status dot's `paused`
// class carry the colors; the stylesheet paints them.
func (v *recorderView) applyState(c recorder.Change) {
	v.status.SetVisible(c.Active)
	v.time.SetText(timeclock.FormatDuration(c.Elapsed))
	if c.Paused {
		v.statusDot.AddClass("paused")
	} else {
		v.statusDot.RemoveClass("paused")
	}
	v.record.RemoveClass(css.DestructiveAction, css.SuggestedAction)
	if c.Active {
		v.record.AddClass(css.DestructiveAction)
		v.recordFace.SetIconName(symbolic.Square)
		v.recordFace.SetLabel(shelllocale.T("dropdown-recorder-stop"))
	} else {
		v.record.AddClass(css.SuggestedAction)
		v.recordFace.SetIconName(symbolic.CircleDot)
		v.recordFace.SetLabel(shelllocale.T("dropdown-recorder-record"))
	}
	v.pause.SetEnabled(c.Active)
	armed := c.Replay == recorder.ReplayArmed
	v.replaySave.SetEnabled(armed && !c.ReplaySaving)
	memory := "-"
	if armed {
		memory = shelllocale.Desktop().ByteSize(c.ReplayBytes)
	}
	v.replayMemory.SetText(memory)
	if c.Paused {
		v.pauseIcon.SetThemeName(symbolic.Play)
		v.pause.SetTooltip(shelllocale.T("dropdown-recorder-resume"))
	} else {
		v.pauseIcon.SetThemeName(symbolic.Pause)
		v.pause.SetTooltip(shelllocale.T("dropdown-recorder-pause"))
	}
}

// syncMics follows the microphones: a changed source list rebuilds the
// picker, keeping the saved selection when it is still there.
func (v *recorderView) syncMics(mics []devicechoice.DeviceChoice) {
	if slices.Equal(mics, v.mics) {
		return
	}
	v.mics = mics
	v.mic.replace(v.picker(mics, v.ctx.Config.Recorder.MicrophoneDevice, recorderPathMicDevice, func() []devicechoice.DeviceChoice { return v.mics }))
}

// cameraList is one listing of the cameras: the choices, or why there
// are none.
type cameraList struct {
	cams []devicechoice.DeviceChoice
	err  error
}

// syncCams follows the cameras: a listing that failed says so in the
// dropdown's alert, keeping the picker as it was; one that succeeds
// takes that alert back and rebuilds a changed picker.
func (v *recorderView) syncCams(l cameraList) {
	if l.err != nil {
		v.camsFailed = true
		reportWrite(v.failure, "recorder", shelllocale.T("recorder-cameras-not-listed"), l.err)
		return
	}
	if v.camsFailed {
		v.camsFailed = false
		showFailure(v.failure, "", nil)
	}
	cams := l.cams
	if slices.Equal(cams, v.cams) {
		return
	}
	v.cams = cams
	v.cam.replace(v.picker(cams, v.ctx.Config.Recorder.WebcamDevice, recorderPathCamDevice, func() []devicechoice.DeviceChoice { return v.cams }))
	v.webcam.SetVisible(len(cams) > 1)
}

func (v *recorderView) follow(life context.Context) {
	v.applyState(v.snapshot())
	v.camReads.first()
	if r := v.ctx.Recorder; r != nil {
		changes, stop := r.Changes()
		v.ctx.Go(func() {
			defer stop()
			for {
				select {
				case <-life.Done():
					return
				case c, ok := <-changes:
					if !ok {
						return
					}
					v.ctx.Invoke(func() { v.applyState(c) })
				}
			}
		})
	}
	if src := v.ctx.Pulse; src != nil {
		if v.micReads == nil {
			v.micReads = newRefresher(v.ctx, v.life, func(context.Context) []pulse.InputDevice { return src.InputDevices() }, func(devs []pulse.InputDevice) {
				v.syncMics(microphoneSources(devs, v.ctx.Config.Recorder.MicrophoneDevice))
			})
		}
		followInto(life, "recorder microphones", infallibleStop(src.Subscribe), v.micReads)
	}
}
