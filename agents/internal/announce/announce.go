// Package announce tells the user of sessions they do not have before them:
// that one waits for them, is done, or failed.
package announce

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/agentsapp"
	"github.com/stubbedev/lys/agents/desk"
	"github.com/stubbedev/lys/agents/internal/client/locale"
	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/pango"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/service/notifications/notifymodel"
	"github.com/stubbedev/lys/lib/desktopnotify"
	"github.com/stubbedev/lys/lib/fdnotify"
)

const (
	openKey  = "open"
	allowKey = "allow"
	denyKey  = "deny"
	// mostText and mostLines bound what a notification says of a question or
	// an answer. What is longer cannot be allowed in one, as nobody could read
	// all of it.
	mostText  = 400
	mostLines = 8
)

// decisions are the buttons that answer a question, by their keys.
var decisions = map[string]struct {
	decision agentsapi.Decision
	icon     string
}{
	allowKey: {agentsapi.AllowOnce, symbolic.Check},
	denyKey:  {agentsapi.Deny, symbolic.X},
}

// Sessions is what is told of, and where a question is answered.
type Sessions interface {
	agentsapi.Watching
	Snapshot(ctx context.Context, id agentsapi.SessionID) (agentsapi.View, error)
	Workspaces(ctx context.Context, req agentsapi.None) ([]agentsapi.Workspace, error)
	AnswerApproval(ctx context.Context, req agentsapi.AnswerApproval) (agentsapi.None, error)
	// Unattended reports a session whose end whoever began it hears of.
	Unattended(ctx context.Context, id agentsapi.SessionID) (bool, error)
}

// Asker puts a question to the user, and withdraws it when ctx ends.
type Asker interface {
	AskWhile(ctx context.Context, q desktopnotify.Question) (desktopnotify.Answer, error)
}

// Config is what an Announcer works with.
type Config struct {
	Sessions Sessions
	Ask      Asker
	// Open shows a session in the window.
	Open   func(ctx context.Context, id agentsapi.SessionID, token string) error
	Tells  func() config.AgentNotifications
	Home   string
	Now    func() time.Time
	Failed func(error)
}

// Run tells of the sessions until ctx ends or they are lost, and returns why
// once every notification is withdrawn.
func Run(ctx context.Context, cfg Config) error {
	ctx, stop := context.WithCancel(ctx)
	a := &announcer{cfg: cfg, ctx: ctx, up: map[agentsapi.SessionID]*card{}}
	defer a.cards.Wait()
	defer stop()
	return agentsapi.Watch(ctx, cfg.Sessions, agentsapi.Cursor{}, a.fresh, a.happened)
}

// announcer has at most one notification up for each session.
type announcer struct {
	cfg   Config
	ctx   context.Context
	now   agentsapi.Activity
	cards sync.WaitGroup

	mu sync.Mutex
	up map[agentsapi.SessionID]*card
}

// card is a notification that is up: of the question ask, or of a turn that
// ended for "".
type card struct {
	ask       agentsapi.AskID
	stop      context.CancelFunc
	withdrawn chan struct{}
}

func (a *announcer) fresh(now agentsapi.Activity) error {
	a.now = now
	a.mu.Lock()
	up := make(map[agentsapi.SessionID]agentsapi.AskID, len(a.up))
	for id, c := range a.up {
		up[id] = c.ask
	}
	a.mu.Unlock()
	for id, ask := range up {
		doing := now.Sessions[id]
		if doing.Attended || ask == "" && doing.Works || ask != "" && !slices.Contains(doing.Asks, ask) {
			a.withdraw(id)
		}
	}
	for id, doing := range now.Sessions {
		if len(doing.Asks) > 0 {
			a.asks(id)
		}
	}
	return nil
}

func (a *announcer) happened(e agentsapi.Event) error {
	a.now.Apply(e)
	id := e.Session
	ask, told := a.told(id)
	switch what := e.What.(type) {
	case agentsapi.AttentionChanged:
		if what.Attended {
			a.withdraw(id)
		}
	case agentsapi.SessionDeleted:
		a.withdraw(id)
	case agentsapi.TurnChanged:
		if told && ask == "" {
			a.withdraw(id)
		}
	case agentsapi.TurnEnded:
		a.ended(id, what.Outcome)
	case agentsapi.ApprovalAsked, agentsapi.FormAsked, agentsapi.SecretAsked:
		a.asks(id)
	case agentsapi.AskClosed:
		if told && ask == what.Ask {
			a.withdraw(id)
			a.asks(id)
		}
	}
	return nil
}

// told is what the notification of a session asks, false without one.
func (a *announcer) told(id agentsapi.SessionID) (agentsapi.AskID, bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if c := a.up[id]; c != nil {
		return c.ask, true
	}
	return "", false
}

func (a *announcer) withdraw(id agentsapi.SessionID) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if c := a.up[id]; c != nil {
		c.stop()
	}
}

// ended tells that a turn is done or failed, unless the session goes on, the
// user stopped it, or another one works with what it said.
func (a *announcer) ended(id agentsapi.SessionID, o agentsapi.Outcome) {
	if a.cfg.Tells() != config.AgentNotificationsAlways || a.now.Sessions[id].Attended || o.Cancelled || o.Message == 0 && o.Error == nil {
		return
	}
	v, ok := a.look(id)
	if !ok || v.Session.Parent != "" || v.Turn != nil || len(v.Queue) > 0 {
		return
	}
	switch alone, err := a.cfg.Sessions.Unattended(a.ctx, id); {
	case err != nil:
		a.failed(err)
		return
	case alone:
		return
	}
	says := desk.Opening(o.Text)
	if says == "" {
		says = locale.T().Get("agents-finished")
	}
	if o.Error != nil {
		says = i18n.Detail(locale.T().Get("agents-failed"), o.Error.Message)
	}
	a.show(id, "", a.question(v.Session, shortened(says)), nil)
}

// asks tells of the first question that waits in a session, unless one is told
// of.
func (a *announcer) asks(id agentsapi.SessionID) {
	if a.cfg.Tells() == config.AgentNotificationsNever || a.now.Sessions[id].Attended {
		return
	}
	v, ok := a.look(id)
	if !ok {
		return
	}
	if ask, told := a.told(id); told && ask != "" && slices.Contains(v.Asked(), ask) {
		return
	}
	switch {
	case len(v.Approvals) > 0:
		a.approval(&v, v.Approvals[0])
	case len(v.Forms) > 0:
		f := v.Forms[0]
		says := locale.T().Get("agents-ask-questions")
		if len(f.Questions) == 1 {
			says = f.Questions[0].Question
		}
		a.show(id, f.ID, a.waiting(v.Session, shortened(lines(append([]string{says}, desk.AskedBy(f.By, nil)...)...))), nil)
	case len(v.Secrets) > 0:
		s := v.Secrets[0]
		says := append([]string{locale.T().Get("agents-ask-password"), s.Command, desk.InFolder(s.Dir, a.cfg.Home)}, desk.AskedBy(s.By, nil)...)
		a.show(id, s.ID, a.waiting(v.Session, shortened(i18n.Unisolated(lines(says...)))), nil)
	}
}

// approval asks whether a call may run. It is answered in the notification
// when all that is asked stands there.
func (a *announcer) approval(v *agentsapi.View, p agentsapi.Approval) {
	workspaces, err := a.cfg.Sessions.Workspaces(a.ctx, agentsapi.None{})
	if err != nil {
		a.failed(err)
		return
	}
	var projects desk.Projects
	projects.Become(workspaces, nil, true)
	does, in, ok := desk.Does(p, a.cfg.Home)
	says := i18n.Unisolated(lines(append([]string{projects.AskedAbout(v.Session, p, a.cfg.Home), does, in, p.Detail.Note}, desk.AskedBy(p.By, p.Peer)...)...))
	q := a.waiting(v.Session, shortened(says))
	if ok && readable(does) && shortened(says) == says {
		for _, key := range []string{allowKey, denyKey} {
			q.Actions = append(q.Actions, desktopnotify.Action{Key: key, Label: desk.AnswerName(p, decisions[key].decision)})
			q.Looks[key] = fdnotify.ActionLook{Icon: decisions[key].icon}
		}
	}
	a.show(v.Session.ID, p.ID, q, func(d agentsapi.Decision) error {
		_, err := a.cfg.Sessions.AnswerApproval(a.ctx, agentsapi.AnswerApproval{Session: v.Session.ID, Ask: p.ID, Decision: d})
		if errors.Is(err, agentsapi.ErrAnswered) {
			return nil
		}
		return err
	})
}

func (a *announcer) look(id agentsapi.SessionID) (agentsapi.View, bool) {
	v, err := a.cfg.Sessions.Snapshot(a.ctx, id)
	if err != nil && !errors.Is(err, agentsapi.ErrNotFound) {
		a.failed(err)
	}
	return v, err == nil
}

func (a *announcer) failed(err error) {
	if a.ctx.Err() == nil {
		a.cfg.Failed(err)
	}
}

// question is a notification about a session. A click on it opens the session,
// as its button does.
func (a *announcer) question(s agentsapi.Session, says string) desktopnotify.Question {
	open := locale.T().Get("agents-open")
	return desktopnotify.Question{
		AppName: locale.T().Get("agents-title"), DesktopEntry: agentsapp.AppID, Icon: agentsapi.Program,
		Summary: desk.Title(s), Body: pango.Escape(says),
		Actions: []desktopnotify.Action{{Key: notifymodel.DefaultActionID, Label: open}, {Key: openKey, Label: open}},
		Looks:   map[string]fdnotify.ActionLook{openKey: {Icon: symbolic.MessageCircle}},
	}
}

// waiting is a question that stays up until it is answered.
func (a *announcer) waiting(s agentsapi.Session, says string) desktopnotify.Question {
	q := a.question(s, says)
	q.Timeout = -1
	return q
}

// show puts q up in place of what the session had, and has decide do what is
// answered in it.
func (a *announcer) show(id agentsapi.SessionID, ask agentsapi.AskID, q desktopnotify.Question, decide func(agentsapi.Decision) error) {
	ctx, stop := context.WithCancel(a.ctx)
	next := &card{ask: ask, stop: stop, withdrawn: make(chan struct{})}
	a.mu.Lock()
	former := a.up[id]
	a.up[id] = next
	a.mu.Unlock()
	a.cards.Go(func() {
		defer func() {
			stop()
			a.mu.Lock()
			defer a.mu.Unlock()
			if a.up[id] == next {
				delete(a.up, id)
			}
			close(next.withdrawn)
		}()
		if former != nil {
			former.stop()
			<-former.withdrawn
		}
		if err := a.put(ctx, id, q, decide); err != nil {
			a.failed(err)
		}
	})
}

// put asks q until it is answered or ctx ends. An answer that comes as soon as
// the question was meant for what stood there before.
func (a *announcer) put(ctx context.Context, id agentsapi.SessionID, q desktopnotify.Question, decide func(agentsapi.Decision) error) error {
	for ctx.Err() == nil {
		asked := a.cfg.Now()
		answer, err := a.cfg.Ask.AskWhile(ctx, q)
		if err != nil || !answer.Pressed {
			return err
		}
		pressed, decides := decisions[answer.Key]
		switch {
		case !decides:
			return a.cfg.Open(a.ctx, id, answer.Token)
		case a.cfg.Now().Sub(asked) >= desk.SettleTime:
			return decide(pressed.decision)
		}
	}
	return nil
}

// lines are those of all that say something.
func lines(all ...string) string {
	return strings.Join(slices.DeleteFunc(all, func(s string) bool { return s == "" }), "\n")
}

// readable reports text without signs that show nothing, or something else than
// they do.
func readable(text string) bool {
	return !strings.ContainsFunc(text, func(r rune) bool { return r != '\n' && !unicode.IsPrint(r) })
}

// shortened is as much of text as a notification says.
func shortened(text string) string {
	cut := text
	if all := strings.SplitN(cut, "\n", mostLines+1); len(all) > mostLines {
		cut = strings.Join(all[:mostLines], "\n")
	}
	if utf8.RuneCountInString(cut) > mostText {
		cut = string([]rune(cut)[:mostText])
	}
	if cut == text {
		return text
	}
	return strings.TrimSpace(cut) + "…"
}
