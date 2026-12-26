package settings

import (
	"fmt"
	"log"
	"math"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/shell/widgets"
	"github.com/stubbedev/lys/settings/internal/locale"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

// editorFunc builds the control for the field at path.
type editorFunc func(k *kit, s valuePlace, meta config.FieldMeta) control

// composedEditor builds the control of a row of several fields, which it
// reaches through be, the backend the row edits: a write refused at any of
// them, and a value of any that cannot be read, is the row's to say.
type composedEditor func(k *kit, be backend, meta config.FieldMeta) control

// placesAt are the values at paths of be.
func placesAt(be backend, paths []string) []valuePlace {
	places := make([]valuePlace, len(paths))
	for i, path := range paths {
		places[i] = be.place(path)
	}
	return places
}

// autoEditor is the control a field's type calls for: toggle, a closed
// choice, number_*, a percentage read in percent, text, size, color, and
// the optional (inherit) forms.
func autoEditor(k *kit, s valuePlace, path string, meta config.FieldMeta) (control, error) {
	switch {
	case meta.Type == "Size":
		return newSizeEditor(k, slotOf[config.Size](s), 1), nil
	case meta.Type == "PixelLength" && meta.Optional:
		return k.numberField(newOptionalNumber(k, pixelLength(s), wholeSpin(0, maxPixels), pixelsFallback), unitPixels), nil
	case meta.Type == "PixelLength":
		return k.numberField(newNumber(k, pixelLength(s), wholeSpin(0, maxPixels)), unitPixels), nil
	case meta.Type == "HexColor":
		return newHexColorEditor(k, slotOf[string](s)), nil
	case meta.Type == "ColorValue":
		return newColorValueEditor(k, slotOf[string](s)), nil
	case meta.Optional && meta.Kind == config.FieldInt:
		return newOptionalNumber(k, numberSlot(s, meta.Kind), wholeSpin(meta.Min, meta.Max), 0), nil
	case meta.Optional && meta.Kind == config.FieldFloat:
		return newOptionalNumber(k, numberSlot(s, meta.Kind), spinRange{lo: meta.Min, hi: meta.Max, step: optionalFloatStep, digits: 2}, min(max(0, meta.Min), meta.Max)), nil
	case meta.Type == "Percentage":
		return numberEditor(k, s, meta, unitPercent), nil
	}
	if c, ok := semanticEditor(k, s, path, meta); ok {
		return c, nil
	}
	switch meta.Kind {
	case config.FieldBool:
		return newToggle(k, slotOf[bool](s)), nil
	case config.FieldEnum:
		return enumEditor(k, s, meta), nil
	case config.FieldInt, config.FieldFloat:
		return numberEditor(k, s, meta, bareCount), nil
	case config.FieldText:
		return newText(k, slotOf[string](s), meta.Optional), nil
	}
	return nil, fmt.Errorf("settings: a %s needs its own editor", meta.Type)
}

// optionalFloatStep is the step of an optional fraction without a page's own
// editor, the hundredths it shows.
const optionalFloatStep = 0.01

// sliderSpan is the widest range a slider edits: past it one pixel of
// travel skips values, and the spin button, which types any of them, stays.
const sliderSpan = 100

// fitsSlider reports whether a number's bounds are narrow enough for a
// slider with its value beside it.
func fitsSlider(meta config.FieldMeta) bool { return meta.Max-meta.Min <= sliderSpan }

// numberEditor is a required number in u: a slider reading the value in
// u when its bounds fit one, else a field typing it with u as its addon;
// whole for an integer, in hundredths for a float.
func numberEditor(k *kit, s valuePlace, meta config.FieldMeta, u unit) control {
	if meta.Optional || (meta.Kind != config.FieldInt && meta.Kind != config.FieldFloat) {
		log.Panicf("settings: a %s is no required number to edit in %q", meta.Type, u)
	}
	p := hundredths
	if meta.Kind == config.FieldInt {
		p = wholeNumbers
	}
	if fitsSlider(meta) {
		return newSlider(k, numberSlot(s, meta.Kind), sliderSpec{lo: meta.Min, hi: meta.Max, precision: p, format: u.format(p.digits())})
	}
	return k.numberField(newNumber(k, numberSlot(s, meta.Kind), spinRange{lo: meta.Min, hi: meta.Max, step: p.step(), digits: p.digits()}), u)
}

// measuredIn edits a number field in u.
func measuredIn(u unit) rowOpt {
	return withEditor(func(k *kit, s valuePlace, meta config.FieldMeta) control { return numberEditor(k, s, meta, u) })
}

// toggle is ToggleControl: a switch writing the bool.
type toggle struct {
	onSwitch
	k       *kit
	slot    slot[bool]
	syncing bool
}

func newToggle(k *kit, s slot[bool]) *toggle {
	c := &toggle{k: k, slot: s}
	c.root = rootSwitch{widget.NewSwitch(false), owned{c}}
	c.root.OnChanged = func(on bool) {
		if !c.syncing {
			c.slot.commit(c, on)
		}
	}
	c.refresh()
	return c
}

func (c *toggle) refresh() {
	on := c.slot.shown()
	c.syncing = true
	c.root.SetOn(on)
	c.syncing = false
}

// negated is s seen through a not: on while the bool it holds is false.
func negated(s slot[bool]) slot[bool] {
	not := func(on bool) (bool, error) { return !on, nil }
	return mapped(s, not, not)
}

// invertedSwitch is a switch labelled by key that is on while the bool
// is off, for a field named for what it takes away.
func invertedSwitch(key string) rowOpt {
	return func(r *rowSpec) {
		r.key = key
		r.editor = func(k *kit, s valuePlace, _ config.FieldMeta) control { return newToggle(k, negated(slotOf[bool](s))) }
	}
}

// number is NumberControl: lys-ui's spin button over a numeric field.
type number struct {
	onSpin
	k    *kit
	slot slot[float64]
}

// spinRange is what a spin button spans: lo to hi, stepping by step and
// showing digits decimals.
type spinRange struct {
	lo, hi, step float64
	digits       int
}

// wholeSpin is the spinRange of whole numbers from lo to hi.
func wholeSpin(lo, hi float64) spinRange { return spinRange{lo: lo, hi: hi, step: 1} }

// spinButton is a spin button over r.
func (k *kit) spinButton(r spinRange) *widget.SpinButton {
	return widget.NewSpinButton(widget.TextFace{Font: k.face, Px: k.textPx()}, 0, r.lo, r.hi, r.step, r.digits)
}

func newNumber(k *kit, s slot[float64], r spinRange) *number {
	c := &number{k: k, slot: s}
	c.root = rootSpin{k.spinButton(r), owned{c}}
	c.root.OnValueChanged = func(v float64) { c.slot.commit(c, v) }
	c.refresh()
	return c
}

// spin holds a number at its own width on the control edge (controlFit).
func (c *number) spin() {}

func (c *number) spinButton() *widget.SpinButton { return c.root.SpinButton }

func (c *number) refresh() {
	if v, ok := c.slot.held(); ok {
		c.root.SetValue(v)
	}
}

// text is TextControl: an entry committing on Enter and when it loses the
// keys, with the "unsaved" badge up while the typed text is not committed.
// An optional field's empty text is no value (store.unset).
type text struct {
	onEntry
	k        *kit
	slot     slot[string]
	optional bool
	badge    *widget.Badge
	syncing  bool
}

func newText(k *kit, s slot[string], optional bool) *text { return bindText(k, k.entry(), s, optional) }

// hinted is a text row whose empty field shows placeholder's text, what
// the field takes or what leaving it empty does.
func hinted(placeholder func() string) rowOpt {
	return withEditor(func(k *kit, s valuePlace, meta config.FieldMeta) control {
		c := newText(k, slotOf[string](s), meta.Optional)
		c.root.SetPlaceholder(placeholder())
		return c
	})
}

// bindText has e edit s as a text control.
func bindText(k *kit, e *widget.Entry, s slot[string], optional bool) *text {
	t := locale.T()
	c := &text{k: k, slot: s, optional: optional}
	c.root = rootEntry{e, owned{c}}
	c.root.AddClass("setting-text-entry")
	c.badge = k.badge(t.Get("settings-source-unsaved"), "warning")
	c.badge.SetVisible(false)
	c.root.OnChanged = func(string) {
		if !c.syncing {
			c.badge.SetVisible(true)
		}
	}
	c.root.OnActivate = func(s string) {
		if c.commit(s) {
			c.badge.SetVisible(false)
		}
	}
	c.root.SetOnFocusChanged(func(focused bool) {
		if !focused && c.badge.Visible() {
			c.root.OnActivate(c.root.Text())
		}
	})
	c.refresh()
	return c
}

func (c *text) dirtyBadge() *widget.Badge { return c.badge }

// commit writes the typed text; false when the field refused it (the
// badge stays up).
func (c *text) commit(s string) bool {
	if c.optional && s == "" {
		return c.slot.unset() == nil
	}
	return c.slot.set(s) == nil
}

func (c *text) refresh() {
	s := c.slot.shown()
	c.syncing = true
	c.root.SetText(s)
	c.syncing = false
}

// fieldControl builds a row's control: the page's editor, or the one
// the field's type calls for. A path naming no field is a page bug.
func fieldControl(k *kit, be backend, spec rowSpec) control {
	meta, ok := be.field(spec.path)
	if !ok {
		log.Panicf("settings: page row %q names no config field", spec.path)
	}
	if spec.scoped != nil {
		return spec.scoped(k, k.wm, be.place(spec.path), meta)
	}
	if spec.composed != nil {
		return spec.composed(k, be, meta)
	}
	if spec.editor != nil {
		return spec.editor(k, be.place(spec.path), meta)
	}
	c, err := autoEditor(k, be.place(spec.path), spec.path, meta)
	if err != nil {
		log.Panicf("settings: %s: %v", spec.path, err)
	}
	return c
}

// sliderLoop is the loop the window's sliders run their work on.
func (k *kit) sliderLoop() widgets.Loop { return widgets.Loop{Invoke: k.invoke, Clock: k.clock} }

// valueSlider is the window's slider over [lo, hi], read by its value
// label in format.
func (k *kit) valueSlider(lo, hi float64, format func(float64) string) *widgets.DebouncedSlider {
	d := widgets.NewRangedSlider(widgets.Range{Min: lo, Max: hi}, lo, widget.TextFace{Font: k.face, Px: k.textPx()}, k.sliderLoop())
	d.ValueLabel().AddClass(css.Numeric)
	d.SetFormat(format)
	return k.readOf(d)
}

// fieldSlider is the window's slider over [lo, hi], read by field.
func (k *kit) fieldSlider(lo, hi float64, field widget.Widget) *widgets.DebouncedSlider {
	return k.readOf(widgets.NewFieldSlider(widgets.Range{Min: lo, Max: hi}, lo, field, k.sliderLoop()))
}

// slider is SliderControl: a debounced slider writing what it commits
// to its slot at its precision.
type slider struct {
	onSlider
	slot slot[float64]
}

// sliderPrecision rounds what a slider writes to the hundredths its label
// shows, so a drag does not store float noise.
const sliderPrecision = 100

// precision is what a number is edited in: whole numbers, or hundredths.
type precision int

const (
	wholeNumbers precision = iota
	hundredths
)

// precisions is each precision's spin step and digits, and what it rounds
// a number to.
var precisions = [...]struct {
	step   float64
	digits int
	round  func(float64) float64
}{
	wholeNumbers: {step: 1, digits: 0, round: math.Round},
	hundredths:   {step: 0.05, digits: 2, round: roundHundredths},
}

func (p precision) step() float64           { return precisions[p].step }
func (p precision) digits() int             { return precisions[p].digits }
func (p precision) round(v float64) float64 { return precisions[p].round(v) }

// sliderSpec is a slider's range, the precision it writes in and the
// format reading its value.
type sliderSpec struct {
	lo, hi    float64
	precision precision
	format    func(float64) string
}

// newSlider is a slider over the spec's range, read in its format.
func newSlider(k *kit, s slot[float64], spec sliderSpec) *slider {
	return bindSlider(k.valueSlider(spec.lo, spec.hi, spec.format), s, spec.precision)
}

// bindSlider has d show s and write what it commits to it in p.
func bindSlider(d *widgets.DebouncedSlider, s slot[float64], p precision) *slider {
	c := &slider{slot: s}
	c.root = rootSlider{d, owned{c}}
	c.root.OnCommit = func(v float64) { c.slot.commit(c, p.round(v)) }
	c.refresh()
	return c
}

func (c *slider) refresh() {
	if v, ok := c.slot.held(); ok {
		c.root.Set(v)
	}
}

// normalized is a 0-1 slider labeled with two decimals.
var normalized = withEditor(func(k *kit, s valuePlace, meta config.FieldMeta) control {
	return newSlider(k, numberSlot(s, meta.Kind), sliderSpec{lo: 0, hi: 1, precision: hundredths, format: bareCount.format(2)})
})

// signedNormalized is a -1-1 slider labeled with two decimals.
var signedNormalized = withEditor(func(k *kit, s valuePlace, meta config.FieldMeta) control {
	return newSlider(k, numberSlot(s, meta.Kind), sliderSpec{lo: -1, hi: 1, precision: hundredths, format: bareCount.format(2)})
})

// fraction is a 0-1 value shown and set as a whole percent.
var fraction = withEditor(func(k *kit, s valuePlace, _ config.FieldMeta) control {
	percent := mapped(slotOf[float64](s),
		func(v float64) (float64, error) { return math.Round(v * 100), nil },
		func(pct float64) (float64, error) { return pct / 100, nil })
	return newSlider(k, percent, sliderSpec{lo: 0, hi: 100, precision: wholeNumbers, format: unitPercent.format(0)})
})

// wholePixels is a pixel length lys-wm stores as a number with a
// fraction, typed and shown in whole pixels with the unit as its addon.
var wholePixels = withEditor(func(k *kit, s valuePlace, meta config.FieldMeta) control {
	return k.numberField(newNumber(k, numberSlot(s, meta.Kind), wholeSpin(meta.Min, meta.Max)), unitPixels)
})

// softPixels is a slider over the pixel range nearly every setup sits
// in, read by a field that takes a value past it.
func softPixels(lo, hi float64) rowOpt { return softIn(lo, hi, 1, unitPixels) }

// softCount is softPixels over a count.
func softCount(lo, hi float64) rowOpt { return softIn(lo, hi, 1, bareCount) }

// softPerSecond is softPixels over a rate a second.
func softPerSecond(lo, hi float64) rowOpt { return softIn(lo, hi, 1, unitPerSecond) }

// softMilliseconds is softPixels over a duration in milliseconds.
func softMilliseconds(lo, hi float64) rowOpt {
	return softIn(lo, hi, durationStepMS, unitMilliseconds)
}

// softIn is a softRange over [lo, hi] in u, its field stepping by step.
func softIn(lo, hi, step float64, u unit) rowOpt {
	return withEditor(func(k *kit, s valuePlace, meta config.FieldMeta) control {
		return newSoftRange(k, numberSlot(s, meta.Kind), meta, softSpan{lo: lo, hi: hi, step: step, unit: u})
	})
}

// softSpan is a softRange's slider span, lo to hi, the step its field
// types in and the unit of both.
type softSpan struct {
	lo, hi, step float64
	unit         unit
}

// softRange is a whole number on a slider over [lo, hi], read by a
// number field as wide as its page's others (numberField) typing any
// value of the field's
// range in steps of step, its unit the field's trailing addon: the value
// shows once, in the field.
type softRange struct {
	*slider
	number *number
}

func newSoftRange(k *kit, s slot[float64], meta config.FieldMeta, span softSpan) *softRange {
	n := newNumber(k, s, spinRange{lo: meta.Min, hi: meta.Max, step: span.step})
	n.root.SetFitRange(span.lo, span.hi)
	c := &softRange{slider: bindSlider(k.fieldSlider(span.lo, span.hi, k.numberField(n, span.unit).widget()), s, wholeNumbers), number: n}
	c.root.claim(c)
	c.root.OnValue = n.root.SetValue
	n.refresh()
	return c
}

// fit keeps a soft range at its own width, as every slider is
// (controlFit): its field is the reading its card's sliders share
// (widget.ItemValue), so its track ends where theirs do; in the control
// column its track would set the width of every field of the card.
func (c *softRange) fit() widget.ItemControlFit { return widget.ItemControlNatural }

// refresh moves the knob, clamped to the slider's range, then shows the
// value itself in the field.
func (c *softRange) refresh() {
	c.slider.refresh()
	c.number.refresh()
}

func countSlider(lo, hi float64) rowOpt {
	return withEditor(func(k *kit, s valuePlace, meta config.FieldMeta) control {
		return newSlider(k, numberSlot(s, meta.Kind), sliderSpec{lo: lo, hi: hi, precision: wholeNumbers, format: bareCount.format(0)})
	})
}
