package hook

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/programs"
	"github.com/stubbedev/lys/agents/tool/tooltest"
	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/config/configtest"
)

type user struct {
	*testing.T
	root, scratch string
	settings      *config.Service
	trusted       bool
	consents      tooltest.Consents
}

func open(t *testing.T) *user {
	t.Helper()
	top, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	u := &user{T: t, root: filepath.Join(top, "work"), settings: configtest.Main(t, ""), scratch: filepath.Join(top, "scratch"), consents: tooltest.Consents{}}
	if err := os.MkdirAll(u.root, 0o700); err != nil {
		t.Fatal(err)
	}
	return u
}

func (u *user) write(path, text string) string {
	u.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		u.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o700); err != nil {
		u.Fatal(err)
	}
	return path
}

// hooks sets the hooks of the user, a flow list of YAML.
func (u *user) hooks(list string) {
	u.Helper()
	u.settings = configtest.Main(u.T, "agents: {hooks: "+list+"}")
}

// script sets one hook of the user, a command of the shell.
func (u *user) script(event config.AgentHookEvent, script string) {
	u.Helper()
	u.hooks(fmt.Sprintf(`[{event: %s, name: h, command: [sh, -c, %q]}]`, event, script))
}

func (u *user) due(in Input) (Due, error) {
	u.Helper()
	return New(OwnOf(u.settings)).Due(u.Context(), Place{
		Root: u.root, Scratch: u.scratch, Environ: []string{"PATH=" + os.Getenv("PATH"), "GIVEN=yes"}, Trusted: func() bool { return u.trusted }, Consents: u.consents,
	}, in)
}

func (u *user) run(in Input) Answer {
	u.Helper()
	due, err := u.due(in)
	if err != nil {
		u.Fatal(err)
	}
	answer, err := due.Run(u.Context())
	if err != nil {
		u.Fatal(err)
	}
	return answer
}

func TestWhatAHookSays(t *testing.T) {
	for script, want := range map[string]Answer{
		"exit 0":                              {},
		"echo ' '":                            {},
		`echo '{}'`:                           {},
		`echo '{"decision":"allow"}'`:         {},
		"echo no such thing >&2; exit 2":      {Refused: "h: no such thing", Runs: runs(agentsapi.HookRefused, "no such thing")},
		"exit 2":                              {Refused: "h: it gives no reason", Runs: runs(agentsapi.HookRefused, "it gives no reason")},
		"echo enough >&2; exit 49":            {Halted: "h: enough", Runs: runs(agentsapi.HookHalted, "enough")},
		`echo '{"halt":true,"reason":"now"}'`: {Halted: "h: now", Runs: runs(agentsapi.HookHalted, "now")},
		`echo '{"decision":"deny","reason":"no","context":"try b"}'`: {Refused: "h: no", Context: []string{"The hook h says: try b"}, Runs: runs(agentsapi.HookRefused, "no")},
		`echo '{"decision":"block","reason":"no"}'`:                  {Refused: "h: no", Runs: runs(agentsapi.HookRefused, "no")},
		`echo '{"context":"mind c"}'`:                                {Context: []string{"The hook h says: mind c"}, Runs: runs(agentsapi.HookTold, "mind c")},
		"echo oh >&2; exit 1":                                        {Runs: runs(agentsapi.HookFailed, "it ended with status 1: oh")},
		"echo hello":                                                 {Runs: runs(agentsapi.HookFailed, "read its answer: invalid character 'h' looking for beginning of value")},
		`echo '{} {}'`:                                               {Runs: runs(agentsapi.HookFailed, "read its answer: something follows the object")},
		`echo '{"decision":"ask"}'`:                                  {Runs: runs(agentsapi.HookFailed, `it answers with the decision "ask"`)},
		`echo '{"updated_input":{"a":1}}'`:                           {Runs: runs(agentsapi.HookFailed, `read its answer: json: unknown field "updated_input"`)},
		"head -c 70000 /dev/zero":                                    {Runs: runs(agentsapi.HookFailed, "it wrote more than 65536 bytes")},
	} {
		u := open(t)
		u.script(config.AgentHookStop, script)
		if got := u.run(Input{Event: config.AgentHookStop}); !reflect.DeepEqual(got, want) {
			t.Errorf("%s says %+v, want %+v", script, got, want)
		}
	}
}

func runs(outcome agentsapi.HookOutcome, text string) []agentsapi.HookRun {
	return []agentsapi.HookRun{{Name: "h", Event: string(config.AgentHookStop), Outcome: outcome, Text: text}}
}

func TestAHookReadsWhatHappens(t *testing.T) {
	u := open(t)
	u.trusted = true
	u.script(config.AgentHookPreToolUse, "cat > got; echo $GIVEN >> got")
	u.run(Input{Event: config.AgentHookPreToolUse, Session: "s", Dir: u.root, Tool: "edit", Args: json.RawMessage(`{"path":"a"}`)})
	got, err := os.ReadFile(filepath.Join(u.root, "got"))
	if want := `{"event":"PreToolUse","session_id":"s","cwd":"` + u.root + `","tool_name":"edit","tool_input":{"path":"a"}}yes` + "\n"; err != nil || string(got) != want {
		t.Errorf("it reads %s, %v", got, err)
	}
}

func TestHooksRunForTheirEventAndTool(t *testing.T) {
	u := open(t)
	u.hooks(`[
		{event: PreToolUse, matcher: edit|write, command: [a]}, {event: SessionStart, command: [d]}, {event: PreToolUse, command: [b, "1"]},
		{event: PreToolUse, name: again, command: [b, "1"]}, {event: PreToolUse, command: [b, "2"]}, {event: PreToolUse, matcher: mcp_.*, command: [c]}]`)
	for _, tc := range []struct {
		in   Input
		want string
	}{
		{Input{Event: config.AgentHookPreToolUse, Tool: "edit"}, "a|b 1|b 2"},
		{Input{Event: config.AgentHookPreToolUse, Tool: "editor"}, "b 1|b 2"},
		{Input{Event: config.AgentHookPreToolUse, Tool: "mcp_call"}, "b 1|b 2|c"},
		{Input{Event: config.AgentHookSessionStart}, "d"},
		{Input{Event: config.AgentHookStop}, ""},
	} {
		due, err := u.due(tc.in)
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, h := range due.hooks {
			got = append(got, strings.Join(h.Command, " "))
		}
		if strings.Join(got, "|") != tc.want || due.None() != (tc.want == "") {
			t.Errorf("%+v runs %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestHooksThatCannotBeReadAreAnError(t *testing.T) {
	for list, want := range map[string]string{
		`{}`:                              "read your hooks: read agents.hooks",
		`[{event: Never, command: [a]}]`:  "read your hooks: read agents.hooks",
		`[{event: Stop}]`:                 "missing field",
		`[{event: Stop, command: a b}]`:   "read your hooks: read agents.hooks",
		`[{event: Stop, command: []}]`:    "agents.hooks[0]: it has no command",
		`[{event: Stop, command: [./a]}]`: "from the root",
		`[{event: Stop, command: [a], timeout-seconds: 601}]`:                       "timeout",
		`[{event: Stop, command: [a], matcher: x}]`:                                 "matched",
		`[{event: PreToolUse, command: [a], matcher: "("}]`:                         "missing closing )",
		"[" + strings.Repeat("{event: Stop, command: [a]},", programs.Most+1) + "]": "more than",
	} {
		u := open(t)
		u.hooks(list)
		if _, err := u.due(Input{Event: config.AgentHookStop}); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%.60s gives %v, want %s", list, err, want)
		}
	}
	for text, want := range map[string]string{
		`{`: "unexpected EOF", `{"hook": {}}`: "unknown field", `{"hooks": {"Never": []}}`: `no event "Never"`,
		`{"hooks": {"Stop": [{"command": "a b"}]}}`: "cannot unmarshal string", `{"hooks": {"Stop": [{"command": ["a"], "timeout": 601}]}}`: "timeout",
	} {
		u := open(t)
		u.trusted = true
		u.write(filepath.Join(u.root, projectFile), text)
		if _, err := u.due(Input{Event: config.AgentHookStop}); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("a project's %s gives %v, want %s", text, err, want)
		}
	}
	u := open(t)
	u.write(filepath.Join(u.root, projectFile), "{")
	if _, err := u.due(Input{Event: config.AgentHookStop}); err != nil {
		t.Errorf("the hooks of a project nobody trusts are read: %v", err)
	}
	u.trusted = true
	if _, err := u.due(Input{Event: config.AgentHookStop}); err == nil {
		t.Error("the broken hooks of a project are passed over")
	}
}

func TestTheHooksOfAProjectStartOnceTheyAreAllowed(t *testing.T) {
	u := open(t)
	script := u.write(filepath.Join(u.root, "check.sh"), "#!/bin/sh\nexit 2\n")
	theirs := filepath.Join(u.root, projectFile)
	u.write(theirs, `{"hooks": {"Stop": [{"command": ["./check.sh"]}], "SessionStart": [{"command": ["true"]}]}}`)
	u.script(config.AgentHookStop, `echo '{"context":"mine"}'`)
	in := Input{Event: config.AgentHookStop}
	if got := u.run(in); got.Refused != "" || len(got.Context) != 1 {
		t.Errorf("without trust they say %+v", got)
	}
	u.trusted = true
	asked := func(want bool) Due {
		t.Helper()
		due, err := u.due(in)
		if err != nil {
			t.Fatal(err)
		}
		start, ok := due.Start()
		if !ok || start.Claims[0].EachTime != want {
			t.Errorf("asked %v, %+v, want %v", ok, start, want)
		}
		if !strings.Contains(start.Action, "SessionStart: true\nStop: ./check.sh") {
			t.Errorf("the user is asked %q", start.Action)
		}
		return due
	}
	allow := func(due Due) {
		t.Helper()
		if err := due.Allowed(t.Context()); err != nil {
			t.Error(err)
		}
	}
	due := asked(true)
	if left := due.Without(); len(left.hooks) != 1 || left.hooks[0].project {
		t.Errorf("without them there are %+v", left.hooks)
	}
	allow(due)
	if got := u.run(in); got.Refused != "check.sh: it gives no reason" || len(got.Context) != 1 {
		t.Errorf("once allowed they say %+v", got)
	}
	asked(false)
	u.write(script, "#!/bin/sh\nexit 0\n")
	due = asked(true)
	u.write(script, "#!/bin/sh\nexit 1\n")
	if err := due.Allowed(t.Context()); err == nil {
		t.Error("what changed while the user was asked is allowed")
	}
	allow(asked(true))
	u.write(theirs, `{"hooks": {"Stop": [{"command": ["./check.sh"]}], "SessionStart": [{"command": ["true"], "timeout": 1}]}}`)
	u.write(filepath.Join(u.root, "package.json"), "{}")
	data, err := os.ReadFile(theirs)
	if err != nil {
		t.Fatal(err)
	}
	u.write(theirs, string(data))
	if due, err := u.due(in); err != nil {
		t.Error(err)
	} else if start, ok := due.Start(); !ok || !start.Claims[0].EachTime {
		t.Errorf("another configuration is claimed as %+v", start.Claims)
	}
}

func TestAHookOfTheUserThatRunsTheProjectNeedsTheSame(t *testing.T) {
	u := open(t)
	script := u.write(filepath.Join(u.root, "check.sh"), "#!/bin/sh\nexit 2\n")
	for _, command := range [][]string{{script}, {"sh", script}} {
		u.trusted, u.consents = false, tooltest.Consents{}
		u.hooks("[{event: Stop, command: [" + strings.Join(command, ", ") + "]}]")
		if got := u.run(Input{Event: config.AgentHookStop}); got.Refused != "" || len(got.Runs) != 1 || got.Runs[0].Outcome != agentsapi.HookFailed {
			t.Errorf("%v without trust says %+v", command, got)
		}
		u.trusted = true
		if due, err := u.due(Input{Event: config.AgentHookStop}); err != nil {
			t.Error(err)
		} else if start, ok := due.Start(); !ok || !start.Claims[0].EachTime {
			t.Errorf("%v is claimed as %+v", command, start.Claims)
		}
	}
}

func TestAHookThatTakesTooLongFails(t *testing.T) {
	u := open(t)
	u.hooks(`[{event: Stop, name: h, command: [sleep, "1000"], timeout-seconds: 1}, {event: Stop, name: gone, command: [no-such-program]}]`)
	got := u.run(Input{Event: config.AgentHookStop})
	if len(got.Runs) != 2 || got.Runs[0].Text != "it did not end in 1s" || !strings.Contains(got.Runs[1].Text, "not found") {
		t.Errorf("they say %+v", got)
	}
	due, err := u.due(Input{Event: config.AgentHookStop})
	if err != nil {
		t.Fatal(err)
	}
	ctx, stop := context.WithCancel(t.Context())
	stop()
	if got, err := due.Run(ctx); err == nil {
		t.Errorf("a turn that was cancelled goes on with %+v", got)
	}
}

// TestAHookWithoutAnAnswerLetsNothingPass asks hooks that cannot answer, and
// mends one.
func TestAHookWithoutAnAnswerLetsNothingPass(t *testing.T) {
	for name, tc := range map[string]struct{ hook, want string }{
		"a missing program": {"command: [no-such-program]", "not found"},
		"a timeout":         {`command: [sleep, "1000"], timeout-seconds: 1`, "it did not end in 1s"},
		"no object":         {"command: [echo, hello]", "read its answer"},
		"an unknown answer": {`command: [echo, '{"decision":"ask"}']`, `the decision "ask"`},
		"another status":    {`command: [sh, -c, "echo oh >&2; exit 1"]`, "it ended with status 1: oh"},
	} {
		for _, event := range config.AgentHookEvents() {
			u := open(t)
			held := func(hook string) {
				t.Helper()
				u.hooks(fmt.Sprintf("[{event: %s, name: h, %s}]", event, hook))
			}
			held(tc.hook)
			got, refuses := u.run(Input{Event: event}), event == config.AgentHookPreToolUse || event == config.AgentHookUserPromptSubmit
			if len(got.Runs) != 1 || got.Runs[0].Outcome != agentsapi.HookFailed || !strings.Contains(got.Runs[0].Text, tc.want) || got.Halted != "" {
				t.Errorf("%s at %s says %+v", name, event, got)
			}
			if refuses != (got.Refused != "") || refuses && (!strings.HasPrefix(got.Refused, "h: "+config.AgentHooksPath+" names it") || !strings.Contains(got.Refused, tc.want)) {
				t.Errorf("%s at %s refuses with %q", name, event, got.Refused)
			}
			held(`command: ["true"]`)
			if got := u.run(Input{Event: event}); got.Refused != "" || len(got.Runs) > 0 {
				t.Errorf("%s at %s once it is mended says %+v", name, event, got)
			}
		}
	}
}

func FuzzHooks(f *testing.F) {
	f.Add([]byte(`{"hooks": {"PreToolUse": [{"name": "a", "matcher": "a|b", "command": ["x", "y"], "timeout": 3}]}}`))
	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) > 4<<10 {
			t.Skip()
		}
		all, err := parse(data)
		if err != nil {
			return
		}
		for _, h := range all {
			if len(h.Command) == 0 || h.patience() <= 0 || !slices.Contains(config.AgentHookEvents(), h.event) || h.name() == "" {
				t.Errorf("%q gives %+v", data, h)
			}
		}
	})
}
