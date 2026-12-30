package client

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/desk"
	"github.com/stubbedev/lys/agents/internal/client/locale"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/shell/attach"
	"github.com/stubbedev/lys/desktop/shell/transcript"
	"github.com/stubbedev/lys/desktop/shell/widgets"
	"github.com/stubbedev/lys/desktop/styling"
	"github.com/stubbedev/lys/desktop/tokens"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/urischeme"
	uidoc "github.com/stubbedev/lys/ui/document"
	"github.com/stubbedev/lys/ui/transfer"
	"github.com/stubbedev/lys/ui/widget"
)

// conversation shows what is said in a session as it goes on.
type conversation struct {
	c     *Client
	root  *attach.Target
	lines *transcript.Transcript[desk.Seen]
	// reading holds lines, and the keyboard while they are read.
	reading *reading
	top     *widget.Box
	// earlier reads the messages before those that show.
	earlier *widget.Button
	leave   context.CancelFunc
	held    *heldView
	// shown is the session as it shows, nil until it does.
	shown *agentsapi.View
	// away is that the service is, so that nobody knows what goes on in it.
	away     bool
	composer *composer
	asks     *asks
	pulse    *pulse
	fresh    *fresh
	// left are where the sessions that were left stood, none for their end,
	// and wanted that the keyboard goes to the field once there is one.
	left   map[agentsapi.SessionID]uidoc.Place
	wanted bool
}

// heldView is a session as the service tells of it, and how it shows.
type heldView struct {
	desk.Held
	mu sync.Mutex
	// opened are the groups of steps that show each of them.
	opened map[string]bool
}

// open has the group of steps called name show each of them, or not.
func (h *heldView) open(name string, on bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.opened == nil {
		h.opened = map[string]bool{}
	}
	h.opened[name] = on
}

func (h *heldView) opens(name string) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.opened[name]
}

func newConversation(c *Client) *conversation {
	t, cfg := locale.T(), c.cfg
	v := &conversation{c: c, left: map[agentsapi.SessionID]uidoc.Place{}, lines: transcript.New[desk.Seen](transcript.Config{
		Text: cfg.Face(styling.Body), Class: transcriptClass, Px: cfg.Px, Home: cfg.Home, Spawn: func(fn func()) { go fn() }, Invoke: cfg.Host.Invoke,
		Copy: c.copyText, CopyName: t.Get("agents-copy-code"),
	})}
	v.lines.View.SetReadingWidth(cfg.Px(readingW))
	v.lines.View.SetDiffWords(widgets.DiffWords())
	v.lines.View.OnLinkClick(v.opens)
	v.lines.View.OnAction(v.act)
	v.lines.View.OnSectionClick(func(m uidoc.Mark) {
		if picture, ok := v.pictureAt(m); ok {
			c.showPicture(picture)
		}
	})
	v.lines.View.OnFold(func(section string, folded bool) {
		if strings.HasPrefix(section, stepsPrefix) {
			v.held.open(section, !folded)
			v.lines.Nudge()
		}
	})
	v.earlier = widget.NewButton(widget.NewLabel(cfg.Face(styling.Body), t.Get("agents-earlier"), 0), 0, 0)
	v.earlier.OnClick = v.readEarlier
	v.top = widget.NewBox(widget.Row, 0, 0)
	v.top.AddClass("agents-earlier")
	v.top.AppendAligned(v.earlier, true, widget.AlignCenter)
	v.top.SetVisible(false)
	v.composer, v.asks, v.pulse = newComposer(c), newAsks(c), newPulse(c)
	v.fresh = newFresh(c)
	v.root = &attach.Target{Box: widget.NewBox(widget.Column, 0, 0), Take: v.composer.take, Over: func(on bool) { v.composer.frame.SetClass("drop", on) }}
	v.root.Append(v.top, false)
	menu := widget.NewContextMenuAt(cfg.Font, v.lines.View.Widget(), v.menuAt)
	v.reading = &reading{Box: widget.NewBox(widget.Column, 0, 0).Append(widgets.NewFading(menu, v.lines.View.Scroll(), cfg.Metrics), true), view: v.lines.View, step: cfg.Px(lineStep)}
	v.reading.SetAccessibleName(t.Get("agents-conversation"))
	v.root.Append(v.reading, true)
	foot := widget.NewBox(widget.Column, cfg.Space(tokens.SpaceMD), 0)
	foot.Append(v.pulse.root, false)
	foot.Append(v.asks.root, false)
	foot.Append(v.composer.root, false)
	side := cfg.Space(tokens.SpaceLG)
	under := widget.NewBox(widget.Column, 0, 0)
	under.SetPadding(render.Insets{Top: cfg.Space(tokens.SpaceMD), Left: side, Right: side, Bottom: side})
	under.Append(widget.NewClamp(cfg.Px(readingW), foot), false)
	v.root.Append(v.fresh.head, true)
	v.root.Append(under, false)
	v.root.Append(v.fresh.foot, true)
	v.root.SetVisible(false)
	return v
}

// messageIn is the message that the section named shows some of.
func messageIn(section string) (agentsapi.MessageID, bool) {
	number, _, _ := strings.Cut(strings.TrimPrefix(section, stepsPrefix), ".")
	id, err := strconv.ParseInt(number, 10, 64)
	return agentsapi.MessageID(id), err == nil
}

// pictureAt is the address of the picture that m marks, false for anything
// else.
func (v *conversation) pictureAt(m uidoc.Mark) (string, bool) {
	parts := v.lines.View.Document().Parts(m.Section)
	if m.Part < 0 || m.Part >= len(parts) || parts[m.Part].Kind != uidoc.PicturePart {
		return "", false
	}
	return parts[m.Part].Destination, true
}

// act does what a button under a message says.
func (v *conversation) act(section, what string) {
	id, ok := messageIn(section)
	if !ok || v.shown == nil {
		return
	}
	i := slices.IndexFunc(v.shown.Messages, func(m agentsapi.Message) bool { return m.ID == id })
	if i < 0 {
		return
	}
	switch m := v.shown.Messages[i]; what {
	case copyAct:
		v.c.copyText(m.Text())
	case backAct:
		v.c.lookBack(m)
	}
}

// menuAt is what can be done about the message at a point: opening the picture
// there, copying its text and going back to the prompt that it is or answers.
func (v *conversation) menuAt(at widget.Point) []widget.MenuItem {
	t, mark := locale.T(), v.lines.View.SectionAt(at)
	id, ok := messageIn(mark.Section)
	if !ok || v.shown == nil {
		return nil
	}
	var items []widget.MenuItem
	if picture, ok := v.pictureAt(mark); ok {
		items = append(items, widget.MenuItem{Label: t.Get("agents-open-picture"), OnClick: func() { v.c.showPicture(picture) }})
	}
	if i := slices.IndexFunc(v.shown.Messages, func(m agentsapi.Message) bool { return m.ID == id }); i >= 0 {
		if text := v.shown.Messages[i].Text(); strings.TrimSpace(text) != "" {
			items = append(items, widget.MenuItem{Label: t.Get("agents-copy-message"), OnClick: func() { v.c.copyText(text) }})
		}
	}
	return append(items, v.backItems(id)...)
}

// backItems is going back to the prompt that a message is or answers, nothing
// where that cannot be.
func (v *conversation) backItems(id agentsapi.MessageID) []widget.MenuItem {
	if !rested(v.c, nil) {
		return nil
	}
	prompts := desk.Prompts(v.shown)
	i := slices.IndexFunc(prompts, func(m agentsapi.Message) bool { return m.ID > id })
	if i < 0 {
		i = len(prompts)
	}
	if i == 0 {
		return nil
	}
	return []widget.MenuItem{{Label: locale.T().Get("agents-go-back-here"), OnClick: func() { v.c.lookBack(prompts[i-1]) }}}
}

// opens opens a link that somebody or something wrote.
func (v *conversation) opens(link string) {
	if urischeme.FromStranger(link) {
		v.c.cfg.Host.OpenURI(link)
	}
}

func (c *Client) copyText(text string) {
	if err := c.cfg.Host.Copy(transfer.Text(text)); err != nil {
		c.failed("agents-copy-failed", err, func() { c.copyText(text) })
	}
}

// lineStep is how far an arrow key scrolls the conversation.
const lineStep = 48

// reading scrolls a conversation by the keys.
type reading struct {
	*widget.Box
	view *uidoc.View
	step int
}

// Role implements widget.Roleer.
func (*reading) Role() widget.Role { return widget.RoleScrollArea }

// KeyAction implements widget.KeyActionHandler. The keys with Alt are the
// window's.
func (r *reading) KeyAction(a widget.KeyAction, mods widget.Mods) {
	if mods&widget.ModAlt != 0 {
		return
	}
	switch a {
	case widget.KeyUp:
		r.view.ScrollBy(-r.step)
	case widget.KeyDown:
		r.view.ScrollBy(r.step)
	case widget.KeyPriorPage:
		r.view.PageUp()
	case widget.KeyNextPage, widget.KeySpace:
		r.view.PageDown()
	case widget.KeyHome:
		r.view.Home()
	case widget.KeyEnd:
		r.view.End()
	case widget.KeyLeft, widget.KeyRight, widget.KeyEnter, widget.KeyBackspace, widget.KeyDelete, widget.KeyDismiss, widget.KeyContextMenu:
	}
}

// remember keeps where the session that is left is read.
func (v *conversation) remember() {
	view := v.lines.View
	if v.shown == nil || view.Document() == nil {
		return
	}
	if at, ok := view.Place(); ok {
		v.left[v.shown.Session.ID] = at
	} else {
		delete(v.left, v.shown.Session.ID)
	}
}

// recall goes back to where the session was read when it was left.
func (v *conversation) recall(id agentsapi.SessionID) {
	if at, ok := v.left[id]; ok {
		v.lines.View.GoTo(at)
	}
}

// takeKeyboard has the keyboard in the field, as soon as the session shows.
func (v *conversation) takeKeyboard() {
	if v.wanted = v.shown == nil; !v.wanted {
		v.c.focus(v.composer.field)
	}
}

// show shows a session where it was left, or from its end, "" for none.
func (v *conversation) show(id agentsapi.SessionID) {
	v.remember()
	v.composer.turnTo(id)
	v.asks.show(nil)
	v.pulse.show(nil)
	if v.leave != nil {
		v.leave()
		v.leave = nil
	}
	v.lines.Leave()
	v.shown, v.away, v.held = nil, false, &heldView{}
	v.root.SetVisible(false)
	if id == "" {
		return
	}
	ctx, leave := context.WithCancel(v.c.ctx)
	v.leave = leave
	held, host, service := v.held, v.c.cfg.Host, v.c.cfg.Service
	var view agentsapi.View
	var follow sync.Once
	v.c.persist(ctx, func(alive func()) error {
		return agentsapi.Keep(ctx, service, id, &view, func(what agentsapi.What) error {
			alive()
			held.Set(&view, what)
			follow.Do(func() {
				host.Invoke(func() {
					if ctx.Err() == nil {
						v.follow(ctx, held)
					}
				})
			})
			return nil
		})
	}, func(err error) bool {
		if errors.Is(err, agentsapi.ErrNotFound) {
			v.c.close(id)
			return false
		}
		held.GoAway()
		view.Cursor = agentsapi.Cursor{}
		return true
	})
}

// lay has the conversation show, or what a new session begins with while
// nothing was said in it.
func (v *conversation) lay() {
	begins := v.shown != nil && desk.Untouched(v.shown)
	v.reading.SetVisible(!begins)
	v.fresh.show(begins)
}

func (v *conversation) follow(ctx context.Context, held *heldView) {
	v.root.SetVisible(true)
	when := func(at time.Time) string {
		if at.IsZero() {
			return ""
		}
		return shelllocale.Desktop().Recent(at.In(v.c.cfg.Zone), v.c.cfg.now())
	}
	v.lines.Follow(ctx, v.c.cfg.Pictures, func(context.Context) (desk.Seen, []transcript.Item) {
		now := held.Now()
		return now, items(&now, held.opens, when)
	}, held.Watch, func(now desk.Seen) {
		if now.Deleted {
			v.c.close(now.Session.ID)
			return
		}
		opens := v.shown == nil
		v.shown, v.away = &now.View, now.Away
		v.top.SetVisible(now.Earlier)
		v.composer.refresh(v.shown)
		v.asks.show(v.shown)
		v.pulse.show(&now)
		v.lay()
		v.c.page.refresh()
		if opens {
			v.recall(now.Session.ID)
			if v.wanted {
				v.takeKeyboard()
			}
		}
	})
}

// readEarlier reads the messages before those that show.
func (v *conversation) readEarlier() {
	held := v.held
	req, ok := held.Before()
	if !ok || !v.earlier.Enabled() {
		return
	}
	v.earlier.SetEnabled(false)
	ask(v.c, func(ctx context.Context) ([]agentsapi.Message, error) {
		return v.c.cfg.Service.Messages(ctx, req)
	}, func(messages []agentsapi.Message, err error) {
		v.earlier.SetEnabled(true)
		if held != v.held {
			return
		}
		if err != nil {
			v.c.failed("agents-earlier-failed", err, v.readEarlier)
			return
		}
		held.Precede(req, messages)
		v.lines.Nudge()
	})
}
