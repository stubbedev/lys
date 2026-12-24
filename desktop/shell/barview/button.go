// Package barview draws lys-shell's bar from a config: the bar root and
// its zones, a module's button and the separator rule, the classes and
// the per-button variables the bar stylesheet reads. It holds no
// service, bus or surface, so lys-shell's bar builds its live modules
// on it and lys-settings previews the bar from a draft config with the
// same code.
package barview

import (
	"strings"
	"time"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/styling"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/anim"
	"github.com/stubbedev/lys/ui/widget"
)

// Button is a module's button: lys-ui's BarButton with the module's
// icon and label as its own, so the bar-button CSS styles it —
//
//	button.bar-button.<variant>[.icon-only][.label-only][.vertical][.border-*][.icon-end]
//	└ box
//	  ├ image.bar-button-icon
//	  └ revealer (the label's width)
//	    └ revealer (the label's opacity)
//	      └ box.bar-button-value
//	        └ label.bar-button-label
//
// (the label first with button-icon-position end), with the module's
// colors injected as the per-button custom properties
// (styling.ButtonCSS) on the button. The module writes its label
// through SetLabel, which the button shows as its label mode says
// (config.LabelMode): always, never, or while the pointer is on the
// button or its dropdown is open, growing out beside the icon, its
// width and opacity easing together. A blank text shows nothing, and a
// frozen label keeps the text it shows.
type Button struct {
	*widget.BarButton
	labelFloor   int
	labelPending bool

	icon      *widget.Icon
	iconShown bool
	text      string
	frozen    bool
	title     string
	detail    string
	failure   string

	cfg        *config.Config
	button     config.ButtonConfig
	thresholds config.ThresholdColors
	ownClasses []string

	// width reveals the label's slot beside the icon, opacity its ink:
	// one transition each, run together.
	width, opacity *widget.Revealer
	slot           *widget.Box
	open           bool
}

// NewButton builds a module's button of its icon (nil for none) and its
// label text (empty for none yet), styled for cfg; a nil cfg leaves it
// unstyled.
func NewButton(cfg *config.Config, font render.Font, icon *widget.Icon, label string) *Button {
	if icon != nil {
		icon.AddClass("bar-button-icon")
	}
	b := newButtonOf(cfg, font, nil)
	b.icon, b.text = icon, label
	b.refresh()
	return b
}

// NewButtonAround wraps arbitrary module content (a canvas, a row of
// its own) in the same button, in the icon's place.
func NewButtonAround(cfg *config.Config, font render.Font, content widget.Widget) *Button {
	b := newButtonOf(cfg, font, content)
	b.refresh()
	return b
}

func newButtonOf(cfg *config.Config, font render.Font, lead widget.Widget) *Button {
	b := &Button{cfg: cfg, BarButton: widget.NewBarButton(font, lead, "")}
	b.Label().AddClass("bar-button-label")
	b.holdLabel()
	if cfg != nil {
		b.button = config.ButtonConfig{IconShow: true, Label: config.LabelAlways, Tooltip: true, AutoIconColor: config.TokenFgDefault}
		if cfg.Bar.ButtonIconPosition == config.IconEnd {
			b.SetIconPosition(widget.IconEnd)
		}
	}
	return b
}

// holdLabel puts the label in its value slot, behind the revealers that
// show it: hidden, it takes no width, so an icon at rest keeps one
// width whatever the label says.
func (b *Button) holdLabel() {
	slot := widget.NewBox(widget.Row, 0, 0)
	b.slot = slot
	slot.AddClass(ValueClass)
	slot.AppendAligned(b.Label(), false, widget.AlignCenter)
	b.opacity = widget.NewRevealer(slot)
	b.width = widget.NewRevealer(b.opacity)
	b.width.SetCollapse(true)
	b.width.SetTransition(widget.RevealNone)
	b.width.SetOnTransitionDone(func(revealed bool) {
		if !revealed {
			b.width.SetTransition(widget.RevealNone)
		}
		b.SyncLabelHolder()
	})
	b.SetLabelHolder(b.width, b.valueInView)
}

// valueInView reports whether any of the label is in view: revealed, or
// on its way out.
func (b *Button) valueInView() bool { return b.width.Revealed() || b.width.Progress() > 0 }

// IconOnlyClass marks a button while its label mode keeps the label
// hidden.
const IconOnlyClass = "icon-only"

// ValueClass marks the box holding a module's label, which carries the
// gap between the label and the icon.
const ValueClass = "bar-button-value"

// LabelShown reports whether the label is shown or on its way in.
func (b *Button) LabelShown() bool { return b.width.Revealed() && b.Label().Visible() }

// ValueRevealers are the revealers easing the label's width and its
// opacity.
func (b *Button) ValueRevealers() (width, opacity *widget.Revealer) { return b.width, b.opacity }

// labelMotion is how a label shown or hidden gets there: eased when the
// pointer or the dropdown moved it, landing at once when the module
// changed it.
type labelMotion uint8

const (
	labelEases labelMotion = iota
	labelLands
)

// revealLabel shows the label or hides it as the label mode says for
// the pointer and the dropdown now. Eased, the label grows out beside
// the icon and fades in together, or back; landing, and under reduced
// motion, it lands at once.
func (b *Button) revealLabel(motion labelMotion) {
	reveal := b.button.Label.Shows(b.Hovered || b.open)
	if b.cfg != nil {
		b.SetClass(IconOnlyClass, !reveal)
	}
	if reveal == b.width.Revealed() {
		return
	}
	duration, transition := time.Duration(0), widget.RevealNone
	if motion == labelEases && b.cfg != nil && anim.MotionOf(b).Travels() {
		duration = time.Duration(b.cfg.Animations.InteractionDurationMs()) * time.Millisecond
		transition = widget.RevealSlideLeft
		if b.cfg.Bar.ButtonIconPosition == config.IconEnd {
			transition = widget.RevealSlideRight
		}
	}
	for _, r := range []*widget.Revealer{b.width, b.opacity} {
		r.SetDuration(duration)
	}
	b.width.SetTransition(transition)
	b.width.SetRevealed(reveal)
	b.opacity.SetRevealed(reveal)
	b.SyncLabelHolder()
}

// SetHovered follows the pointer onto the button and off it: under the
// hover label mode the label grows out beside the icon and back.
func (b *Button) SetHovered(on bool) {
	b.BarButton.SetHovered(on)
	b.revealLabel(labelEases)
}

// HitTest keeps the button the hit leaf, so the router hands it the
// pointer's hover.
func (b *Button) HitTest(p widget.Point) widget.Widget {
	if b.BarButton.HitTest(p) != nil {
		return b
	}
	return nil
}

// SetLabel is the module's label text: shown at once, or on thaw while
// the label is frozen.
func (b *Button) SetLabel(text string) {
	b.text = text
	b.showLabel()
	b.describe()
}

// SetDescription is the module's state in words for the accessible
// name and the tooltip, after its title: what the label alone does not
// say (charging, muted, the network's name). Empty describes the module
// by its label text.
func (b *Button) SetDescription(detail string) {
	b.detail = detail
	b.describe()
}

// Detail is the state SetDescription last gave.
func (b *Button) Detail() string { return b.detail }

// Text is the module's latest label, shown or not.
func (b *Button) Text() string { return b.text }

// Title is the module's translated name Configure gave.
func (b *Button) Title() string { return b.title }

// Icon is the module's icon, nil for none and for a content button.
func (b *Button) Icon() *widget.Icon { return b.icon }

// Frozen reports whether HoldOpen holds the label still.
func (b *Button) Frozen() bool { return b.frozen }

// Thresholds are the threshold color overrides in force.
func (b *Button) Thresholds() config.ThresholdColors { return b.thresholds }

// SetFailure marks the button failed with message, which its accessible
// name and tooltip say in place of the module's state and a blank label
// stands in for; empty clears it.
func (b *Button) SetFailure(message string) {
	b.failure = message
	if message == "" {
		b.RemoveClass(FailedClass)
	} else {
		b.AddClass(FailedClass)
	}
	b.showLabel()
	b.describe()
}

// FailedClass marks a module's button while it fails.
const FailedClass = "failed"

func (b *Button) describe() {
	detail := b.detail
	if b.failure != "" {
		detail = b.failure
	}
	name := ModuleDescription(b.title, detail, b.text)
	b.SetAccessibleName(name)
	if !b.button.Tooltip {
		name = ""
	}
	b.SetTooltip(name)
}

// ModuleDescription is title, then detail or else the label text, comma
// separated, each left out when blank.
func ModuleDescription(title, detail, label string) string {
	state := strings.TrimSpace(detail)
	if state == "" {
		state = strings.TrimSpace(label)
	}
	switch {
	case state == "":
		return title
	case title == "":
		return state
	}
	return title + ", " + state
}

func (b *Button) showLabel() {
	if b.frozen {
		return
	}
	shown := b.text
	if strings.TrimSpace(shown) == "" && b.failure != "" {
		shown = shelllocale.T("bar-module-failed")
	}
	if b.button.Label == config.LabelNever || strings.TrimSpace(shown) == "" {
		shown = ""
	}
	b.BarButton.SetLabel(shown)
	b.ratchetLabel(shown)
}

func (b *Button) ratchetLabel(shown string) {
	if b.Parent() == nil {
		// Measuring a label before a container links it styles it alone
		// and again under its ancestors (#577): wait for the first
		// measure, when it is linked, to take the floor.
		b.labelPending = true
		return
	}
	if !strings.ContainsAny(shown, "0123456789") {
		if b.labelFloor != 0 {
			b.labelFloor = 0
			b.Label().SetSizeRequest(0, 0)
		}
		return
	}
	width := b.Label().Measure(widget.Row, widget.Unknown).Nat
	if width > b.labelFloor {
		b.labelFloor = width
		b.Label().SetSizeRequest(width, 0)
	}
}

// settleLabelFloor links the label under the button and takes its floor
// on the first measure or arrange, once its cascade is the one it will
// paint with.
func (b *Button) settleLabelFloor() {
	if !b.labelPending {
		return
	}
	b.labelPending = false
	b.linkLabel()
	b.ratchetLabel(b.Label().Text())
}

// linkLabel records the parent chain from the button down to its label,
// so the label's first measure styles it under its ancestors.
func (b *Button) linkLabel() {
	kids := b.AppendChildren(nil)
	if len(kids) == 0 {
		return
	}
	row := kids[0]
	widget.SetParents(b, row)
	widget.SetParents(row, b.width)
	widget.SetParents(b.width, b.opacity)
	widget.SetParents(b.opacity, b.slot)
	widget.SetParents(b.slot, b.Label())
}

// Measure settles the label's floor once the button is linked, then
// measures the button.
func (b *Button) Measure(axis widget.Axis, forSize int) widget.Sizes {
	b.settleLabelFloor()
	return b.BarButton.Measure(axis, forSize)
}

// Arrange settles the label's floor when the button is arranged without
// a measure first, then arranges the button.
func (b *Button) Arrange(r render.Rect) {
	b.settleLabelFloor()
	b.BarButton.Arrange(r)
}

// LabelFloor is the width a numeric label keeps: the widest it has
// been, so a digit changing repaints the label and moves nothing beside
// it; zero for a label without digits.
func (b *Button) LabelFloor() int { return b.labelFloor }

func (b *Button) showIcon() {
	show := b.icon != nil && b.button.IconShow
	if show == b.iconShown {
		return
	}
	b.iconShown = show
	if show {
		b.SetIcon(b.icon)
		return
	}
	b.SetIcon(nil)
}

// LabelHold is what a button's label does while its dropdown is open.
type LabelHold uint8

const (
	// LabelFollows keeps the label following the module.
	LabelFollows LabelHold = iota
	// LabelFrozen holds the label still (dropdown-freeze-label), so the
	// popover stays anchored.
	LabelFrozen
)

// HoldOpen marks the button while its dropdown is open: :checked, as a
// BarButton stays while its own popover is, its label shown under the
// hover label mode as under the pointer, and its label held as hold
// says. The returned func ends all three, showing what the module set
// meanwhile.
func (b *Button) HoldOpen(hold LabelHold) func() {
	b.SetState(widget.StateChecked, true)
	b.frozen = hold == LabelFrozen
	b.open = true
	b.revealLabel(labelEases)
	return func() {
		b.SetState(widget.StateChecked, false)
		b.frozen = false
		b.open = false
		b.showLabel()
		b.revealLabel(labelEases)
	}
}

// Configure applies a module's title and button config: which of the
// icon and label show, the label's cap, the classes and the variables.
func (b *Button) Configure(title string, button config.ButtonConfig) {
	b.title, b.button = title, button
	b.Label().SetMaxWidthChars(button.LabelMaxLength)
	if button.LabelMaxLength > 0 {
		b.Label().SetEllipsize(widget.EllipsizeEnd)
	} else {
		b.Label().SetEllipsize(widget.EllipsizeNone)
	}
	b.refresh()
	b.describe()
}

// SetThresholds applies threshold color overrides over the config
// colors: the per-button variables rebuild when they changed.
func (b *Button) SetThresholds(t config.ThresholdColors) {
	if ThresholdsEqual(t, b.thresholds) {
		return
	}
	b.thresholds = t
	b.refresh()
}

// ApplyThresholds evaluates value against the module's thresholds and
// applies the matching colors.
func (b *Button) ApplyThresholds(value float64, entries []config.ThresholdEntry) {
	b.SetThresholds(config.EvaluateThresholds(value, entries))
}

func (b *Button) refresh() {
	b.showIcon()
	b.showLabel()
	b.revealLabel(labelLands)
	if b.cfg == nil {
		return
	}
	b.RemoveClass(b.ownClasses...)
	b.ownClasses = b.classes()
	b.AddClass(b.ownClasses...)
	b.applyVariables()
}

func (b *Button) applyVariables() {
	b.SetInlineStyle(InlineDecls(styling.ButtonCSS(b.button, b.cfg.Bar, b.cfg.Styling, b.thresholds)))
}

// RestyleFor gives the button cfg's variables in place, for a reload
// that only changes high contrast or reduce transparency.
func (b *Button) RestyleFor(cfg *config.Config) {
	if b.cfg == nil {
		return
	}
	b.cfg = cfg
	b.applyVariables()
}

// Restyle restyles every bar button under w for cfg, a hidden
// revealer's content included.
func Restyle(w widget.Widget, cfg *config.Config) {
	if b, ok := w.(interface{ RestyleFor(*config.Config) }); ok {
		b.RestyleFor(cfg)
	}
	if r, ok := w.(*widget.Revealer); ok {
		Restyle(r.Child(), cfg)
		return
	}
	if c, ok := w.(interface{ Children() []widget.Widget }); ok {
		for _, k := range c.Children() {
			Restyle(k, cfg)
		}
	}
}

func (b *Button) classes() []string {
	bar := b.cfg.Bar
	out := []string{bar.ButtonVariant.CSSClass()}
	if !b.button.IconShow {
		out = append(out, "label-only")
	}
	if b.button.BorderShow {
		if c, ok := bar.ButtonBorderLocation.CSSClass(); ok {
			out = append(out, c)
		}
	}
	if c, ok := bar.ButtonIconPosition.CSSClass(); ok {
		out = append(out, c)
	}
	return out
}

// InlineDecls strips a `selector { ... }` rule down to its declaration
// list, the widget's inline declarations.
func InlineDecls(rule string) string {
	open, end := strings.IndexByte(rule, '{'), strings.LastIndexByte(rule, '}')
	if open < 0 || end < open {
		return rule
	}
	return strings.TrimSpace(rule[open+1 : end])
}

// ThresholdsEqual compares two override sets by value.
func ThresholdsEqual(a, b config.ThresholdColors) bool {
	eq := func(x, y *config.ColorValue) bool {
		if x == nil || y == nil {
			return x == y
		}
		return *x == *y
	}
	return eq(a.IconColor, b.IconColor) && eq(a.LabelColor, b.LabelColor) &&
		eq(a.IconBgColor, b.IconBgColor) && eq(a.ButtonBgColor, b.ButtonBgColor) &&
		eq(a.BorderColor, b.BorderColor)
}
