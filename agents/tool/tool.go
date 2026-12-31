// Package tool is what a tool of the agents is: how it is offered to a
// model, what a call of it declares before it runs, and what it may use of
// the session it runs for. Everything a model can do, whether built in, of
// an MCP server or of a skill, is a Tool that a Kit makes.
package tool

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/model"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/mcp"
)

// Tool is something a model may do.
type Tool interface {
	Spec() Spec
	// Plan reads the arguments of a call and tells what it would do. It
	// changes nothing. Its error is what the model is told.
	Plan(ctx context.Context, args json.RawMessage) (Plan, error)
}

// Spec is how a tool is offered and run.
type Spec struct {
	model.Tool
	// Parallel lets calls run beside each other and beside those of other
	// parallel tools; the others run one at a time, in order.
	Parallel bool
	// Repeatable is a tool whose calls change nothing, so that one the
	// service lost may be made again.
	Repeatable bool
	// AsksUser is a tool that is not offered where nobody answers.
	AsksUser bool
	// Deferred is a tool that is offered only once an Output introduces it.
	Deferred bool
	// Public is what a log may repeat of its calls.
	Public mcp.Public
}

// Plan is a call that has read its arguments.
type Plan struct {
	// Action tells the user what the call would do, in one or a few lines.
	Action string
	// Command is the command it runs, "" for none.
	Command string
	// Shows is what exactly the call would run or change, for the user to judge
	// it by, nil where Action tells it all. Its error is why the call cannot be
	// made, which nobody needs to be asked about then.
	Shows func(ctx context.Context) (agentsapi.Detail, error)
	// Claims are what must be allowed before Run; none for a call that
	// touches nothing outside its session.
	Claims []Claim
	// Run makes the call. Live hears of its output as it comes. An error is
	// told to the model after the text of the output.
	Run func(ctx context.Context, live func(text string)) (Output, error)
}

// Claim is one thing a call does, judged by the user's rules.
type Claim struct {
	// Rule names it to the rules as agent_<rule>.
	Rule   string
	Effect op.Effect
	// Files are the files it touches, by absolute paths.
	Files op.Files
	// EachTime is a claim the user is asked about whatever they allowed
	// before.
	EachTime bool
	// Allows tells the user all that the rule stands for, which is what they
	// allow by it from then on. "" is told by the name of the rule.
	Allows string
}

// Output is what a call gave.
type Output struct {
	// Text and Files are what the model reads.
	Text  string
	Files []agentsapi.File
	// Detail is what an interface shows.
	Detail agentsapi.Detail
	// Introduces names the deferred tools that are offered from now on.
	Introduces []string
}

// Host is the session that tools run for.
type Host interface {
	// Seen is the version of the file at path that the model last saw, ""
	// for one it never did, and SetSeen records it.
	Seen(ctx context.Context, path string) (string, error)
	SetSeen(ctx context.Context, path, version string) error
	// Ask puts questions to the user and waits. Answered is false when they
	// dismiss them.
	Ask(ctx context.Context, questions []agentsapi.Question) (replies []agentsapi.Reply, answered bool, err error)
	// AskSecret asks the user for what a program reads without showing it, and
	// waits. It gives the secret its ID and By. The password is for that program
	// alone: no Output, Note or error may tell it.
	AskSecret(ctx context.Context, secret agentsapi.Secret) (agentsapi.SecretAnswer, error)
	SetTodos(ctx context.Context, todos []agentsapi.Todo) error
	// JobChanged tells of a background job that began or ended.
	JobChanged(job agentsapi.Job)
	// ServersChanged is that a server that the tools started stands otherwise,
	// offers something else or finds other problems.
	ServersChanged()
	// Note tells the model something once, before its next answer.
	Note(text string)
	// Blind reports a model that reads no pictures.
	Blind() bool
}

// Place is where the tools of a session work.
type Place struct {
	Session agentsapi.SessionID
	// Root is where the session works, an absolute path: the workspace, or a
	// worktree that was made of it.
	Root string
	// Workspace is the workspace itself.
	Workspace string
	// Scratch is a private directory of the session, which goes with it.
	Scratch string
	// Environ is the environment of its commands.
	Environ []string
	// Trusted reports whether what the project configures may run.
	Trusted func() bool
	// Off reports a language server or MCP server that the user switched off.
	Off func(name string) bool
	// Consents are what of the project the user let start.
	Consents Consents
	// Wrote hears of each file a tool wrote, with the checkpoint.Digest of
	// what it holds then, unless it is nil.
	Wrote func(path, digest string)
	Host  Host
	// Agents starts sessions that help this one, nil where none may be.
	Agents Agents
	// Peers are the other sessions of the user, nil for an agent that works
	// for one, and where nobody can be asked.
	Peers Peers
}

// The names of what several tools do, by which the model asks for it.
const (
	ActionList = "list"
	ActionTell = "tell"
)

// Consents remembers, for a workspace, what of its project the user allowed
// to start, by a digest of all that decides what that does. When the digest
// is another, they are asked again.
type Consents interface {
	Consented(ctx context.Context, to, digest string) (bool, error)
	Consent(ctx context.Context, to, digest string) error
}

// Jobs are the background jobs of a session's tools.
type Jobs interface {
	// Stop ends a job; ErrNoJob is one there is not.
	Stop(id agentsapi.JobID) error
}

// ErrNoJob is a job that is not running.
var ErrNoJob = errors.New("no such job is running")

// Prompts are what others than the user wrote for them to say, as commands.
type Prompts interface {
	Prompts(ctx context.Context) ([]agentsapi.Command, error)
	// Say is what the user says by running a command; ErrNoPrompt is one
	// there is not.
	Say(ctx context.Context, req agentsapi.RunCommand) (Said, error)
}

// Said is a prompt as the user sends it.
type Said struct {
	Text  string
	Files []agentsapi.File
}

// ErrNoPrompt is a command that is none of these prompts.
var ErrNoPrompt = errors.New("there is no such prompt")

// Set is the tools of one session. Closers end with the session.
type Set struct {
	Tools   []Tool
	Jobs    []Jobs
	Prompts []Prompts
	// Languages and Contexts are the servers that the tools use.
	Languages []LanguageServers
	Contexts  []ContextServers
	Closers   []io.Closer
	// Wrote are told of each file that a tool of the session wrote.
	Wrote []func(path string)
}

// Close ends all that the tools left running.
func (s Set) Close() error {
	errs := make([]error, len(s.Closers))
	for i, c := range slices.Backward(s.Closers) {
		errs[i] = c.Close()
	}
	return errors.Join(errs...)
}

// StopJob ends a job of any of the tools.
func (s Set) StopJob(id agentsapi.JobID) error {
	for _, jobs := range s.Jobs {
		if err := jobs.Stop(id); !errors.Is(err, ErrNoJob) {
			return err
		}
	}
	return fmt.Errorf("%s: %w", id, ErrNoJob)
}

// Commands are the prompts of all the tools.
func (s Set) Commands(ctx context.Context) ([]agentsapi.Command, error) {
	var all []agentsapi.Command
	for _, p := range s.Prompts {
		some, err := p.Prompts(ctx)
		if err != nil {
			return nil, err
		}
		all = append(all, some...)
	}
	return all, nil
}

// Say is what the user says by running a prompt of any of the tools.
func (s Set) Say(ctx context.Context, req agentsapi.RunCommand) (Said, error) {
	for _, p := range s.Prompts {
		if said, err := p.Say(ctx, req); !errors.Is(err, ErrNoPrompt) {
			return said, err
		}
	}
	return Said{}, agentsapi.Errorf(agentsapi.CodeNotFound, "there is no command %q", req.Command)
}

// Find is the tool called name; its error lists the tools there are.
func (s Set) Find(name string) (Tool, error) {
	names := make([]string, len(s.Tools))
	for i, t := range s.Tools {
		if names[i] = t.Spec().Name; names[i] == name {
			return t, nil
		}
	}
	return nil, fmt.Errorf("there is no tool %q; the tools are %s", name, strings.Join(names, ", "))
}

// Kit makes the tools of a session.
type Kit func(ctx context.Context, place Place) (Set, error)

// Join is the kits as one, their tools in order.
func Join(kits ...Kit) Kit {
	return func(ctx context.Context, place Place) (Set, error) {
		var all Set
		wrote := place.Wrote
		place.Wrote = func(path, digest string) {
			if wrote != nil {
				wrote(path, digest)
			}
			for _, hear := range all.Wrote {
				hear(path)
			}
		}
		for _, kit := range kits {
			set, err := kit(ctx, place)
			if err != nil {
				return Set{}, errors.Join(err, all.Close())
			}
			all.Tools = append(all.Tools, set.Tools...)
			all.Jobs = append(all.Jobs, set.Jobs...)
			all.Prompts = append(all.Prompts, set.Prompts...)
			all.Languages = append(all.Languages, set.Languages...)
			all.Contexts = append(all.Contexts, set.Contexts...)
			all.Closers = append(all.Closers, set.Closers...)
			all.Wrote = append(all.Wrote, set.Wrote...)
		}
		return all, nil
	}
}
