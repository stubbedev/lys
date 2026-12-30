package client

import (
	"context"
	"errors"
	"slices"
	"strings"
	"unicode"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/desk"
	"github.com/stubbedev/lys/agents/internal/client/locale"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/styling"
	"github.com/stubbedev/lys/desktop/tokens"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

const (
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
	root *askCard
	// answers are the controls that answer.
	answers []control
	// yes and no answer by a key while the card itself has the keyboard, nil
	// for a question that takes more than that, and hints name the two keys.
	yes, no func()
	hints   []*widget.Label
	// ready reports whether the answers can be given, nil for always.
	ready func() bool
	send  *widget.Button
	// hidden is where a password is typed, nil for a question without one. What
	// is typed for it goes nowhere else.
	hidden *widget.Entry
	// holds is what in the card has the keyboard, nil when nothing has.
	holds widget.Widget
}

// askCard is the plate of a question. It takes the keyboard as a whole, so that
// a key answers without looking for a button first.
type askCard struct {
	*widget.Box
	k *asks
}

// Role implements widget.Roleer: a question is told as it comes.
func (*askCard) Role() widget.Role { return widget.RoleAlert }

// KeyAction implements widget.KeyActionHandler.
func (*askCard) KeyAction(widget.KeyAction, widget.Mods) {}

// InterceptKey implements widget.KeyInterceptor.
func (a *askCard) InterceptKey(target widget.Widget, key widget.KeyAction, mods widget.Mods) bool {
	of := a.k.shown
	switch {
	case of == nil || of.root != a || mods != 0:
		return false
	case key == widget.KeyEnter && target == widget.Widget(a) && of.yes != nil:
		of.yes()
		return true
	case key == widget.KeyDismiss && !widget.Editable(target) && of.no != nil:
		of.no()
		return true
	}
	return false
}

// InsertRune implements widget.RuneHandler: what is typed is meant for the
// field, which comes back for it, unless a password is asked for.
func (a *askCard) InsertRune(r rune) {
	if of := a.k.shown; of != nil && of.hidden != nil {
		if a.k.settled && !a.k.sending {
			of.hidden.InsertRune(r)
			a.k.c.focus(of.hidden)
		}
		return
	}
	if unicode.IsSpace(r) {
		return
	}
	w := a.k.c.page.talk.composer
	w.field.InsertRune(r)
	a.k.c.focus(w.field)
}

// asks is what waits for the user in the session, one question at a time. It
// stands where the field is, and over it while something is written there.
type asks struct {
	c     *Client
	root  *widget.Box
	more  *widget.Label
	shown *card
	// settled is that the card has stood long enough to be answered, and
	// sending that it was.
	settled, sending bool
	settle           func()
}

func newAsks(c *Client) *asks {
	cfg := c.cfg
	k := &asks{c: c, root: widget.NewBox(widget.Column, cfg.Space(tokens.SpaceXS), 0)}
	k.root.SetVisible(false)
	k.more = c.label(styling.Caption, "", css.Caption, css.DimLabel)
	return k
}

// show shows what waits in a session, nil for none. A question that is still
// asked stays, whatever else is, and none comes before the projects are known
// that it speaks of.
func (k *asks) show(now *agentsapi.View) {
	if now == nil {
		k.turnTo(nil)
		return
	}
	if !k.c.read {
		k.c.whenRead(func() { k.show(k.c.page.talk.shown) })
		return
	}
	waiting := now.Asked()
	if len(waiting) == 0 {
		k.turnTo(nil)
		return
	}
	if k.shown == nil || !slices.Contains(waiting, k.shown.id) {
		switch {
		case len(now.Approvals) > 0:
			k.turnTo(k.approvalCard(now, now.Approvals[0]))
		case len(now.Forms) > 0:
			k.turnTo(k.formCard(now.Session.ID, now.Forms[0]))
		default:
			k.turnTo(k.secretCard(now.Session.ID, now.Secrets[0]))
		}
	}
	k.more.SetText(locale.T().Get("agents-more-asked", i18n.Int("count", int64(len(waiting)-1))))
	k.more.SetVisible(len(waiting) > 1)
}

func (k *asks) turnTo(next *card) {
	if next == nil && k.shown == nil {
		return
	}
	if k.settle != nil {
		k.settle()
		k.settle = nil
	}
	held := k.holds()
	if held && k.shown.hidden != nil && !k.sending {
		k.c.focus(nil)
		held = false
	}
	k.shown, k.settled, k.sending = next, false, false
	k.root.Clear()
	k.root.SetVisible(next != nil)
	w := k.c.page.talk.composer
	if next == nil {
		w.weigh()
		if held {
			k.c.focus(w.field)
		}
		return
	}
	next.root.SetOnFocusChanged(next.held(next.root))
	for _, one := range next.answers {
		one.SetOnFocusChanged(next.held(one))
	}
	k.root.Append(next.root, false)
	k.root.Append(k.more, false)
	k.enable()
	w.weigh()
	if held {
		k.goOn()
	}
	k.settle = k.c.cfg.Host.After(desk.SettleTime, func() {
		if k.shown == next {
			k.settled = true
			k.enable()
			if next.hidden != nil && next.holds == widget.Widget(next.root) {
				k.takeKeyboard()
			}
		}
	})
}

// held keeps that w has the keyboard, or no longer.
func (d *card) held(w widget.Widget) func(focused bool) {
	return func(focused bool) {
		if focused {
			d.holds = w
		} else if d.holds == w {
			d.holds = nil
		}
	}
}

func (k *asks) holds() bool { return k.shown != nil && k.shown.holds != nil }

// goOn has the keyboard where the user goes on: in the field while something is
// written there, else in the question.
func (k *asks) goOn() {
	if w := k.c.page.talk.composer; w.frame.Visible() {
		k.c.focus(w.field)
		return
	}
	k.takeKeyboard()
}

// inPlace has the keys that answer shown while the question stands where the
// field is, which is when it has the keyboard.
func (k *asks) inPlace(on bool) {
	if k.shown != nil {
		for _, hint := range k.shown.hints {
			hint.SetVisible(on)
		}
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

// takeKeyboard has the keyboard in the question.
func (k *asks) takeKeyboard() {
	switch {
	case k.shown == nil:
	case k.shown.hidden != nil && k.settled && !k.sending:
		k.c.focus(k.shown.hidden)
	default:
		k.c.focus(k.shown.root)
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
	if k.holds() {
		k.goOn()
	}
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
func (k *asks) cardBox(icon, heading string, by []string) *askCard {
	c, cfg := k.c, k.c.cfg
	box := &askCard{Box: widget.NewBox(widget.Column, cfg.Space(tokens.SpaceMD), cfg.Space(tokens.SpaceMD)), k: k}
	box.AddClass("agents-ask")
	box.SetAccessibleName(strings.Join(append([]string{heading}, by...), ". "))
	said := widget.NewBox(widget.Column, cfg.Space(tokens.Space2XS), 0)
	head := widget.NewBox(widget.Row, cfg.Space(tokens.SpaceSM), 0)
	head.AppendAligned(cfg.Icon(icon), false, widget.AlignCenter)
	head.AppendAligned(c.paragraph(styling.Body, heading, css.Heading), true, widget.AlignCenter)
	said.Append(head, false)
	for _, line := range by {
		said.Append(c.paragraph(styling.Caption, line, css.Caption, css.DimLabel), false)
	}
	box.Append(said, false)
	return box
}
