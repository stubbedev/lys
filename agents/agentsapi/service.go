package agentsapi

import "context"

// None is the answer to a request that has nothing to answer.
type None struct{}

// OpenWorkspace asks for the workspace at an absolute path.
type OpenWorkspace struct {
	Root string `json:"root"`
	// Env is the environment its commands run in, that of whoever opens it.
	// It is held in memory only.
	Env []string `json:"env,omitempty"`
}

// TrustWorkspace says whether what a project configures may run.
type TrustWorkspace struct {
	Workspace WorkspaceID `json:"workspace"`
	Trusted   bool        `json:"trusted"`
}

// NewSession is a session to create. What it leaves empty is the config's
// default.
type NewSession struct {
	Workspace WorkspaceID `json:"workspace"`
	Title     string      `json:"title,omitempty"`
	Model     ModelRef    `json:"model,omitzero"`
	// Small is the model that writes titles and summaries, Model when none
	// is named.
	Small     ModelRef  `json:"small,omitzero"`
	Effort    Effort    `json:"effort,omitempty"`
	Approvals Approvals `json:"approvals,omitempty"`
	// Unattended is a session nobody answers in: it is offered no tool that
	// asks the user, and what needs an approval is denied.
	Unattended bool `json:"unattended,omitempty"`
}

// ListSessions asks for sessions, the latest changed first, or with a Title
// the latest created.
type ListSessions struct {
	// Workspace limits them to one, "" for every workspace.
	Workspace WorkspaceID `json:"workspace,omitempty"`
	// Title limits them to those whose title holds its words.
	Title string `json:"title,omitempty"`
	// After continues the list after this session.
	After SessionID `json:"after,omitempty"`
	Limit int       `json:"limit,omitempty"`
}

// FindSession names a session by its id or a prefix no other session's id
// has.
type FindSession struct {
	Prefix string `json:"prefix"`
}

// ChangeSession changes what is not nil.
type ChangeSession struct {
	Session SessionID `json:"session"`
	// Title names the session, and keeps the name.
	Title     *string    `json:"title,omitempty"`
	Model     *ModelRef  `json:"model,omitempty"`
	Small     *ModelRef  `json:"small,omitempty"`
	Effort    *Effort    `json:"effort,omitempty"`
	Approvals *Approvals `json:"approvals,omitempty"`
}

// ListMessages asks for the messages before one, in order.
type ListMessages struct {
	Session SessionID `json:"session"`
	// Before is the message they end before, 0 for the end of the session.
	Before MessageID `json:"before,omitempty"`
	Limit  int       `json:"limit,omitempty"`
}

// Prompt is what the user says.
type Prompt struct {
	Session SessionID `json:"session"`
	Text    string    `json:"text"`
	Files   []File    `json:"files,omitempty"`
	// Run gives the prompt a turn of its own by this name. One without it
	// that comes while a turn runs joins that turn.
	Run RunID `json:"run,omitempty"`
}

// Accepted is what became of a prompt.
type Accepted struct {
	// Run is the turn it is part of, or will have.
	Run RunID `json:"run"`
	// Queued reports that it waits for the turn that runs.
	Queued bool `json:"queued,omitempty"`
}

// Compact asks for the history of a session to be summed up for the model.
type Compact struct {
	Session SessionID `json:"session"`
	// Instructions say what the summary should keep.
	Instructions string `json:"instructions,omitempty"`
}

// Restores is what a rewind puts back.
type Restores string

// What a rewind may put back.
const (
	RestoreConversation Restores = "conversation"
	RestoreFiles        Restores = "files"
	RestoreBoth         Restores = "both"
)

// Known reports whether r is one of them.
func (r Restores) Known() bool {
	return r == RestoreConversation || r == RestoreFiles || r == RestoreBoth
}

// LookBack asks what putting the files back as they were before a prompt
// would change.
type LookBack struct {
	Session SessionID `json:"session"`
	Prompt  MessageID `json:"prompt"`
}

// Past is how the files of a project differ from what they were before a
// prompt.
type Past struct {
	// Kept reports that they were kept then. Otherwise only the conversation
	// can be put back.
	Kept bool `json:"kept"`
	// Count is how many files would change, whoever changed them since, and
	// Changes the first of them.
	Count   int          `json:"count"`
	Changes []FileChange `json:"changes,omitempty"`
}

// FileChange is what a rewind does to a file.
type FileChange struct {
	Path   string         `json:"path"`
	Change FileChangeKind `json:"change"`
}

// FileChangeKind is how a file changes.
type FileChangeKind string

// How a file changes.
const (
	FileCreated FileChangeKind = "created"
	FileChanged FileChangeKind = "changed"
	FileDeleted FileChangeKind = "deleted"
)

// Rewind asks for a session, its project or both to be put back as they were
// before a prompt.
type Rewind struct {
	Session SessionID `json:"session"`
	Prompt  MessageID `json:"prompt"`
	Restore Restores  `json:"restore"`
}

// Rewound is what a rewind did, with what the prompt held, to say it anew.
type Rewound struct {
	Text  string `json:"text"`
	Files []File `json:"files,omitempty"`
	// Changed is how many files of the project changed.
	Changed int `json:"changed"`
}

// AnswerApproval answers an approval.
type AnswerApproval struct {
	Session  SessionID `json:"session"`
	Ask      AskID     `json:"ask"`
	Decision Decision  `json:"decision"`
}

// AnswerForm answers a form, one reply to each question, or dismisses it
// with none.
type AnswerForm struct {
	Session   SessionID `json:"session"`
	Ask       AskID     `json:"ask"`
	Replies   []Reply   `json:"replies,omitempty"`
	Dismissed bool      `json:"dismissed,omitempty"`
}

// StopJob ends a background job.
type StopJob struct {
	Session SessionID `json:"session"`
	Job     JobID     `json:"job"`
}

// Follow asks for the events of a topic after a cursor.
type Follow struct {
	Topic Topic `json:"topic"`
	// After is where to begin, the zero cursor for now, which the event
	// Following then tells.
	After Cursor `json:"after,omitzero"`
}

// Workspaces keeps the directories sessions work in.
type Workspaces interface {
	// OpenWorkspace is the workspace at a path, new when there is none.
	OpenWorkspace(ctx context.Context, req OpenWorkspace) (Workspace, error)
	// Workspaces lists them, the latest opened first.
	Workspaces(ctx context.Context, req None) ([]Workspace, error)
	TrustWorkspace(ctx context.Context, req TrustWorkspace) (Workspace, error)
}

// Sessions keeps the sessions.
type Sessions interface {
	CreateSession(ctx context.Context, req NewSession) (Session, error)
	Sessions(ctx context.Context, req ListSessions) ([]Session, error)
	FindSession(ctx context.Context, req FindSession) (Session, error)
	ChangeSession(ctx context.Context, req ChangeSession) (Session, error)
	// DeleteSession cancels its turn and deletes it with all it made.
	DeleteSession(ctx context.Context, id SessionID) (None, error)
	// Snapshot is the session as it stands, for events to be applied to.
	Snapshot(ctx context.Context, id SessionID) (View, error)
	Messages(ctx context.Context, req ListMessages) ([]Message, error)
	// Models are the models the user may choose.
	Models(ctx context.Context, req None) ([]Model, error)
}

// Turns runs them. A turn goes on when whoever asked for it is gone.
type Turns interface {
	// Prompt begins a turn, or waits for the one that runs. What waited when
	// the service ended still does: it goes on before the next prompt, or by
	// an empty one.
	Prompt(ctx context.Context, req Prompt) (Accepted, error)
	// Cancel ends the turn that runs and drops the prompts queued so far,
	// which it returns.
	Cancel(ctx context.Context, id SessionID) ([]Queued, error)
	// ClearQueue drops the prompts that wait, which it returns.
	ClearQueue(ctx context.Context, id SessionID) ([]Queued, error)
	Compact(ctx context.Context, req Compact) (None, error)
	StopJob(ctx context.Context, req StopJob) (None, error)
}

// Rewinds takes sessions back to an earlier prompt.
type Rewinds interface {
	LookBack(ctx context.Context, req LookBack) (Past, error)
	// Rewind is refused while a turn runs or prompts wait. It goes on when
	// whoever asked for it is gone.
	Rewind(ctx context.Context, req Rewind) (Rewound, error)
}

// Asks answers what waits for the user. The first answer counts; a later
// one is ErrAnswered.
type Asks interface {
	AnswerApproval(ctx context.Context, req AnswerApproval) (None, error)
	AnswerForm(ctx context.Context, req AnswerForm) (None, error)
}

// Events tells what happens.
type Events interface {
	// Follow hands deliver each event of the topic after the cursor, in
	// order and without a gap, until ctx ends or deliver fails, and returns
	// why. ErrSnapshotNeeded is a cursor whose events are gone.
	Follow(ctx context.Context, req Follow, deliver func(Event) error) error
}

// Service is all of it.
type Service interface {
	Workspaces
	Sessions
	Turns
	Rewinds
	Asks
	Events
}
