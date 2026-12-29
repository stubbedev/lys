// Package hook runs programs of the user, and of a project they trust, at
// certain moments of a session. A hook may refuse a call, tell the model
// something or end the turn. It can allow nothing: what the rules ask about is
// asked about whatever a hook says.
package hook

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/internal/locale"
	"github.com/stubbedev/lys/agents/internal/process"
	"github.com/stubbedev/lys/agents/internal/steer"
	"github.com/stubbedev/lys/agents/tool"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/lib/xdg"
)

// Event is a moment hooks run at.
type Event string

// The moments.
const (
	// PreToolUse is before a call is approved, and PostToolUse once it ran.
	PreToolUse  Event = "PreToolUse"
	PostToolUse Event = "PostToolUse"
	// UserPromptSubmit is before the model is told a prompt, and SessionStart
	// before the first of a session.
	UserPromptSubmit Event = "UserPromptSubmit"
	SessionStart     Event = "SessionStart"
	// Stop is when the model has given its last answer to a prompt.
	Stop Event = "Stop"
	// SubagentStop is that of an agent which a session started.
	SubagentStop Event = "SubagentStop"
	// PreCompact and PostCompact are before and after the conversation is
	// summed up.
	PreCompact  Event = "PreCompact"
	PostCompact Event = "PostCompact"
)

// Events are all moments.
func Events() []Event {
	return []Event{PreToolUse, PostToolUse, UserPromptSubmit, SessionStart, Stop, SubagentStop, PreCompact, PostCompact}
}

// eventOf is the event a file means by name: pre_tool_use too.
func eventOf(name string) (Event, bool) {
	name = strings.ReplaceAll(name, "_", "")
	i := slices.IndexFunc(Events(), func(e Event) bool { return strings.EqualFold(string(e), name) })
	if i < 0 {
		return "", false
	}
	return Events()[i], true
}

// matches reports an event whose hooks may be for some tools, or some kinds
// of agent, alone.
func (e Event) matches() bool { return e == PreToolUse || e == PostToolUse || e == SubagentStop }

// guards reports an event that a hook is asked before: one that gives no
// answer refuses what it is about, which would pass unseen otherwise.
func (e Event) guards() bool { return e == PreToolUse || e == UserPromptSubmit }

// Trigger is why a conversation is summed up.
type Trigger string

// The triggers.
const (
	Manual Trigger = "manual"
	Auto   Trigger = "auto"
)

// Input is what a hook reads, as one JSON object. What does not apply to its
// event is empty.
type Input struct {
	Event   Event               `json:"event"`
	Session agentsapi.SessionID `json:"session_id"`
	Dir     string              `json:"cwd"`
	// Kind is the kind of agent it is when another session started it.
	Kind   string          `json:"agent_type,omitempty"`
	Tool   string          `json:"tool_name,omitempty"`
	Args   json.RawMessage `json:"tool_input,omitempty"`
	Gave   *Response       `json:"tool_response,omitempty"`
	Prompt string          `json:"prompt,omitempty"`
	// Message is the last answer of the model.
	Message string  `json:"message,omitempty"`
	Trigger Trigger `json:"trigger,omitempty"`
}

// Response is what a call gave.
type Response struct {
	Content string `json:"content"`
	Failed  bool   `json:"is_error"`
}

// about is the name that a matcher is held against.
func (in Input) about() string {
	if in.Event == SubagentStop {
		return in.Kind
	}
	return in.Tool
}

// Place is the session that hooks run for.
type Place struct {
	Root, Scratch string
	Environ       []string
	Trusted       func() bool
	Consents      tool.Consents
}

// Hooks are those of the user of env and of the projects they trust.
type Hooks struct{ env xdg.Env }

// New are the hooks of the user of env.
func New(env xdg.Env) Hooks { return Hooks{env} }

// Due are the hooks that are to run now.
type Due struct {
	place Place
	input Input
	hooks []hook
	start *steer.Start
	// theirs are all the hooks of the project, which are allowed at once.
	theirs theirs
}

// Tool is what the hooks of a project go by where a tool is named: in an
// approval, in a rule and in what the user consented to.
const Tool = "hooks"

// Due are the hooks for what in tells of.
func (h Hooks) Due(ctx context.Context, place Place, in Input) (Due, error) {
	d := Due{place: place, input: in}
	held, err := all(h.env, place)
	if err != nil {
		return d, err
	}
	for _, one := range held {
		if one.project {
			d.theirs = append(d.theirs, one)
		}
		if one.event == in.Event && (one.only == nil || one.only.MatchString(in.about())) &&
			!slices.ContainsFunc(d.hooks, func(o hook) bool { return slices.Equal(o.Command, one.Command) && o.project == one.project }) {
			d.hooks = append(d.hooks, one)
		}
	}
	if !place.Trusted() || !slices.ContainsFunc(d.hooks, func(one hook) bool { return one.project }) {
		return d, nil
	}
	start, err := steer.Plan(ctx, place.Consents, Tool, func() (string, error) { return d.theirs.digest(place.Root) })
	d.start = &start
	return d, err
}

// theirs are the hooks of a project.
type theirs []hook

// digest is of all of them and of what decides what they do in the project at
// root.
func (t theirs) digest(root string) (string, error) {
	configs, commands := make([]string, len(t)), make([][]string, len(t))
	for i, h := range t {
		data, err := json.Marshal(h.config)
		if err != nil {
			return "", err
		}
		configs[i], commands[i] = string(h.event)+" "+string(data), h.Command
	}
	return steer.Programs(strings.Join(configs, "\n"), root, commands...)
}

// shown is the hook as the user is asked about it.
func (h hook) shown() string {
	when := string(h.event)
	if h.Matcher != "" {
		when += " (" + h.Matcher + ")"
	}
	return when + ": " + steer.Shown(h.Command)
}

// Brought are the hooks that the project at root brings, trusted or not, false
// for none.
func (h Hooks) Brought(root string, environ []string) (steer.Brought, bool, error) {
	held, err := all(h.env, Place{Root: root, Environ: environ, Trusted: func() bool { return true }})
	if err != nil {
		path := filepath.Join(root, projectFile)
		if _, missing := os.Lstat(path); missing != nil {
			return steer.Brought{}, false, err
		}
		out, err := steer.Unread(Tool, agentsapi.Brought{Kind: agentsapi.BroughtHook, Name: file, Path: path}, err)
		return out, err == nil, err
	}
	of := theirs(slices.DeleteFunc(held, func(h hook) bool { return !h.project }))
	if len(of) == 0 {
		return steer.Brought{}, false, nil
	}
	out := steer.Brought{To: Tool, Things: make([]agentsapi.Brought, len(of))}
	for i, h := range of {
		out.Things[i] = agentsapi.Brought{Kind: agentsapi.BroughtHook, Name: h.name(), Path: h.from, Text: h.shown()}
	}
	if out.Digest, err = of.digest(root); err != nil {
		out, err = steer.Unread(Tool, out.Things[0], err)
	}
	return out, err == nil, err
}

// None reports that nothing is to run.
func (d Due) None() bool { return len(d.hooks) == 0 }

// Start is the call that starts what the project brings, to be approved
// first; false when nothing of it is to run.
func (d Due) Start() (tool.Plan, bool) {
	if d.start == nil {
		return tool.Plan{}, false
	}
	shown := make([]string, len(d.theirs))
	for i, h := range d.theirs {
		shown[i] = h.shown()
	}
	return tool.Plan{Action: locale.Text("agents-hooks", i18n.Str("commands", strings.Join(shown, "\n"))), Claims: []tool.Claim{d.start.Claim(Tool)}}, true
}

// Known reports that the user let what the project brings start as it is.
func (d Due) Known() bool { return d.start == nil || d.start.Known }

// Digest tells what is started by Start from what was before it changed.
func (d Due) Digest() string {
	if d.start == nil {
		return ""
	}
	return d.start.Digest
}

// Without are the hooks that are to run when the user did not allow those of
// the project.
func (d Due) Without() Due {
	d.hooks = slices.DeleteFunc(slices.Clone(d.hooks), func(h hook) bool { return h.project })
	d.start = nil
	return d
}

// Answer is what the hooks say together.
type Answer struct {
	// Refused is why one of them refuses, and Halted why one ends the turn,
	// "" for none that does.
	Refused, Halted string
	// Context is what they tell the model.
	Context []string
	// Runs are those that did something, for the user to see.
	Runs []agentsapi.HookRun
}

// Allowed records that Start was approved. What changed since is not.
func (d Due) Allowed(ctx context.Context) error { return d.start.Allowed(ctx) }

// Run runs the hooks beside each other. One that fails is told of, and refuses
// where it guards something; the error is that of ctx.
func (d Due) Run(ctx context.Context) (Answer, error) {
	in, err := json.Marshal(d.input)
	if err != nil {
		return Answer{}, err
	}
	said := make([]said, len(d.hooks))
	var running sync.WaitGroup
	for i, h := range d.hooks {
		running.Go(func() { said[i] = d.run(ctx, h, in) })
	}
	running.Wait()
	if ctx.Err() != nil {
		return Answer{}, context.Cause(ctx)
	}
	var out Answer
	for i, h := range d.hooks {
		out.add(h, said[i])
	}
	return out, nil
}

func (a *Answer) add(h hook, s said) {
	run := agentsapi.HookRun{Name: h.name(), Event: string(h.event)}
	switch {
	case s.failed != nil:
		run.Outcome, run.Text = agentsapi.HookFailed, s.failed.Error()
		if h.event.guards() {
			run.Text = fmt.Sprintf("%s names it, and it gave no answer: %v", h.from, s.failed)
			a.refuse(run)
		}
	case s.halts:
		run.Outcome, run.Text = agentsapi.HookHalted, s.reason
		if a.Halted == "" {
			a.Halted = run.Name + ": " + s.reason
		}
	case s.refuses:
		run.Outcome, run.Text = agentsapi.HookRefused, s.reason
		a.refuse(run)
	case s.context != "":
		run.Outcome, run.Text = agentsapi.HookTold, s.context
	default:
		return
	}
	if s.context != "" {
		a.Context = append(a.Context, fmt.Sprintf("The hook %s says: %s", run.Name, s.context))
	}
	a.Runs = append(a.Runs, run)
}

// refuse has the first reason count.
func (a *Answer) refuse(run agentsapi.HookRun) {
	if a.Refused == "" {
		a.Refused = run.Name + ": " + run.Text
	}
}

const (
	// The statuses a hook ends with beside 0, which leaves it to its output.
	exitRefuses = 2
	exitHalts   = 49

	maxOutput = 64 << 10
	// maxSaid is how much of what a hook says is passed on.
	maxSaid = 10_000
)

// said is what one hook answers.
type said struct {
	refuses, halts  bool
	reason, context string
	failed          error
}

func (d Due) run(ctx context.Context, h hook, in []byte) said {
	if h.project && !d.place.Trusted() {
		return said{failed: errors.New("it runs something of the project, which is not trusted")}
	}
	dir := d.place.Root
	if !d.place.Trusted() {
		dir = d.place.Scratch
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return said{failed: err}
		}
	}
	program, err := process.Find(h.Command[0], d.place.Root, d.place.Environ)
	if err != nil {
		return said{failed: err}
	}
	ctx, cancel := context.WithTimeoutCause(ctx, h.patience(), fmt.Errorf("it did not end in %v", h.patience()))
	defer cancel()
	ended, err := process.Run(ctx, process.Command{Path: program, Args: h.Command[1:], Dir: dir, Env: d.place.Environ}, in, maxOutput)
	if err != nil {
		return said{failed: err}
	}
	return answered(ended)
}

// answered is what a hook says by its end.
func answered(ended process.Ended) said {
	reason := bounded(ended.Said)
	if reason == "" {
		reason = "it gives no reason"
	}
	switch ended.Exit {
	case exitRefuses:
		return said{refuses: true, reason: reason}
	case exitHalts:
		return said{halts: true, reason: reason}
	case 0:
	default:
		return said{failed: fmt.Errorf("it ended with status %d: %s", ended.Exit, reason)}
	}
	text := strings.TrimSpace(string(ended.Out))
	if text == "" {
		return said{}
	}
	var out struct {
		Decision string `json:"decision"`
		Halt     bool   `json:"halt"`
		Reason   string `json:"reason"`
		Context  string `json:"context"`
	}
	if err := strict([]byte(text), &out); err != nil {
		return said{failed: fmt.Errorf("read its answer: %w", err)}
	}
	if out.Reason != "" {
		reason = bounded(out.Reason)
	}
	s := said{halts: out.Halt, reason: reason, context: bounded(out.Context)}
	switch out.Decision {
	case "", "allow":
	case "deny", "block":
		s.refuses = true
	default:
		return said{failed: fmt.Errorf("it answers with the decision %q", out.Decision)}
	}
	return s
}

func bounded(text string) string {
	text = strings.TrimSpace(strings.ToValidUTF8(text, "\uFFFD"))
	if len(text) <= maxSaid {
		return text
	}
	return strings.ToValidUTF8(text[:maxSaid], "") + "…"
}
