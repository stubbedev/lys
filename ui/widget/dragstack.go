package widget

import (
	"strconv"

	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/internal/sysfont"
)

// dragStackOffset is how far each card behind the front one shows,
// dragStackRing a card's border, and the count badge's inset from the
// front's corner, size, radius and text size, all at scale 1.
const (
	dragStackOffset = 4
	dragStackRing   = 1
	dragBadgeInset  = 2
	dragBadgeW      = 20
	dragBadgeH      = 18
	dragBadgeRadius = 9
	dragBadgeTextPx = 11
)

// dragStack is the drag icon of several items: the front item over two
// cards offset behind it, and a count badge on its corner.
type dragStack struct {
	node
	front Widget
	count string
}

// newDragStack stacks front for count items.
func newDragStack(front Widget, count int) *dragStack {
	return &dragStack{front: front, count: strconv.Itoa(count)}
}

// Measure is the front item's size plus the offset of the two cards.
func (s *dragStack) Measure(axis Axis, forSize int) Sizes {
	off := atScale(dragStackOffset)
	if forSize != Unknown {
		forSize = max(0, forSize-2*off)
	}
	return s.front.Measure(axis, forSize).grow(2 * off)
}

func (*dragStack) measuresBare() {}

// Arrange records the rect; Paint lays the front item out.
func (s *dragStack) Arrange(r render.Rect) { s.node.Arrange(r) }

// Paint draws the two cards, the front item over them, and the count.
// The front item is a live widget of its list: it is laid out at the
// stack's front for the paint and put back where it was.
func (s *dragStack) Paint(cv *render.Canvas) {
	th := Current()
	b := s.bounds
	off := th.Px(dragStackOffset)
	front := render.Rect{X: b.X, Y: b.Y, W: b.W - 2*off, H: b.H - 2*off}
	for i := 2; i >= 1; i-- {
		card := front
		card.X += i * off
		card.Y += i * off
		cv.RoundedRect(card, th.Radius, th.CardColor())
		cv.RoundedBorder(card, render.UniformCorners(th.Radius), render.UniformInsets(th.Px(dragStackRing)), th.Border)
	}
	cv.RoundedRect(front, th.Radius, th.CardColor())
	if n := nodeOf(s.front); n != nil {
		slot := n.slot
		ArrangeOwn(s.front, front)
		PaintChild(cv, s.front)
		ArrangeOwn(s.front, slot)
	}
	inset, bw := th.Px(dragBadgeInset), th.Px(dragBadgeW)
	badge := render.Rect{X: front.X + front.W - bw - inset, Y: front.Y + inset, W: bw, H: th.Px(dragBadgeH)}
	cv.RoundedRect(badge, th.Px(dragBadgeRadius), th.Accent)
	if face, err := sysfont.UI(); err == nil {
		face.DrawAligned(cv, s.count, badge, th.PxF(dragBadgeTextPx), th.OnAccent, render.AlignCenter)
	}
}

// HitTest is the stack's own: an icon takes no input.
func (s *dragStack) HitTest(p Point) Widget { return s.HitLeaf(s, p) }
