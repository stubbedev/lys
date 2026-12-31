package widget

import (
	"math"
	"time"

	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/xcursor"
	"github.com/stubbedev/lys/ui/anim"
	"github.com/stubbedev/lys/ui/internal/style"
)

const (
	// expanderDuration is the reveal/collapse tween length.
	expanderDuration = 180 * time.Millisecond
	// headerPadX/headerPadY inset the header row's content at scale 1.
	headerPadX = 8
	headerPadY = 5
	// chevronSize is the rotate glyph's box; headerGap spaces the
	// title from it; both at scale 1.
	chevronSize = 12
	headerGap   = 6
	// bodyPadX insets the child from the expander's sides at scale 1.
	bodyPadX = 2
)

// Expander is a collapsible section: a header row (the title, and a
// chevron at the end turning from down to up) toggles the child beneath
// it. Toggling animates the height over the animation clock, with the
// chevron turning on the same progress, and the open state is
// remembered — a collapsed expander reopens to where it was, and state
// survives being hidden by a parent. Children exposes the child only
// while open, so focus traversal never lands inside a closed section.
type Expander struct {
	hoverAt Point
	node
	last   arrangement
	face   render.Font
	title  string
	sizePx float64
	child  Widget
	open   bool
	// progress is the reveal fraction: 0 closed, 1 open, animated
	// between on toggle. The painted height and the chevron angle hang
	// off it.
	progress float64
	cancel   anim.Cancel
	shown    quantum[expanderFrame]
	hovered  bool
	// titleNode and arrow are the header's style nodes (`expander >
	// title`, `title > arrow`): the title's color paints the caption,
	// the arrow's the chevron.
	titleNode stylePart
	arrow     stylePart
	// childRect is where the last Arrange put the child, the clip the
	// painter reveals through.
	childRect render.Rect

	// OnToggled fires after every open-state change, including
	// programmatic ones.
	OnToggled func(open bool)
}

// NewExpander returns a collapsed section titled title wrapping child,
// painted with face at the theme's text size. Face may be a
// render.Chain for mixed-script fallback. A nil face panics here (see
// requireFace) instead of failing later, in shaping.
func NewExpander(face render.Font, title string, child Widget) *Expander {
	e := &Expander{face: requireFace("widget.NewExpander", face), title: title, sizePx: Current().TextSize, child: child}
	e.titleNode.SetElement("title")
	e.arrow.SetElement("arrow")
	setParents(e, &e.titleNode)
	setParents(&e.titleNode, &e.arrow)
	e.SetAccessibleExpansion(ExpansionCollapsed)
	return e
}

// appendStyleKids is the title and the child, open or not (styleKids):
// a collapsed child keeps its cascade, so a restyle reaches it before
// it opens.
func (e *Expander) appendStyleKids(buf []Widget) []Widget {
	buf = append(buf, &e.titleNode)
	if e.child != nil {
		buf = append(buf, e.child)
	}
	return buf
}

// Open reports the toggle state (the settled layout, not the animated
// progress).
func (e *Expander) Open() bool { return e.open }

// SetTitle replaces the header text.
func (e *Expander) SetTitle(title string) {
	if e.title == title {
		return
	}
	e.title = title
	e.InvalidateLayout()
}

// Title returns the header text.
func (e *Expander) Title() string { return e.title }

// SetOpen opens or closes the section, animating the height. Fires
// OnToggled when the state flipped.
func (e *Expander) SetOpen(open bool) {
	if open == e.open {
		return
	}
	e.open = open
	e.SetAccessibleExpansion(ExpansionOf(open))
	if e.OnToggled != nil {
		e.OnToggled(open)
	}
	e.animate()
}

// Toggle flips the open state.
func (e *Expander) Toggle() { e.SetOpen(!e.open) }

// Children exposes the child only while open, so keyboard traversal
// and tree walks skip a closed section's content.
func (e *Expander) Children() []Widget {
	if e.open && e.child != nil {
		return []Widget{e.child}
	}
	return nil
}

// AppendChildren appends the open expander's child, matching Children.
func (e *Expander) AppendChildren(buf []Widget) []Widget {
	if e.open && e.child != nil {
		return append(buf, e.child)
	}
	return buf
}

// SetEnabled turns the expander and its content on or off through the
// per-query enable walk, like Box.
func (e *Expander) SetEnabled(enabled bool) {
	if e.turnEnabled(enabled) {
		invalidateTree(e)
	}
}

// animate moves progress toward the open state over expanderDuration.
// A hidden expander — nothing arranged — settles instantly and
// schedules no timer: nothing animates while hidden.
func (e *Expander) animate() {
	if e.cancel != nil {
		e.cancel()
		e.cancel = nil
	}
	if e.progress == e.target() {
		e.InvalidateLayout()
		return
	}
	if e.bounds.Empty() {
		e.progress = e.target()
		e.InvalidateLayout()
		return
	}
	from := e.progress
	e.shown.shown = e.frame()
	e.cancel = anim.Play(e, anim.Animate(expanderDuration, func(t float64) {
		if t >= 1 {
			e.progress = e.target() // the landing lands exactly
		} else {
			e.progress = from + float64((e.target()-from)*t)
		}
		e.settleFrame()
	}))
}

type expanderFrame struct {
	body    Sizes
	chevron chevronPoints
}

func (e *Expander) frame() expanderFrame {
	f := expanderFrame{chevron: e.chevron()}
	if e.child != nil {
		f.body = e.shownBody(measureChild(e, e.child, Column, max(0, e.bounds.W-2*atScale(bodyPadX))))
	}
	return f
}

func (e *Expander) settleFrame() {
	was := e.shown.shown
	if !e.shown.moved(e.frame()) {
		return
	}
	if e.shown.shown.body != was.body {
		e.InvalidateLayout()
		return
	}
	e.repaintRect(was.chevron.ink().Union(e.shown.shown.chevron.ink()))
}

func (e *Expander) shownBody(body Sizes) Sizes {
	shown := func(n int) int { return int(float64(float64(n)*e.progress) + 0.5) }
	return Sizes{Min: shown(body.Min), Nat: shown(body.Nat)}
}

func (e *Expander) chevron() chevronPoints {
	head := e.headerRect()
	th := lengths()
	size := th.Px(chevronSize)
	cx := head.X + head.W - th.Px(headerPadX) - size/2
	cy := head.Y + head.H/2
	return chevronAt(cx, cy, size/3, math.Pi/2+float64(math.Pi*math01(e.progress)))
}

// target is the progress the open state asks for.
func (e *Expander) target() float64 {
	if e.open {
		return 1
	}
	return 0
}

// Arrange records the rect, positions the child under the header at
// the animated height, and stops the reveal cold when the expander
// went off screen (a hidden widget holds no timer; the state keeps
// whatever it reached).
func (e *Expander) Arrange(r render.Rect) {
	if e.last.holds(e, r) {
		return
	}
	defer e.last.begin(&e.node, r).end()
	e.node.Arrange(r)
	if r.Empty() {
		if e.cancel != nil {
			e.cancel()
			e.cancel = nil
		}
		e.childRect = render.Rect{}
		e.arrangeChild(r)
		return
	}
	e.arrangeChild(r)
}

// arrangeChild places the child in the revealed strip below the
// header, or off-tree when nothing is revealed.
func (e *Expander) arrangeChild(r render.Rect) {
	if e.child == nil {
		return
	}
	h := e.bodyH(r)
	if h <= 0 {
		arrangeGone(e.child)
		e.childRect = render.Rect{}
		return
	}
	e.childRect = render.Rect{
		X: r.X + atScale(bodyPadX),
		Y: r.Y + e.headerH(),
		W: max(0, r.W-2*atScale(bodyPadX)),
		H: h,
	}
	setParents(e, e.child)
	arrangeChild(e.child, e.childRect)
}

func (e *Expander) damageClip() (render.Rect, bool, bool) { return e.childRect, true, false }

// headerH is the header row's height.
func (e *Expander) headerH() int {
	if e.face == nil {
		return 2 * atScale(headerPadY)
	}
	return e.face.Shape("lg", e.sizePx).LineHeight() + 2*atScale(headerPadY)
}

// bodyH maps the animated progress onto pixels of child height.
func (e *Expander) bodyH(r render.Rect) int {
	if e.child == nil || e.progress <= 0 {
		return 0
	}
	nat := measureChild(e, e.child, Column, max(0, r.W-2*atScale(bodyPadX))).Nat
	return min(max(0, r.H-e.headerH()), int(float64(float64(nat)*e.progress)+0.5))
}

// headerRect is the clickable strip.
func (e *Expander) headerRect() render.Rect {
	return render.Rect{X: e.bounds.X, Y: e.bounds.Y, W: e.bounds.W, H: min(e.bounds.H, e.headerH())}
}

// Measure reports the header plus the revealed fraction of the child.
func (e *Expander) Measure(axis Axis, forSize int) Sizes {
	if sz, ok := e.measureHit(axis, forSize); ok {
		return sz
	}
	if axis == Row {
		head := 2*atScale(headerPadX) + atScale(chevronSize) + atScale(headerGap)
		if e.face != nil {
			head += int(e.face.Shape(e.title, e.sizePx).Advance() + 0.5)
		}
		req := FixedSizes(head)
		if e.child != nil {
			req = req.widest(measureChild(e, e.child, Row, Unknown).grow(2 * atScale(bodyPadX)))
		}
		return e.measureStore(axis, forSize, req)
	}
	req := FixedSizes(e.headerH())
	if e.child != nil {
		width := forSize
		if width != Unknown {
			width = max(0, width-2*atScale(bodyPadX))
		}
		req = req.plus(e.shownBody(measureChild(e, e.child, Column, width)))
	}
	return e.measureStore(axis, forSize, req)
}

// Paint draws the header — hover shade, title, chevron at the reveal
// angle — then the child, clipped to the revealed strip.
func (e *Expander) Paint(cv *render.Canvas) {
	th := Current()
	head := e.headerRect()
	if head.Empty() {
		return
	}
	if e.hovered {
		cv.RoundedRect(head, th.Radius, th.SurfaceHover)
	}
	av := e.arrow.style(&e.arrow)
	strokeChevronAt(cv, e.chevron(), pickc(0, av, style.PropColor, th.TextMuted))
	if e.face != nil {
		sh := e.face.Shape(e.title, e.sizePx)
		baseline := head.Y + (head.H-sh.LineHeight())/2 + int(sh.Ascent()+0.5)
		col := th.Text
		if e.title == "" {
			col = th.TextMuted
		}
		col = pickc(0, e.titleNode.style(&e.titleNode), style.PropColor, col)
		e.face.Draw(cv, sh, head.X+atScale(headerPadX), baseline, col)
	}
	if e.progress > 0 && e.child != nil && !e.childRect.Empty() {
		prev := cv.PushClip(e.childRect)
		PaintChild(cv, e.child)
		cv.PopClip(prev)
	}
}

// HitTest resolves the header into the expander (clicks toggle) and
// otherwise delegates to the revealed child.
func (e *Expander) HitTest(p Point) Widget {
	if !e.bounds.Contains(p.X, p.Y) {
		return nil
	}
	if e.headerRect().Contains(p.X, p.Y) {
		return e
	}
	if e.progress > 0 && e.child != nil {
		if hit := HitChild(e.child, p); hit != nil {
			return hit
		}
	}
	return e
}

// ClickAt toggles when the release landed on the header.
func (e *Expander) ClickAt(p Point) {
	if e.headerRect().Contains(p.X, p.Y) {
		e.Toggle()
	}
}

// SetHovered implements HoverSetter; the header shade repaints.
func (e *Expander) SetHovered(on bool) {
	if e.hovered == on {
		return
	}
	e.hovered = on
	e.invalidateStyle()
}

// KeyAction implements KeyActionHandler: Enter toggles when focused,
// which makes the section reachable and operable by keyboard only.
func (e *Expander) KeyAction(a KeyAction, _ Mods) {
	if a == KeyEnter {
		e.Toggle()
	}
}

// InsertRune implements RuneHandler: Space toggles, the other half of
// the GTK activation pair.
func (e *Expander) InsertRune(r rune) {
	if r == ' ' {
		e.Toggle()
	}
}

// HoverMove tracks the pointer for CursorName.
func (e *Expander) HoverMove(p Point) { e.hoverAt = p }

// CursorName is the hand over the header, the part a click toggles.
func (e *Expander) CursorName() string {
	if e.headerRect().Contains(e.hoverAt.X, e.hoverAt.Y) {
		return xcursor.ShapePointer
	}
	return ""
}

func (e *Expander) hoverState() style.State { return stateIf(e.hovered, style.Hover) }

func (e *Expander) elementName() (Widget, string) { return e, "expander" }
