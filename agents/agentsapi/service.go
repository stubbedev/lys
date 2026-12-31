package agentsapi

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"
)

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
	// Reviewed is the Digest of the Brings that the user was shown, whose hooks
	// and servers then start unasked. It is refused when the project brings
	// something else by now. Without one each is still asked about.
	Reviewed string `json:"reviewed,omitempty"`
}

// BroughtKind is what a project brings something as.
type BroughtKind string

// The kinds. A hook and a server are programs that start by themselves, the
// others are text that agents are told.
const (
	BroughtHook    BroughtKind = "project-hook"
	BroughtServer  BroughtKind = "project-server"
	BroughtCommand BroughtKind = "project-command"
	BroughtSkill   BroughtKind = "project-skill"
	BroughtAgent   BroughtKind = "project-agent"
)

// Brought is something that a project has the agents run or go by.
type Brought struct {
	Kind BroughtKind `json:"kind"`
	Name string      `json:"name"`
	// Path is the file that says so.
	Path string `json:"path"`
	// Text is what it runs or says, word for word, "" for one too long to tell.
	Text string `json:"text,omitempty"`
	// Problem is why it cannot be used, "" when it can.
	Problem string `json:"problem,omitempty"`
	// Trusted is that the user trusted it as it is now.
	Trusted bool `json:"trusted,omitempty"`
}

// Brings is all that a project has the agents run or go by, whether it is
// trusted or not.
type Brings struct {
	Things []Brought `json:"things,omitempty"`
	// Digest changes with any of them, and with the files they run.
	Digest string `json:"digest"`
	// Trusted is that the project is.
	Trusted bool `json:"trusted"`
}

// NewSession is a session to create. What it leaves empty is the config's
// default.
type NewSession struct {
	Workspace WorkspaceID `json:"workspace"`
	// Blank is a session of the workspace that becomes the new one, unless
	// something was said in it by now or it is gone, "" for none.
	Blank SessionID `json:"blank,omitempty"`
	Title string    `json:"title,omitempty"`
	Model ModelRef  `json:"model,omitzero"`
	// Small is the model that writes titles and summaries, Model when none
	// is named.
	Small     ModelRef  `json:"small,omitzero"`
	Effort    Effort    `json:"effort,omitempty"`
	Approvals Approvals `json:"approvals,omitempty"`
	// Unattended is a session nobody answers in: it is offered no tool that
	// asks the user, and what needs an approval is denied.
	Unattended bool `json:"unattended,omitempty"`
}

// Branches are those of the repository a workspace is in.
type Branches struct {
	// Copies is that copies can be made: it is in a repository that has a
	// commit.
	Copies bool `json:"copies"`
	// Current is the one that is checked out, "" for none.
	Current string `json:"current,omitempty"`
	// Names are the branches, the latest committed to first.
	Names []string `json:"names,omitempty"`
}

// Copy is what is only in the copy of a project.
type Copy struct {
	// Gone is that somebody else deleted its folder.
	Gone bool `json:"gone,omitempty"`
	// Files are those that were changed in it and are not the same in the
	// project, and Commits those on no other branch, the latest first.
	Files   []string `json:"files,omitempty"`
	Commits []string `json:"commits,omitempty"`
	// Ignored are files that git ignores, as what was built there.
	Ignored []string `json:"ignored,omitempty"`
	// Digest changes with any of it.
	Digest string `json:"digest"`
}

// Holds reports whether anything is only there.
func (c Copy) Holds() bool { return len(c.Files)+len(c.Commits)+len(c.Ignored) > 0 }

// BroughtOver is what came to a workspace from the copy of a session.
type BroughtOver struct {
	// Files are those that changed.
	Files []string `json:"files,omitempty"`
	// Clashes are those that were changed in both so that they do not go
	// together. Then nothing was changed.
	Clashes []string `json:"clashes,omitempty"`
	Undo    TakeBack `json:"undo,omitzero"`
}

// TakeBack undoes that changes were brought over. It is part of the answer to
// BringOver.
type TakeBack struct {
	Session SessionID `json:"session"`
	// Before and After are the trees of the files of the workspace, and
	// Brought is what was brought over before.
	Before  string `json:"before"`
	After   string `json:"after"`
	Brought string `json:"brought,omitempty"`
}

// DropCopy deletes the copy of a session.
type DropCopy struct {
	Session SessionID `json:"session"`
	// Digest is that of the Copy that the user has seen. One that holds
	// something else by now stays.
	Digest string `json:"digest"`
}

// ListSessions asks for sessions, the latest changed first.
type ListSessions struct {
	// Workspace limits them to one, "" for every workspace.
	Workspace WorkspaceID `json:"workspace,omitempty"`
	// Parent lists those that a session started instead, the first one first,
	// whatever else is given but After and Limit.
	Parent SessionID `json:"parent,omitempty"`
	// After continues the list after this session.
	After SessionID `json:"after,omitempty"`
	Limit int       `json:"limit,omitempty"`
}

// SearchSessions asks for the sessions whose title has words, the latest
// created first. Where there are too few, a word that no title has is taken for
// a mistyped one, and then for a part of others.
type SearchSessions struct {
	Words string `json:"words"`
	Limit int    `json:"limit,omitempty"`
}

// FoundSessions is what SearchSessions finds.
type FoundSessions struct {
	Sessions []Session `json:"sessions"`
	// Instead is what was searched for instead of what was typed, "" for
	// nothing else.
	Instead string `json:"instead,omitempty"`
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
	// Place is refused once something was said in the session.
	Place *Place `json:"place,omitempty"`
}

// ListMessages asks for the messages before one, in order.
type ListMessages struct {
	Session SessionID `json:"session"`
	// Before is the message they end before, 0 for the end of the session.
	Before MessageID `json:"before,omitempty"`
	Limit  int       `json:"limit,omitempty"`
}

// FileRef is where a file is in a session: in which part of which message, and
// which of them where that is a result.
type FileRef struct {
	Session SessionID `json:"session"`
	Message MessageID `json:"message"`
	Part    int       `json:"part"`
	Nth     int       `json:"nth,omitempty"`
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

// MaxFiles is how many files a prompt may have, and MaxFile how many bytes one
// may hold.
const (
	MaxFiles = 10
	MaxFile  = 5 << 20
)

// Accepted is what became of a prompt.
type Accepted struct {
	// Run is the turn it is part of, or will have.
	Run RunID `json:"run"`
	// Queued reports that it waits for the turn that runs.
	Queued bool `json:"queued,omitempty"`
}

// CommandID names a command: whose it is, a colon and its name.
type CommandID string

// The beginnings of the ids of commands: those of the user, those of the
// project, the skills of both and the prompts of the servers of MCP, which go
// on with the name of the server and a colon.
const (
	CommandOfUser    = "user:"
	CommandOfProject = "project:"
	CommandOfSkill   = "skill:"
	CommandOfServer  = "mcp:"
)

// Command is a prompt that the user, a project or a server of MCP wrote
// beforehand, or a skill, to be run by its name.
type Command struct {
	ID          CommandID `json:"id"`
	Description string    `json:"description,omitempty"`
	// Hint tells which arguments it takes.
	Hint string `json:"hint,omitempty"`
	// Values are the names of what it has to be given, in order.
	Values []string `json:"values,omitempty"`
	// Path is the file it is in, "" for one of a server, and Text what it
	// says, which a list of commands leaves out.
	Path string `json:"path,omitempty"`
	Text string `json:"text,omitempty"`
	// Problem is why it cannot be run, "" when it can.
	Problem string `json:"problem,omitempty"`
}

// ReadCommand names a command of a workspace.
type ReadCommand struct {
	Workspace WorkspaceID `json:"workspace"`
	Command   CommandID   `json:"command"`
}

// RunCommand asks for a prompt made of a command.
type RunCommand struct {
	Session SessionID `json:"session"`
	Command CommandID `json:"command"`
	// Arguments are what the user typed after its name, and Values what they
	// gave for some of its values by their names.
	Arguments string            `json:"arguments,omitempty"`
	Values    map[string]string `json:"values,omitempty"`
	Files     []File            `json:"files,omitempty"`
	Run       RunID             `json:"run,omitempty"`
}

// Given are the values that r has for needed and optional: those given by
// name, and the words of the arguments for the others in order, the last of
// which gets all that is left. Left is what nothing took.
func (r RunCommand) Given(needed, optional []string) (given map[string]string, left string, err error) {
	names := slices.Concat(needed, optional)
	for _, name := range slices.Sorted(maps.Keys(r.Values)) {
		if !slices.Contains(names, name) {
			return nil, "", fmt.Errorf("it takes no value %s", name)
		}
	}
	given, left = map[string]string{}, strings.TrimSpace(r.Arguments)
	maps.Copy(given, r.Values)
	missing := slices.DeleteFunc(names, func(name string) bool { return strings.TrimSpace(given[name]) != "" })
	for i, name := range missing {
		if left == "" {
			unmet := slices.DeleteFunc(missing[i:], func(name string) bool { return !slices.Contains(needed, name) })
			if len(unmet) > 0 {
				return nil, "", errors.New("it needs " + strings.Join(unmet, ", "))
			}
			break
		}
		if given[name] = left; i == len(missing)-1 {
			left = ""
			break
		}
		word := strings.Fields(left)[0]
		given[name], left = word, strings.TrimSpace(left[len(word):])
	}
	return given, left, nil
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
func (r Restores) Known() bool { return r.Files() || r.Conversation() }

// Files reports whether r has the files.
func (r Restores) Files() bool { return r == RestoreFiles || r == RestoreBoth }

// Conversation reports whether r has the conversation.
func (r Restores) Conversation() bool { return r == RestoreConversation || r == RestoreBoth }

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
	// Others is how many of all these files somebody else than the session
	// wrote last. Changes begin with them.
	Others int `json:"others"`
}

// FileChange is what a rewind does to a file.
type FileChange struct {
	Path   string         `json:"path"`
	Change FileChangeKind `json:"change"`
	// By wrote what the file holds now, or deleted it.
	By Writer `json:"by"`
}

// Writer is who wrote a file.
type Writer string

// Who wrote a file.
const (
	// WriterSession is a tool of the session that changes files.
	WriterSession Writer = "session"
	// WriterOther is anybody else: the user, another session or a program,
	// one that the session ran among them, as nothing tells whose it was.
	WriterOther Writer = "other"
)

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

// UndoRewind asks for what a rewind changed to be put back as it was before.
// Of the conversation that is also what later rewinds dropped.
type UndoRewind struct {
	Session SessionID `json:"session"`
	Rewind  RewindID  `json:"rewind"`
}

// Rewound is what a rewind did, or the undoing of one.
type Rewound struct {
	// Text and Files are what the prompt held, to say it anew.
	Text  string `json:"text,omitempty"`
	Files []File `json:"files,omitempty"`
	// Changed is how many files of the project changed. Left are those that
	// somebody wrote in the meantime, which were not touched.
	Changed int      `json:"changed"`
	Left    []string `json:"left,omitempty"`
	// Returned is how many messages an undone rewind brought back.
	Returned int `json:"returned,omitempty"`
	// Undo undoes it, 0 when nothing needs to be.
	Undo RewindID `json:"undo,omitempty"`
}

// AnswerApproval answers an approval.
type AnswerApproval struct {
	Session  SessionID `json:"session"`
	Ask      AskID     `json:"ask"`
	Decision Decision  `json:"decision"`
}

// WithdrawAllowance takes back what AllowAlways allowed in a workspace.
type WithdrawAllowance struct {
	Workspace WorkspaceID `json:"workspace"`
	Allowance AllowanceID `json:"allowance"`
}

// KeptDeleted is for how long a deleted session can be brought back.
const KeptDeleted = 30 * 24 * time.Hour

// DeletedSession is a session that can be brought back.
type DeletedSession struct {
	Session Session   `json:"session"`
	Deleted time.Time `json:"deleted"`
}

// AnswerForm answers a form, one reply to each question, or dismisses it
// with none.
type AnswerForm struct {
	Session   SessionID `json:"session"`
	Ask       AskID     `json:"ask"`
	Replies   []Reply   `json:"replies,omitempty"`
	Dismissed bool      `json:"dismissed,omitempty"`
}

// AnswerSecret answers a Secret.
type AnswerSecret struct {
	Session SessionID    `json:"session"`
	Ask     AskID        `json:"ask"`
	Answer  SecretAnswer `json:"answer"`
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
	// TrustWorkspace sets whether what the project configures may run. One that
	// is no more trusted loses its allowances too.
	TrustWorkspace(ctx context.Context, req TrustWorkspace) (Workspace, error)
	// Brings tells what the project would have run, for the user to trust it.
	Brings(ctx context.Context, id WorkspaceID) (Brings, error)
	// Allowances are what the user always allows there, the latest first.
	Allowances(ctx context.Context, id WorkspaceID) ([]Allowance, error)
	// WithdrawAllowance has the user asked about it again.
	WithdrawAllowance(ctx context.Context, req WithdrawAllowance) (None, error)
}

// Sessions keeps the sessions.
type Sessions interface {
	CreateSession(ctx context.Context, req NewSession) (Session, error)
	Sessions(ctx context.Context, req ListSessions) ([]Session, error)
	SearchSessions(ctx context.Context, req SearchSessions) (FoundSessions, error)
	FindSession(ctx context.Context, req FindSession) (Session, error)
	ChangeSession(ctx context.Context, req ChangeSession) (Session, error)
	// DeleteSession cancels its turn and deletes it with those it started.
	// They are kept for KeptDeleted, in which RestoreSession brings them back.
	DeleteSession(ctx context.Context, id SessionID) (None, error)
	RestoreSession(ctx context.Context, id SessionID) (Session, error)
	// DeletedSessions are the user's that can be brought back, the latest
	// deleted first.
	DeletedSessions(ctx context.Context, req None) ([]DeletedSession, error)
	// Snapshot is the session as it stands, for events to be applied to. Files
	// come without their data in it, in the events and in Messages.
	Snapshot(ctx context.Context, id SessionID) (View, error)
	Messages(ctx context.Context, req ListMessages) ([]Message, error)
	// File is a file of a message with its data.
	File(ctx context.Context, req FileRef) (File, error)
	// Activity is what goes on in all sessions, for events to be applied to.
	Activity(ctx context.Context, req None) (Activity, error)
	// Models are the models the user may choose.
	Models(ctx context.Context, req None) ([]Model, error)
}

// Copies are the git worktrees that sessions of the user work in. Of a
// session, its turn has to have ended.
type Copies interface {
	// Branches are what a copy of a workspace can begin with.
	Branches(ctx context.Context, id WorkspaceID) (Branches, error)
	// LookAtCopy tells what would be lost with the copy of a session.
	LookAtCopy(ctx context.Context, id SessionID) (Copy, error)
	// BringOver changes the files of the workspace as they were changed in the
	// copy since it was made or last brought over. It commits nothing, and
	// changes all of them or none.
	BringOver(ctx context.Context, id SessionID) (BroughtOver, error)
	// TakeBack undoes it, unless the files changed since.
	TakeBack(ctx context.Context, req TakeBack) (None, error)
	// DropCopy deletes a copy with its branch, after which the session works
	// in the workspace itself.
	DropCopy(ctx context.Context, req DropCopy) (Session, error)
}

// Turns runs them. A turn goes on when whoever asked for it is gone.
type Turns interface {
	// Prompt begins a turn, or waits for the one that runs. What waited when
	// the service ended still does: it goes on before the next prompt, or by
	// an empty one. An agent that another session started hears it at its next
	// step, and goes on by it when it has ended.
	Prompt(ctx context.Context, req Prompt) (Accepted, error)
	// Cancel ends the turn that runs and drops the prompts queued so far,
	// which it returns. It ends the agents that the session started too, but
	// none that started it.
	Cancel(ctx context.Context, id SessionID) ([]Waiting, error)
	// ClearQueue drops the prompts that wait, which it returns.
	ClearQueue(ctx context.Context, id SessionID) ([]Waiting, error)
	Compact(ctx context.Context, req Compact) (None, error)
	StopJob(ctx context.Context, req StopJob) (None, error)
}

// Goals has sessions work until something is reached.
type Goals interface {
	// SetGoal gives the session a goal in place of the one it has, and prompts
	// it with that.
	SetGoal(ctx context.Context, req SetGoal) (Accepted, error)
	// ClearGoal drops the goal. A turn that runs is not judged by it any more.
	ClearGoal(ctx context.Context, id SessionID) (None, error)
}

// Commands runs what the user and, in a trusted workspace, its project wrote
// for the agents.
type Commands interface {
	// Commands lists those that are files, and those that cannot be run with
	// why.
	Commands(ctx context.Context, id WorkspaceID) ([]Command, error)
	// Prompts lists those of the servers of MCP that the session may use,
	// which starts them. A server that does not start is one that cannot be
	// run.
	Prompts(ctx context.Context, id SessionID) ([]Command, error)
	ReadCommand(ctx context.Context, req ReadCommand) (Command, error)
	// RunCommand is Prompt with the text of a command. One that lacks a
	// value is refused, and the error names it.
	RunCommand(ctx context.Context, req RunCommand) (Accepted, error)
}

// ServerTool is a tool of an MCP server.
type ServerTool struct {
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
}

// Servers knows the MCP servers of the user.
type Servers interface {
	// ServerTools starts the user's server of that name, on or off, and lists
	// all that it offers, what the user left out too.
	ServerTools(ctx context.Context, server string) ([]ServerTool, error)
}

// Rewinds takes sessions back to an earlier prompt.
type Rewinds interface {
	LookBack(ctx context.Context, req LookBack) (Past, error)
	// Rewind is refused while a turn runs or prompts wait. It goes on when
	// whoever asked for it is gone. The files are kept as they are first, and
	// none changes when they cannot be. When it fails after that, the
	// session's Undo still undoes what it did.
	Rewind(ctx context.Context, req Rewind) (Rewound, error)
	// UndoRewind brings the messages back until the session goes on, with a
	// prompt or a summary, and the files while they are kept. It is a rewind
	// itself, and its files can be put back in turn.
	UndoRewind(ctx context.Context, req UndoRewind) (Rewound, error)
}

// Asks answers what waits for the user. The first answer counts; a later
// one is ErrAnswered.
type Asks interface {
	AnswerApproval(ctx context.Context, req AnswerApproval) (None, error)
	AnswerForm(ctx context.Context, req AnswerForm) (None, error)
	// AnswerSecret hands the password to the program and keeps it nowhere.
	AnswerSecret(ctx context.Context, req AnswerSecret) (None, error)
}

// Attention is what the user has before them, which nobody has to tell them of
// elsewhere.
type Attention interface {
	// Attend tells that a client shows the session where the user is: in the
	// window that has the keyboard. It lasts until ctx ends, and returns why.
	Attend(ctx context.Context, id SessionID) (None, error)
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
	Copies
	Turns
	Goals
	Commands
	Servers
	Rewinds
	Inspections
	Providers
	Asks
	Attention
	Events
}
