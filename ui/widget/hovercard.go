package widget

import (
	"time"

	"github.com/stubbedev/lys/ui/anim"
)

// The hover card's delays.
const (
	hoverCardOpenDelay  = 700 * time.Millisecond
	hoverCardCloseDelay = 300 * time.Millisecond
)

// HoverCard previews content beside a trigger: resting the pointer on
// the trigger opens the card after a delay, and it stays open while the
// pointer is on the trigger or the card, closing a moment after it
// leaves both. Keyboard focus on the trigger opens it the same way. The
// card takes no input grab: what the user points at keeps the keyboard.
// It styles as the `hovercard` element; the card's content as a
// .hovercard-content box.
type HoverCard struct {
	composite
	// OnWanted, unless it is nil, runs as the pointer or the keyboard comes to
	// the trigger, before the card opens: content that is asked for is there by
	// then.
	OnWanted func()

	card *FloatingCard
}

// NewHoverCard wraps trigger with a card showing content.
func NewHoverCard(trigger, content Widget) *HoverCard {
	h := &HoverCard{}
	h.initComposite(h, trigger)
	h.boxed = true
	h.card = NewFloatingCard(h, content)
	h.card.wanting = func() {
		if h.OnWanted != nil {
			h.OnWanted()
		}
	}
	return h
}

func (h *HoverCard) elementName() (Widget, string) { return h, "hovercard" }

// Open reports whether the card is showing.
func (h *HoverCard) Open() bool { return h.card.Showing() }

// hoverWithin tracks the pointer on the trigger.
func (h *HoverCard) hoverWithin(on bool) { h.rest(on) }

// FocusMoved implements FocusObserver: visible keyboard focus inside
// the trigger opens the card as the pointer does.
func (h *HoverCard) FocusMoved(_, to Widget) { h.rest(inSubtree(to, h) && FocusVisible(to)) }

func (h *HoverCard) rest(on bool) {
	if on {
		h.card.Rest(h)
		return
	}
	h.card.Leave()
}

// FloatingCard is the card of a HoverCard over something that is no widget to
// wrap: a word of a text, a row that is drawn again as others. Whoever draws
// that says when the pointer comes to it and leaves it.
type FloatingCard struct {
	from Widget
	over Boundser
	body *hoverCardBody
	// wanting, unless it is nil, runs as the card is first wanted.
	wanting func()
	// rests and within report the pointer on what the card is over and on the
	// card, and held that the keyboard opened it, which only closing it ends.
	rests, within, held bool
	timer               anim.Timer
	close               func()
}

// hoverCardBody is the card's content box: it tells the card while the
// pointer is on it.
type hoverCardBody struct {
	*Box
	card *FloatingCard
}

// hoverWithin keeps the card open while the pointer is on it.
func (b *hoverCardBody) hoverWithin(on bool) {
	b.card.within = on
	b.card.settle()
}

// NewFloatingCard is a card showing content, not open yet, in the tree of from.
func NewFloatingCard(from, content Widget) *FloatingCard {
	f := &FloatingCard{from: from}
	f.body = &hoverCardBody{Box: NewBox(Column, 0, 0), card: f}
	f.body.AddClass("hovercard-content")
	f.body.Append(content, true)
	f.timer.Bind(from.styleNode(), f.due)
	return f
}

// Showing reports whether the card is open.
func (f *FloatingCard) Showing() bool { return f.close != nil }

// Rest says that the pointer came to over: the card opens beside it once it
// rested there.
func (f *FloatingCard) Rest(over Boundser) {
	f.over, f.rests = over, true
	f.settle()
}

// Leave says that the pointer left what it rested on: the card closes a moment
// later, unless the pointer is on the card by then or the keyboard opened it.
func (f *FloatingCard) Leave() {
	f.rests = false
	f.settle()
}

// Open opens the card beside over at once, with the keyboard in it at focus,
// until Escape or a press elsewhere closes it.
func (f *FloatingCard) Open(over Boundser, focus Widget) {
	f.Close()
	f.over, f.held = over, true
	f.show(PopoverOptions{Focus: focus})
}

// Close closes the card and forgets what it was over.
func (f *FloatingCard) Close() {
	f.timer.Stop()
	f.hide()
	f.rests, f.within, f.held = false, false, false
}

// settle schedules the card toward what the pointer and focus ask: open
// after the open delay, closed after the close delay, nothing pending
// when it already is what they ask.
func (f *FloatingCard) settle() {
	want := f.wanted()
	if want == f.Showing() {
		f.timer.Stop()
		return
	}
	delay := hoverCardCloseDelay
	if want {
		delay = hoverCardOpenDelay
		if f.wanting != nil {
			f.wanting()
		}
	}
	f.timer.Restart(delay)
}

func (f *FloatingCard) wanted() bool { return f.rests || f.within || f.held }

func (f *FloatingCard) due() {
	if f.wanted() {
		f.show(PopoverOptions{NoGrab: true})
		return
	}
	f.hide()
}

// show opens the card under what it is over.
func (f *FloatingCard) show(opts PopoverOptions) {
	if f.Showing() {
		return
	}
	opts.Gap, opts.OnClosed = PopoverGap(), func() { f.close, f.held = nil, false }
	f.close = OpenPopover(f.from, f.over, f.body, opts)
}

// hide closes the card.
func (f *FloatingCard) hide() {
	if f.close != nil {
		f.close()
		f.close = nil
	}
}
