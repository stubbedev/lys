package settings

import (
	"log"
	"slices"
	"unicode/utf8"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/settings/internal/locale"
	"github.com/stubbedev/lys/ui/widget"
)

// Segmented control limits: a choice of this many options, their labels
// this many characters together, reads at a glance as segments; a longer
// one stays a dropdown.
const (
	minSegments     = 2
	maxSegments     = 4
	maxSegmentChars = 28
)

// fitsSegments reports whether labels fit a segmented control.
func fitsSegments(labels []string) bool {
	if len(labels) < minSegments || len(labels) > maxSegments {
		return false
	}
	chars := 0
	for _, l := range labels {
		chars += utf8.RuneCountInString(l)
	}
	return chars <= maxSegmentChars
}

// choicePick is the window's one closed choice over labels, one of them
// selected: lys-ui's segmented control when fitsSegments holds for the
// labels it is built with, its dropdown otherwise. Segments given less
// width than they take show the dropdown in their place, so a choice
// never reaches past its row. It keeps its form when its labels are
// replaced. OnSelect hears the user's picks, never a selection shown
// from code.
type choicePick struct {
	*widget.Box
	// segments is the segmented control, nil for a dropdown alone.
	segments *widget.ToggleGroup
	// drop is the dropdown, shown in the segments' place while they do
	// not fit.
	drop   *widget.Dropdown
	k      *kit
	labels []string
	// live marks a dropdown over a list read from the system.
	live bool
	// fill stretches a dropdown over the width it is given.
	fill     bool
	showing  bool
	OnSelect func(i int)
}

// newChoicePick is the choice over labels, selected the one shown.
func newChoicePick(k *kit, labels []string, selected int) *choicePick {
	p := dropdownPick(k)
	if fitsSegments(labels) {
		p.segments = widget.NewToggleGroup()
		p.segments.OnChanged = p.picked
		p.Append(p.segments, false)
		p.drop.SetVisible(false)
	}
	p.setLabels(labels, selected)
	return p
}

// newDropdownPick is the choice over labels as a dropdown whatever their
// number: a list read from the system, which can grow and shrink while
// the window is open.
func newDropdownPick(k *kit, labels []string, selected int) *choicePick {
	p := dropdownPick(k)
	p.live = true
	p.setLabels(labels, selected)
	return p
}

// dropdownPick is a choice over no labels yet, as a dropdown.
func dropdownPick(k *kit) *choicePick {
	p := &choicePick{Box: widget.NewBox(widget.Row, 0, 0), k: k, drop: widget.NewDropdown(widget.TextFace{Font: k.face, Px: k.textPx()}, nil, -1)}
	p.drop.OnSelect = p.picked
	p.AppendAligned(p.drop, true, widget.AlignCenter)
	return p
}

// picked hears a pick in the segments or the dropdown, and shows it in
// the other.
func (p *choicePick) picked(i int) {
	p.InvalidateLayout()
	if p.showing {
		return
	}
	p.show(i)
	if p.OnSelect != nil {
		p.OnSelect(i)
	}
}

// Measure is the box's request, a dropdown asking for the width of the
// value it shows rather than of its longest option: one long option
// ("Ask the session manager…") made the page's control column that
// wide around a three-letter value, squeezing every row's text. The
// list still shows every option whole. A dropdown that fills takes the
// width it is given; one that does not is capped at its value's, at
// the start of it, the box laying it out once where it shows. Segments
// ask for their own width, and need no more than their dropdown does.
func (p *choicePick) Measure(axis widget.Axis, forSize int) widget.Sizes {
	limit := 0
	if !p.fill {
		limit = p.drop.SelectionWidth()
	}
	p.drop.SetMaximumSize(limit, 0)
	if p.segments != nil {
		if axis != widget.Row {
			return p.Box.Measure(axis, forSize)
		}
		seg := p.segments.Measure(widget.Row, widget.Unknown)
		return widget.Sizes{Min: min(seg.Min, p.drop.Measure(widget.Row, widget.Unknown).Min), Nat: seg.Nat}
	}
	s := p.Box.Measure(axis, forSize)
	if axis != widget.Row || !p.fill {
		return s
	}
	s.Nat = max(s.Min, s.Nat-p.drop.Measure(widget.Row, forSize).Nat+p.drop.SelectionWidth())
	return s
}

// Arrange shows the segments where r holds them and the dropdown in
// their place where it does not, and lays the shown one out.
func (p *choicePick) Arrange(r render.Rect) {
	if p.segments != nil {
		fits := r.W >= p.segments.Measure(widget.Row, widget.Unknown).Min
		p.segments.SetVisible(fits)
		p.drop.SetVisible(!fits)
	}
	p.Box.Arrange(r)
}

// SetAccessibleName names the segments and the dropdown.
func (p *choicePick) SetAccessibleName(name string) {
	p.drop.SetAccessibleName(name)
	if p.segments != nil {
		p.segments.SetAccessibleName(name)
	}
}

// Selected is the selected label's index.
func (p *choicePick) Selected() int { return p.drop.Selected() }

// Items are the labels, in order.
func (p *choicePick) Items() []string { return slices.Clone(p.labels) }

// show selects label i without OnSelect hearing it; i must be one of
// the labels.
func (p *choicePick) show(i int) {
	if n := len(p.labels); i < 0 || i >= n {
		log.Panicf("settings: choice %d shown out of %d", i, n)
	}
	if p.drop.Selected() == i && (p.segments == nil || p.segments.Active() == i) {
		return
	}
	p.showing = true
	defer func() { p.showing = false }()
	p.drop.SetSelected(i)
	p.InvalidateLayout()
	if p.segments != nil {
		p.segments.SetActive(i)
	}
}

// setLabels replaces the labels, selected the one shown, without
// OnSelect hearing it. No labels leave nothing to choose: the pick shows
// none, disabled, as a field with nothing to offer is (a city list not
// read yet), and selected is not read; labels given again enable it. The
// labels it has already stay, an open list over them with them.
func (p *choicePick) setLabels(labels []string, selected int) {
	if len(labels) > 0 && slices.Equal(labels, p.labels) {
		p.show(selected)
		return
	}
	p.labels = slices.Clone(labels)
	p.showing = true
	p.drop.SetItems(labels, -1)
	if p.segments != nil {
		p.segments.Clear()
		for _, l := range labels {
			p.segments.Append(p.k.label(l))
		}
	}
	p.showing = false
	p.SetEnabled(len(labels) > 0)
	if len(labels) == 0 {
		p.InvalidateLayout()
		return
	}
	p.show(selected)
}

// closedChoice is what a choiceControl offers: its options, the option
// that unsets an optional value, and whether the options are a live
// list.
type closedChoice struct {
	options []choice
	// unset, when not empty, labels the option ahead of the others that
	// unsets an optional value.
	unset string
	// live marks options read from the system (devices), which change
	// while the window is open: a dropdown whatever their number.
	live bool
	// warnings are the questions (confirmSpec) asked back before a value is
	// taken, by the value.
	warnings map[string]string
}

// enumChoice is the closed choice of an enum field: its variants under
// their labels, an optional one led by the option that inherits.
func enumChoice(meta config.FieldMeta) closedChoice {
	labels := enumLabels(meta)
	c := closedChoice{options: make([]choice, len(meta.Variants))}
	for i, v := range meta.Variants {
		c.options[i] = choice{value: v, label: labels[i]}
	}
	if meta.Optional {
		c.unset = locale.T().Get("settings-inherited")
	}
	return c
}

// namedValue is a value a row offers, under the name its message key
// gives.
type namedValue struct{ value, key string }

// namedChoiceRow edits a row as the closed choice of values.
func namedChoiceRow(values ...namedValue) rowOpt {
	return withEditor(func(k *kit, s valuePlace, _ config.FieldMeta) control {
		t := locale.T()
		options := make([]choice, len(values))
		for i, v := range values {
			options[i] = choice{value: v.value, label: t.Get(v.key)}
		}
		return newChoiceControl(k, slotOf[string](s), closedChoice{options: options})
	})
}

// enumEditor edits an enum field.
func enumEditor(k *kit, s valuePlace, meta config.FieldMeta) control {
	return newChoiceControl(k, slotOf[string](s), enumChoice(meta))
}

// warned is an enum field that asks the question back before it takes value.
func warned(value, question string) rowOpt {
	return withEditor(func(k *kit, s valuePlace, meta config.FieldMeta) control {
		c := enumChoice(meta)
		c.warnings = map[string]string{value: question}
		return newChoiceControl(k, slotOf[string](s), c)
	})
}

// choiceShown is one option a choiceControl shows: a value, the option
// that unsets it, or the stored value no option holds, kept.
type choiceShown struct {
	value string
	unset bool
	kept  bool
}

// choiceControl is the window's closed choice over a slot: a choicePick
// of its options writing the picked one's value, or unsetting the slot
// through the unset option. A stored value no option holds is shown,
// never hidden: a kept option leads the others, selected and reading the
// value, and the unknown badge beside the pick marks it.
type choiceControl struct {
	onBox
	k       *kit
	pick    *choicePick
	unknown *widget.Badge
	slot    slot[string]
	choice  closedChoice
	shown   []choiceShown
}

func newChoiceControl(k *kit, s slot[string], c closedChoice) *choiceControl {
	cc := &choiceControl{k: k, unknown: k.unknownBadge(), slot: s}
	cc.root = rootBox{gapBox(widget.Row), owned{cc}}
	cc.choice, cc.shown = c, cc.offered(c)
	labels := cc.labels()
	if c.live {
		cc.pick = newDropdownPick(k, labels, 0)
	} else {
		cc.pick = newChoicePick(k, labels, 0)
	}
	cc.pick.OnSelect = cc.choose
	cc.root.AppendAligned(cc.unknown, false, widget.AlignCenter)
	cc.root.AppendAligned(cc.pick, false, widget.AlignCenter)
	cc.root.SetHAlign(widget.AlignEnd)
	cc.refresh()
	return cc
}

// unknownToTitle hands the unknown badge to place, out of the control's
// own line: a row sets it on its title line, where it leaves the pick
// and the row's description their width.
func (c *choiceControl) unknownToTitle(place func(widget.Widget)) {
	moveUnknown(c.root.Box, c.unknown, place)
}

// valueWidth is the width the control reads its value in, the pick at
// its value's width and the unknown badge while it shows.
func (c *choiceControl) valueWidth() int {
	return widget.MeasureAsChild(c.root.Box, widget.Row, widget.Unknown).Nat
}

// filling stretches the control's dropdown over the width it is given,
// so the entries of a list, one under another, start and end at one x
// whatever each one shows.
func (c *choiceControl) filling() *choiceControl {
	c.pick.fill = true
	c.pick.SetHExpand(true)
	c.root.SetHAlign(widget.AlignFill)
	return c
}

// SetAccessibleName names the pick.
func (c *choiceControl) SetAccessibleName(name string) { c.pick.SetAccessibleName(name) }

// offered are the options of ch the pick shows, the stored value's kept
// one aside.
func (c *choiceControl) offered(ch closedChoice) []choiceShown {
	out := make([]choiceShown, 0, len(ch.options)+2)
	if ch.unset != "" {
		out = append(out, choiceShown{unset: true})
	}
	for _, o := range ch.options {
		out = append(out, choiceShown{value: o.value})
	}
	return out
}

// labels are what the shown options read.
func (c *choiceControl) labels() []string {
	t := locale.T()
	out := make([]string, len(c.shown))
	at := 0
	for i, s := range c.shown {
		switch {
		case s.kept:
			out[i] = t.Get("settings-choice-kept", i18n.Str("value", s.value))
		case s.unset:
			out[i] = c.choice.unset
		default:
			out[i] = c.choice.options[at].label
			at++
		}
	}
	return out
}

// setOptions replaces the options, a live list's latest.
func (c *choiceControl) setOptions(options []choice) {
	c.choice.options = options
	c.refresh()
}

// current is the shown option the slot holds, kept when no option does.
func (c *choiceControl) current() (choiceShown, int) {
	text, set := c.slot.held()
	if !set && c.choice.unset != "" {
		return choiceShown{unset: true}, 0
	}
	at := slices.IndexFunc(c.choice.options, func(o choice) bool { return o.value == text })
	if at < 0 {
		return choiceShown{value: text, kept: true}, -1
	}
	if c.choice.unset != "" {
		at++
	}
	return choiceShown{value: text}, at
}

func (c *choiceControl) refresh() {
	cur, at := c.current()
	c.shown = c.offered(c.choice)
	if cur.kept {
		c.shown = slices.Insert(c.shown, 0, cur)
		at = 0
	}
	c.unknown.SetVisible(cur.kept)
	c.pick.setLabels(c.labels(), at)
}

// choose writes the option picked: its value, or no value for the unset
// option; the kept option is the stored value already. A refused value
// shows the stored one again, and a pick away from the kept option shows
// the value it left.
func (c *choiceControl) choose(i int) {
	kept := c.shown[0].kept
	switch s := c.shown[i]; {
	case s.kept:
		return
	case s.unset:
		c.slot.clear(c)
	case c.choice.warnings[s.value] != "":
		c.warn(s.value)
		return
	default:
		c.slot.commit(c, s.value)
	}
	if kept {
		c.refresh()
	}
}

// warn writes value once the user says so. Until then the one held shows.
func (c *choiceControl) warn(value string) {
	c.refresh()
	if err := c.k.confirm("ask back about "+value, c.choice.warnings[value], func() {
		c.slot.commit(c, value)
		c.refresh()
	}); err != nil {
		c.slot.unread(err)
	}
}

// moveUnknown takes the unknown badge out of the control box from and
// hands it to place.
func moveUnknown(from *widget.Box, badge *widget.Badge, place func(widget.Widget)) {
	from.Remove(badge)
	place(badge)
}

// unknownBadge is the warning badge that marks a stored value no choice
// holds, kept as it is; it starts hidden.
func (k *kit) unknownBadge() *widget.Badge {
	t := locale.T()
	b := k.badge(t.Get("settings-choice-unknown"), "warning")
	b.SetTooltip(t.Attr("settings-choice-unknown", "description"))
	b.SetVisible(false)
	return b
}
