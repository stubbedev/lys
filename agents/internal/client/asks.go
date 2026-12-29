package client

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/internal/client/locale"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/styling"
	"github.com/stubbedev/lys/desktop/tokens"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

const (
	// settleTime is how long a question cannot be answered after it came, so
	// that a press that was meant for what stood there before does not.
	settleTime = 700 * time.Millisecond
	// askedH is the tallest that what is asked about shows, in pixels at scale
	// 1.
	askedH = 280
)

// control is a widget that answers.
type control interface {
	widget.Widget
	SetEnabled(on bool)
	SetOnFocusChanged(fn func(focused bool))
}

// card is one question to the user as it shows.
type card struct {
	id   agentsapi.AskID
	root widget.Widget
	// answers are the controls that answer, and first the one that the
	// keyboard goes to when the user asks for it: none that allows anything.
	answers []control
	first   control
	// ready reports whether the answers can be given, nil for always.
	ready func() bool
	send  *widget.Button
	// holds is the answer that has the keyboard, nil when none has.
	holds control
}

// asks is what waits for the user in the session, one question at a time over
// the field. None takes the keyboard by itself.
type asks struct {
	c     *Client
	root  *widget.Box
	more  *widget.Label
	shown *card
	// settled is that the card has stood long enough to be answered, and
	// sending that it was.
	settled, sending bool
	// wanted is that the keyboard goes to the card once it is settled.
	wanted bool
	settle func()
}

func newAsks(c *Client) *asks {
	cfg := c.cfg
	k := &asks{c: c, root: widget.NewBox(widget.Column, cfg.Space(tokens.SpaceXS), 0)}
	side := cfg.Space(tokens.SpaceLG)
	k.root.SetPadding(render.Insets{Left: side, Right: side, Top: cfg.Space(tokens.SpaceXS)})
	k.root.SetVisible(false)
	k.more = c.label(styling.Caption, "", css.Caption, css.DimLabel)
	return k
}

// show shows what waits in a session, nil for none. A question that is still
// asked stays, whatever else is.
func (k *asks) show(now *agentsapi.View) {
	if now == nil {
		k.turnTo(nil)
		return
	}
	waiting := len(now.Approvals) + len(now.Forms)
	if waiting == 0 {
		k.turnTo(nil)
		return
	}
	if k.shown == nil || !k.asked(now) {
		if len(now.Approvals) > 0 {
			k.turnTo(k.approvalCard(now, now.Approvals[0]))
		} else {
			k.turnTo(k.formCard(now.Session.ID, now.Forms[0]))
		}
	}
	k.more.SetText(locale.T().Get("agents-more-asked", i18n.Int("count", int64(waiting-1))))
	k.more.SetVisible(waiting > 1)
}

func (k *asks) asked(now *agentsapi.View) bool {
	return slices.ContainsFunc(now.Approvals, func(a agentsapi.Approval) bool { return a.ID == k.shown.id }) ||
		slices.ContainsFunc(now.Forms, func(f agentsapi.Form) bool { return f.ID == k.shown.id })
}

func (k *asks) turnTo(next *card) {
	if next == nil && k.shown == nil {
		return
	}
	if k.settle != nil {
		k.settle()
		k.settle = nil
	}
	k.leave()
	k.shown, k.settled, k.sending, k.wanted = next, false, false, false
	k.root.Clear()
	k.root.SetVisible(next != nil)
	if next == nil {
		return
	}
	for _, w := range next.answers {
		w.SetOnFocusChanged(func(focused bool) {
			if focused {
				next.holds = w
			} else if next.holds == w {
				next.holds = nil
			}
		})
	}
	k.root.Append(next.root, false)
	k.root.Append(k.more, false)
	k.enable()
	k.settle = k.c.cfg.Host.After(settleTime, func() {
		if k.shown != next {
			return
		}
		k.settled = true
		k.enable()
		if k.wanted {
			k.takeKeyboard()
		}
	})
}

// leave gives the keyboard back to the field.
func (k *asks) leave() {
	if k.shown != nil && k.shown.holds != nil {
		k.c.focus(k.c.page.talk.composer.field)
	}
}

func (k *asks) enable() {
	on := k.settled && !k.sending
	for _, w := range k.shown.answers {
		w.SetEnabled(on)
	}
	if k.shown.ready != nil {
		k.shown.send.SetEnabled(on && k.shown.ready())
	}
}

// takeKeyboard has the keyboard in the question, on what allows nothing.
func (k *asks) takeKeyboard() {
	if k.shown == nil {
		return
	}
	if k.wanted = !k.settled; !k.wanted {
		k.c.focus(k.shown.first)
	}
}

// answer sends an answer to the card that shows. Somebody else may have been
// first, whose answer then counts.
func (k *asks) answer(send func(ctx context.Context) (agentsapi.None, error)) {
	if !k.settled || k.sending {
		return
	}
	k.sending = true
	of := k.shown
	k.leave()
	k.enable()
	ask(k.c, send, func(_ agentsapi.None, err error) {
		if err == nil || errors.Is(err, agentsapi.ErrAnswered) {
			return
		}
		k.c.failed("agents-answer-failed", err, func() {
			if k.shown == of {
				k.answer(send)
			}
		})
		if k.shown == of {
			k.sending = false
			k.enable()
		}
	})
}

// cardBox is a card under its heading, with who asks when that is not the
// session itself.
func (k *asks) cardBox(heading string, by []string) *widget.Box {
	c, cfg := k.c, k.c.cfg
	box := widget.NewBox(widget.Column, cfg.Space(tokens.SpaceSM), cfg.Space(tokens.SpaceMD))
	box.AddClass("agents-ask")
	box.SetAccessibleName(strings.Join(append([]string{heading}, by...), ". "))
	box.Append(c.paragraph(styling.Body, heading, css.Heading), false)
	for _, line := range by {
		box.Append(c.paragraph(styling.Caption, line, css.Caption, css.DimLabel), false)
	}
	return box
}

func askedBy(by *agentsapi.Asker, peer *agentsapi.Peer) []string {
	t := locale.T()
	var out []string
	if by != nil {
		out = append(out, t.Get("agents-asked-by", i18n.Str("agent", by.Title)))
	}
	if peer != nil {
		out = append(out, t.Get("agents-asked-for", i18n.Str("session", peer.Title)))
	}
	return out
}

// buttons is a row of buttons that wraps where there is no room.
func (k *asks) buttons(all ...control) *widget.FlowBox {
	gap := k.c.cfg.Space(tokens.SpaceSM)
	row := widget.NewWrapBox(gap, gap, widget.JustifyStart)
	for _, b := range all {
		row.Append(b)
	}
	return row
}
