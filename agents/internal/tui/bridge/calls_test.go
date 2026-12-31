package bridge

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/stubbedev/lys/agents/agentsapi"
	shown "github.com/stubbedev/lys/agents/internal/tui/toolname"
	"github.com/stubbedev/lys/agents/toolname"
)

func TestACallIsToldByTheNamesOfTheClient(t *testing.T) {
	for name, of := range map[string]struct {
		call          agentsapi.Call
		name, server  string
		input         map[string]any
		asItWasCalled bool
	}{
		"shell": {
			call: agentsapi.Call{Tool: toolname.Shell, Args: `{"command":"go test","working_dir":"/p","run_in_background":true}`},
			name: shown.Shell, input: map[string]any{"command": "go test", "working_dir": "/p", "run_in_background": true},
		},
		"read":                     {call: agentsapi.Call{Tool: toolname.Read, Args: `{"path":"a.go"}`}, name: shown.View, asItWasCalled: true},
		"a tool of an MCP server":  {call: agentsapi.Call{Tool: toolname.MCPCall, Args: `{"server":"web","tool":"get","arguments":{"id":7}}`}, name: "mcp_web_get", server: "web", input: map[string]any{"id": 7.0}},
		"one that takes nothing":   {call: agentsapi.Call{Tool: toolname.MCPCall, Args: `{"server":"web","tool":"list"}`}, name: "mcp_web_list", server: "web", input: map[string]any{}},
		"one that is half written": {call: agentsapi.Call{Tool: toolname.Shell, Args: `{"command":"go te`}, name: shown.Shell, asItWasCalled: true},
		"a tool nobody knows":      {call: agentsapi.Call{Tool: "juggle", Args: `{"balls":3}`}, name: "juggle", asItWasCalled: true},
	} {
		t.Run(name, func(t *testing.T) {
			name, input, server := toldCall(of.call)
			if name != of.name || server != of.server {
				t.Errorf("told as %q of %q, not %q of %q", name, server, of.name, of.server)
			}
			if of.asItWasCalled {
				if input != of.call.Args {
					t.Errorf("input %q, not %q", input, of.call.Args)
				}
				return
			}
			var got map[string]any
			if err := json.Unmarshal([]byte(input), &got); err != nil || !reflect.DeepEqual(got, of.input) {
				t.Errorf("input %s, %v, not %v", input, err, of.input)
			}
		})
	}
}

func TestAnswersAreToldBesideTheirQuestions(t *testing.T) {
	call := agentsapi.Call{Tool: toolname.Question, Args: `{"questions":[{"label":"Push","question":"Push it?"},{"label":"Name","question":"Which name?"}]}`}
	for name, of := range map[string]struct {
		call   agentsapi.Call
		result agentsapi.Result
		want   string
	}{
		"both":             {call, agentsapi.Result{Status: agentsapi.StatusOK, Text: "Push: yes\nName: main\nor so"}, "Q1: Push it?\nyes\n\nQ2: Which name?\nmain\nor so"},
		"one is missing":   {call, agentsapi.Result{Status: agentsapi.StatusOK, Text: "Push: yes"}, "Push: yes"},
		"it failed":        {call, agentsapi.Result{Status: agentsapi.StatusDenied, Text: "Push: yes\nName: main"}, "Push: yes\nName: main"},
		"of another tool":  {agentsapi.Call{Tool: toolname.Shell, Args: call.Args}, agentsapi.Result{Status: agentsapi.StatusOK, Text: "Push: yes\nName: a"}, "Push: yes\nName: a"},
		"cannot be parsed": {agentsapi.Call{Tool: toolname.Question, Args: "{"}, agentsapi.Result{Status: agentsapi.StatusOK, Text: "Push: yes"}, "Push: yes"},
	} {
		t.Run(name, func(t *testing.T) {
			if got := toldText(of.result, of.call); got != of.want {
				t.Errorf("told %q, not %q", got, of.want)
			}
		})
	}
}

func TestWhatACommandIsGivenComesBack(t *testing.T) {
	names := []string{"FROM", "TO"}
	for name, of := range map[string]struct {
		body   string
		values map[string]string
		rest   string
	}{
		"filled in":           {given(names, map[string]string{"FROM": "a\nb", "TO": "c=d"}), map[string]string{"FROM": "a\nb", "TO": "c=d"}, ""},
		"free words":          {"fix the build", map[string]string{}, "fix the build"},
		"nothing is asked of": {"", map[string]string{}, ""},
	} {
		t.Run(name, func(t *testing.T) {
			values, rest := readGiven(of.body, names)
			if !reflect.DeepEqual(values, of.values) || rest != of.rest {
				t.Errorf("read %q and %q, not %q and %q", values, rest, of.values, of.rest)
			}
		})
	}
}
