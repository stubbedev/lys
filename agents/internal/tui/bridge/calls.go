package bridge

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/internal/tui/agent"
	"github.com/stubbedev/lys/agents/internal/tui/agent/tools"
	"github.com/stubbedev/lys/agents/internal/tui/hooks"
	"github.com/stubbedev/lys/agents/internal/tui/question"
	shown "github.com/stubbedev/lys/agents/internal/tui/toolname"
	"github.com/stubbedev/lys/agents/tool"
	"github.com/stubbedev/lys/agents/toolname"
)

// arguments are those of every tool whose calls are told otherwise than they
// were made.
type arguments struct {
	Action     string          `json:"action"`
	Path       string          `json:"path"`
	Symbol     string          `json:"symbol"`
	NewName    string          `json:"new_name"`
	Query      string          `json:"query"`
	Name       string          `json:"name"`
	File       string          `json:"file"`
	Command    string          `json:"command"`
	Dir        string          `json:"working_dir"`
	Background bool            `json:"run_in_background"`
	After      int             `json:"background_after"`
	Job        string          `json:"job"`
	Timeout    int             `json:"timeout"`
	Prompt     string          `json:"prompt"`
	Kind       string          `json:"kind"`
	Worktree   bool            `json:"worktree"`
	ID         string          `json:"id"`
	Text       string          `json:"text"`
	Server     string          `json:"server"`
	Tool       string          `json:"tool"`
	Arguments  json.RawMessage `json:"arguments"`
	Questions  []asked         `json:"questions"`
}

type asked struct {
	Label       string                 `json:"label"`
	Question    string                 `json:"question"`
	Description string                 `json:"description"`
	Kind        agentsapi.QuestionKind `json:"kind"`
	Choices     []agentsapi.Choice     `json:"choices"`
}

var questionTypes = map[agentsapi.QuestionKind]question.Type{
	agentsapi.QuestionYesNo:    question.TypeYesNo,
	agentsapi.QuestionSingle:   question.TypeSingleChoice,
	agentsapi.QuestionMultiple: question.TypeMultiChoice,
	agentsapi.QuestionText:     question.TypeFreeText,
}

// toldCall is the name and the input that the client shows a call by, and the
// MCP server of one that asks one. A call that is still being written is told
// by its own input until it can be read.
func toldCall(c agentsapi.Call) (name, input, server string) {
	tell, ok := tellings[c.Tool]
	if !ok {
		return c.Tool, c.Args, ""
	}
	var args arguments
	if err := json.Unmarshal([]byte(c.Args), &args); err != nil {
		name, _, _ = tell(arguments{})
		return name, c.Args, ""
	}
	name, as, server := tell(args)
	if as == nil {
		return name, c.Args, server
	}
	return name, asJSON(as), server
}

// tellings are the tools that the client knows by other names or arguments. A
// nil input is that of the call itself.
var tellings = map[string]func(arguments) (name string, input any, server string){
	toolname.Read: func(arguments) (string, any, string) { return shown.View, nil, "" },
	toolname.Skill: func(a arguments) (string, any, string) {
		return shown.View, tools.ViewParams{FilePath: strings.TrimSuffix(a.Name+"/"+a.File, "/")}, ""
	},
	toolname.Shell: func(a arguments) (string, any, string) {
		return shown.Shell, tools.ShellParams{Command: a.Command, WorkingDir: a.Dir, RunInBackground: a.Background, AutoBackgroundAfter: a.After}, ""
	},
	toolname.Jobs: func(a arguments) (string, any, string) {
		if a.Action != "wait" {
			return toolname.Jobs, nil, ""
		}
		wait := tools.WaitParams{}
		if a.Job != "" {
			wait.WaitFor = []string{a.Job}
		}
		if a.Timeout > 0 {
			wait.TimeoutSeconds = &a.Timeout
		}
		return shown.Wait, wait, ""
	},
	toolname.Agent: func(a arguments) (string, any, string) {
		start := agent.AgentDispatchParams{SubagentType: a.Kind, Prompt: a.Prompt, Blocking: !a.Background}
		if a.Worktree {
			start.Isolation = "worktree"
		}
		return shown.Agent, start, ""
	},
	toolname.Agents: func(a arguments) (string, any, string) {
		if a.Action == tool.ActionList {
			return toolname.Agents, nil, ""
		}
		lead := agent.AgentDispatchParams{Message: a.Text, Cancel: a.Action == "cancel"}
		if a.ID != "" {
			lead.Handles = []string{a.ID}
		}
		return shown.Agent, lead, ""
	},
	toolname.Peers: func(a arguments) (string, any, string) {
		action := a.Action
		if action == tool.ActionTell {
			action = "send"
		}
		return shown.Peer, tools.PeerParams{Action: action, Address: a.ID, Message: a.Text}, ""
	},
	toolname.LSP: func(a arguments) (string, any, string) {
		if a.Action == "diagnostics" {
			return shown.LegacyDiagnostics, map[string]string{"file_path": a.Path}, ""
		}
		symbol := a.Symbol
		if symbol == "" {
			symbol = a.Query
		}
		return shown.LSP, tools.LSPParams{Action: tools.LSPAction(a.Action), Path: a.Path, Symbol: symbol, NewName: a.NewName}, ""
	},
	toolname.MCPTools: func(a arguments) (string, any, string) {
		if a.Server == "" {
			return toolname.MCPTools, nil, ""
		}
		return shown.MCPSearch(a.Server), nil, a.Server
	},
	toolname.MCPCall: func(a arguments) (string, any, string) {
		if a.Server == "" {
			return toolname.MCPCall, nil, ""
		}
		given := a.Arguments
		if len(given) == 0 {
			given = json.RawMessage("{}")
		}
		return "mcp_" + a.Server + "_" + a.Tool, given, a.Server
	},
	toolname.Question: func(a arguments) (string, any, string) {
		form := struct {
			Questions []tools.QuestionItem `json:"questions"`
		}{make([]tools.QuestionItem, len(a.Questions))}
		for i, q := range a.Questions {
			form.Questions[i] = tools.QuestionItem{Label: q.Label, Question: q.Question, Description: q.Description, Type: string(questionTypes[q.Kind])}
			for _, c := range q.Choices {
				form.Questions[i].Choices = append(form.Questions[i].Choices, tools.QuestionChoice{ID: c.Label, Label: c.Label, Description: c.Description})
			}
		}
		return shown.Question, form, ""
	},
}

// toldText is what the client shows of a result: its text, but the answers to
// questions beside what was asked.
func toldText(r agentsapi.Result, c agentsapi.Call) string {
	if c.Tool != toolname.Question || r.Status.Failed() {
		return r.Text
	}
	var args arguments
	if err := json.Unmarshal([]byte(c.Args), &args); err != nil {
		return r.Text
	}
	var out strings.Builder
	rest := r.Text
	for i, q := range args.Questions {
		after, found := strings.CutPrefix(rest, q.Label+": ")
		if !found {
			return r.Text
		}
		answer := after
		rest = ""
		if i+1 < len(args.Questions) {
			next := "\n" + args.Questions[i+1].Label + ": "
			before, _, more := strings.Cut(after, next)
			if !more {
				return r.Text
			}
			answer, rest = before, after[len(before)+1:]
		}
		fmt.Fprintf(&out, "Q%d: %s\n%s\n\n", i+1, q.Question, strings.TrimSpace(answer))
	}
	return strings.TrimSpace(out.String())
}

type hooked struct {
	Hook *hooks.HookMetadata `json:"hook,omitempty"`
}

// metadata tells the client what it draws a result by.
func metadata(r agentsapi.Result, c agentsapi.Call, began time.Time) string {
	d, hook := r.Detail, hooked{hookOf(r)}
	switch c.Tool {
	case toolname.Edit:
		return asJSON(struct {
			tools.EditResponseMetadata
			hooked
		}{tools.EditResponseMetadata{Diff: d.Diff, Additions: d.Added, Removals: d.Removed}, hook})
	case toolname.Write:
		return asJSON(struct {
			tools.WriteResponseMetadata
			hooked
		}{tools.WriteResponseMetadata{Diff: d.Diff, Additions: d.Added, Removals: d.Removed}, hook})
	case toolname.Shell:
		output := r.Text
		return asJSON(struct {
			tools.ShellResponseMetadata
			hooked
		}{tools.ShellResponseMetadata{
			StartTime: began.UnixMilli(), EndTime: began.Add(r.Took).UnixMilli(), Output: output, Description: d.Command, WorkingDirectory: d.Dir,
			ExitCode: d.Exit, Background: d.Job != "", JobID: string(d.Job),
		}, hook})
	case toolname.Skill:
		var args arguments
		if err := json.Unmarshal([]byte(c.Args), &args); err != nil {
			return asJSON(hook)
		}
		return asJSON(struct {
			tools.ViewResponseMetadata
			hooked
		}{tools.ViewResponseMetadata{FilePath: d.Path, Content: r.Text, ResourceType: tools.ViewResourceSkill, ResourceName: args.Name}, hook})
	}
	return asJSON(hook)
}

// hookOf is what hooks did beside a call, nil for nothing.
func hookOf(r agentsapi.Result) *hooks.HookMetadata {
	runs := r.Detail.Hooks
	if len(runs) == 0 {
		return nil
	}
	out := &hooks.HookMetadata{HookCount: len(runs), Decision: hooks.DecisionAllow.String()}
	for _, h := range runs {
		one := hooks.HookInfo{Name: h.Name, Event: h.Event, Reason: h.Text}
		if r.Status == agentsapi.StatusDenied && h.Outcome == agentsapi.HookRefused {
			one.Decision, out.Decision, out.Reason = hooks.DecisionDeny, hooks.DecisionDeny.String(), h.Text
		}
		out.Hooks = append(out.Hooks, one)
	}
	return out
}
