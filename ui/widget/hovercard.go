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

	content Widget
	body    *hoverCardBody
	// trigger and card report the pointer or focus on the trigger and
	// the pointer on the card.
	trigger, card bool
	timer         anim.Timer
	close         func()
}

// hoverCardBody is the card's content box: it tells the card while the
// pointer is on it.
type hoverCardBody struct {
	*Box
	hc *HoverCard
}

// hoverWithin keeps the card open while the pointer is on it.
func (b *hoverCardBody) hoverWithin(on bool) {
	b.hc.card = on
	b.hc.settle()
}

// NewHoverCard wraps trigger with a card showing content.
func NewHoverCard(trigger, content Widget) *HoverCard {
	h := &HoverCard{content: content}
	h.body = &hoverCardBody{Box: NewBox(Column, 0, 0), hc: h}
	h.body.AddClass("hovercard-content")
	h.body.Append(content, true)
	h.initComposite(h, trigger)
	h.boxed = true
	h.timer.Bind(h, h.due)
	return h
}

func (h *HoverCard) elementName() (Widget, string) { return h, "hovercard" }

// Open reports whether the card is showing.
func (h *HoverCard) Open() bool { return h.close != nil }

// hoverWithin tracks the pointer on the trigger.
func (h *HoverCard) hoverWithin(on bool) {
	h.trigger = on
	h.settle()
}

// FocusMoved implements FocusObserver: visible keyboard focus inside
// the trigger opens the card as the pointer does.
func (h *HoverCard) FocusMoved(_, to Widget) {
	h.trigger = inSubtree(to, h) && FocusVisible(to)
	h.settle()
}

// settle schedules the card toward what the pointer and focus ask: open
// after the open delay, closed after the close delay, nothing pending
// when it already is what they ask.
func (h *HoverCard) settle() {
	want := h.wanted()
	if want == h.Open() {
		h.timer.Stop()
		return
	}
	delay := hoverCardCloseDelay
	if want {
		delay = hoverCardOpenDelay
		if h.OnWanted != nil {
			h.OnWanted()
		}
	}
	h.timer.Restart(delay)
}

func (h *HoverCard) wanted() bool { return h.trigger || h.card }

func (h *HoverCard) due() {
	if h.wanted() {
		h.show()
		return
	}
	h.hide()
}

// show opens the card under the trigger.
func (h *HoverCard) show() {
	if h.Open() {
		return
	}
	h.close = OpenPopover(h, h, h.body, PopoverOptions{NoGrab: true, Gap: PopoverGap(), OnClosed: func() { h.close = nil }})
}

// hide closes the card.
func (h *HoverCard) hide() {
	if h.close != nil {
		h.close()
		h.close = nil
	}
}
