// Package agent is the operations on the sessions of the coding agents and on
// the models they use.
package agent

import (
	"context"
	"iter"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/agentsock"
	"github.com/stubbedev/lys/ctl/locale"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/ctl/ops/internal/named"
)

// Noun is `lysctl agent`.
func Noun() op.Noun {
	return noun(onAgents(func(c *agentsock.Client) sessions { return c }), onAgents(func(c *agentsock.Client) asker { return c }))
}

func noun(on op.Service[sessions], asking op.Service[asker]) op.Noun {
	return op.Noun{
		Name: "agent", Area: op.Apps, Summary: locale.Key("agent-summary"),
		Declare: func() []op.Operation {
			return []op.Operation{run(on, asking), list(on), show(on), rename(on), stop(on), remove(on), restore(on), models(on), watch(on)}
		},
	}
}

// Session is a session as a list has it.
type Session struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	// Project is the folder of its project.
	Project string `json:"project"`
	// Model is written as provider/model.
	Model   string    `json:"model"`
	Updated time.Time `json:"updated"`
	Tokens  int64     `json:"tokens"`
	// Cost is in US dollars, left out when it is not known of every token.
	Cost *float64 `json:"cost,omitempty"`
}

func describe(s agentsapi.Session, projects []agentsapi.Workspace) Session {
	out := Session{ID: string(s.ID), Title: s.Title, Model: s.Model.String(), Updated: s.Updated, Tokens: s.Usage.Total(), Cost: costOf(s.Spending)}
	if i := slices.IndexFunc(projects, func(w agentsapi.Workspace) bool { return w.ID == s.Workspace }); i >= 0 {
		out.Project = projects[i].Root
	}
	return out
}

// costOf is what was spent in US dollars, nil when it is not known of every
// token.
func costOf(s agentsapi.Spending) *float64 {
	if s.Unpriced() != 0 {
		return nil
	}
	return new(s.Cost.Dollars())
}

const (
	// cents and exact are how many decimals an amount has.
	cents = 2
	exact = -1
)

func dollars(amount *float64, decimals int) op.Value {
	if amount == nil {
		return op.Message(locale.Key("agent-unknown")).In(op.Muted)
	}
	return op.Text("$" + strconv.FormatFloat(*amount, 'f', decimals, 64))
}

func sessionFields() op.Fields[Session] {
	return op.Fields[Session]{
		{Label: "agent-label-session", Value: func(s Session) op.Value { return op.Text(s.ID) }},
		{Label: "agent-label-title", Value: func(s Session) op.Value { return op.Text(s.Title) }},
		{Label: "agent-label-project", Value: func(s Session) op.Value { return op.Text(s.Project) }},
		{Label: "agent-label-model", Value: func(s Session) op.Value { return op.Text(s.Model).In(op.Muted) }},
		{Label: "agent-label-changed", Value: func(s Session) op.Value { return op.Time(s.Updated.Local()).In(op.Muted) }},
		{Label: "agent-label-cost", Value: func(s Session) op.Value { return dollars(s.Cost, cents) }},
	}
}

// page is how many sessions or messages are asked for at once.
const page = 200

// read lists sessions from the latest on, no more than most, 0 for all.
func read(ctx context.Context, on sessions, in agentsapi.WorkspaceID, most int) ([]agentsapi.Session, error) {
	var out []agentsapi.Session
	req := agentsapi.ListSessions{Workspace: in, Limit: page}
	for {
		some, err := on.Sessions(ctx, req)
		if err != nil {
			return nil, err
		}
		out = append(out, some...)
		if most > 0 && len(out) >= most {
			return out[:most], nil
		}
		if len(some) < req.Limit {
			return out, nil
		}
		req.After = some[len(some)-1].ID
	}
}

type listParams struct {
	Project op.File
	Limit   int
}

func list(on op.Service[sessions]) op.Operation {
	return op.New(on, op.Spec[sessions, listParams, []Session]{
		Verb: "list", Effect: op.Read, Summary: locale.Key("agent-list"),
		Params: func(p *listParams) []op.Param {
			return []op.Param{
				op.Flag("project", &p.Project, locale.Key("agent-list-project")),
				op.Flag("limit", &p.Limit, locale.Key("agent-list-limit")).Short('n'),
			}
		},
		Run: func(ctx context.Context, s sessions, p listParams) ([]Session, error) {
			if p.Limit < 0 {
				return nil, op.Fail(op.Misused, "agent-error-limit")
			}
			projects, err := s.Workspaces(ctx, agentsapi.None{})
			if err != nil {
				return nil, err
			}
			var in agentsapi.WorkspaceID
			if p.Project != "" {
				i := slices.IndexFunc(projects, func(w agentsapi.Workspace) bool { return w.Root == string(p.Project) })
				if i < 0 {
					return []Session{}, nil
				}
				in = projects[i].ID
			}
			return listed(ctx, s, projects, in, p.Limit)
		},
		View: sessionTable(),
	})
}

func sessionTable() func([]Session) op.Document {
	return sessionFields().Table(locale.Key("agent-empty"), nil)
}

// listed is what read lists, in their projects.
func listed(ctx context.Context, on sessions, projects []agentsapi.Workspace, in agentsapi.WorkspaceID, most int) ([]Session, error) {
	all, err := read(ctx, on, in, most)
	out := make([]Session, len(all))
	for i, one := range all {
		out[i] = describe(one, projects)
	}
	return out, err
}

func watch(on op.Service[sessions]) op.Operation {
	return op.Watch(on, op.WatchSpec[sessions, op.None, []Session]{
		Verb:    "watch",
		Summary: locale.Key("agent-watch"),
		Run:     func(ctx context.Context, s sessions, _ op.None) iter.Seq2[[]Session, error] { return follow(ctx, s) },
		View:    sessionTable(),
	})
}

func completeSession(on op.Service[sessions]) func(context.Context) ([]op.Candidate, error) {
	return named.Completing(on, func(ctx context.Context, s sessions) ([]agentsapi.Session, error) {
		return read(ctx, s, "", page)
	}, func(s agentsapi.Session) op.Candidate {
		return op.Candidate{Value: string(s.ID), Help: locale.Verbatim(s.Title)}
	})
}

func sessionParam(on op.Service[sessions], id *string) op.Param {
	return op.Arg("session", id, locale.Key("agent-param-session")).Completing(completeSession(on))
}

// find is the session whose id begins with prefix.
func find(ctx context.Context, on sessions, prefix string) (Session, error) {
	found, err := on.FindSession(ctx, agentsapi.FindSession{Prefix: prefix})
	if err != nil {
		return Session{}, err
	}
	projects, err := on.Workspaces(ctx, agentsapi.None{})
	return describe(found, projects), err
}

// Speaker is who said something in a session.
type Speaker string

// Who says something: the user, the agent, or another session.
const (
	byUser    Speaker = "user"
	byAgent   Speaker = "agent"
	bySession Speaker = "session"
)

// Message is something that was said in a session.
type Message struct {
	By   Speaker   `json:"by"`
	At   time.Time `json:"at"`
	Text string    `json:"text,omitempty"`
	// Files are the names of those that went along, and Did what the agent did
	// with its tools or the command that the user ran.
	Files []string `json:"files,omitempty"`
	Did   []string `json:"did,omitempty"`
}

// Conversation is a session with what was said in it.
type Conversation struct {
	Session
	Messages []Message `json:"messages"`
}

func (s Speaker) words() locale.Key {
	switch s {
	case byUser:
		return "agent-by-user"
	case bySession:
		return "agent-by-session"
	default:
		return "agent-by-agent"
	}
}

func (c Conversation) view() op.Document {
	out := sessionFields().Record(c.Session)
	for _, m := range c.Messages {
		out = append(out, op.Line{}, op.Line{op.Message(m.By.words()).In(op.Active), op.Time(m.At.Local()).In(op.Muted)})
		if m.Text != "" {
			out = append(out, op.Prose(m.Text))
		}
		for _, line := range slices.Concat(m.Files, m.Did) {
			out = append(out, op.Line{op.Text(line).In(op.Muted)})
		}
	}
	return out
}

// tell is what messages say, in order. What only the model is told is left out.
func tell(messages []agentsapi.Message) []Message {
	did := map[agentsapi.CallID]string{}
	for _, m := range messages {
		for _, p := range m.Parts {
			if r, ok := p.(agentsapi.Result); ok {
				did[r.Call] = r.Detail.Action
			}
		}
	}
	out := []Message{}
	for _, m := range messages {
		if m.Kind.Hidden() || m.Kind == agentsapi.KindResults {
			continue
		}
		one := Message{By: byUser, At: m.Created}
		if m.Kind == agentsapi.KindAnswer {
			one.By = byAgent
		}
		var said []string
		for _, p := range m.Parts {
			switch p := p.(type) {
			case agentsapi.Text:
				said = append(said, strings.TrimSpace(p.Text))
			case agentsapi.Said:
				one.By = bySession
				said = append(said, strings.TrimSpace(p.Text))
			case agentsapi.File:
				one.Files = append(one.Files, p.Name)
			case agentsapi.Ran:
				one.Did = append(one.Did, "$ "+p.Command)
			case agentsapi.Call:
				action := did[p.ID]
				if action == "" {
					action = p.Tool
				}
				one.Did = append(one.Did, action)
			}
		}
		if one.Text = strings.TrimSpace(strings.Join(said, "\n\n")); one.Text != "" || len(one.Files)+len(one.Did) > 0 {
			out = append(out, one)
		}
	}
	return out
}

// messages are all of a session.
func messages(ctx context.Context, on sessions, id agentsapi.SessionID) ([]agentsapi.Message, error) {
	var out []agentsapi.Message
	req := agentsapi.ListMessages{Session: id, Limit: page}
	for {
		some, err := on.Messages(ctx, req)
		if err != nil {
			return nil, err
		}
		out = append(slices.Clone(some), out...)
		if len(some) < req.Limit {
			return out, nil
		}
		req.Before = some[0].ID
	}
}

func show(on op.Service[sessions]) op.Operation {
	return op.New(on, op.Spec[sessions, string, Conversation]{
		Verb: "show", Effect: op.Read, Summary: locale.Key("agent-show"),
		Params: func(id *string) []op.Param { return []op.Param{sessionParam(on, id)} },
		Run: func(ctx context.Context, s sessions, id string) (Conversation, error) {
			found, err := find(ctx, s, id)
			if err != nil {
				return Conversation{}, err
			}
			all, err := messages(ctx, s, agentsapi.SessionID(found.ID))
			return Conversation{Session: found, Messages: tell(all)}, err
		},
		View: Conversation.view,
	})
}

func (s Session) line() op.Document { return op.Answer(op.Text(s.Title), op.Text(s.ID).In(op.Muted)) }

type renameParams struct{ Session, Title string }

func rename(on op.Service[sessions]) op.Operation {
	return op.New(on, op.Spec[sessions, renameParams, Session]{
		Verb: "rename", Effect: op.Write, Summary: locale.Key("agent-rename"),
		Params: func(p *renameParams) []op.Param {
			return []op.Param{sessionParam(on, &p.Session), op.Arg("title", &p.Title, locale.Key("agent-rename-title"))}
		},
		Run: func(ctx context.Context, s sessions, p renameParams) (Session, error) {
			found, err := find(ctx, s, p.Session)
			if err != nil {
				return Session{}, err
			}
			changed, err := s.ChangeSession(ctx, agentsapi.ChangeSession{Session: agentsapi.SessionID(found.ID), Title: &p.Title})
			found.Title = changed.Title
			return found, err
		},
		View: Session.line,
	})
}

func stop(on op.Service[sessions]) op.Operation {
	return op.New(on, op.Spec[sessions, string, Session]{
		Verb: "stop", Effect: op.Write,
		Summary: locale.Key("agent-stop"), Help: locale.Key("agent-stop-help"),
		Params: func(id *string) []op.Param { return []op.Param{sessionParam(on, id)} },
		Run: func(ctx context.Context, s sessions, id string) (Session, error) {
			found, err := find(ctx, s, id)
			if err != nil {
				return Session{}, err
			}
			_, err = s.Cancel(ctx, agentsapi.SessionID(found.ID))
			return found, err
		},
		View: Session.line,
	})
}

func remove(on op.Service[sessions]) op.Operation {
	return op.New(on, op.Spec[sessions, string, Session]{
		Verb: "delete", Effect: op.Write,
		Summary: locale.Key("agent-delete"), Help: locale.Key("agent-delete-help"),
		Params: func(id *string) []op.Param { return []op.Param{sessionParam(on, id)} },
		Run: func(ctx context.Context, s sessions, id string) (Session, error) {
			found, err := find(ctx, s, id)
			if err != nil {
				return Session{}, err
			}
			_, err = s.DeleteSession(ctx, agentsapi.SessionID(found.ID))
			return found, err
		},
		View: Session.line,
	})
}

func deleted(ctx context.Context, s sessions) ([]agentsapi.DeletedSession, error) {
	return s.DeletedSessions(ctx, agentsapi.None{})
}

func restore(on op.Service[sessions]) op.Operation {
	return op.New(on, op.Spec[sessions, string, Session]{
		Verb: "restore", Effect: op.Write, Summary: locale.Key("agent-restore"),
		Params: func(id *string) []op.Param {
			return []op.Param{op.Arg("session", id, locale.Key("agent-param-session")).Completing(named.Completing(on, deleted, func(d agentsapi.DeletedSession) op.Candidate {
				return op.Candidate{Value: string(d.Session.ID), Help: locale.Verbatim(d.Session.Title)}
			}))}
		},
		Run: func(ctx context.Context, s sessions, prefix string) (Session, error) {
			all, err := deleted(ctx, s)
			if err != nil {
				return Session{}, err
			}
			gone, err := named.One(named.Kind{NoneCalled: "agent-error-none-deleted", SeveralCalled: "agent-error-several-deleted"}, all, prefix, func(d agentsapi.DeletedSession, prefix string) bool {
				return strings.HasPrefix(string(d.Session.ID), prefix)
			})
			if err != nil {
				return Session{}, err
			}
			back, err := s.RestoreSession(ctx, gone.Session.ID)
			if err != nil {
				return Session{}, err
			}
			projects, err := s.Workspaces(ctx, agentsapi.None{})
			return describe(back, projects), err
		},
		View: Session.line,
	})
}

// Model is a model that a session may use.
type Model struct {
	// Model is written as provider/model.
	Model string `json:"model"`
	// Default is that new sessions use it, and Small that titles and summaries
	// are written by it.
	Default bool `json:"default,omitempty"`
	Small   bool `json:"small,omitempty"`
	// Window is how many tokens it takes at once and MaxOutput how many it
	// writes at most, left out when that is unknown.
	Window    int `json:"window,omitempty"`
	MaxOutput int `json:"max_output,omitempty"`
	// Pictures is that it reads them, as far as known.
	Pictures bool     `json:"pictures"`
	Efforts  []string `json:"efforts,omitempty"`
	// Input and Output are what a million tokens cost that it reads and writes,
	// in US dollars, left out when that is unknown.
	Input  *float64 `json:"input,omitempty"`
	Output *float64 `json:"output,omitempty"`
}

func about(m agentsapi.Model) Model {
	out := Model{Model: m.Ref.String(), Default: m.Default, Small: m.Small, Window: m.Window, MaxOutput: m.MaxOutput, Pictures: !m.Blind, Efforts: op.Strings(m.Efforts)}
	if m.Price != nil {
		out.Input, out.Output = new(m.Price.Input.Dollars()), new(m.Price.Output.Dollars())
	}
	return out
}

func modelFields() op.Fields[Model] {
	return op.Fields[Model]{
		{Label: "agent-label-model", Value: func(m Model) op.Value { return op.Text(m.Model) }},
		{Label: "agent-label-window", Value: func(m Model) op.Value { return op.If(m.Window > 0, op.Count(m.Window)) }},
		{Label: "agent-label-output", Value: func(m Model) op.Value { return op.If(m.MaxOutput > 0, op.Count(m.MaxOutput)) }},
		{Label: "agent-label-reads", Value: func(m Model) op.Value { return dollars(m.Input, exact) }},
		{Label: "agent-label-writes", Value: func(m Model) op.Value { return dollars(m.Output, exact) }},
	}
}

func models(on op.Service[sessions]) op.Operation {
	return op.New(on, op.Spec[sessions, op.None, []Model]{
		Verb: "models", Effect: op.Read, Public: true,
		Summary: locale.Key("agent-models"), Help: locale.Key("agent-models-help"),
		Run: func(ctx context.Context, s sessions, _ op.None) ([]Model, error) {
			all, err := s.Models(ctx, agentsapi.None{})
			out := make([]Model, len(all))
			for i, m := range all {
				out[i] = about(m)
			}
			return out, err
		},
		View: modelFields().Table(locale.Key("agent-models-empty"), func(m Model) bool { return m.Default }),
	})
}
