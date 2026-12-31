// Package agentsapi is the contract of lys' coding agents: what a session, a
// message and an event are, what may be asked of the service that owns them,
// and the errors it answers with. The service, its socket, the terminal and
// the window all speak it; it depends on none of them.
package agentsapi

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/stubbedev/lys/agents/identity"
	"github.com/stubbedev/lys/desktop/config"
)

// The programs of the component.
const (
	Program       = identity.Name
	DaemonProgram = "lys-agentd"
	CLIProgram    = "lys-agent"
)

type (
	// WorkspaceID names a workspace.
	WorkspaceID string
	// SessionID names a session.
	SessionID string
	// MessageID names a message; a later message of a session has a higher
	// one.
	MessageID int64
	// CallID names a tool call within its session, as the model made it up.
	CallID string
	// RunID names a turn. The caller may choose it, to know its own turn by.
	RunID string
	// AskID names an approval or a form that waits for the user.
	AskID string
	// JobID names a command running in the background of a session.
	JobID string
)

// ModelRef names a model of a provider.
type ModelRef struct {
	Provider string `json:"provider"`
	Model    string `json:"model"`
}

// String is the reference as the config spells it, "" for none.
func (r ModelRef) String() string { return config.AIModelRef(r.Provider, r.Model) }

// ClaudeModels begins the names of the models of Anthropic, which Name writes
// out.
const ClaudeModels = "claude-"

// Name is what the model is called: "Opus 5.6" for claude-opus-5-6, and any
// other by its own name.
func (r ModelRef) Name() string {
	rest, ok := strings.CutPrefix(r.Model, ClaudeModels)
	if !ok {
		return r.Model
	}
	var name strings.Builder
	number := false
	for part := range strings.SplitSeq(rest, "-") {
		digits := part != "" && strings.IndexFunc(part, func(r rune) bool { return !unicode.IsDigit(r) }) < 0
		switch {
		case digits && len(part) > 2:
			return name.String()
		case digits && number:
			name.WriteString(".")
		case name.Len() > 0:
			name.WriteString(" ")
		}
		number = digits
		name.WriteString(strings.ToUpper(part[:min(1, len(part))]) + part[min(1, len(part)):])
	}
	return name.String()
}

// Effort is how much a model thinks before it answers.
type Effort string

// The efforts, from the least. EffortDefault leaves it to the provider.
const (
	EffortDefault Effort = ""
	EffortNone           = Effort(config.AgentEffortNone)
	EffortMinimal        = Effort(config.AgentEffortMinimal)
	EffortLow            = Effort(config.AgentEffortLow)
	EffortMedium         = Effort(config.AgentEffortMedium)
	EffortHigh           = Effort(config.AgentEffortHigh)
	EffortXHigh          = Effort(config.AgentEffortXHigh)
	EffortMax            = Effort(config.AgentEffortMax)
)

// EffortOf is the effort that the config names.
func EffortOf(e config.AgentEffort) Effort {
	if e == config.AgentEffortDefault {
		return EffortDefault
	}
	return Effort(e)
}

// Values are the efforts that a user may ask for, by name.
func (Effort) Values() []string {
	efforts := Efforts()
	names := make([]string, len(efforts))
	for i, e := range efforts {
		names[i] = string(e)
	}
	return names
}

// Efforts are every effort a user may ask for, from the least.
func Efforts() []Effort {
	return []Effort{EffortNone, EffortMinimal, EffortLow, EffortMedium, EffortHigh, EffortXHigh, EffortMax}
}

// Model is a model the user may choose.
type Model struct {
	Ref ModelRef `json:"ref"`
	// Efforts are the efforts it takes, from the least; none when it takes
	// none or that is unknown.
	Efforts []Effort `json:"efforts,omitempty"`
	// Window is how many tokens a request and its answer may hold together, and
	// MaxOutput the longest answer; 0 is unknown.
	Window    int `json:"window,omitempty"`
	MaxOutput int `json:"maxOutput,omitempty"`
	// Blind is a model known not to read pictures.
	Blind bool `json:"blind,omitempty"`
	// Price is nil when it is unknown.
	Price *Price `json:"price,omitempty"`
	// Default reports the model a new session uses.
	Default bool `json:"default,omitempty"`
	// Small reports the model that writes the titles and summaries of a new
	// session, for which there is none when its own does.
	Small bool `json:"small,omitempty"`
}

// Money is an amount in billionths of a US dollar.
type Money int64

// Dollar is one US dollar.
const Dollar Money = 1_000_000_000

// Dollars is an amount in US dollars.
func Dollars(amount float64) Money { return Money(math.Round(amount * float64(Dollar))) }

// Dollars is m in US dollars.
func (m Money) Dollars() float64 { return float64(m) / float64(Dollar) }

// Rates are what a million tokens of each kind cost.
type Rates struct {
	Input      Money `json:"input"`
	Output     Money `json:"output"`
	CacheRead  Money `json:"cacheRead"`
	CacheWrite Money `json:"cacheWrite"`
}

// RatesAbove are those of a request that holds more than Tokens.
type RatesAbove struct {
	Tokens int64 `json:"tokens"`
	Rates
}

// Price is what a model costs, in all zero when it is not charged for by the
// token.
type Price struct {
	Rates
	// Above are the rates of long requests, from the shortest on.
	Above []RatesAbove `json:"above,omitempty"`
}

// Same reports whether p and q cost the same.
func (p Price) Same(q Price) bool { return p.Rates == q.Rates && slices.Equal(p.Above, q.Above) }

const priceTokens = 1_000_000

// Of is what one request costs that took u. Nil is an unknown price.
func (p *Price) Of(u Usage) Spending {
	if p == nil {
		return Spending{Usage: u}
	}
	rates := p.Rates
	for _, a := range p.Above {
		if u.Input+u.CacheRead+u.CacheWrite > a.Tokens {
			rates = a.Rates
		}
	}
	return Spending{
		Usage: u, Priced: u.Total(),
		Cost: (rates.Input*Money(u.Input) + rates.Output*Money(u.Output) + rates.CacheRead*Money(u.CacheRead) + rates.CacheWrite*Money(u.CacheWrite)) / priceTokens,
	}
}

// Spending is what requests took, and what that cost.
type Spending struct {
	Usage Usage `json:"usage"`
	Cost  Money `json:"cost"`
	// Priced is how many of the tokens Cost is for: the price of the others is
	// unknown.
	Priced int64 `json:"priced,omitempty"`
}

// Plus is s and more together.
func (s Spending) Plus(more Spending) Spending {
	return Spending{Usage: s.Usage.Plus(more.Usage), Cost: s.Cost + more.Cost, Priced: s.Priced + more.Priced}
}

// Unpriced is how many tokens nobody knows the price of.
func (s Spending) Unpriced() int64 { return s.Usage.Total() - s.Priced }

// Usage counts the tokens of one or more requests to a model. No token is
// counted twice, but Reasoning, which is the part of Output that was
// thought.
type Usage struct {
	Input      int64 `json:"input"`
	CacheRead  int64 `json:"cacheRead"`
	CacheWrite int64 `json:"cacheWrite"`
	Output     int64 `json:"output"`
	Reasoning  int64 `json:"reasoning"`
}

// Total is all of its tokens.
func (u Usage) Total() int64 { return u.Input + u.CacheRead + u.CacheWrite + u.Output }

// Plus is u and v together.
func (u Usage) Plus(v Usage) Usage {
	return Usage{
		Input: u.Input + v.Input, CacheRead: u.CacheRead + v.CacheRead, CacheWrite: u.CacheWrite + v.CacheWrite,
		Output: u.Output + v.Output, Reasoning: u.Reasoning + v.Reasoning,
	}
}

// Context is how many tokens the request held, its answer included: what
// the next request of the session starts from.
func (u Usage) Context() int64 { return u.Input + u.CacheRead + u.CacheWrite + u.Output }

// Workspace is a directory sessions work in.
type Workspace struct {
	ID   WorkspaceID `json:"id"`
	Root string      `json:"root"`
	// Trusted lets what the project itself configures run: its hooks, its
	// commands and its MCP servers.
	Trusted bool      `json:"trusted"`
	Opened  time.Time `json:"opened"`
}

// Approvals is when a session asks before a tool acts.
type Approvals string

// The approvals. ApproveEdits does not ask before a file of the workspace is
// written, and ApproveAll asks nothing. Both are still refused what the user's
// rules deny.
const (
	ApproveByRules = Approvals(config.AgentApprovalsRules)
	ApproveEdits   = Approvals(config.AgentApprovalsEdits)
	ApproveAll     = Approvals(config.AgentApprovalsNever)
)

var approvalsByCare = []Approvals{ApproveByRules, ApproveEdits, ApproveAll}

// ApprovalsByCare are the approvals, the most careful first.
func ApprovalsByCare() []Approvals { return slices.Clone(approvalsByCare) }

// Known reports whether a is one of them.
func (a Approvals) Known() bool { return slices.Contains(approvalsByCare, a) }

// Careful is the more careful of a and other.
func (a Approvals) Careful(other Approvals) Approvals {
	return approvalsByCare[max(0, min(slices.Index(approvalsByCare, a), slices.Index(approvalsByCare, other)))]
}

// Session is a conversation with a model about a workspace.
type Session struct {
	ID        SessionID   `json:"id"`
	Workspace WorkspaceID `json:"workspace"`
	// Parent is the session that started this one, "" for one of the
	// user's.
	Parent SessionID `json:"parent,omitempty"`
	// Kind is the kind of agent it is when another session started it.
	Kind string `json:"kind,omitempty"`
	// Place is where the user wants it to work, until its first prompt.
	Place Place `json:"place,omitzero"`
	// Worktree is the one it works in, nil for the workspace itself.
	Worktree *Worktree `json:"worktree,omitempty"`
	Title    string    `json:"title"`
	// Named reports a title the user chose, which nothing else replaces.
	Named bool     `json:"named,omitempty"`
	Model ModelRef `json:"model"`
	// Small is the model that writes titles and summaries, and judges goals.
	Small     ModelRef  `json:"small"`
	Effort    Effort    `json:"effort,omitempty"`
	Approvals Approvals `json:"approvals"`
	Todos     []Todo    `json:"todos,omitempty"`
	// Goal is what the user wants it to reach, nil for none.
	Goal *Goal `json:"goal,omitempty"`
	// Spending is of every request made for the session, and for those it
	// started.
	Spending
	// Context is how many tokens the last request held, Window how many the
	// session lets one hold, 0 until each is known.
	Context int64 `json:"context,omitempty"`
	Window  int64 `json:"window,omitempty"`
	// Undo is the latest rewind, which UndoRewind undoes, 0 for none.
	Undo RewindID `json:"undo,omitempty"`
	// Failed is why the latest turn failed, nil when it did not.
	Failed  *Error    `json:"failed,omitempty"`
	Created time.Time `json:"created"`
	Updated time.Time `json:"updated"`
}

// Place is where a session is to work.
type Place struct {
	// Copy is a git worktree of its own, rather than the workspace itself.
	Copy bool `json:"copy,omitempty"`
	// From is the branch that the copy begins with, "" for the files of the
	// workspace as they are, with what is not committed.
	From string `json:"from,omitempty"`
}

// Worktree is a git worktree that was made for an agent, or as the copy of a
// project for a session of the user.
type Worktree struct {
	Path string `json:"path"`
	// Root is where in it the agent works.
	Root   string `json:"root"`
	Branch string `json:"branch"`
	// Base is the commit it began at, and Start the tree of the files it was
	// given, which holds what was not committed too.
	Base  string `json:"base"`
	Start string `json:"start"`
	// Brought is the tree of the files that were last brought over to the
	// workspace, "" for none.
	Brought string `json:"brought,omitempty"`
}

// RewindID names a rewind of a session.
type RewindID int64

// TodoStatus is how far a todo is.
type TodoStatus string

// The statuses of a todo.
const (
	TodoPending    TodoStatus = "pending"
	TodoInProgress TodoStatus = "in-progress"
	TodoCompleted  TodoStatus = "completed"
)

// TodoStatuses are every status, in order.
func TodoStatuses() []TodoStatus {
	return []TodoStatus{TodoPending, TodoInProgress, TodoCompleted}
}

// Todo is a step of what the model set out to do.
type Todo struct {
	Text   string     `json:"text"`
	Status TodoStatus `json:"status"`
}

// Kind is what a message is.
type Kind string

// The kinds of message. A peer message is what another session said, which is
// never the user's word. A command is one that the user ran themselves. A note
// is what the service told the model, and a summary stands for the messages
// before it: neither is shown.
const (
	KindPrompt  Kind = "prompt"
	KindPeer    Kind = "peer"
	KindAnswer  Kind = "answer"
	KindResults Kind = "results"
	KindSummary Kind = "summary"
	KindNote    Kind = "note"
	KindCommand Kind = "command"
)

// Kinds are every kind of message.
func Kinds() []Kind {
	return []Kind{KindPrompt, KindPeer, KindAnswer, KindResults, KindSummary, KindNote, KindCommand}
}

// Hidden reports a message a transcript leaves out.
func (k Kind) Hidden() bool { return k == KindSummary || k == KindNote }

// Asks reports a message that a turn answers.
func (k Kind) Asks() bool { return k == KindPrompt || k == KindPeer }

// Message is one message of a session.
type Message struct {
	ID   MessageID `json:"id"`
	Kind Kind      `json:"kind"`
	// Model is who wrote an answer or a summary.
	Model ModelRef `json:"model,omitzero"`
	Parts Parts    `json:"parts"`
	// Finish is how an answer ended, nil while it is written.
	Finish  *Finish   `json:"finish,omitempty"`
	Created time.Time `json:"created"`
}

// Text is the text of the message, without what was thought.
func (m Message) Text() string {
	var out []byte
	for _, p := range m.Parts {
		if t, ok := p.(Text); ok {
			out = append(out, t.Text...)
		}
	}
	return string(out)
}

// Says reports whether there is any text in the message to read.
func (m Message) Says() bool {
	return slices.ContainsFunc(m.Parts, func(p Part) bool {
		t, ok := p.(Text)
		return ok && strings.TrimSpace(t.Text) != ""
	})
}

// Calls are the tool calls of the message, in order.
func (m Message) Calls() []Call {
	var out []Call
	for _, p := range m.Parts {
		if c, ok := p.(Call); ok {
			out = append(out, c)
		}
	}
	return out
}

// StopReason is why an answer ended.
type StopReason string

// The reasons. The calls of an answer that ended for another reason than
// StopTools never ran.
const (
	StopDone      StopReason = "done"
	StopTools     StopReason = "tools"
	StopLength    StopReason = "length"
	StopDeclined  StopReason = "declined"
	StopError     StopReason = "error"
	StopCancelled StopReason = "cancelled"
	// StopInterrupted is a service that ended before the answer did.
	StopInterrupted StopReason = "interrupted"
)

// Finish is how an answer ended and what it took.
type Finish struct {
	Reason StopReason `json:"reason"`
	Spending
	Took time.Duration `json:"took"`
}

// Job is a command that runs in the background of a session.
type Job struct {
	ID      JobID     `json:"id"`
	Command string    `json:"command"`
	Started time.Time `json:"started"`
	// Ended is the zero time while it runs.
	Ended time.Time `json:"ended,omitzero"`
	// Exit is its exit status once it has ended, -1 for one a signal ended.
	Exit int `json:"exit"`
}

// Peer is another session of the user, whose agent said something.
type Peer struct {
	Session SessionID `json:"session"`
	Title   string    `json:"title"`
	// Nth is how many messages sessions had told each other with it since the
	// user last said something to the first of them.
	Nth int `json:"nth"`
	// Approvals is when that session asked as it said it: what comes of it is
	// done with no less care.
	Approvals Approvals `json:"approvals,omitempty"`
}

// Queued is a prompt that waits for the turn before it.
type Queued struct {
	// Order is higher for a later prompt.
	Order int64  `json:"order"`
	Text  string `json:"text"`
	Run   RunID  `json:"run,omitempty"`
	// From is the session that said it, nil for the user.
	From *Peer `json:"from,omitempty"`
}

// Waiting is a queued prompt with its files, which the queue that is shown
// leaves out.
type Waiting struct {
	Queued
	Files []File `json:"files,omitempty"`
}

// MaxWaiting is how many bytes the prompts that wait in a session may take as
// they are sent: whoever takes them back gets all of them at once.
const MaxWaiting = 80 << 20

// Size is how many bytes w takes as it is sent.
func (w Waiting) Size() (int, error) {
	files, size := slices.Clone(w.Files), 0
	for i := range files {
		size += base64.StdEncoding.EncodedLen(len(files[i].Data))
		files[i].Data = []byte{}
	}
	w.Files = files
	rest, err := json.Marshal(w)
	if err != nil {
		return 0, fmt.Errorf("size the prompt %d: %w", w.Order, err)
	}
	return size + len(rest), nil
}

// Turn is a turn that runs.
type Turn struct {
	Run     RunID     `json:"run"`
	Started time.Time `json:"started"`
	Phase   Phase     `json:"phase"`
	// Retry is set in PhaseRetrying.
	Retry *Retry `json:"retry,omitempty"`
}

// Phase is what a turn is doing.
type Phase string

// The phases of a turn.
const (
	PhaseAnswering Phase = "answering"
	PhaseTools     Phase = "tools"
	PhaseFolding   Phase = "folding"
	PhaseRetrying  Phase = "retrying"
	PhaseRewinding Phase = "rewinding"
	// PhaseJudging is that a model says whether the goal is met.
	PhaseJudging Phase = "judging"
)

// Retry is a request to the model that is made again.
type Retry struct {
	Attempt int       `json:"attempt"`
	Most    int       `json:"most"`
	Reason  string    `json:"reason"`
	At      time.Time `json:"at"`
}

// Outcome is how a turn ended.
type Outcome struct {
	Run RunID `json:"run"`
	// Message is its last answer, 0 when it got none.
	Message MessageID `json:"message,omitempty"`
	// Text is the text of that answer.
	Text string `json:"text"`
	Spending
	Cancelled bool `json:"cancelled,omitempty"`
	// Hooks are what hooks did beside a call.
	Hooks []HookRun `json:"hooks,omitempty"`
	// Error is why it failed, nil for one that did not.
	Error *Error `json:"error,omitempty"`
}

// HookOutcome is what became of a hook that ran.
type HookOutcome string

// What becomes of hooks. One that had nothing to say is not told of.
const (
	HookRefused HookOutcome = "refused"
	HookHalted  HookOutcome = "halted"
	HookTold    HookOutcome = "told"
	HookFailed  HookOutcome = "failed"
)

// HookRun is a hook that ran.
type HookRun struct {
	Name    string      `json:"name"`
	Event   string      `json:"event"`
	Outcome HookOutcome `json:"outcome"`
	// Text is its reason, what it told the model or why it failed.
	Text string `json:"text"`
}
