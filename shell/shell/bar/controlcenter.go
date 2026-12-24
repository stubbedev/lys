package bar

import (
	"context"
	"errors"
	"log"
	"slices"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/service/bluetooth"
	"github.com/stubbedev/lys/desktop/service/network"
	"github.com/stubbedev/lys/desktop/service/rfkill"
	"github.com/stubbedev/lys/desktop/shell/barview"
	"github.com/stubbedev/lys/desktop/shell/widgets"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/shell/service/brightness"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

// controlCenterModule is the icon-only button whose default left-click
// opens the control center dropdown through the shared binding path.
type controlCenterModule struct {
	icon *widget.Icon
	btn  *barButton
	cfg  config.ControlCenterConfig
}

func newControlCenterModule(ctx ModuleContext) (Module, error) {
	cfg := ctx.Config.ControlCenter
	icon := barview.Icon(cfg.Icon())
	return &controlCenterModule{icon: icon, btn: newBarButton(ctx, icon, ""), cfg: cfg}, nil
}

func (m *controlCenterModule) Root() widget.Widget { return m.btn }

func (m *controlCenterModule) button() *barButton { return m.btn }

// heldOpen flips the icon's switches while the dropdown is open.
func (m *controlCenterModule) heldOpen(open bool) {
	barview.ShowIcon(m.icon, m.cfg.IconWhile(open))
}

// controlCenterMain is the control center's own page; every other page
// is a section's dropdown.
const controlCenterMain = "main"

// controlCenterReads are the services each section reads.
var controlCenterReads = map[config.ControlCenterSection]panelRead{
	config.ControlCenterTiles:      readNetwork | readRadios,
	config.ControlCenterSound:      readSink,
	config.ControlCenterMicrophone: readSource,
	config.ControlCenterBrightness: readBrightness,
	config.ControlCenterMedia:      0,
}

// controlCenterView is the control center dropdown
// (dropdowns/control-center): the sections modules.control-center
// lists, following their services while open, and the dropdowns of the
// network, Bluetooth, audio and brightness modules as pages it opens in
// its own place.
type controlCenterView struct {
	widget.Base
	*livePanel
	popoverHook

	root   *widget.Box
	pages  *widget.Stack
	main   *widget.Box
	scroll *widget.Scroll
	// details are the section dropdowns it holds, in the order built;
	// shown is the one on screen, nil on the main page.
	details []*controlCenterDetail
	shown   *controlCenterDetail
	// audio is the audio dropdown the sound and microphone sections
	// share, nil until one is built.
	audio       *audioView
	audioDetail *controlCenterDetail
}

// controlCenterDetail is a section's dropdown on a page of its own,
// under the button back to the main page.
type controlCenterDetail struct {
	name    string
	content widget.Widget
	back    *widget.Button
	// from is the control that opened it, which takes the keyboard
	// back.
	from widget.Widget
}

func controlCenterDropdown(ctx ModuleContext) widget.Widget {
	return newControlCenterDropdown(ctx, rfkill.New(rfkill.DevicePath))
}

// newControlCenterDropdown is the control center with its airplane tile
// on radios.
func newControlCenterDropdown(ctx ModuleContext, radios radioSource) *controlCenterView {
	cfg := ctx.Config.ControlCenter
	sections := cfg.Shown()
	var reads panelRead
	for _, s := range sections {
		reads |= controlCenterReads[s]
	}
	v := &controlCenterView{livePanel: newLivePanel(ctx, "control-center", reads, radios)}
	v.pages = pageStack()
	pageSlide(v.pages, ctx.Config)
	v.main = widget.NewBox(widget.Column, 0, 0)
	v.main.Append(dropdownHeader(v.font, cfg.IconName, shelllocale.T("dropdown-control-center-title")), false)
	content := dropdownContent()
	box := widget.NewBox(widget.Column, widget.Current().Spacing, 0)
	box.AddClass("control-center-content-box")
	for _, s := range sections {
		section := v.section(s)
		section.AddClass("control-center-" + string(s))
		box.Append(section, false)
	}
	v.scroll = growingScroll(dropdownScroll(box, "control-center-scroll"))
	content.Append(v.scroll, true)
	v.main.Append(content, true)
	v.pages.Add(controlCenterMain, v.main)
	v.pages.Show(controlCenterMain)
	v.root = widget.NewBox(widget.Column, 0, 0)
	v.root.AddClass("dropdown", "control-center-dropdown")
	v.root.Append(v.pages, true)
	v.apply(panelReadings{})
	return v
}

func (v *controlCenterView) section(s config.ControlCenterSection) *widget.Box {
	switch s {
	case config.ControlCenterTiles:
		return v.tiles()
	case config.ControlCenterSound:
		return v.volume(audioOutput)
	case config.ControlCenterMicrophone:
		return v.volume(audioInput)
	case config.ControlCenterBrightness:
		return v.brightness()
	case config.ControlCenterMedia:
		return v.media()
	}
	log.Panicf("control center: no section %q", s)
	return nil
}

func (v *controlCenterView) Measure(axis widget.Axis, forSize int) widget.Sizes {
	widget.SetParents(v, v.root)
	return v.root.Measure(axis, forSize)
}

func (v *controlCenterView) Arrange(r render.Rect) {
	v.ArrangeSelf(r)
	widget.SetParents(v, v.root)
	widget.ArrangeOwn(v.root, r)
}

func (v *controlCenterView) Paint(cv *render.Canvas) { widget.PaintChild(cv, v.root) }

func (v *controlCenterView) Children() []widget.Widget { return v.AppendChildren(nil) }

// AppendChildren appends the children onto buf, the buffered tree walks' form.
func (v *controlCenterView) AppendChildren(buf []widget.Widget) []widget.Widget {
	return append(buf, v.root)
}

func (v *controlCenterView) HitTest(pt widget.Point) widget.Widget { return v.root.HitTest(pt) }

// detail is the page holding content, the dropdown named name.
func (v *controlCenterView) detail(name string, content widget.Widget) *controlCenterDetail {
	d := &controlCenterDetail{name: name, content: content}
	d.back = dropdownButton(widget.NewButtonContent(widget.TextFace{Font: v.font, Px: v.px}, symbolic.ChevronLeft, shelllocale.T("dropdown-control-center-title")), v.back, "control-center-back", css.Ghost, css.Small)
	in := dropdownInset()
	bar := widget.NewBox(widget.Row, 0, 0)
	bar.SetPadding(render.Insets{Left: in, Right: in, Top: in})
	bar.Append(d.back, false)
	page := widget.NewBox(widget.Column, 0, 0)
	page.AddClass("control-center-detail")
	page.Append(bar, false)
	page.Append(content, true)
	v.pages.Add(name, page)
	v.details = append(v.details, d)
	return d
}

// open shows d in the main page's place, following what it shows as
// its own popover's opening would; from opened it.
func (v *controlCenterView) open(d *controlCenterDetail, from widget.Widget) {
	d.from = from
	v.shown = d
	v.pages.Show(d.name)
	openContent(d.content)
	if widget.FocusVisible(from) {
		v.focus(d.back)
	}
}

// back returns to the main page, the keyboard to the control that
// opened the page.
func (v *controlCenterView) back() {
	d := v.leave()
	if d != nil && widget.FocusVisible(d.back) {
		v.focus(d.from)
	}
}

// leave shows the main page, the page it leaves told as its popover's
// closing would tell it; nil when the main page shows.
func (v *controlCenterView) leave() *controlCenterDetail {
	d := v.shown
	if d == nil {
		return nil
	}
	v.shown = nil
	v.pages.Show(controlCenterMain)
	hideContent(d.content)
	return d
}

// dropdownHidden implements dropdownHider: a closing popover leaves the
// page it shows, so the next opening shows the main page.
func (v *controlCenterView) dropdownHidden() {
	v.leave()
	v.openFollow.dropdownHidden()
}

// dropdownClosed implements dropdownCloser for the control center and
// every page it holds.
func (v *controlCenterView) dropdownClosed() {
	v.leave()
	for _, d := range v.details {
		closeContent(d.content)
	}
	v.livePanel.dropdownClosed()
}

// attachPopover implements dropdownAttacher for the control center and
// every page it holds.
func (v *controlCenterView) attachPopover(h popoverHandle) {
	v.popoverHook.attachPopover(h)
	for _, d := range v.details {
		attachContent(d.content, h)
	}
}

func (v *controlCenterView) dropdownFocus() widget.Widget {
	if all := focusablesUnder(v.main, nil); len(all) > 0 {
		return all[0]
	}
	return nil
}

// NavigateFocus is the dashboard's arrow keys on the main page; a
// section's page keeps its own.
func (v *controlCenterView) NavigateFocus(target widget.Widget, k widget.KeyAction) widget.Widget {
	if v.shown != nil {
		return nil
	}
	return navigateArrows(v.main, v.scroll, target, k)
}

// tileFace is what a tile shows for one read.
type tileFace struct {
	shown, active bool
	icon          config.IconChoice
	title, state  string
}

// controlTile is one tile: its switch's round toggle beside its title
// and state, which open the section's page; a tile without a page is
// one button pressing the switch.
type controlTile struct {
	sw *panelSwitch
	// root is the tile as laid out: box, opening its context menu.
	root         *widget.ContextMenu
	box          *widget.Box
	icon         *widget.Icon
	title, state *widget.Label
	face         func(r panelReadings) tileFace
}

// switchFace is a tile showing its switch as it is: there while its
// device is, its state On or Off.
func switchFace(sw *panelSwitch) tileFace {
	return tileFace{shown: sw.has, active: sw.on, icon: config.IconChoice{Name: sw.glyph()}, title: shelllocale.T(sw.labelID), state: onOffText(sw.on)}
}

func onOffText(on bool) string {
	if on {
		return shelllocale.T("dropdown-control-center-on")
	}
	return shelllocale.T("dropdown-control-center-off")
}

// networkTileFace is the network tile: Wi-Fi, named by its link, or the
// wired link while it is the one in use or the only one there.
func networkTileFace(cfg config.NetworkConfig, r panelReadings, wifi *panelSwitch) tileFace {
	snap := r.network
	wired := r.networkOK && snap.HasWired && (snap.Primary == network.ConnectionWired || !wifi.has)
	if wired {
		icon, state := wiredDisplay(cfg, snap)
		return tileFace{shown: true, active: snap.Wired == network.StatusConnected, icon: icon, title: shelllocale.T("dropdown-dashboard-network-ethernet"), state: state}
	}
	face := tileFace{shown: wifi.has, active: wifi.on, icon: config.IconChoice{Name: wifi.glyph()}, title: shelllocale.T(wifi.labelID), state: onOffText(false)}
	if wifi.on && r.networkOK {
		face.icon, face.state = wifiDisplay(cfg, snap)
	}
	return face
}

// bluetoothTileFace is the Bluetooth tile, its state the module's
// label: off, disconnected, the device connected, or how many are.
func bluetoothTileFace(src bluetooth.Source, sw *panelSwitch) tileFace {
	face := switchFace(sw)
	face.state = bluetoothLabel(src.State().Snapshot())
	return face
}

// tiles is the grid of Wi-Fi, Bluetooth, airplane mode and Do Not
// Disturb, two to a row, each tile there while its device is.
func (v *controlCenterView) tiles() *widget.Box {
	failed := writeAlert(v.font, "control-tile-failed")
	wifi, bt, airplane, dnd := v.wifiSwitch(), v.bluetoothSwitch(), v.airplaneSwitch(), v.dndSwitch()
	cfg := v.ctx.Config.Network
	tiles := []*controlTile{
		v.tile(wifi, failed, v.detail("network", networkDropdown(v.ctx)), func(r panelReadings) tileFace { return networkTileFace(cfg, r, wifi) }),
	}
	if v.ctx.Bluetooth != nil {
		tiles = append(tiles, v.tile(bt, failed, v.detail("bluetooth", bluetoothDropdown(v.ctx)), func(panelReadings) tileFace {
			return bluetoothTileFace(v.ctx.Bluetooth, bt)
		}))
	}
	tiles = append(tiles,
		v.tile(airplane, failed, nil, func(panelReadings) tileFace { return switchFace(airplane) }),
		v.tile(dnd, failed, nil, func(panelReadings) tileFace {
			face := switchFace(dnd)
			if n := v.ctx.Notifications; n != nil {
				if why := focusText(n.Focus()); why != "" {
					face.state = why
				}
			}
			return face
		}),
	)
	grid := widget.NewBox(widget.Column, widget.Current().Spacing, 0)
	grid.AddClass("control-tiles")
	section := widget.NewBox(widget.Column, widget.Current().Spacing, 0)
	section.Append(grid, false)
	section.Append(failed, false)
	var shown []*controlTile
	v.refreshers = append(v.refreshers, func(r panelReadings) {
		var now []*controlTile
		for _, t := range tiles {
			t.sw.refresh(r)
			face := t.face(r)
			setClass(t.box, "active", face.active)
			barview.ShowIcon(t.icon, face.icon)
			t.title.SetText(face.title)
			t.state.SetText(face.state)
			if face.shown {
				now = append(now, t)
			}
		}
		if !slices.Equal(now, shown) {
			shown = now
			layoutTiles(grid, shown)
		}
		section.SetVisible(len(shown) > 0)
	})
	return section
}

// layoutTiles lays the shown tiles out two to a row, a last odd one at
// half the width.
func layoutTiles(grid *widget.Box, shown []*controlTile) {
	grid.Clear()
	for i := 0; i < len(shown); i += 2 {
		row := widget.NewBox(widget.Row, widget.Current().Spacing, 0)
		row.SetHomogeneous(true)
		row.Append(shown[i].root, true)
		if i+1 < len(shown) {
			row.Append(shown[i+1].root, true)
		} else {
			row.Append(widget.NewSpacer(0, 0), true)
		}
		grid.Append(row, false)
	}
}

// tile builds sw's tile: with a page, the round toggle presses the
// switch and the rest opens d; without one, the whole tile presses it.
func (v *controlCenterView) tile(sw *panelSwitch, failed *widget.Alert, d *controlCenterDetail, look func(panelReadings) tileFace) *controlTile {
	t := &controlTile{sw: sw, face: look}
	t.icon = widget.NewThemeIcon(sw.glyph(), itemIconPx)
	t.title = v.label(shelllocale.T(sw.labelID))
	t.title.AddClass("control-tile-title")
	t.title.SetEllipsize(widget.EllipsizeEnd)
	t.state = v.label("")
	t.state.AddClass("control-tile-state", css.Caption, css.DimLabel)
	t.state.SetEllipsize(widget.EllipsizeEnd)
	text := widget.NewBox(widget.Column, 0, 0)
	text.Append(t.title, false)
	text.Append(t.state, false)
	t.box = widget.NewBox(widget.Row, 0, 0)
	t.box.AddClass("control-tile")
	press := func() { v.press(sw, failed) }
	if d == nil {
		circle := widget.NewBox(widget.Row, 0, 0)
		circle.AddClass("control-tile-icon")
		circle.Append(widgets.Center(t.icon), true)
		face := widget.NewBox(widget.Row, widget.Current().Spacing, 0)
		face.AppendAligned(circle, false, widget.AlignCenter)
		face.AppendAligned(text, true, widget.AlignCenter)
		sw.btn = dropdownButton(face, press, "control-tile-toggle", "control-tile-body")
		t.box.Append(sw.btn, true)
		t.root = widget.NewContextMenuFunc(v.font, t.box, func() []widget.MenuItem { return []widget.MenuItem{sw.menuItem()} })
		return t
	}
	sw.btn = iconButton(t.icon, shelllocale.T(sw.labelID), press, "control-tile-toggle", css.Icon)
	face := widget.NewBox(widget.Row, widget.Current().Spacing/2, 0)
	face.AppendAligned(text, true, widget.AlignCenter)
	face.AppendAligned(widget.NewThemeIcon(symbolic.ChevronRight, itemIconPx), false, widget.AlignCenter)
	var body *widget.Button
	body = dropdownButton(face, func() { v.open(d, body) }, "control-tile-body")
	body.SetAccessibleName(shelllocale.T("dropdown-control-center-details", i18n.Str("section", shelllocale.T(sw.labelID))))
	t.box.AppendAligned(sw.btn, false, widget.AlignCenter)
	t.box.Append(body, true)
	t.root = widget.NewContextMenuFunc(v.font, t.box, func() []widget.MenuItem {
		return append([]widget.MenuItem{sw.menuItem()}, buttonItems(body)...)
	})
	return t
}

// sectionPage is the page a section opens: its detail, shown after
// prepare readies it.
type sectionPage struct {
	detail  *controlCenterDetail
	prepare func()
}

// sliderCard is a slider section's card: its title, naming the device
// it acts on, beside the chevron button named label, over row; the
// title and the button both open the section's page, and the title's
// context menu offers row's buttons and the chevron's page.
func (v *controlCenterView) sliderCard(title, label string, page sectionPage, row *widget.Box, buttons ...*widget.Button) (*widget.Box, *widget.Item) {
	open := func(from widget.Widget) {
		page.prepare()
		v.open(page.detail, from)
	}
	item := widget.NewItem(v.font, title, "")
	item.SetSmall(true)
	item.SetEllipsize(true)
	item.AddClass("control-section-title")
	item.SetOnActivate(func() { open(item) })
	var opener *widget.Button
	opener = ghostIconButton(widget.NewThemeIcon(symbolic.ChevronRight, itemIconPx), label, func() { open(opener) }, "control-section-open")
	item.AddAction(opener)
	card := dashboardCard()
	entries := append(buttons, opener)
	card.Append(widget.NewContextMenuFunc(v.font, item, func() []widget.MenuItem { return buttonItems(entries...) }), false)
	card.Append(row, false)
	return card, item
}

// audioPage is the audio dropdown's page, built once for the sound and
// microphone sections both.
func (v *controlCenterView) audioPage() (*audioView, *controlCenterDetail) {
	if v.audio == nil {
		v.audio = newAudioView(v.ctx)
		v.audioDetail = v.detail("audio", v.audio)
	}
	return v.audio, v.audioDetail
}

// volume is the sound (output) or microphone (input) section: the
// default device's mute and level, its title and its chevron opening
// the audio dropdown's picker for kind. The microphone section shows
// while an input is there to pick, a default one or not.
func (v *controlCenterView) volume(kind audioKind) *widget.Box {
	audio, d := v.audioPage()
	title, none := shelllocale.T("dropdown-control-center-sound"), shelllocale.T("dropdown-dashboard-no-device")
	if kind == audioInput {
		title, none = shelllocale.T("dropdown-control-center-microphone"), ""
	}
	failed, written := v.volumeFailed()
	control := v.volumeControl(kind, written)
	card, item := v.sliderCard(title, kind.pickerTitle(), sectionPage{detail: d, prepare: func() { audio.showPage(kind.page()) }}, control.row, control.mute)
	card.Append(failed, false)
	v.refreshers = append(v.refreshers, func(r panelReadings) {
		dev, ok := r.sink, r.sinkOK
		if kind == audioInput {
			dev, ok = r.source, r.sourceOK
			card.SetVisible(ok || len(r.inputs) > 0)
		}
		control.show(dev, ok)
		if !ok {
			item.SetDescription(none)
			return
		}
		item.SetDescription(dev.Description)
	})
	return card
}

// brightness is the display section, shown while a backlight is there:
// one slider over every backlight, at their mean level, its title and
// its chevron opening the brightness dropdown.
func (v *controlCenterView) brightness() *widget.Box {
	d := v.detail("brightness", brightnessDropdown(v.ctx))
	failed := writeAlert(v.font, "brightness-failed")
	var devices []brightness.Device
	slider := widgets.NewDebouncedSlider(0, widget.TextFace{Font: v.font, Px: v.px}, v.ctx.sliderLoop())
	slider.ValueLabel().AddClass("dashboard-slider-value", css.Numeric)
	slider.Knob.AddClass("dashboard-slider")
	slider.Write = func(pct float64) func() {
		src, targets := v.ctx.Brightness, devices
		return func() {
			err := boundedWrite(v.ctx, func(c context.Context) error { return setBacklights(c, src, targets, pct) })
			v.ctx.Invoke(func() {
				reportWrite(failed, v.name, shelllocale.T("dropdown-control-center-brightness-failed"), err)
				if err != nil {
					v.refreshAll()
				}
			})
		}
	}
	glyph := widget.NewBox(widget.Row, 0, 0)
	glyph.AddClass("control-slider-glyph")
	glyph.Append(widgets.Center(widget.NewThemeIcon(brightnessDeviceIcon, itemIconPx)), true)
	row := widget.NewBox(widget.Row, widget.Current().Spacing, 0)
	row.AddClass("dashboard-slider-row")
	row.AppendAligned(glyph, false, widget.AlignCenter)
	row.Append(slider, true)
	card, item := v.sliderCard(shelllocale.T("dropdown-control-center-display"), shelllocale.T("dropdown-brightness-title"), sectionPage{detail: d, prepare: func() {}}, row)
	card.SetVisible(false)
	card.Append(failed, false)
	v.refreshers = append(v.refreshers, func(r panelReadings) {
		level, ok := brightness.AveragePercentage(r.brightness)
		card.SetVisible(r.brightnessOK && ok)
		if !card.Visible() {
			return
		}
		devices = r.brightness
		slider.Set(level)
		name := ""
		if len(devices) == 1 {
			name = friendlyDeviceName(devices[0].Name, devices[0].Type)
		}
		item.SetDescription(name)
	})
	return card
}

// setBacklights sets every one of devices to percent, trying each and
// failing with every refusal.
func setBacklights(ctx context.Context, src brightness.Source, devices []brightness.Device, percent float64) error {
	var errs []error
	for _, d := range devices {
		if err := src.Set(ctx, d.Name, percent); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}
