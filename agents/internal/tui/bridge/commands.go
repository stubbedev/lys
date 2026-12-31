package bridge

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/internal/tui/commands"
	"github.com/stubbedev/lys/agents/internal/tui/message"
	"github.com/stubbedev/lys/agents/internal/tui/skills"
)

// A command is sent as an invocation by its id, whose body has a line for each
// value that it takes and then what else the user typed.
const givenAs = "="

// givenFor is the body of an invocation for the client to fill.
func givenFor(values []string) string {
	var out strings.Builder
	for _, name := range values {
		out.WriteString(name + givenAs + "$" + name + "\n")
	}
	return out.String() + commands.ArgumentsPlaceholder
}

// given is the body of an invocation with values.
func given(names []string, values map[string]string) string {
	var out strings.Builder
	for _, name := range names {
		out.WriteString(name + givenAs + values[name] + "\n")
	}
	return out.String()
}

// readGiven reads the body of an invocation of a command that takes names.
func readGiven(body string, names []string) (values map[string]string, rest string) {
	values = map[string]string{}
	for i, name := range names {
		after, ok := strings.CutPrefix(body, name+givenAs)
		if !ok {
			return values, strings.TrimSpace(body)
		}
		end := "\n"
		if i+1 < len(names) {
			end += names[i+1] + givenAs
		}
		value, _, _ := strings.Cut(after, end)
		values[name] = value
		body = strings.TrimPrefix(after[len(value):], "\n")
	}
	return values, strings.TrimSpace(body)
}

// valuesOf are the names of what a command takes.
func (w *Workspace) valuesOf(id agentsapi.CommandID) []string {
	w.mu.Lock()
	defer w.mu.Unlock()
	for _, c := range slices.Concat(w.commands, w.prompts) {
		if c.ID == id {
			return c.Values
		}
	}
	return nil
}

func fields(values []string) []commands.Argument {
	out := make([]commands.Argument, len(values))
	for i, name := range values {
		out[i] = commands.Argument{ID: name, Title: name, Required: true}
	}
	return out
}

// CustomCommands implements workspace.Workspace.
func (w *Workspace) CustomCommands() []commands.CustomCommand {
	all, err := w.service.Commands(w.ctx, w.in.ID)
	if err != nil {
		w.failed("The commands were not read", err)
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if err == nil {
		w.commands = all
	}
	var out []commands.CustomCommand
	for _, c := range w.commands {
		if c.Problem == "" {
			one := commands.CustomCommand{ID: string(c.ID), Name: string(c.ID), Content: givenFor(c.Values), Arguments: fields(c.Values), Description: c.Description, ArgumentHint: c.Hint}
			if name, isSkill := strings.CutPrefix(string(c.ID), agentsapi.CommandOfSkill); isSkill {
				one.Skill = &skills.Skill{Name: name, Description: c.Description, SkillFilePath: c.Path}
			}
			out = append(out, one)
		}
	}
	return out
}

// ListMCPPrompts implements workspace.Workspace.
func (w *Workspace) ListMCPPrompts(ctx context.Context) ([]commands.MCPPrompt, error) {
	all, err := servers(w, ctx, w.service.Prompts)
	if err != nil {
		return nil, err
	}
	w.mu.Lock()
	w.prompts = all
	w.mu.Unlock()
	var out []commands.MCPPrompt
	for _, c := range all {
		server, name, ok := strings.Cut(strings.TrimPrefix(string(c.ID), agentsapi.CommandOfServer), ":")
		if ok && c.Problem == "" {
			out = append(out, commands.MCPPrompt{ID: string(c.ID), Title: name, Description: c.Description, PromptID: name, ClientID: server, Arguments: fields(c.Values)})
		}
	}
	return out, nil
}

// GetMCPPrompt implements workspace.Workspace. The service asks the server as
// the prompt is sent, so that what it gives is the invocation.
func (w *Workspace) GetMCPPrompt(server, name string, args map[string]string) (string, error) {
	id := agentsapi.CommandOfServer + server + ":" + name
	return message.FormatPromptInvocation(id, given(w.valuesOf(agentsapi.CommandID(id)), args)), nil
}

// skillCommands are the skills of the project by the commands that they are.
func (w *Workspace) skillCommands() []agentsapi.Command {
	w.mu.Lock()
	defer w.mu.Unlock()
	return slices.DeleteFunc(slices.Clone(w.commands), func(c agentsapi.Command) bool { return !strings.HasPrefix(string(c.ID), agentsapi.CommandOfSkill) })
}

// SkillStates implements workspace.Workspace.
func (w *Workspace) SkillStates() []*skills.SkillState {
	var out []*skills.SkillState
	for _, c := range w.skillCommands() {
		s := &skills.SkillState{Name: strings.TrimPrefix(string(c.ID), agentsapi.CommandOfSkill), Path: c.Path, Err: problem(c.Problem)}
		s.State = skills.StateNormal
		if s.Err != nil {
			s.State = skills.StateError
		}
		out = append(out, s)
	}
	return out
}

// firstPrompt has a model write what agents are to know of a project.
const firstPrompt = `Look at this project and write AGENTS.md at its root, or improve the one that is there.
It is read by coding agents at the start of every session, so keep it short and say only what they
cannot see for themselves: how to build, test and lint, how to run one test, the conventions that the
code follows, how the parts fit together and what is easily got wrong. Take over what CLAUDE.md,
README.md or the rules of other tools already say of this.`

// InitializePrompt implements workspace.Workspace.
func (w *Workspace) InitializePrompt() (string, error) { return firstPrompt, nil }

// FileTrackerRecordRead implements workspace.Workspace.
func (w *Workspace) FileTrackerRecordRead(_ context.Context, id, path string) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.reads[id] == nil {
		w.reads[id] = map[string]time.Time{}
	}
	w.reads[id][w.absolute(path)] = time.Now()
	return nil
}

// FileTrackerLastReadTime implements workspace.Workspace.
func (w *Workspace) FileTrackerLastReadTime(_ context.Context, id, path string) (time.Time, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.reads[id][w.absolute(path)], nil
}

// FileTrackerListReadFiles implements workspace.Workspace.
func (w *Workspace) FileTrackerListReadFiles(_ context.Context, id string) ([]string, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	out := make([]string, 0, len(w.reads[id]))
	for path := range w.reads[id] {
		out = append(out, path)
	}
	slices.Sort(out)
	return out, nil
}
