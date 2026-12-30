package client

import (
	"context"
	"errors"
	"math"
	"slices"
	"strings"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/internal/client/locale"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/shell/attach"
	"github.com/stubbedev/lys/desktop/shell/keymap"
	"github.com/stubbedev/lys/desktop/shell/widgets"
	"github.com/stubbedev/lys/desktop/styling"
	"github.com/stubbedev/lys/desktop/tokens"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

const (
	// fieldH is the tallest the field grows, in pixels at scale 1.
	fieldH = 200
	// squarePx is the side of the square that stands for stopping, in pixels at
	// scale 1.
	squarePx = 10
	// narrowW is the widest, in pixels at scale 1, that the line under the field
	// is without room for the word of the effort, and tightW for that of when it
	// asks.
	narrowW, tightW = 460, 380
	// noModelMessage says that there is no model to talk to.
	noModelMessage = "agents-no-model"
)

// draft is a prompt that is written.
type draft struct {
	text  string
	files []agentsapi.File
}

func (d draft) empty() bool { return strings.TrimSpace(d.text) == "" && len(d.files) == 0 }

// before is d with next after it.
func (d draft) before(next draft) draft {
	if strings.TrimSpace(d.text) == "" {
		d.text = next.text
	} else if strings.TrimSpace(next.text) != "" {
		d.text += "\n\n" + next.text
	}
	d.files = slices.Concat(d.files, next.files)
	return d
}

// composer is where the next prompt of a session is written.
type composer struct {
	c    *Client
	root *widget.Box
	// frame is the field with what belongs to the prompt.
	frame   *widget.Box
	field   *field
	offers  *offers
	files   *attached
	choice  *choice
	queue   *widget.Box
	problem *widget.Label
	halt    *widget.Button
	send    *widget.Button
	trust   *trusting
	spent   *spent
	// over is what else is told over the field, unless something is asked.
	over *widget.Box
	// held is that the field has the keyboard.
	held bool

	// shown is the session that is written to as it stands, nil until it is
	// known.
	shown   *agentsapi.View
	session agentsapi.SessionID
	// drafts are what was written in the sessions that were left, and waiting
	// what was sent with files, which the service does not give back.
	drafts  map[agentsapi.SessionID]draft
	waiting map[agentsapi.SessionID][]draft
	sending bool
	// moves is that what is written goes along to the session that is turned to.
	moves bool
}

func newComposer(c *Client) *composer {
	t, cfg := locale.T(), c.cfg
	w := &composer{c: c, drafts: map[agentsapi.SessionID]draft{}, waiting: map[agentsapi.SessionID][]draft{}}
	w.field = &field{Field: &attach.Field{TextArea: widget.NewTextArea(cfg.Face(styling.Body), 0), Take: w.take}, w: w}
	w.field.AddClass("agents-field")
	w.field.SetAccessibleName(t.Get("agents-field"))
	w.field.OnChanged = w.changed
	w.field.SetOnFocusChanged(func(focused bool) { w.held = focused })
	scroll := widget.NewScroll(w.field)
	scroll.VerticalOnly, scroll.FillX, scroll.ShowBars, scroll.Overlay = true, true, true, true
	scroll.SetMaxContentHeight(cfg.Px(fieldH))
	w.offers, w.files, w.choice = newOffers(w), newAttached(w), newChoice(w)
	w.trust, w.spent = newTrusting(c), newSpent(c)

	w.problem = c.paragraph(styling.Caption, "", css.Caption, css.Error)
	w.problem.SetVisible(false)
	w.queue = widget.NewBox(widget.Column, cfg.Space(tokens.SpaceXS), 0)
	w.queue.AddClass("agents-queue")
	w.queue.SetVisible(false)

	square := widget.NewBox(widget.Row, 0, 0)
	square.SetSizeRequest(cfg.Px(squarePx), cfg.Px(squarePx))
	square.AddClass("agents-square")
	w.halt = w.round(stopAction, widgets.Center(square), w.stop)
	w.halt.AddClass("agents-halt")
	w.halt.SetVisible(false)
	w.send = w.round(sendAction, cfg.Icon(sendAction.Icon), w.submit)

	line := widget.NewBox(widget.Row, cfg.Space(tokens.SpaceXS), 0)
	line.AppendAligned(keymap.MenuButton(cfg.Metrics, symbolic.Plus, t.Get("agents-add"), keymap.ItemsAt(t, c, addActions)), false, widget.AlignCenter)
	line.AppendAligned(w.choice.approvals, false, widget.AlignCenter)
	line.Append(widget.NewBox(widget.Row, 0, 0), true)
	line.AppendAligned(w.spent.button, false, widget.AlignCenter)
	line.AppendAligned(w.choice.root, false, widget.AlignCenter)
	line.AppendAligned(w.halt, false, widget.AlignCenter)
	line.AppendAligned(w.send, false, widget.AlignCenter)
	w.frame = widget.NewBox(widget.Column, cfg.Space(tokens.SpaceSM), 0)
	w.frame.AddClass("agents-composer")
	pad := cfg.Space(tokens.SpaceSM)
	w.frame.SetPadding(render.Insets{Top: cfg.Space(tokens.SpaceMD), Right: pad, Bottom: pad, Left: pad})
	w.frame.Append(w.files.root, false)
	w.frame.Append(scroll, false)
	bin := widget.NewBreakpointBin(line)
	for most, bare := range map[int]*bool{narrowW: &w.choice.bareEffort, tightW: &w.choice.bareApprovals} {
		bin.Add(widget.Breakpoint{Max: cfg.Px(most), Apply: func() { w.choice.bare(bare, true) }, Unapply: func() { w.choice.bare(bare, false) }})
	}
	w.frame.Append(bin, false)

	w.over = widget.NewBox(widget.Column, cfg.Space(tokens.SpaceSM), 0)
	w.over.Append(w.trust.root, false)
	w.over.Append(w.queue, false)
	w.root = widget.NewBox(widget.Column, cfg.Space(tokens.SpaceSM), 0)
	w.root.Append(w.over, false)
	w.root.Append(w.offers.root, false)
	w.root.Append(w.problem, false)
	w.root.Append(w.frame, false)
	return w
}

// round is the round button at the end of the field, which shows what.
func (w *composer) round(a action, what widget.Widget, do func()) *widget.Button {
	t := locale.T()
	b := widget.NewButton(what, 0, 0)
	b.AddClass("agents-round", css.Icon, css.Circular, css.Secondary)
	b.SetAccessibleName(a.Title(t))
	b.SetTooltip(a.Tooltip(t))
	b.SetFocusOnClick(false)
	b.OnClick = do
	return b
}

func (w *composer) draft() draft { return draft{text: w.field.Text(), files: w.files.files()} }

func (w *composer) write(d draft) {
	w.field.SetText(d.text)
	w.field.SetCursor(math.MaxInt32, math.MaxInt32)
	w.files.become(d.files)
	w.offers.close()
	w.weigh()
}

// weigh has Send stand out while there is something to send, and no question
// that is to be answered first, and Stop in its place while the agent works and
// there is not. A question takes the place of the field while nothing is
// written there.
func (w *composer) weigh() {
	asks, empty := w.c.page.talk.asks, w.draft().empty()
	inPlace := asks.shown != nil && empty
	w.over.SetVisible(asks.shown == nil)
	w.frame.SetVisible(!inPlace)
	asks.inPlace(inPlace)
	if inPlace && w.held {
		w.held = false
		asks.takeKeyboard()
	}
	stops := w.shown != nil && w.shown.Turn != nil && empty
	w.halt.SetVisible(stops)
	w.send.SetVisible(!stops)
	ready := !empty && asks.shown == nil
	w.send.SetClass(css.SuggestedAction, ready)
	w.send.SetClass(css.Secondary, !ready)
}

// turnTo has the composer write to another session, with what was written
// there before.
func (w *composer) turnTo(id agentsapi.SessionID) {
	if id == w.session {
		return
	}
	d := w.draft()
	next := w.drafts[id]
	switch {
	case w.moves:
		next = d.before(next)
		delete(w.drafts, w.session)
	case d.empty():
		delete(w.drafts, w.session)
	default:
		w.drafts[w.session] = d
	}
	w.session, w.shown, w.moves = id, nil, false
	w.offers.forget()
	w.write(next)
	delete(w.drafts, id)
	w.tell("")
	w.choice.read()
}

func (w *composer) refresh(now *agentsapi.View) {
	w.shown = now
	w.weigh()
	w.trust.show(now)
	w.spent.show(now)
	w.choice.show(now.Session)
	w.showQueue()
}

// invite says in the empty field what goes there.
func (w *composer) invite() {
	if w.shown == nil {
		return
	}
	t := locale.T()
	text := t.Get("agents-field-goes-on")
	if in := w.c.projects.of(w.shown.Session.Workspace); in != nil && untouched(w.shown) {
		text = t.Get("agents-field-new", i18n.Str("project", w.c.projects.name(in)))
	}
	w.field.SetPlaceholder(text)
}

func (w *composer) showQueue() {
	c, t, cfg := w.c, locale.T(), w.c.cfg
	w.queue.Clear()
	w.queue.SetVisible(len(w.shown.Queue) > 0)
	if len(w.shown.Queue) == 0 {
		delete(w.waiting, w.session)
		return
	}
	head := widget.NewBox(widget.Row, cfg.Space(tokens.SpaceSM), 0)
	message := "agents-queued"
	if w.shown.Turn == nil {
		message = "agents-queued-still"
		head.AppendAligned(c.button(t.Get("agents-go-on"), w.goOn, css.Secondary, css.Small), false, widget.AlignCenter)
	}
	head.InsertAligned(0, c.paragraph(styling.Caption, t.Get(message), css.Caption, css.DimLabel), true, widget.AlignCenter)
	head.AppendAligned(c.button(t.Get("agents-take-back"), w.takeBack, css.Ghost, css.Small), false, widget.AlignCenter)
	w.queue.Append(head, false)
	for _, q := range w.shown.Queue {
		text := strings.Join(strings.Fields(q.Text), " ")
		if q.From != nil {
			text = t.Get("agents-queued-from", i18n.Str("session", q.From.Title), i18n.Str("text", text))
		}
		one := c.label(styling.Body, text)
		one.SetEllipsize(widget.EllipsizeEnd)
		w.queue.Append(one, false)
	}
}

// tell says what is wrong with what was written, "" for nothing.
func (w *composer) tell(text string) {
	w.problem.SetText(text)
	w.problem.SetVisible(text != "")
}

func (w *composer) changed() {
	w.tell("")
	w.offers.refresh()
	w.weigh()
}

// submit sends what is written.
func (w *composer) submit() {
	d := w.draft()
	if w.sending || w.shown == nil {
		return
	}
	if d.empty() {
		if len(w.shown.Queue) > 0 && w.shown.Turn == nil {
			w.goOn()
		}
		return
	}
	w.write(draft{})
	w.deliver(d)
	w.c.page.talk.lines.View.End()
}

// goOn has the prompts go on that waited as the service ended.
func (w *composer) goOn() {
	if !w.sending {
		w.deliver(draft{})
	}
}

func (w *composer) deliver(d draft) {
	w.sending = true
	id, in, service := w.session, w.shown.Session.Workspace, w.c.cfg.Service
	ask(w.c, func(ctx context.Context) (agentsapi.Accepted, error) {
		run, isCommand, err := asCommand(ctx, service, in, id, d)
		switch {
		case err != nil:
			return agentsapi.Accepted{}, err
		case isCommand:
			return service.RunCommand(ctx, run)
		}
		return service.Prompt(ctx, agentsapi.Prompt{Session: id, Text: d.text, Files: d.files})
	}, func(as agentsapi.Accepted, err error) {
		w.sending = false
		if err != nil {
			w.c.cfg.Log.Printf("agents: %v", err)
			w.putBack(id, d)
			if id == w.session {
				w.tell(whyNotSent(err))
			}
			return
		}
		if as.Queued && len(d.files) > 0 {
			w.waiting[id] = append(w.waiting[id], d)
		}
	})
}

func whyNotSent(err error) string {
	t := locale.T()
	if errors.Is(err, &agentsapi.Error{Code: agentsapi.CodeNoModel}) {
		return t.Get(noModelMessage)
	}
	return t.Get("agents-send-failed", i18n.Str("why", err.Error()))
}

// putBack has what was sent stand in its session again, before what was written
// since.
func (w *composer) putBack(id agentsapi.SessionID, d draft) {
	if id != w.session {
		w.drafts[id] = d.before(w.drafts[id])
		return
	}
	w.write(d.before(w.draft()))
}

// stop ends the turn. What waited for its end is written again.
func (w *composer) stop() { w.unqueue("agents-stop-failed", w.c.cfg.Service.Cancel, w.stop) }

func (w *composer) takeBack() {
	w.unqueue("agents-take-back-failed", w.c.cfg.Service.ClearQueue, w.takeBack)
}

func (w *composer) unqueue(failed string, do func(context.Context, agentsapi.SessionID) ([]agentsapi.Queued, error), again func()) {
	id := w.session
	ask(w.c, func(ctx context.Context) ([]agentsapi.Queued, error) { return do(ctx, id) }, func(queued []agentsapi.Queued, err error) {
		if err != nil {
			w.c.failed(failed, err, again)
			return
		}
		var back draft
		for _, q := range queued {
			if q.From != nil {
				continue
			}
			one := draft{text: q.Text}
			if i := slices.IndexFunc(w.waiting[id], func(d draft) bool { return d.text == q.Text }); i >= 0 {
				one.files = w.waiting[id][i].files
			}
			back = back.before(one)
		}
		delete(w.waiting, id)
		if !back.empty() {
			w.putBack(id, back)
		}
	})
}

// field is the text of the prompt.
type field struct {
	*attach.Field
	w *composer
}

// HitTest implements widget.Widget.
func (f *field) HitTest(at widget.Point) widget.Widget { return f.HitLeaf(f, at) }

// TrapTab implements widget.TabTrapper: Tab takes what is offered, and else
// goes on to the buttons.
func (f *field) TrapTab(dir widget.FocusDirection) bool {
	return dir == widget.FocusForward && f.w.offers.take()
}

// InterceptKey implements widget.KeyInterceptor. The keys with Alt are the
// window's.
func (f *field) InterceptKey(_ widget.Widget, a widget.KeyAction, mods widget.Mods) bool {
	view := f.w.c.page.talk.lines.View
	switch {
	case mods&widget.ModAlt != 0:
		return true
	case a == widget.KeyEnter && mods&widget.ModShift == 0:
		if !f.w.offers.take() {
			f.w.submit()
		}
		return true
	case a == widget.KeyUp || a == widget.KeyDown:
		return mods == 0 && f.w.offers.step(a)
	case a == widget.KeyDismiss:
		f.w.c.dismiss()
		return true
	case a == widget.KeyPriorPage:
		view.PageUp()
		return true
	case a == widget.KeyNextPage:
		view.PageDown()
		return true
	case a == widget.KeyBackspace && f.Text() == "":
		return f.w.files.dropLast()
	}
	return false
}
