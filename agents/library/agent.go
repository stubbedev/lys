package library

import (
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/toolname"
)

const agents = "agents"

// Role is what a subagent is told and which tools it has.
type Role struct {
	Name string `json:"name"`
	// Prompt is added to the instructions that every session has.
	Prompt string `json:"prompt,omitempty"`
	// Only are the tools it has, every one its parent has when there are none
	// named, and Without those that it has not.
	Only    []string `json:"only,omitempty"`
	Without []string `json:"without,omitempty"`
}

// Has reports whether the role has a tool.
func (r Role) Has(tool string) bool {
	return (len(r.Only) == 0 || slices.Contains(r.Only, tool)) && !slices.Contains(r.Without, tool)
}

// ModelChoice is the model of an agent: one of the choices below, or a
// provider and a model as the configuration writes them.
type ModelChoice string

// The choices that name no model.
const (
	// ModelLarge is the model of the session that starts the agent, and
	// ModelSmall the small one of that session.
	ModelLarge ModelChoice = "large"
	ModelSmall ModelChoice = "small"
)

// Agent is a kind of subagent.
type Agent struct {
	Role
	Description string
	Model       ModelChoice
	Effort      agentsapi.Effort
	// Skills are those whose text it is given from the beginning.
	Skills []string
	// Worktree is one that always works in a worktree of its own.
	Worktree bool
	// Project is one that the project brings, not the user.
	Project bool
	Path    string
	// Problem is why it cannot be used, "" when it can.
	Problem string
}

// Builtin are the kinds there are without anybody writing them.
func Builtin() []Agent {
	return []Agent{
		{
			Name: "general", Prompt: "Do the whole of the task you are given, and check your work as the user's instructions say.",
			Description: "Any task that can be told in one message, with every tool", Model: ModelLarge,
		},
		{
			Name: "explore", Only: []string{toolname.Read, toolname.Search, toolname.Fetch, toolname.LSP, toolname.Skill},
			Prompt:      "Find out what you are asked, as fast as you can, and change nothing. Answer with what you found and where, as path:line, and say what you did not find.",
			Description: "Finding things out in files and on the web, on a fast model that changes nothing", Model: ModelSmall,
		},
	}
}

// list is names that YAML has as a list or as text with commas.
type list []string

// UnmarshalYAML implements yaml.Unmarshaler.
func (l *list) UnmarshalYAML(node *yaml.Node) error {
	if node.Kind == yaml.SequenceNode {
		return node.Decode((*[]string)(l))
	}
	var text string
	if err := node.Decode(&text); err != nil {
		return err
	}
	*l = splitNames(text)
	return nil
}

// splitNames parts names at the commas outside of parentheses.
func splitNames(text string) []string {
	var out []string
	depth, from := 0, 0
	take := func(to int) {
		if name := strings.TrimSpace(text[from:to]); name != "" {
			out = append(out, name)
		}
		from = to + 1
	}
	for i, r := range text {
		switch {
		case r == '(':
			depth++
		case r == ')':
			depth--
		case r == ',' && depth <= 0:
			take(i)
		}
	}
	take(len(text))
	return out
}

type agentSettings struct {
	Name        string           `yaml:"name"`
	Description string           `yaml:"description"`
	Model       string           `yaml:"model"`
	Effort      agentsapi.Effort `yaml:"effort"`
	Tools       *list            `yaml:"tools"`
	Without     list             `yaml:"disallowedTools"`
	Skills      list             `yaml:"skills"`
	Isolation   string           `yaml:"isolation"`
}

const isolationWorktree = "worktree"

// others are the names that agents of another make have for tools like those
// here.
var others = map[string]string{
	"grep": toolname.Search, "glob": toolname.Search, "ls": toolname.Search, "bash": toolname.Shell, "multiedit": toolname.Edit,
	"webfetch": toolname.Fetch, "todowrite": toolname.Todos, "task": toolname.Agent,
}

// partOfMCP begins the names of single tools of MCP servers.
const partOfMCP = "mcp__"

// toolName is a tool as a definition may name it.
var toolName = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]*$`)

// tools are the tools that names mean, and the names that mean a part of one,
// which cannot be told here.
func tools(names []string) (whole, parts []string) {
	for _, name := range names {
		if !toolName.MatchString(name) || strings.HasPrefix(name, partOfMCP) {
			parts = append(parts, name)
			continue
		}
		name = strings.ToLower(name)
		if own, ok := others[name]; ok {
			name = own
		}
		if !slices.Contains(whole, name) {
			whole = append(whole, name)
		}
	}
	return whole, parts
}

// Agents are the kinds of subagent there are, those that cannot be used among
// them, by their names. One of the user or of the project stands in for a
// built-in one of its name.
func (l Library) Agents(p Project) ([]Agent, error) {
	var out []Agent
	err := l.each(p, agents, func(at source) error {
		entries, err := fs.ReadDir(at.files, ".")
		if absent(err) {
			return nil
		}
		if err == nil && len(entries) > maxFound {
			err = fmt.Errorf("it holds more than %d files", maxFound)
		}
		if err != nil {
			out = append(out, Agent{Name: at.dir, Path: at.dir, Project: at.project, Problem: err.Error()})
			return nil
		}
		for _, e := range entries {
			name, ok := strings.CutSuffix(e.Name(), extension)
			if !ok {
				continue
			}
			if a := at.agent(name); !slices.ContainsFunc(out, func(o Agent) bool { return o.Name == a.Name }) {
				out = append(out, a)
			}
		}
		return nil
	})
	for _, a := range Builtin() {
		if !slices.ContainsFunc(out, func(o Agent) bool { return o.Name == a.Name }) {
			out = append(out, a)
		}
	}
	slices.SortStableFunc(out, func(a, b Agent) int { return strings.Compare(a.Name, b.Name) })
	return out, err
}

func (at source) agent(name string) Agent {
	a := Agent{Name: name, Path: filepath.Join(at.dir, name+extension), Project: at.project}
	var set agentSettings
	text, err := document(at.files, name+extension, &set)
	if err == nil {
		err = a.set(set)
	}
	if err != nil {
		a.Problem = err.Error()
	}
	a.Prompt = text
	return a
}

func (a *Agent) set(set agentSettings) error {
	if set.Name != "" {
		a.Name = set.Name
	}
	a.Description, a.Effort, a.Skills = line(set.Description, maxDescription), set.Effort, set.Skills
	switch set.Model {
	case "", "inherit":
		a.Model = ModelLarge
	default:
		a.Model = ModelChoice(set.Model)
	}
	var parts []string
	if a.Without, parts = tools(set.Without); len(parts) > 0 {
		return fmt.Errorf("it is to be without %s, but a tool can only be left out whole", strings.Join(parts, ", "))
	}
	if set.Tools != nil {
		if a.Only, _ = tools(*set.Tools); len(a.Only) == 0 {
			return errors.New("it names no whole tool")
		}
	}
	switch {
	case !plain.MatchString(a.Name):
		return errors.New("its name is not made of letters, digits, points, - and _")
	case a.Description == "":
		return errors.New("it has no description")
	case a.Effort != agentsapi.EffortDefault && !slices.Contains(agentsapi.Efforts(), a.Effort):
		return fmt.Errorf("there is no effort %q", a.Effort)
	case set.Isolation != "" && set.Isolation != isolationWorktree:
		return fmt.Errorf("there is no isolation %q, only %s", set.Isolation, isolationWorktree)
	}
	a.Worktree = set.Isolation == isolationWorktree
	return nil
}
