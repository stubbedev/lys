package agent

import (
	"context"
	"crypto/rand"
	"errors"
	"iter"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/ctl/locale"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/ctl/ops/internal/named"
	"github.com/stubbedev/lys/desktop/config"
)

// asker is what asking an agent needs beside what the other operations do.
type asker interface {
	sessions
	agentsapi.Watched
	OpenWorkspace(ctx context.Context, req agentsapi.OpenWorkspace) (agentsapi.Workspace, error)
	CreateSession(ctx context.Context, req agentsapi.NewSession) (agentsapi.Session, error)
	Prompt(ctx context.Context, req agentsapi.Prompt) (agentsapi.Accepted, error)
}

// EventType says which of the others an Event has.
type EventType string

// The types of an Event, in the order that a turn has them. All between the
// first and the last may come any number of times.
const (
	eventSession  EventType = "session"
	eventText     EventType = "text"
	eventCall     EventType = "tool-call"
	eventUsage    EventType = "usage"
	eventApproval EventType = "approval"
	eventResult   EventType = "tool-result"
	eventOutcome  EventType = "outcome"
)

// Values are the types by name.
func (EventType) Values() []string {
	return op.Strings([]EventType{eventSession, eventText, eventCall, eventUsage, eventApproval, eventResult, eventOutcome})
}

// Event is something that happens while an agent works on a prompt.
type Event struct {
	Type EventType `json:"type"`
	// Session is the one that is asked.
	Session *Session `json:"session,omitempty"`
	// Text is a part of the answer, all of the last one with the outcome.
	Text   string  `json:"text,omitempty"`
	Call   *Call   `json:"call,omitempty"`
	Result *Result `json:"result,omitempty"`
	// Usage is of one request to the model, of all with the outcome.
	Usage *Usage `json:"usage,omitempty"`
	// Approval is what a session that is asked elsewhere too waits to be
	// allowed.
	Approval string `json:"approval,omitempty"`
}

// Call is a tool that the model uses.
type Call struct {
	ID   string `json:"id"`
	Tool string `json:"tool"`
	// Arguments is the JSON of them.
	Arguments string `json:"arguments"`
}

// Result is what a tool gave.
type Result struct {
	Call   string           `json:"call"`
	Status agentsapi.Status `json:"status"`
	Text   string           `json:"text"`
}

// Usage is how many tokens were used.
type Usage struct {
	Input      int64 `json:"input"`
	CacheRead  int64 `json:"cache_read"`
	CacheWrite int64 `json:"cache_write"`
	Output     int64 `json:"output"`
	Reasoning  int64 `json:"reasoning"`
	// Cost is in US dollars, left out when it is not known of every token.
	Cost *float64 `json:"cost,omitempty"`
}

func usageOf(s agentsapi.Spending) *Usage {
	u := s.Usage
	return &Usage{Input: u.Input, CacheRead: u.CacheRead, CacheWrite: u.CacheWrite, Output: u.Output, Reasoning: u.Reasoning, Cost: costOf(s)}
}

// longest is how much of the arguments or the result of a tool a person is
// shown.
const longest = 200

func short(text string) string {
	text = strings.Join(strings.Fields(text), " ")
	if runes := []rune(text); len(runes) > longest {
		return string(runes[:longest]) + "…"
	}
	return text
}

// view is the answers as the result, and what the tools do beside it.
func (e Event) view() op.Document {
	switch e.Type {
	case eventText:
		return op.Document{op.Prose(e.Text)}
	case eventCall:
		return op.Document{op.Aside{Said: locale.Verbatim("> " + e.Call.Tool + " " + short(e.Call.Arguments))}}
	case eventResult:
		if e.Result.Status.Failed() {
			return op.Document{op.Aside{Said: locale.Verbatim("< " + string(e.Result.Status) + ": " + short(e.Result.Text))}}
		}
	case eventApproval:
		return op.Document{op.Aside{Said: locale.Say("agent-run-waits", locale.Str("action", short(e.Approval)))}}
	}
	return nil
}

// modelRef is a model as it is written, provider/model.
type modelRef agentsapi.ModelRef

// UnmarshalText reads one.
func (r *modelRef) UnmarshalText(text []byte) error {
	provider, model, ok := config.SplitAIModelRef(string(text))
	if !ok {
		return locale.Fail("agent-error-model", locale.Str("value", strconv.Quote(string(text))))
	}
	*r = modelRef{Provider: provider, Model: model}
	return nil
}

func modelParam(on op.Service[sessions], name string, into *modelRef, help locale.Key) op.Param {
	return op.Flag(name, into, help).Completing(named.Completing(on, func(ctx context.Context, s sessions) ([]agentsapi.Model, error) {
		return s.Models(ctx, agentsapi.None{})
	}, func(m agentsapi.Model) op.Candidate {
		return op.Candidate{Value: m.Ref.String(), Help: locale.Verbatim(m.Ref.Name())}
	}))
}

type runParams struct {
	Prompt, Input string
	Project       op.File
	Session       string
	Model, Small  modelRef
	Effort        agentsapi.Effort
	Quiet         bool
	ApproveAll    bool
}

func run(on op.Service[sessions], asking op.Service[asker]) op.Operation {
	return op.Watch(asking, op.WatchSpec[asker, runParams, Event]{
		Verb: "run", Effect: op.Destructive, Summary: locale.Key("agent-run"), Help: locale.Key("agent-run-help"),
		Examples: []op.Example{
			{Args: `"Why does the build fail?"`, Does: locale.Key("agent-run-example-1")},
			{Args: `--quiet "Write a commit message for this" -`, Does: locale.Key("agent-run-example-2")},
		},
		Params: func(p *runParams) []op.Param {
			return []op.Param{
				op.Arg("prompt", &p.Prompt, locale.Key("agent-run-prompt")).OrStdin(),
				op.OptionalArg("input", &p.Input, locale.Key("agent-run-input")).OrStdin(),
				op.Flag("project", &p.Project, locale.Key("agent-run-project")),
				op.Flag("session", &p.Session, locale.Key("agent-run-session")).Short('s').Completing(completeSession(on)),
				modelParam(on, "model", &p.Model, "agent-run-model").Short('m'),
				modelParam(on, "small-model", &p.Small, "agent-run-small-model"),
				op.Flag("effort", &p.Effort, locale.Key("agent-run-effort")),
				op.Flag("quiet", &p.Quiet, locale.Key("agent-run-quiet")).Short('q'),
				op.Flag("approve-all", &p.ApproveAll, locale.Key("agent-run-approve-all")),
			}
		},
		Run: func(ctx context.Context, s asker, p runParams) iter.Seq2[Event, error] {
			return func(yield func(Event, error) bool) {
				ctx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
				defer stop()
				err := p.ask(ctx, s, func(e Event) error {
					if !yield(e, nil) {
						return errUnread
					}
					return nil
				})
				if err != nil && !errors.Is(err, errUnread) {
					yield(Event{}, err)
				}
			}
		},
		View: Event.view,
	})
}

// over ends the watch over a session. Nobody is shown it.
type over string

func (o over) Error() string { return string(o) }

const (
	errUnread over = "the events are not read any more"
	errEnded  over = "the turn has ended"
)

func (p runParams) text() (string, error) {
	text := strings.TrimSpace(p.Prompt + "\n\n" + p.Input)
	if text == "" {
		return "", op.Fail(op.Misused, "agent-error-no-prompt")
	}
	return text, nil
}

func (p runParams) approvals() agentsapi.Approvals {
	if p.ApproveAll {
		return agentsapi.ApproveAll
	}
	return ""
}

// session is the one that is asked: a new one, or the one named, changed as
// the parameters say.
func (p runParams) session(ctx context.Context, s asker) (agentsapi.Session, error) {
	if p.Session == "" {
		return p.begin(ctx, s)
	}
	if p.Project != "" {
		return agentsapi.Session{}, op.Fail(op.Misused, "agent-error-session-project")
	}
	found, err := s.FindSession(ctx, agentsapi.FindSession{Prefix: p.Session})
	if err != nil {
		return agentsapi.Session{}, err
	}
	unchanged := agentsapi.ChangeSession{Session: found.ID}
	change := unchanged
	if p.Model != (modelRef{}) {
		change.Model = new(agentsapi.ModelRef(p.Model))
	}
	if p.Small != (modelRef{}) {
		change.Small = new(agentsapi.ModelRef(p.Small))
	}
	if p.Effort != agentsapi.EffortDefault {
		change.Effort = &p.Effort
	}
	if p.ApproveAll {
		change.Approvals = new(p.approvals())
	}
	if change == unchanged {
		return found, nil
	}
	return s.ChangeSession(ctx, change)
}

func (p runParams) begin(ctx context.Context, s asker) (agentsapi.Session, error) {
	folder := string(p.Project)
	if folder == "" {
		here, err := os.Getwd()
		if err != nil {
			return agentsapi.Session{}, err
		}
		folder = here
	}
	workspace, err := s.OpenWorkspace(ctx, agentsapi.OpenWorkspace{Root: folder, Env: os.Environ()})
	if err != nil {
		return agentsapi.Session{}, err
	}
	return s.CreateSession(ctx, agentsapi.NewSession{
		Workspace: workspace.ID, Model: agentsapi.ModelRef(p.Model), Small: agentsapi.ModelRef(p.Small), Effort: p.Effort, Approvals: p.approvals(), Unattended: true,
	})
}

// cancelTimeout is how long the service may take to hear of a cancel.
const cancelTimeout = 5 * time.Second

// ask has the session work on the prompt until it is done, and tells what
// happens. When ctx ends the session is stopped.
func (p runParams) ask(ctx context.Context, s asker, tell func(Event) error) error {
	text, err := p.text()
	if err != nil {
		return err
	}
	session, err := p.session(ctx, s)
	if err != nil {
		return err
	}
	projects, err := s.Workspaces(ctx, agentsapi.None{})
	if err != nil {
		return err
	}
	t := turn{run: agentsapi.RunID(strings.ToLower(rand.Text())), tell: tell, told: map[part]bool{}}
	if p.Quiet {
		t.tell = func(e Event) error {
			switch e.Type {
			case eventApproval:
				return tell(e)
			case eventOutcome:
				return tell(Event{Type: eventText, Text: e.Text})
			}
			return nil
		}
	}
	if err := t.tell(Event{Type: eventSession, Session: new(describe(session, projects))}); err != nil {
		return err
	}
	asked := false
	err = agentsapi.Keep(ctx, s, session.ID, &t.view, func(what agentsapi.What) error {
		if asked {
			return t.changed(what)
		}
		asked, t.after = true, t.last()
		_, err := s.Prompt(ctx, agentsapi.Prompt{Session: session.ID, Text: text, Run: t.run})
		return err
	})
	switch {
	case errors.Is(err, errEnded):
		return t.failure()
	case ctx.Err() != nil:
		telling, cancel := context.WithTimeout(context.WithoutCancel(ctx), cancelTimeout)
		defer cancel()
		_, err := s.Cancel(telling, session.ID)
		return errors.Join(errStopped(), err)
	}
	return err
}

func errStopped() error { return op.Fail(op.Refused, "ctl-error-cancelled") }

// part is a message, or the part of one from 1 on, that was told of.
type part struct {
	message agentsapi.MessageID
	nth     int
}

// turn is what a session does about one prompt.
type turn struct {
	view agentsapi.View
	run  agentsapi.RunID
	tell func(Event) error
	// after is the last message before the turn.
	after agentsapi.MessageID
	began bool
	told  map[part]bool
}

func (t *turn) last() agentsapi.MessageID {
	if n := len(t.view.Messages); n > 0 {
		return t.view.Messages[n-1].ID
	}
	return 0
}

// failure is why the turn that has ended came to nothing, nil when it did not.
func (t *turn) failure() error {
	outcome, _ := t.view.Outcome(t.run)
	switch {
	case outcome.Cancelled:
		return errStopped()
	case outcome.Error != nil:
		return outcome.Error
	}
	return nil
}

func (t *turn) changed(what agentsapi.What) error {
	if turned, ok := what.(agentsapi.TurnChanged); ok && turned.Turn.Run == t.run && !t.began {
		t.began, t.after = true, t.last()
	}
	outcome, ended := t.view.Outcome(t.run)
	if !ended && (t.view.Turn == nil || t.view.Turn.Run != t.run) {
		return nil
	}
	switch what := what.(type) {
	case nil, agentsapi.MessageFinished, agentsapi.PartSet, agentsapi.TurnEnded:
		if err := t.tellMessages(); err != nil {
			return err
		}
	case agentsapi.ApprovalAsked:
		if err := t.tell(Event{Type: eventApproval, Approval: what.Approval.Action}); err != nil {
			return err
		}
	}
	switch {
	case !ended:
		return nil
	case t.failure() != nil:
		return errEnded
	}
	if err := t.tell(Event{Type: eventOutcome, Text: outcome.Text, Usage: usageOf(outcome.Spending)}); err != nil {
		return err
	}
	return errEnded
}

// tellMessages tells of the answers and results of the turn that are whole
// and were not told of yet.
func (t *turn) tellMessages() error {
	from := len(t.view.Messages)
	for from > 0 && t.view.Messages[from-1].ID > t.after {
		from--
	}
	for _, m := range t.view.Messages[from:] {
		switch {
		case m.Kind == agentsapi.KindAnswer && m.Finish != nil:
			if err := t.once(part{message: m.ID}, answered(m)...); err != nil {
				return err
			}
		case m.Kind == agentsapi.KindResults:
			for i, p := range m.Parts {
				r, ok := p.(agentsapi.Result)
				if !ok {
					continue
				}
				if err := t.once(part{m.ID, i + 1}, Event{Type: eventResult, Result: &Result{Call: string(r.Call), Status: r.Status, Text: r.Text}}); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

func (t *turn) once(p part, events ...Event) error {
	if t.told[p] {
		return nil
	}
	t.told[p] = true
	for _, e := range events {
		if err := t.tell(e); err != nil {
			return err
		}
	}
	return nil
}

// answered is an answer that is whole, with its calls.
func answered(m agentsapi.Message) []Event {
	var out []Event
	if text := m.Text(); strings.TrimSpace(text) != "" {
		out = append(out, Event{Type: eventText, Text: text})
	}
	for _, c := range m.Calls() {
		out = append(out, Event{Type: eventCall, Call: &Call{ID: string(c.ID), Tool: c.Tool, Arguments: c.Args}})
	}
	return append(out, Event{Type: eventUsage, Usage: usageOf(m.Finish.Spending)})
}
