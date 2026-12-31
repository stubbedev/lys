package widget

import (
	"fmt"
	"slices"

	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/internal/style"
)

// eventMore says how many events a day has no room for, and shows them by
// its press. It is a view's own part: the view takes the pointer for it.
type eventMore struct {
	node
	deck  *eventDeck
	day   Date
	text  string
	press func(day Date)
}

// newEventMores returns what the days from first on say, which leave
// counts events out; a day leaving none out says nothing.
func newEventMores(deck *eventDeck, first Date, counts []int, press func(day Date)) []*eventMore {
	var mores []*eventMore
	for i, n := range counts {
		if n > 0 {
			text := fmt.Sprintf(TrN("%d more", "%d more", n), n)
			mores = append(mores, &eventMore{deck: deck, day: first.AddDays(i), text: text, press: press})
		}
	}
	return mores
}

// keepMores is now with those of was that say the same in their place, the
// others of was gone.
func keepMores(was, now []*eventMore) []*eventMore {
	for i, m := range now {
		if at := slices.IndexFunc(was, func(w *eventMore) bool { return w.day == m.day && w.text == m.text }); at >= 0 {
			now[i] = was[at]
		}
	}
	for _, m := range was {
		if !slices.Contains(now, m) {
			clearParents(m)
		}
	}
	return now
}

// moreAt is the one of mores on show at p, nil for none.
func moreAt(mores []*eventMore, p Point) *eventMore {
	i := slices.IndexFunc(mores, func(m *eventMore) bool { return m.Visible() && m.Bounds().Contains(p.X, p.Y) })
	if i < 0 {
		return nil
	}
	return mores[i]
}

// Measure implements Widget: the view gives it a line of its events.
func (m *eventMore) Measure(axis Axis, forSize int) Sizes {
	if sz, ok := m.measureHit(axis, forSize); ok {
		return sz
	}
	return m.measureStore(axis, forSize, FixedSizes(0))
}

// Paint implements Widget.
func (m *eventMore) Paint(cv *render.Canvas) {
	v, box := m.style(m), m.bounds
	paintBoxBehind(cv, v, box, radiusOr(v, 0), borderOf(v), pickc(0, v, style.PropBackgroundColor, 0))
	box.X += atScale(eventPadX)
	box.W -= atScale(eventPadX)
	small := m.deck.detailText()
	face, px := styledText(small.Font, small.Px, v)
	text := render.EllipsizeText(face, m.text, EllipsizeEnd, float64(box.W), px)
	face.DrawAligned(cv, text, box, px, pickc(0, v, style.PropColor, Current().TextMuted), render.AlignStart)
}

func (m *eventMore) ownInk() (Widget, render.Insets, bool) { return m, render.Insets{}, true }

// HitTest implements Widget: the view takes the pointer.
func (*eventMore) HitTest(Point) Widget { return nil }

func (m *eventMore) elementName() (Widget, string) { return m, "more" }

// Role implements Roleer.
func (*eventMore) Role() Role { return RoleButton }

func (m *eventMore) a11yName() string { return m.text }

func (m *eventMore) a11yDescription() string { return m.deck.longDate(m.day) }

// AccessibleActivate implements AccessibleActivator.
func (m *eventMore) AccessibleActivate() { m.press(m.day) }
