package settings

import (
	"cmp"
	"errors"
	"log"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/service/outputs"
	"github.com/stubbedev/lys/desktop/shell/widgets"
	"github.com/stubbedev/lys/lib/wmipc"
	"github.com/stubbedev/lys/lib/wmipc/wmclient"
	"github.com/stubbedev/lys/settings/internal/displays"
	"github.com/stubbedev/lys/settings/internal/locale"
	"github.com/stubbedev/lys/settings/internal/wmconfig"
	"github.com/stubbedev/lys/settings/internal/wmstate"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

const (
	displaysID     = "wm-outputs"
	outputsPath    = "outputs"
	primaryPath    = "primary_output"
	identifyFor    = 2 * time.Second
	minCustomScale = 0.25
	maxCustomScale = 10
)

var arrangedKeys = []string{"match", "mode", "position", "scale", "disabled"}

func connectOutputs(onHeads func([]outputs.Head)) (displayManager, error) {
	return outputs.Connect(onHeads)
}

type displayManager interface {
	Test(settings []outputs.Setting) error
	Apply(settings []outputs.Setting) error
	Close()
}

func displaysPage() pageSpec {
	return pageSpec{
		id: displaysID, navKey: "settings-nav-wm-outputs", icon: symbolic.Monitor,
		header: "settings-page-wm-outputs", wmLead: true, lead: displaysLead,
		sections: append([]sectionSpec{{title: "wm-section-display", rows: append(wmFields("color_management", "tearing", "gpu", "hidden_frame_rate", "power_saver_frame_rate"), field("general.tearing-mode"))}}, displayLightSections()...),
	}
}

type displaysConnection struct {
	mgr displayManager
	err error
}

type displaysPanel struct {
	onBox
	k          *kit
	mgr        displayManager
	heads      []outputs.Head
	draft      []outputs.Setting
	selected   int
	offTray    *widget.Box
	offRows    *widgets.KeptRows[offShape, offDisplay]
	canvas     *displaysCanvas
	controls   *widget.Box
	output     *widget.Box
	state      *cardState
	enabled    *widget.Switch
	primary    *widget.Switch
	primaryRow *settingRow
	primaryAt  int
	resolution *widget.Dropdown
	sizes      [][2]int
	refresh    *widget.Dropdown
	rates      []outputs.Mode
	scale      *presetPicker[float64]
	rows       *widget.ItemGroup
	extra      []*settingRow
	capsNote   *inlineState
	capsRow    *insetRow
	// shaped is what the selected display's own rows were built of, and
	// extraCtls their controls.
	shaped      extraShape
	extraCtls   []control
	caps        outputCapabilities
	identify    *widget.Button
	addVirtual  *widget.Button
	virtual     []string
	apply       *widget.Button
	status      *inlineState
	confirm     *confirmation
	identified  []func()
	light       displayLight
	lightRow    *settingRow
	lightSlider *widgets.DebouncedSlider
	// lightState says why the selected display shows no level.
	lightState *inlineState
	closed     bool
	syncing    bool
}

type confirmation struct {
	previous []outputs.Setting
	applied  []outputs.Setting
	heads    []outputs.Head
	pending  *outputs.Confirmation
	boxes    []*confirmBox
	overlays []func()
}

type confirmBox struct {
	onBox
	countdown *widget.Label
}

func displaysLead(k *kit) widget.Widget {
	t := locale.T()
	p := &displaysPanel{k: k, primaryAt: -1}
	p.root = rootBox{sectionStack(), owned{p}}
	p.status = k.inlineState()
	p.canvas = newDisplaysCanvas(p)
	p.canvas.SetAccessibleName(t.Get("settings-displays-arrangement"))
	p.state = k.cardState()
	p.state.Loading(t.Get("settings-displays-reading"))
	p.canvas.SetVisible(false)
	p.identify = k.secondaryButton(t.Get("settings-displays-identify"), func() { p.identifyOutputs(p.enabledNames()) })
	p.apply = k.primaryButton(t.Get("settings-displays-apply"), p.applyLayout)
	p.apply.SetEnabled(false)
	gap := widget.Current().Spacing
	tools := widget.NewWrapBox(gap, gap, widget.JustifyStart)
	tools.Append(p.identify)
	p.addVirtual = k.listAddButton("settings-displays-virtual-add", p.addVirtualOutput)
	tools.Append(p.addVirtual)
	actions := newReflow(gap)
	inset := cardInsets()
	inset.Top = 0
	actions.SetPadding(inset)
	actions.add(tools, true, widget.AlignFill)
	actions.add(p.apply, false, widget.AlignFill)
	arrangement := gapBox(widget.Column)
	arrangement.Append(p.state.lone(), false)
	arrangement.Append(p.canvas, false)
	p.offTray = gapBox(widget.Row)
	p.offTray.AddClass("displays-off-tray")
	p.offTray.AppendAligned(k.label(locale.T().Get("settings-displays-off"), css.Caption, css.DimLabel), false, widget.AlignCenter)
	p.offRows = widgets.NewKeptRows(offDisplay.shape, p.offButton)
	arrangement.Append(p.offTray, false)
	arrangement.Append(actions, false)
	arrangement.Append(p.status.widget(), false)
	p.root.Append(newSection(k, "settings-section-displays-arrangement", arrangement), false)
	p.controls = gapBox(widget.Column)
	p.buildControls()
	p.output = newSection(k, "settings-section-displays-output", p.controls)
	p.output.SetVisible(false)
	p.root.Append(p.output, false)
	p.connect()
	return p.widget()
}

func (p *displaysPanel) buildControls() {
	t := locale.T()
	k := p.k
	rows := widget.NewItemGroup()
	p.rows = rows
	p.enabled = widget.NewSwitch(true)
	p.enabled.SetAccessibleName(t.Get("settings-displays-enabled"))
	p.enabled.OnChanged = func(on bool) {
		if !p.syncing {
			p.setEnabled(on)
		}
	}
	rows.Append(k.row(t.Get("settings-displays-enabled"), "").withControl(p.enabled))
	p.primary = widget.NewSwitch(false)
	p.primary.SetAccessibleName(t.Get("settings-displays-primary"))
	p.primary.OnChanged = func(on bool) {
		if !p.syncing && on {
			p.makePrimary()
		}
	}
	p.primaryRow = k.keyRow("settings-displays-primary").withControl(p.primary)
	rows.Append(p.primaryRow)
	p.resolution = widget.NewDropdown(widget.TextFace{Font: k.face, Px: k.textPx()}, nil, 0)
	p.resolution.SetAccessibleName(t.Get("settings-displays-resolution"))
	p.resolution.OnSelect = func(i int) {
		if !p.syncing && i < len(p.sizes) {
			p.setSize(p.sizes[i])
		}
	}
	rows.Append(k.row(t.Get("settings-displays-resolution"), "").withControl(p.resolution))
	p.refresh = widget.NewDropdown(widget.TextFace{Font: k.face, Px: k.textPx()}, nil, 0)
	p.refresh.SetAccessibleName(t.Get("settings-displays-refresh"))
	p.refresh.OnSelect = func(i int) {
		if !p.syncing && i < len(p.rates) {
			p.edit(func(s *outputs.Setting) { s.Mode = p.rates[i] }, false)
		}
	}
	rows.Append(k.row(t.Get("settings-displays-refresh"), "").withControl(p.refresh))
	p.scale = displayScalePicker(k, p.scaleSlot())
	p.scale.root.SetAccessibleName(t.Get("settings-displays-scale"))
	scale := k.keyRow("settings-displays-scale")
	scale.SetControl(p.scale.widget(), widget.ItemControlWide)
	rows.Append(scale)
	p.lightSlider = k.valueSlider(0, 100, unitPercent.format(0))
	p.lightSlider.SetAccessibleName(t.Get("settings-displays-brightness"))
	p.lightSlider.OnCommit = p.setBrightness
	p.lightRow = k.row(t.Get("settings-displays-brightness"), "").withControl(p.lightSlider)
	p.lightState = k.inlineState()
	p.lightRow.AddDetail(p.lightState.widget())
	p.lightRow.SetVisible(false)
	rows.Append(p.lightRow)
	p.controls.Append(rows, false)
	p.capsNote = k.inlineState()
	p.capsRow = newInsetRow(p.capsNote.widget())
	p.capsRow.root.SetVisible(false)
	rows.Append(p.capsRow.widget())
}

func (p *displaysPanel) connect() {
	asyncAlways(p.k, func() displaysConnection {
		mgr, err := p.k.connectDisplays(func(heads []outputs.Head) { p.k.invoke(func() { p.showHeads(heads) }) })
		return displaysConnection{mgr, err}
	}, func(c displaysConnection) {
		if p.closed {
			if c.mgr != nil {
				c.mgr.Close()
			}
			return
		}
		if c.err != nil {
			log.Printf("settings: displays: %v", c.err)
			p.state.Unavailable(symbolic.Monitor, locale.T().Get("settings-displays-unavailable"), c.err)
			return
		}
		p.mgr = c.mgr
		p.followBrightness()
		p.identifyOutputs(p.enabledNames())
	})
}

func (p *displaysPanel) close() {
	p.closed = true
	p.endConfirm()
	for _, done := range p.identified {
		done()
	}
	p.identified = nil
	p.closeBrightness()
	if p.mgr != nil {
		p.mgr.Close()
		p.mgr = nil
	}
}

// fail says why the arrangement's last action failed: the message key's
// sentence, over err.
func (p *displaysPanel) fail(key string, err error) {
	log.Printf("settings: displays: %v", err)
	p.status.Error(locale.T().Get(key), err, nil)
}

func (p *displaysPanel) showHeads(heads []outputs.Head) {
	if p.closed {
		return
	}
	p.heads = heads
	if p.confirm != nil {
		return
	}
	p.draft = outputs.Settings(heads)
	p.selected = min(max(p.selected, 0), max(len(heads)-1, 0))
	p.render()
	p.showExtraRows()
	p.readCapabilities()
}

// offDisplay is a display that is turned off, at an index of the draft.
type offDisplay struct {
	at          int
	name, label string
}

// offShape is what the button of a display that is off is built of.
type offShape struct{ name, label string }

func (d offDisplay) shape() offShape { return offShape{d.name, d.label} }

func (p *displaysPanel) showOffTray() {
	labels := headLabels(p.heads)
	var off []offDisplay
	for i, s := range p.draft {
		if !s.Enabled {
			off = append(off, offDisplay{at: i, name: s.Name, label: cmp.Or(labels[s.Name], s.Name)})
		}
	}
	caption := p.offTray.Children()[0]
	p.offTray.SetChildren(append([]widget.Widget{caption}, p.offRows.Of(off)...)...)
	p.offTray.SetVisible(len(off) > 0)
}

func (p *displaysPanel) offButton(d offDisplay) widgets.KeptRow[offDisplay] {
	b := p.k.textButton(roleSecondary, d.label, func() { p.selectOutput(d.at) })
	b.SetTooltip(locale.T().Get("settings-displays-off-tooltip", i18n.Str("name", d.name)))
	return widgets.KeptRow[offDisplay]{Root: b, Show: func(now offDisplay) {
		d = now
		selected := d.at == p.selected
		for role, on := range map[buttonRole]bool{rolePrimary: selected, roleSecondary: !selected} {
			for _, class := range role.classes() {
				b.SetClass(class, on)
			}
		}
	}}
}

func (p *displaysPanel) enabledNames() []string {
	var out []string
	for _, s := range p.draft {
		if s.Enabled {
			out = append(out, s.Name)
		}
	}
	return out
}

func (p *displaysPanel) dirty() bool {
	return !slices.Equal(p.draft, outputs.Settings(p.heads))
}

func (p *displaysPanel) render() {
	p.syncing = true
	defer func() { p.syncing = false }()
	has := len(p.draft) > 0
	if has {
		p.state.Clear()
	} else {
		p.state.Empty(symbolic.Monitor, locale.T().Get("settings-displays-none"))
	}
	p.canvas.SetVisible(has)
	p.output.SetVisible(has)
	p.apply.SetEnabled(has && p.dirty() && p.confirm == nil && p.mgr != nil)
	w, wmErr := p.k.wmBackend()
	p.primaryAt = -1
	p.virtual = nil
	if wmErr == nil {
		primary, err := slotAt[string](w, primaryPath).get()
		virtual, virtualErr := virtualOutputs(w).get()
		if err := errors.Join(err, virtualErr); err != nil {
			p.fail("settings-wm-unreadable", err)
		}
		p.primaryAt = displays.Primary(primary, p.heads)
		p.virtual = virtualNames(virtual)
	}
	p.addVirtual.SetVisible(wmErr == nil)
	p.canvas.layout()
	p.showOffTray()
	if !has {
		return
	}
	s, h := p.draft[p.selected], p.heads[p.selected]
	if p.enabled.On() != s.Enabled {
		p.enabled.SetOn(s.Enabled)
	}
	isPrimary := p.primaryAt == p.selected
	p.primaryRow.SetVisible(wmErr == nil)
	if p.primary.On() != isPrimary {
		p.primary.SetOn(isPrimary)
	}
	p.primary.SetEnabled(!isPrimary && s.Enabled && h.Enabled)
	p.sizes = p.sizes[:0]
	for _, m := range h.Modes {
		size := [2]int{m.Width, m.Height}
		if !slices.Contains(p.sizes, size) {
			p.sizes = append(p.sizes, size)
		}
	}
	slices.SortFunc(p.sizes, func(a, b [2]int) int { return cmp.Compare(b[0]*b[1], a[0]*a[1]) })
	sizeNames := make([]string, len(p.sizes))
	for i, size := range p.sizes {
		sizeNames[i] = strconv.Itoa(size[0]) + " × " + strconv.Itoa(size[1])
	}
	setChoices(p.resolution, sizeNames, slices.Index(p.sizes, [2]int{s.Mode.Width, s.Mode.Height}))
	p.rates = p.rates[:0]
	for _, m := range h.Modes {
		if m.Width == s.Mode.Width && m.Height == s.Mode.Height {
			p.rates = append(p.rates, m)
		}
	}
	slices.SortFunc(p.rates, func(a, b outputs.Mode) int { return cmp.Compare(b.RefreshMHz, a.RefreshMHz) })
	rateNames := make([]string, len(p.rates))
	for i, m := range p.rates {
		rate := strconv.FormatFloat(float64(m.RefreshMHz)/1000, 'f', 2, 64)
		key := "settings-displays-rate"
		if m.Preferred {
			key = "settings-displays-rate-preferred"
		}
		rateNames[i] = locale.T().Get(key, i18n.Str("rate", rate))
	}
	setChoices(p.refresh, rateNames, slices.Index(p.rates, s.Mode))
	p.scale.refresh()
	p.resolution.SetEnabled(s.Enabled)
	p.refresh.SetEnabled(s.Enabled)
	p.scale.root.SetEnabled(s.Enabled)
	p.showBrightness()
}

func (p *displaysPanel) selectOutput(i int) {
	if i == p.selected || i < 0 || i >= len(p.draft) {
		return
	}
	p.selected = i
	p.render()
	p.showExtraRows()
	if p.draft[i].Enabled {
		p.identifyOutputs([]string{p.draft[i].Name})
	}
}

func (p *displaysPanel) edit(change func(*outputs.Setting), relayout bool) {
	change(&p.draft[p.selected])
	if relayout {
		p.settle(p.selected)
	}
	p.status.Clear()
	p.render()
}

func (p *displaysPanel) setEnabled(on bool) {
	edit := outputs.TurnOff()
	if on {
		edit = outputs.TurnOn()
	}
	p.edit(func(s *outputs.Setting) { *s = edit(p.heads[p.selected], *s) }, true)
}

func (p *displaysPanel) makePrimary() {
	w, err := p.k.wmBackend()
	if err != nil {
		p.fail("settings-wm-unreadable", err)
		return
	}
	if err := slotAt[string](w, primaryPath).set(displays.Match(p.heads[p.selected])); err != nil {
		p.fail("settings-displays-save-failed", err)
	}
	p.render()
}

func (p *displaysPanel) setSize(size [2]int) {
	h := p.heads[p.selected]
	current := p.draft[p.selected].Mode
	best := -1
	for i, m := range h.Modes {
		if m.Width != size[0] || m.Height != size[1] {
			continue
		}
		if best < 0 || m.RefreshMHz == current.RefreshMHz || (h.Modes[best].RefreshMHz != current.RefreshMHz && m.RefreshMHz > h.Modes[best].RefreshMHz) {
			best = i
		}
	}
	if best < 0 {
		return
	}
	p.edit(func(s *outputs.Setting) { s.Mode = h.Modes[best] }, true)
}

// displayScalePicker picks a display's scale from s: the preset
// percentages, or a custom multiple of the normal size from
// minCustomScale to maxCustomScale.
func displayScalePicker(k *kit, s slot[float64]) *presetPicker[float64] {
	return newPresetPicker(k, s, presetSpec[float64]{presets: scalePicks(outputs.ScalePresets), unit: scaleUnit, bounds: config.FieldMeta{Min: minCustomScale, Max: maxCustomScale}})
}

// scaleSlot is the selected display's scale, held to the steps lys-wm
// takes; it has none while no display is selected.
func (p *displaysPanel) scaleSlot() slot[float64] {
	return slot[float64]{
		read: func() (float64, bool, error) {
			if p.selected < 0 || p.selected >= len(p.draft) {
				return 0, false, nil
			}
			return displays.ScaleValue(p.draft[p.selected].Scale), true, nil
		},
		write: func(v float64) error {
			p.setScale(displays.ScaleValue(v))
			return nil
		},
	}
}

func (p *displaysPanel) setScale(v float64) {
	p.edit(func(s *outputs.Setting) { s.Scale = v }, true)
}

func (p *displaysPanel) settle(moved int) {
	rects, index := p.enabledRects()
	at := slices.Index(index, moved)
	if at < 0 {
		return
	}
	p.place(index, displays.Settle(rects, at))
}

func (p *displaysPanel) enabledRects() ([]displays.Rect, []int) {
	var rects []displays.Rect
	var index []int
	for i, s := range p.draft {
		if s.Enabled {
			rects = append(rects, displays.Logical(s))
			index = append(index, i)
		}
	}
	return rects, index
}

func (p *displaysPanel) place(index []int, rects []displays.Rect) {
	for j, i := range index {
		p.draft[i].X, p.draft[i].Y = rects[j].X, rects[j].Y
	}
}

func (p *displaysPanel) moved(index []int, rects []displays.Rect) {
	p.place(index, rects)
	p.status.Clear()
	p.render()
}

func (p *displaysPanel) identifyOutputs(names []string) {
	if p.k.overlays == nil {
		return
	}
	for _, name := range names {
		label := p.k.label(name, "display-identify", css.H1)
		done, err := p.k.overlays(name, label, overlayCorner)
		if err != nil {
			log.Printf("settings: identify %s: %v", name, err)
			continue
		}
		p.identified = append(p.identified, done)
		p.k.clock.AfterFunc(identifyFor, func() { p.k.invoke(done) })
	}
}

func (p *displaysPanel) applyLayout() {
	if p.mgr == nil || p.confirm != nil {
		return
	}
	t := locale.T()
	mgr, settings := p.mgr, slices.Clone(p.draft)
	previous, heads := outputs.Settings(p.heads), slices.Clone(p.heads)
	p.apply.SetEnabled(false)
	p.status.Loading(t.Get("settings-displays-testing"))
	async(p.k, func() error {
		if err := mgr.Test(settings); err != nil {
			return err
		}
		return mgr.Apply(settings)
	}, func(err error) {
		switch {
		case p.closed:
		case errors.Is(err, outputs.ErrRefused):
			p.fail("settings-displays-refused", err)
			p.render()
		case err != nil:
			p.fail("settings-displays-apply-failed", err)
			p.render()
		default:
			p.status.Clear()
			p.startConfirm(previous, settings, heads)
		}
	})
}

func (p *displaysPanel) startConfirm(previous, applied []outputs.Setting, heads []outputs.Head) {
	c := &confirmation{previous: previous, applied: applied, heads: heads}
	p.confirm = c
	inline := p.newConfirmBox()
	c.boxes = append(c.boxes, inline)
	p.root.InsertAt(0, inline.widget(), false)
	if p.k.overlays != nil {
		for _, s := range applied {
			if !s.Enabled {
				continue
			}
			box := p.newConfirmBox()
			done, err := p.k.overlays(s.Name, box.widget(), overlayCentred)
			if err != nil {
				log.Printf("settings: confirm on %s: %v", s.Name, err)
				continue
			}
			c.boxes = append(c.boxes, box)
			c.overlays = append(c.overlays, done)
		}
	}
	c.pending = outputs.Countdown{Clock: p.k.clock, Invoke: p.k.invoke, Show: p.showCountdown, Revert: p.revertLayout}.Start()
	p.render()
}

func (p *displaysPanel) newConfirmBox() *confirmBox {
	t := locale.T()
	k := p.k
	b := &confirmBox{}
	b.root = rootBox{gapBox(widget.Column), owned{b}}
	b.root.AddClass(css.Card, "display-confirm")
	b.root.Append(k.label(t.Get("settings-displays-confirm"), css.Heading), false)
	b.countdown = k.label("", css.DimLabel)
	b.root.Append(b.countdown, false)
	buttons := gapBox(widget.Row)
	buttons.Append(k.secondaryButton(t.Get("settings-displays-revert"), p.revertNow), false)
	buttons.Append(k.primaryButton(t.Get("settings-displays-keep"), p.keepLayout), false)
	b.root.Append(buttons, false)
	return b
}

// showCountdown shows the whole seconds left before the applied layout
// reverts on every confirmation box.
func (p *displaysPanel) showCountdown(seconds int64) {
	text := locale.T().Get("settings-displays-reverting", i18n.Int("seconds", seconds))
	for _, b := range p.confirm.boxes {
		b.countdown.SetText(text)
	}
}

func (p *displaysPanel) revertNow() {
	if p.confirm != nil {
		p.confirm.pending.Revert()
	}
}

func (p *displaysPanel) endConfirm() *confirmation {
	c := p.confirm
	if c == nil {
		return nil
	}
	p.confirm = nil
	c.pending.Abandon()
	for _, done := range c.overlays {
		done()
	}
	p.root.Remove(c.boxes[0].widget())
	return c
}

func (p *displaysPanel) keepLayout() {
	if p.confirm == nil || !p.confirm.pending.Keep() {
		return
	}
	c := p.endConfirm()
	w, err := p.k.wmBackend()
	if err != nil {
		p.fail("settings-wm-unreadable", err)
		return
	}
	rules := slotAt[[]map[string]any](w, outputsPath)
	existing, err := rules.get()
	if err == nil {
		err = rules.set(displays.Rules(existing, c.heads, c.applied))
	}
	if err != nil {
		p.fail("settings-displays-save-failed", err)
	}
	p.showHeads(p.heads)
}

func (p *displaysPanel) revertLayout() {
	c := p.endConfirm()
	if c == nil {
		return
	}
	mgr := p.mgr
	if mgr == nil {
		return
	}
	async(p.k, func() error { return mgr.Apply(c.previous) }, func(err error) {
		if err != nil && !p.closed {
			p.fail("settings-displays-revert-failed", err)
		}
		p.showHeads(p.heads)
	})
}

func (p *displaysPanel) readCapabilities() {
	if _, err := p.k.wmBackend(); err != nil {
		return
	}
	wm := p.k.lysWM
	async(p.k, func() outputCapabilities {
		byName, err := wmstate.Capabilities(wm)
		return outputCapabilities{read: true, byName: byName, err: err}
	}, func(c outputCapabilities) {
		if p.closed {
			return
		}
		p.caps = c
		p.showExtraRows()
	})
}

// extraShape is what the selected display's own rows are built of.
type extraShape struct {
	name, match string
	virtual     bool
	fields      string
}

func (p *displaysPanel) showExtraRows() {
	if len(p.heads) == 0 {
		p.dropExtras()
		return
	}
	w, err := p.k.wmBackend()
	if err != nil {
		p.dropExtras()
		p.fail("settings-wm-unreadable", err)
		return
	}
	h := p.heads[p.selected]
	rule := outputRulePlace(w, h)
	set, err := slotOf[map[string]any](rule).get()
	virtual, virtualErr := virtualOutputs(w).get()
	if err := errors.Join(err, virtualErr); err != nil {
		p.dropExtras()
		p.fail("settings-wm-unreadable", err)
		return
	}
	caps, known := p.caps.of(h.Name)
	hidden := false
	var fields []cardField
	var labels []string
	for _, f := range wmItemFields(w, wmObject([]string{outputsPath, wmconfig.Each}, outputsPath)) {
		if arranged(f) {
			continue
		}
		if known && !outputCanUse(f, caps, set) {
			hidden = true
			continue
		}
		fields, labels = append(fields, f), append(labels, f.label)
	}
	shape := extraShape{name: h.Name, match: displays.Match(h), virtual: virtualAt(virtual, h.Name) >= 0, fields: strings.Join(labels, " ")}
	if shape == p.shaped {
		for _, ctl := range p.extraCtls {
			ctl.refresh()
		}
	} else {
		p.dropExtras()
		p.shaped = shape
		if shape.virtual {
			p.addVirtualRows(w, h.Name)
		}
		for _, f := range fields {
			ctl := f.item(p.k, func(key string) valuePlace { return nestedPlace(rule, []string{key}) })
			p.extraCtls = append(p.extraCtls, ctl)
			p.extra = append(p.extra, p.k.keyRow(f.label).withControl(ctl.widget()))
		}
		p.rows.Remove(p.capsRow.widget())
		for _, row := range p.extra {
			p.rows.Append(row)
		}
		p.rows.Append(p.capsRow.widget())
	}
	p.showCapsNote(p.caps.note(h.Name, hidden))
}

func (p *displaysPanel) dropExtras() {
	for _, row := range p.extra {
		p.rows.Remove(row)
	}
	p.extra, p.extraCtls, p.shaped = nil, nil, extraShape{}
	p.showCapsNote("", nil)
}

// showCapsNote says note, over why, under the selected display's rows, or
// nothing for "".
func (p *displaysPanel) showCapsNote(note string, why error) {
	p.capsNote.Note(note, why)
	p.capsRow.root.SetVisible(note != "")
}

type outputCapabilities struct {
	read   bool
	byName map[string]wmipc.OutputCapabilities
	err    error
}

func (c outputCapabilities) of(name string) (wmipc.OutputCapabilities, bool) {
	caps, ok := c.byName[name]
	return caps, ok && c.err == nil
}

// note is what the display note says, "" for nothing, and the error
// behind it when the capabilities could not be read.
func (c outputCapabilities) note(name string, hidden bool) (string, error) {
	t := locale.T()
	_, known := c.of(name)
	switch {
	case !c.read:
		return "", nil
	case errors.Is(c.err, wmclient.ErrNotRunning):
		return t.Get("settings-displays-caps-not-running"), nil
	case errors.Is(c.err, wmstate.ErrOutdated):
		return t.Get("settings-displays-caps-outdated"), nil
	case c.err != nil:
		return t.Get("settings-displays-caps-unreadable"), c.err
	case !known:
		return t.Get("settings-displays-caps-off"), nil
	case hidden:
		return t.Get("settings-displays-caps-hidden"), nil
	}
	return "", nil
}

type outputCapabilityKey struct {
	key string
	can func(wmipc.OutputCapabilities) bool
}

var outputCapabilityKeys = []outputCapabilityKey{
	{"hdr", outputHDR},
	{"sdr_brightness", outputHDR},
	{"hdr_peak", outputHDR},
	{"vrr", func(c wmipc.OutputCapabilities) bool { return c.VRR }},
	{"bitdepth", func(c wmipc.OutputCapabilities) bool { return c.MaxBitDepth >= wmipc.Depth10 }},
}

func outputHDR(c wmipc.OutputCapabilities) bool { return c.HDR }

func outputCanUse(f cardField, caps wmipc.OutputCapabilities, rule map[string]any) bool {
	i := slices.IndexFunc(outputCapabilityKeys, func(g outputCapabilityKey) bool { return f.label == wmKey(outputsPath+"."+g.key) })
	if i < 0 {
		return true
	}
	_, set := rule[outputCapabilityKeys[i].key]
	return set || outputCapabilityKeys[i].can(caps)
}

// arranged reports whether f is a key the arrangement above edits, which
// the selected display's extra rows leave out.
func arranged(f cardField) bool {
	return slices.ContainsFunc(arrangedKeys, func(key string) bool { return f.label == wmKey(outputsPath+"."+key) })
}

// outputRulePlace is lys-wm's rule for the display of h: setting it adds
// the rule where there is none.
func outputRulePlace(w *wmBackend, h outputs.Head) valuePlace {
	match := displays.Match(h)
	list := w.place(outputsPath)
	rules := slotOf[[]map[string]any](list)
	find := func(all []map[string]any) int {
		return slices.IndexFunc(all, func(rule map[string]any) bool { return rule["match"] == match || rule["match"] == h.Name })
	}
	return partPlace{valuePlace: list, read: func() (any, error) {
		all, err := rules.get()
		if i := find(all); i >= 0 {
			return all[i], err
		}
		return nil, err
	}, write: func(v any) error {
		rule, err := decodeAs[map[string]any](v)
		if err != nil {
			return err
		}
		all, err := rules.get()
		if err != nil {
			return err
		}
		rule = maps.Clone(rule)
		if _, ok := rule["match"]; !ok {
			rule["match"] = match
		}
		if i := find(all); i >= 0 {
			all[i] = rule
		} else {
			all = append(all, rule)
		}
		return rules.set(all)
	}, drop: func() error {
		all, err := rules.get()
		if err != nil {
			return err
		}
		if i := find(all); i >= 0 {
			return rules.set(slices.Delete(all, i, i+1))
		}
		return nil
	}}
}
