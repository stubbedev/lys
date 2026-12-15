package widget

import (
	"github.com/stubbedev/lys/lib/render"

	"github.com/stubbedev/lys/ui/widget/css"
)

// BadgeVariant picks a badge's look.
type BadgeVariant uint8

// The badge variants.
const (
	// BadgeDefault is the primary fill.
	BadgeDefault BadgeVariant = iota
	// BadgeSecondary is the quiet fill.
	BadgeSecondary
	// BadgeDestructive is the destructive fill.
	BadgeDestructive
	// BadgeOutline is a hairline on the background.
	BadgeOutline
)

// badgeClasses are the variants' style classes on the badge element.
var badgeClasses = [...]string{BadgeDefault: "", BadgeSecondary: css.Secondary, BadgeDestructive: css.Destructive, BadgeOutline: css.Outline}

// Badge is a small inline pill label - a status, a count, a tag - with
// an optional leading icon. It styles as the
// `badge` element with the variant's class.
type Badge struct {
	composite
	row     *Box
	label   *Label
	icon    Widget
	variant BadgeVariant
}

// badgeTextPx is a badge's and a chip's text size, and badgeGap the
// gap between a badge's icon and its text, at scale 1.
const (
	badgeTextPx = 12
	badgeGap    = 4
)

// NewBadge returns a default-variant badge reading text.
func NewBadge(face render.Font, text string) *Badge {
	face = requireFace("widget.NewBadge", face)
	th := lengths()
	b := &Badge{row: NewBox(Row, th.Px(badgeGap), 0)}
	b.label = NewLabel(TextFace{Font: face, Px: th.PxF(badgeTextPx)}, text, 0)
	// A row short of room narrows the badge down to the ellipsis.
	b.label.SetEllipsize(EllipsizeEnd)
	b.row.AppendAligned(b.label, false, AlignCenter)
	b.initComposite(b, b.row)
	b.boxed = true
	return b
}

func (b *Badge) elementName() (Widget, string) { return b, "badge" }

// SetText replaces the badge's text.
func (b *Badge) SetText(text string) { b.label.SetText(text) }

// Text returns the badge's text.
func (b *Badge) Text() string { return b.label.Text() }

// SetVariant switches the badge's look.
func (b *Badge) SetVariant(v BadgeVariant) {
	if old := badgeClasses[b.variant]; old != "" {
		b.RemoveClass(old)
	}
	if c := badgeClasses[v]; c != "" {
		b.AddClass(c)
	}
	b.variant = v
}

// Variant returns the badge's look.
func (b *Badge) Variant() BadgeVariant { return b.variant }

// SetIcon puts w (an icon, typically 12px) before the text; nil
// removes it.
func (b *Badge) SetIcon(w Widget) {
	if b.icon != nil {
		b.row.Remove(b.icon)
	}
	b.icon = w
	if w != nil {
		b.row.InsertAligned(0, w, false, AlignCenter)
	}
	b.InvalidateLayout()
}

// kbdTextPx is a keycap's text size and kbdGap the gap between the
// keycaps of a combination, at scale 1.
const (
	kbdTextPx = 12
	kbdGap    = 3
)

// NewKbd draws one key as a keycap: a .keycap label.
func NewKbd(face render.Font, key string) *Label {
	l := NewLabel(TextFace{Font: requireFace("widget.NewKbd", face), Px: lengths().PxF(kbdTextPx)}, key, 0)
	l.AddClass(css.Keycap)
	l.SetAlignment(render.AlignCenter)
	return l
}

// NewKbdGroup draws a key combination as keycaps side by side:
// NewKbdGroup(face, "Ctrl", "Shift", "P").
func NewKbdGroup(face render.Font, keys ...string) *Box {
	row := NewBox(Row, atScale(kbdGap), 0)
	for _, k := range keys {
		row.AppendAligned(NewKbd(face, k), false, AlignCenter)
	}
	return row
}

// NewSkeleton is a width x height placeholder block that pulses while
// content loads: the `skeleton` element, a muted rounded fill whose
// pulse stops under reduced motion.
func NewSkeleton(width, height int) *Box {
	b := NewBox(Column, 0, 0)
	b.SetElement("skeleton")
	b.SetSizeRequest(width, height)
	return b
}

// bulletListGap is the gap between a bullet list's items and
// bulletGap between a bullet and its text, at scale 1.
const (
	bulletListGap = 6
	bulletGap     = 10
)

// NewBulletList is a typography list: each item a wrapped label behind
// a bullet, indented.
func NewBulletList(tf TextFace, items ...string) *Box {
	face, sizePx := tf.Font, tf.Px
	face = requireFace("widget.NewBulletList", face)
	th := lengths()
	list := NewBox(Column, th.Px(bulletListGap), 0)
	list.SetElement("bullets")
	for _, it := range items {
		row := NewBox(Row, th.Px(bulletGap), 0)
		row.AppendAligned(NewLabel(TextFace{Font: face, Px: sizePx}, "•", 0), false, AlignStart)
		item := NewLabel(TextFace{Font: face, Px: sizePx}, it, 0)
		item.SetWrap(true)
		row.Append(item, true)
		list.Append(row, false)
	}
	return list
}
