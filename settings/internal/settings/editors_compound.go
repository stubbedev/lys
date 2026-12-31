package settings

import (
	"log"
	"math"
	"strconv"
	"strings"
	"sync"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/shell/widgets"
	"github.com/stubbedev/lys/settings/internal/locale"
	"github.com/stubbedev/lys/ui/widget"
)

// The editors built from several controls (editors/optional,
// editors/size, editors/surface_animation).

// enumLabels are the variants' labels: the Fluent key's text, or the
// raw value where the key is missing (variant_label).
func enumLabels(meta config.FieldMeta) []string {
	t := locale.T()
	labels := make([]string, len(meta.Variants))
	for i, v := range meta.Variants {
		labels[i] = v
		if key := config.EnumLabelKey(meta.Type, v); t.Has(key) {
			labels[i] = t.Get(key)
		}
	}
	return labels
}

// optionalNumber is an optional number as one spin button: empty and
// reading "Inherited" while unset, a value typed or stepped (from the
// fallback) setting it, and emptying it inheriting again.
type optionalNumber struct {
	onSpin
	k    *kit
	slot slot[float64]
}

func newOptionalNumber(k *kit, s slot[float64], r spinRange, fallback float64) *optionalNumber {
	c := &optionalNumber{k: k, slot: s}
	c.root = rootSpin{k.spinButton(r), owned{c}}
	c.root.SetOptional(locale.T().Get("settings-inherited"))
	c.root.SetValue(fallback)
	c.root.OnValueChanged = func(v float64) { c.slot.commit(c, v) }
	c.root.OnCleared = func() { c.slot.clear(c) }
	c.refresh()
	return c
}

// spin holds the number at its own width on the control edge
// (controlFit).
func (c *optionalNumber) spin() {}

func (c *optionalNumber) spinButton() *widget.SpinButton { return c.root.SpinButton }

func (c *optionalNumber) refresh() {
	if n, ok := c.slot.held(); ok {
		c.root.SetValue(n)
		return
	}
	c.root.Clear()
}

// Size modes (editors/size).
const (
	sizeScale = iota
	sizePx
)

// sizeMode is what a size is shown in: a scale of the base rem, or
// whole pixels.
type sizeMode interface {
	// precision is what the spin edits the size in.
	precision() precision
	// unit is what the spin's addon reads.
	unit() unit
	// descriptionAttr is the attribute of a row's message that
	// describes a size shown in the mode.
	descriptionAttr() string
	// stored is what a size shown at v writes.
	stored(v float64) config.Size
	// ofPixels is px pixels shown in the mode.
	ofPixels(px, basePx float64) float64
	// switched is v, shown in the other mode, shown in this one.
	switched(v, basePx float64) float64
}

// sizeModes are the size editor's modes by their index among its
// choices.
var sizeModes = [...]sizeMode{sizeScale: scaleSize{}, sizePx: pixelSize{}}

// scaleSize shows a size as a scale of the base rem, in hundredths.
type scaleSize struct{}

func (scaleSize) precision() precision                { return hundredths }
func (scaleSize) unit() unit                          { return bareCount }
func (scaleSize) descriptionAttr() string             { return "description" }
func (scaleSize) stored(v float64) config.Size        { return config.Scale(float32(v)) }
func (scaleSize) ofPixels(px, basePx float64) float64 { return px / basePx }

func (scaleSize) switched(v, basePx float64) float64 {
	if basePx > 0 {
		return v / basePx
	}
	return v
}

// pixelSize shows a size in whole pixels.
type pixelSize struct{}

func (pixelSize) precision() precision           { return wholeNumbers }
func (pixelSize) unit() unit                     { return unitPixels }
func (pixelSize) descriptionAttr() string        { return pixelsDescription }
func (pixelSize) stored(v float64) config.Size   { return config.Px(float32(math.Round(v))) }
func (pixelSize) ofPixels(px, _ float64) float64 { return px }

func (pixelSize) switched(v, basePx float64) float64 { return math.Round(v * basePx) }

const (
	// remBasePx is REM_BASE_PX, the rem a scale multiplies.
	remBasePx = 16.0
	// maxPixels bounds a size in pixels; pixelsFallback is where an optional
	// pixel length starts once stepped.
	maxPixels      = 10000
	pixelsFallback = 400
)

// sizeEditor is size_with_base: a scale-or-pixels dropdown and the
// spin. Switching the mode converts the value through the base (a
// scale of base rem), so the size stays put.
type sizeEditor struct {
	onOwn[*reflow]
	k      *kit
	slot   slot[config.Size]
	basePx float64
	mode   *choicePick
	spin   *widget.SpinButton
	// field is the spin inside one border with the mode's unit after it,
	// as wide in either mode, so switching it moves nothing beside it.
	field *widget.InputGroup
	unit  *widget.Label
	// hold gives the spin its width again once new digits refit it: the
	// page's spins' width, or its own widest scale outside a page.
	hold func()
	// stepped is the mode the spin is set for, nil before the first.
	stepped sizeMode
	// described hears the mode the size is shown in, pixels or not, for
	// a row whose description follows it; nil while nothing listens.
	described func(sizeMode)
	// slide, nil for a size without one, is a slider over loPx to hiPx
	// pixels, or the scales that make them, read by the spin, which
	// takes a value past them.
	slide      *widgets.DebouncedSlider
	loPx, hiPx float64
	syncing    bool
}

func newSizeEditor(k *kit, s slot[config.Size], baseRem float64) *sizeEditor {
	c := newSizeParts(k, s, baseRem)
	c.root.add(c.mode, false, widget.AlignCenter)
	c.root.add(c.field, false, widget.AlignCenter)
	c.refresh()
	return c
}

// newSizeSliderEditor is newSizeEditor with a slider over loPx to hiPx
// pixels, or the scales that make them, read by the spin.
func newSizeSliderEditor(k *kit, s slot[config.Size], baseRem, loPx, hiPx float64) *sizeEditor {
	c := newSizeParts(k, s, baseRem)
	c.loPx, c.hiPx = loPx, hiPx
	c.slide = k.fieldSlider(loPx/c.basePx, hiPx/c.basePx, c.field)
	c.slide.OnValue = func(v float64) {
		if !c.syncing {
			c.spin.SetValue(v)
		}
	}
	c.slide.OnCommit = func(v float64) {
		c.spin.SetValue(v)
		c.commit()
	}
	c.root.add(c.mode, false, widget.AlignCenter)
	c.root.add(c.slide, true, widget.AlignFill)
	c.refresh()
	return c
}

// newSizeParts is a size editor's mode dropdown and spin, not yet
// placed.
func newSizeParts(k *kit, s slot[config.Size], baseRem float64) *sizeEditor {
	t := locale.T()
	c := &sizeEditor{k: k, slot: s, basePx: baseRem * remBasePx}
	c.setRoot(newReflow(widget.Current().Spacing), c)
	c.mode = newChoicePick(k, []string{t.Get("settings-size-scale"), t.Get("settings-size-px")}, sizeScale)
	c.spin = k.spinButton(spinRange{hi: maxPixels, step: hundredths.step(), digits: hundredths.digits()})
	c.unit = k.label("")
	c.unit.SetWidthChars(len([]rune(unitPixels.addon())))
	c.spin.SetWidthChars(sizeChars, sizeChars)
	c.field = widget.NewInputGroup(c.spin)
	c.hold = func() { c.spin.SetWidthChars(sizeChars, sizeChars) }
	if k.spins == nil {
		c.field.Append(c.unit)
	} else {
		spins := k.spins
		spins.addSpin(c.spin)
		c.hold = func() { spins.hold(c.spin) }
		c.field.Append(spins.unit(c.unit))
	}
	c.mode.OnSelect = func(i int) {
		if c.syncing {
			return
		}
		defer c.syncSlide()
		mode := sizeModes[i]
		if c.spin.Empty() {
			c.step(mode)
			return
		}
		c.configure(mode, mode.switched(c.spin.Value(), c.basePx))
		c.commit()
	}
	c.spin.OnValueChanged = func(float64) {
		c.commit()
		c.syncSlide()
	}
	return c
}

// fit keeps a size at its own width (controlFit): the scale-or-pixels
// choice and the spin are two controls each as wide as it reads, and the
// slider of one with a slider ends its track where the card's other
// sliders do, by its reading, not in the control column.
func (c *sizeEditor) fit() widget.ItemControlFit { return widget.ItemControlNatural }

// configure sets the spin for a mode (configure_spin_for_mode): whole
// pixels, or a scale in hundredths, then shows v.
func (c *sizeEditor) configure(mode sizeMode, v float64) {
	c.step(mode)
	c.spin.SetValue(v)
}

// step sets the spin's step, digits and unit for a mode: whole pixels,
// or a scale in hundredths, the spin keeping its width in either.
func (c *sizeEditor) step(mode sizeMode) {
	if mode == c.stepped {
		return
	}
	c.stepped = mode
	defer c.hold()
	if c.described != nil {
		defer c.described(mode)
	}
	c.spin.SetStep(mode.precision().step())
	c.spin.SetDigits(mode.precision().digits())
	c.unit.SetText(mode.unit().addon())
}

func (c *sizeEditor) fieldAtEnd() {}

// shown is the mode the size is shown in.
func (c *sizeEditor) shown() sizeMode { return sizeModes[c.mode.Selected()] }

// describeModes has describe hear the mode the size is shown in, now
// and at every change.
func (c *sizeEditor) describeModes(describe func(sizeMode)) {
	c.described = describe
	describe(c.shown())
}

// sizeChars is the widest a size reads: the largest scale, in hundredths.
var sizeChars = len(strconv.FormatFloat(maxPixels, 'f', 2, 64))

func (c *sizeEditor) commit() {
	c.slot.commit(c, c.shown().stored(c.spin.Value()))
}

// refresh shows the stored size.
func (c *sizeEditor) refresh() {
	c.syncing = true
	defer func() {
		c.syncing = false
		c.syncSlide()
	}()
	size, set := c.slot.held()
	switch {
	case !set:
		c.mode.show(sizeScale)
		c.step(scaleSize{})
		if !c.spin.Empty() {
			c.spin.SetValue(1)
			c.spin.Clear()
		}
	case size.Unit == config.SizePixels:
		c.mode.show(sizePx)
		c.configure(pixelSize{}, math.Round(float64(size.Value)))
	default:
		c.mode.show(sizeScale)
		c.configure(scaleSize{}, roundHundredths(float64(size.Value)))
	}
}

// syncSlide spans the slider over the mode's range, in pixels or as a
// scale, its knob at the spin's value, which it leaves as it is.
func (c *sizeEditor) syncSlide() {
	if c.slide == nil {
		return
	}
	mode := c.shown()
	lo, hi := mode.ofPixels(c.loPx, c.basePx), mode.ofPixels(c.hiPx, c.basePx)
	was := c.syncing
	c.syncing = true
	defer func() { c.syncing = was }()
	c.slide.SetRange(lo, hi)
	c.slide.Set(c.spin.Value())
}

// pixelLength is the pixel length at at as the whole pixels a spin edits.
func pixelLength(at valuePlace) slot[float64] {
	return mapped(slotOf[config.PixelLength](at),
		func(l config.PixelLength) (float64, error) { return math.Round(float64(l)), nil },
		func(px float64) (config.PixelLength, error) { return config.PixelLength(math.Round(px)), nil })
}

// sizeBase is size_with_base for a row: the base rem a scale of 1 is.
func sizeBase(rem float64) rowOpt {
	return withEditor(func(k *kit, s valuePlace, _ config.FieldMeta) control {
		return newSizeEditor(k, slotOf[config.Size](s), rem)
	})
}

// sizeSlider is sizeBase with a slider over loPx to hiPx pixels.
func sizeSlider(rem, loPx, hiPx float64) rowOpt {
	return withEditor(func(k *kit, s valuePlace, _ config.FieldMeta) control {
		return newSizeSliderEditor(k, slotOf[config.Size](s), rem, loPx, hiPx)
	})
}

const motionPageID = "motion"

// animationSurfaces are the config's animated surfaces, the
// animations leaves with an enter duration, listed once.
var animationSurfaces = sync.OnceValue(func() []string {
	var surfaces []string
	for _, p := range config.LeafPaths() {
		if !strings.HasPrefix(p, "animations.") {
			continue
		}
		if _, _, ok := config.LeafPath(p + ".enter-duration-ms"); ok {
			surfaces = append(surfaces, p)
		}
	}
	return surfaces
})

func surfaceAnimationTable() rowSpec {
	surfaces := animationSurfaces()
	rows := make([]gridRow, len(surfaces))
	for i, s := range surfaces {
		key, ok := config.I18nKey(s)
		if !ok {
			log.Panicf("settings: the animated surface %s has no label", s)
		}
		rows[i] = gridRow{key: key, cells: surfaceAnimationRows(s)}
	}
	return cellGridRow("settings-surface-animations", []string{"settings-animations-enter", "settings-animations-exit", "settings-animations-enter-duration-ms", "settings-animations-exit-duration-ms"}, rows...)
}

func surfaceAnimationRows(prefix string) []rowSpec {
	return []rowSpec{
		field(prefix+".enter", withKey("settings-animations-enter")),
		field(prefix+".exit", withKey("settings-animations-exit")),
		field(prefix+".enter-duration-ms", withKey("settings-animations-enter-duration-ms"), animationDuration),
		field(prefix+".exit-duration-ms", withKey("settings-animations-exit-duration-ms"), animationDuration),
	}
}

const (
	durationStepMS     = 10
	durationFallbackMS = 200
)

var animationDuration = withEditor(func(k *kit, s valuePlace, meta config.FieldMeta) control {
	if meta.Optional {
		return newOptionalNumber(k, numberSlot(s, meta.Kind), spinRange{lo: meta.Min, hi: meta.Max, step: durationStepMS}, durationFallbackMS)
	}
	return newSoftRange(k, numberSlot(s, meta.Kind), meta, softSpan{hi: animationSliderMS, step: durationStepMS, unit: unitMilliseconds})
})

// animationSliderMS is the end of an animation duration's slider, past
// every duration that still reads as motion rather than a wait.
const animationSliderMS = 2000

// newOptionalSize is dropdown_size's size_control: the size editor over
// an optional size, its spin empty and reading "Inherited" while unset; a
// value typed or stepped (from a scale of 1) sets it, emptying it unsets.
func newOptionalSize(k *kit, s slot[config.Size], baseRem float64) *sizeEditor {
	c := newSizeEditor(k, s, baseRem)
	c.spin.SetOptional(locale.T().Get("settings-inherited"))
	c.spin.OnCleared = func() { c.slot.clear(c) }
	c.refresh()
	return c
}

// dropdownSizeRows are dropdown_size_rows for the dropdown at path:
// its optional width and height.
func dropdownSizeRows(path string) []rowSpec {
	size := withEditor(func(k *kit, s valuePlace, _ config.FieldMeta) control {
		return newOptionalSize(k, slotOf[config.Size](s), 1)
	})
	return []rowSpec{
		field(path+".width", withKey("settings-dropdown-width"), size),
		field(path+".height", withKey("settings-dropdown-height")),
	}
}
