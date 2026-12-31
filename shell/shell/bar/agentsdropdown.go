package bar

import (
	"context"
	"reflect"
	"slices"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/desk"
	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/shell/widgets"
	"github.com/stubbedev/lys/desktop/styling"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/shell/service/agents"
	"github.com/stubbedev/lys/shell/shell/notifyui"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

// agentsView is the agents dropdown: the sessions that wait, with the first
// question to answer, those that work, the recent ones, and a new one.
type agentsView struct {
	*widget.Box
	ctx                      ModuleContext
	font                     render.Font
	px                       float64
	pages                    *widget.Stack
	groups                   *widget.Box
	waiting, working, recent *sessionGroup
	shown                    *agents.Board
	asked                    *askedCard
	*openFollow
	popoverHook
}

const (
	agentsPage   = string(config.ModuleAgents)
	noAgentsPage = "no-agents"
)

func agentsDropdown(ctx ModuleContext) widget.Widget {
	font, px := dropdownFont(ctx)
	v := &agentsView{ctx: ctx, font: font, px: px}
	v.openFollow = newOpenFollow(ctx, v.follow)
	v.stopped = func() {
		v.shown = nil
		v.ask(nil)
	}
	v.Box = widget.NewBox(widget.Column, 0, 0)
	v.AddClass("dropdown", "agents-dropdown")
	v.Append(dropdownHeader(font, config.AgentsIcon, shelllocale.T("dropdown-agents-title")), false)
	v.groups = widget.NewBox(widget.Column, 3*widget.Current().Spacing, 0)
	v.waiting, v.working, v.recent = v.group("dropdown-agents-waiting"), v.group("dropdown-agents-working"), v.group("dropdown-agents-recent")
	v.pages = pageStack()
	v.pages.Add(agentsPage, growingScroll(scrolledCard(v.groups, "")))
	v.pages.Add(noAgentsPage, widgets.EmptyState(widget.TextFace{Font: font, Px: px}, config.AgentsIcon, shelllocale.T("dropdown-agents-empty-title"), shelllocale.T("dropdown-agents-empty-description")))
	content := dropdownContent()
	content.Append(v.pages, true)
	content.Append(dropdownButton(widget.NewButtonContent(widget.TextFace{Font: font, Px: px}, symbolic.Plus, shelllocale.T("dropdown-agents-new")), func() {
		v.open(func(ctx context.Context, token string) error { return v.ctx.AgentsWindow.Begin(ctx, token) })
	}), false)
	v.Append(content, true)
	v.refresh()
	return v
}

func (v *agentsView) follow(life context.Context) {
	if v.ctx.Agents == nil {
		return
	}
	followChanges(v.ctx, life, v.ctx.Agents, v.refresh)
}

// maxRecentSessions is how many sessions are listed in which nothing goes on.
const maxRecentSessions = 5

func (v *agentsView) refresh() {
	var board agents.Board
	if v.ctx.Agents != nil {
		board = v.ctx.Agents.Board()
	}
	board.Recent = board.Recent[:min(len(board.Recent), maxRecentSessions)]
	if v.shown != nil && reflect.DeepEqual(*v.shown, board) {
		return
	}
	v.shown = &board
	v.ask(board.Waiting)
	var groups []widget.Widget
	for _, g := range []struct {
		*sessionGroup
		sessions []agents.Session
	}{{v.waiting, board.Waiting}, {v.working, board.Working}, {v.recent, board.Recent}} {
		g.show(g.sessions, v.asked)
		if len(g.sessions) > 0 {
			groups = append(groups, g.Box)
		}
	}
	v.groups.SetChildren(groups...)
	page := agentsPage
	if len(board.Waiting)+len(board.Working)+len(board.Recent) == 0 {
		page = noAgentsPage
	}
	v.pages.Show(page)
}

func (v *agentsView) label(role styling.TextRole, text string, classes ...string) *widget.Label {
	l := widget.NewLabel(widget.TextFace{Font: v.font, Px: v.px * role.Ratio()}, text, 0)
	l.AddClass(classes...)
	return l
}

// sessionGroup is some sessions under what they have in common, the question that
// is asked here below the one it is asked in.
type sessionGroup struct {
	*widget.Box
	name *widget.Label
	rows *widgets.KeptRows[sessionRowKey, agents.Session]
}

// sessionRowKey is what makes a row its session's: how it says what goes on in it.
type sessionRowKey struct {
	id    agentsapi.SessionID
	state agentsapi.State
}

func (v *agentsView) group(name string) *sessionGroup {
	g := &sessionGroup{
		name: v.label(styling.Caption, shelllocale.T(name), css.Caption, css.Heading, css.DimLabel),
		rows: widgets.NewKeptRows(func(s agents.Session) sessionRowKey { return sessionRowKey{id: s.ID, state: s.State} }, v.row),
	}
	g.Box = dropdownSection(g.name)
	return g
}

func (g *sessionGroup) show(sessions []agents.Session, asked *askedCard) {
	parts := append([]widget.Widget{g.name}, g.rows.Of(sessions)...)
	if asked != nil {
		if at := slices.IndexFunc(sessions, func(s agents.Session) bool { return s.ID == asked.session }); at >= 0 {
			parts = slices.Insert(parts, at+2, widget.Widget(asked.root))
		}
	}
	g.SetChildren(parts...)
}

// row is a session, which a press opens.
func (v *agentsView) row(s agents.Session) widgets.KeptRow[agents.Session] {
	th := widget.Current()
	name, project := v.label(styling.Body, s.Title), v.label(styling.Caption, s.Project, css.Caption, css.DimLabel)
	name.SetEllipsize(widget.EllipsizeEnd)
	line := widget.NewBox(widget.Row, th.Spacing, 0)
	line.AppendAligned(v.sign(s.State), false, widget.AlignCenter)
	line.AppendAligned(name, true, widget.AlignCenter)
	line.AppendAligned(project, false, widget.AlignCenter)
	row := dropdownButton(line, func() {
		v.open(func(ctx context.Context, token string) error { return v.ctx.AgentsWindow.Open(ctx, s.ID, token) })
	}, "agents-session", css.Activatable)
	if s.State == agentsapi.StateFailed {
		row.SetTooltip(shelllocale.T("agents-failed"))
	}
	return widgets.KeptRow[agents.Session]{Root: row, Show: func(s agents.Session) {
		name.SetText(s.Title)
		project.SetText(s.Project)
	}}
}

// sign says what goes on in a session.
func (v *agentsView) sign(state agentsapi.State) widget.Widget {
	slot := widget.NewOverlay()
	slot.AddClass("place-sign")
	switch state {
	case agentsapi.StateWorks:
		ring := widgets.SmallRing()
		ring.SetSpinning(true)
		slot.AppendAligned(ring, widget.AlignCenter, widget.AlignCenter)
	case agentsapi.StateWaits:
		slot.AppendAligned(statusDot("info"), widget.AlignCenter, widget.AlignCenter)
	case agentsapi.StateFailed:
		mark := widget.NewThemeIcon(symbolic.AlertTriangle, itemIconPx)
		mark.AddClass(css.Error)
		slot.AppendAligned(mark, widget.AlignCenter, widget.AlignCenter)
	case agentsapi.StateIdle:
	}
	return slot
}

// askedCard is the one question that can be answered here.
type askedCard struct {
	session agentsapi.SessionID
	ask     agentsapi.AskID
	// at is the place of the session among those that wait.
	at      int
	root    *widget.Box
	answers []*widget.Button
	disarm  func() bool
}

// ask has the question that is asked stay while it waits, and the first other that
// is shown whole here take its place then. One that has just come, or moved, cannot
// be answered for desk.SettleTime, so that a press that was meant for what was there
// before does not.
func (v *agentsView) ask(waiting []agents.Session) {
	next := slices.IndexFunc(waiting, func(s agents.Session) bool {
		return v.asked != nil && s.Question != nil && s.Question.ID == v.asked.ask
	})
	if next < 0 {
		next = slices.IndexFunc(waiting, func(s agents.Session) bool { return s.Question != nil && s.Question.Does != "" })
	}
	if v.asked != nil {
		if next >= 0 && next == v.asked.at && waiting[next].Question.ID == v.asked.ask {
			return
		}
		v.asked.disarm()
		v.asked = nil
	}
	if next < 0 {
		return
	}
	card := v.card(waiting[next].ID, waiting[next].Question)
	card.at = next
	card.enable(false)
	card.disarm = v.ctx.Clock.At(v.ctx.Clock.Now().Add(desk.SettleTime), func() {
		v.ctx.Invoke(func() {
			if v.asked == card {
				card.enable(true)
			}
		})
	})
	v.asked = card
}

func (c *askedCard) enable(on bool) {
	for _, b := range c.answers {
		b.SetEnabled(on)
	}
}

// card is what q asks in session, whole, with its answers.
func (v *agentsView) card(session agentsapi.SessionID, q *agents.Question) *askedCard {
	th := widget.Current()
	c := &askedCard{session: session, ask: q.ID, root: widget.NewBox(widget.Column, th.Spacing, 0)}
	c.root.AddClass("agents-question")
	c.root.Append(v.wrapped(styling.Body, q.Asks, css.Heading), false)
	for _, by := range q.By {
		c.root.Append(v.wrapped(styling.Caption, by, css.Caption, css.DimLabel), false)
	}
	px := v.px * styling.Caption.Ratio()
	does := widget.NewLabel(widget.TextFace{Font: monoFont(v.ctx, v.font, px), Px: px}, q.Does, 0)
	does.AddClass(css.Monospace)
	does.SetWrap(true)
	c.root.Append(does, false)
	if q.In != "" {
		c.root.Append(v.wrapped(styling.Caption, q.In, css.Caption, css.DimLabel), false)
	}
	if q.Detail.Note != "" {
		c.root.Append(v.wrapped(styling.Body, q.Detail.Note), false)
	}
	line := widget.NewBox(widget.Row, th.Spacing, 0)
	for _, one := range []struct {
		icon, look string
		decision   agentsapi.Decision
	}{{symbolic.Check, css.SuggestedAction, agentsapi.AllowOnce}, {symbolic.X, css.Ghost, agentsapi.Deny}} {
		face := widget.NewButtonContent(widget.TextFace{Font: v.font, Px: v.px}, one.icon, desk.AnswerName(q.Approval, one.decision))
		b := dropdownButton(face, func() { v.answer(c, one.decision) }, one.look)
		c.answers = append(c.answers, b)
		line.Append(b, false)
	}
	c.root.Append(line, false)
	return c
}

func (v *agentsView) wrapped(role styling.TextRole, text string, classes ...string) *widget.Label {
	l := v.label(role, text, classes...)
	l.SetWrap(true)
	return l
}

// answer answers the question of c once.
func (v *agentsView) answer(c *askedCard, d agentsapi.Decision) {
	c.enable(false)
	serviceWrite(v.ctx, func(ctx context.Context) error { return v.ctx.Agents.Answer(ctx, c.session, c.ask, d) }, func(err error) {
		if err != nil {
			toastFailure(v.ctx.Toast, "agents", shelllocale.T("dropdown-agents-answer-failed"), err)
			c.enable(true)
		}
	})
}

// open has the window of Agents come to the front by ask.
func (v *agentsView) open(ask func(ctx context.Context, token string) error) {
	v.popdown()
	notifyui.WithActivationToken(notifyui.Minter(v.ctx.App), func(token string) {
		serviceWrite(v.ctx, func(ctx context.Context) error { return ask(ctx, token) }, func(err error) {
			if err != nil {
				toastFailure(v.ctx.Toast, "agents", shelllocale.T("dropdown-agents-window-failed"), err)
			}
		})
	})
}
