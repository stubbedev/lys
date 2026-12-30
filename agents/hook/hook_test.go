package hook

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/tool/tooltest"
	"github.com/stubbedev/lys/lib/xdg"
)

type user struct {
	*testing.T
	root, config, scratch string
	trusted               bool
	consents              tooltest.Consents
}

func open(t *testing.T) *user {
	t.Helper()
	top, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	u := &user{T: t, root: filepath.Join(top, "work"), config: filepath.Join(top, "config", agentsapi.Program, file), scratch: filepath.Join(top, "scratch"), consents: tooltest.Consents{}}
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

// hooks writes a file of hooks, each for an event a shell command.
func (u *user) hooks(path string, event Event, scripts ...string) {
	u.Helper()
	var all []config
	for _, script := range scripts {
		all = append(all, config{Name: script, Command: []string{"sh", "-c", script}})
	}
	data, err := json.Marshal(map[string]any{"hooks": map[Event][]config{event: all}})
	if err != nil {
		u.Fatal(err)
	}
	u.write(path, string(data))
}

func (u *user) due(in Input) (Due, error) {
	u.Helper()
	env := xdg.Env(func(name string) string {
		return map[string]string{"HOME": "/home/u", xdg.ConfigHomeEnv: filepath.Dir(filepath.Dir(u.config))}[name]
	})
	return New(env).Due(u.Context(), Place{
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
		data, err := json.Marshal(map[string]any{"hooks": map[Event]any{Stop: []config{{Name: "h", Command: []string{"sh", "-c", script}}}}})
		if err != nil {
			t.Fatal(err)
		}
		u.write(u.config, string(data))
		if got := u.run(Input{Event: Stop}); !reflect.DeepEqual(got, want) {
			t.Errorf("%s says %+v, want %+v", script, got, want)
		}
	}
}

func runs(outcome agentsapi.HookOutcome, text string) []agentsapi.HookRun {
	return []agentsapi.HookRun{{Name: "h", Event: string(Stop), Outcome: outcome, Text: text}}
}

func TestAHookReadsWhatHappens(t *testing.T) {
	u := open(t)
	u.trusted = true
	u.hooks(u.config, PreToolUse, "cat > got; echo $GIVEN >> got")
	u.run(Input{Event: PreToolUse, Session: "s", Dir: u.root, Tool: "edit", Args: json.RawMessage(`{"path":"a"}`)})
	got, err := os.ReadFile(filepath.Join(u.root, "got"))
	if want := `{"event":"PreToolUse","session_id":"s","cwd":"` + u.root + `","tool_name":"edit","tool_input":{"path":"a"}}yes` + "\n"; err != nil || string(got) != want {
		t.Errorf("it reads %s, %v", got, err)
	}
}

func TestHooksRunForTheirEventAndTool(t *testing.T) {
	u := open(t)
	u.write(u.config, `{"hooks": {
		"PreToolUse": [{"matcher": "edit|write", "command": ["a"]}, {"command": ["b", "1"]}, {"name": "again", "command": ["b", "1"]}, {"command": ["b", "2"]}, {"matcher": "mcp_.*", "command": ["c"]}],
		"SessionStart": [{"command": ["d"]}]}}`)
	for _, tc := range []struct {
		in   Input
		want string
	}{
		{Input{Event: PreToolUse, Tool: "edit"}, "a|b 1|b 2"},
		{Input{Event: PreToolUse, Tool: "editor"}, "b 1|b 2"},
		{Input{Event: PreToolUse, Tool: "mcp_call"}, "b 1|b 2|c"},
		{Input{Event: SessionStart}, "d"},
		{Input{Event: Stop}, ""},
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
	for text, want := range map[string]string{
		`{`: "unexpected EOF", `{"hook": {}}`: "unknown field", `{"hooks": {"Never": []}}`: `no event "Never"`,
		`{"hooks": {"pre_tool_use": []}}`:                                                                           `no event "pre_tool_use"`,
		`{"hooks": {"Stop": [{"command": "a b"}]}}`:                                                                 "cannot unmarshal string",
		`{"hooks": {"Stop": [{"command": []}]}}`:                                                                    "no command",
		`{"hooks": {"Stop": [{"command": ["a"], "timeout": 601}]}}`:                                                 "timeout",
		`{"hooks": {"Stop": [{"command": ["a"], "matcher": "x"}]}}`:                                                 "matched",
		`{"hooks": {"PreToolUse": [{"command": ["a"], "matcher": "("}]}}`:                                           "missing closing )",
		`{"hooks": {"Stop": [{"command": ["./a"]}]}}`:                                                               "from the root",
		`{"hooks": {"Stop": [` + strings.TrimSuffix(strings.Repeat(`{"command": ["a"]},`, maxHooks+1), ",") + `]}}`: "more than",
	} {
		u := open(t)
		u.write(u.config, text)
		if _, err := u.due(Input{Event: Stop}); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%.60s gives %v, want %s", text, err, want)
		}
	}
	u := open(t)
	u.write(filepath.Join(u.root, projectFile), "{")
	if _, err := u.due(Input{Event: Stop}); err != nil {
		t.Errorf("the hooks of a project nobody trusts are read: %v", err)
	}
	u.trusted = true
	if _, err := u.due(Input{Event: Stop}); err == nil {
		t.Error("the broken hooks of a project are passed over")
	}
}

func TestTheHooksOfAProjectStartOnceTheyAreAllowed(t *testing.T) {
	u := open(t)
	script := u.write(filepath.Join(u.root, "check.sh"), "#!/bin/sh\nexit 2\n")
	config := filepath.Join(u.root, projectFile)
	u.write(config, `{"hooks": {"Stop": [{"command": ["./check.sh"]}], "SessionStart": [{"command": ["true"]}]}}`)
	u.hooks(u.config, Stop, `echo '{"context":"mine"}'`)
	in := Input{Event: Stop}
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
	u.write(config, `{"hooks": {"Stop": [{"command": ["./check.sh"]}], "SessionStart": [{"command": ["true"], "timeout": 1}]}}`)
	u.write(filepath.Join(u.root, "package.json"), "{}")
	data, err := os.ReadFile(config)
	if err != nil {
		t.Fatal(err)
	}
	u.write(config, string(data))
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
		data, err := json.Marshal(map[string]any{"hooks": map[Event][]config{Stop: {{Command: command}}}})
		if err != nil {
			t.Fatal(err)
		}
		u.write(u.config, string(data))
		if got := u.run(Input{Event: Stop}); got.Refused != "" || len(got.Runs) != 1 || got.Runs[0].Outcome != agentsapi.HookFailed {
			t.Errorf("%v without trust says %+v", command, got)
		}
		u.trusted = true
		if due, err := u.due(Input{Event: Stop}); err != nil {
			t.Error(err)
		} else if start, ok := due.Start(); !ok || !start.Claims[0].EachTime {
			t.Errorf("%v is claimed as %+v", command, start.Claims)
		}
	}
}

func TestAHookThatTakesTooLongFails(t *testing.T) {
	u := open(t)
	u.write(u.config, `{"hooks": {"Stop": [{"name": "h", "command": ["sleep", "1000"], "timeout": 1}, {"name": "gone", "command": ["no-such-program"]}]}}`)
	got := u.run(Input{Event: Stop})
	if len(got.Runs) != 2 || got.Runs[0].Text != "it did not end in 1s" || !strings.Contains(got.Runs[1].Text, "not found") {
		t.Errorf("they say %+v", got)
	}
	due, err := u.due(Input{Event: Stop})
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
	for name, tc := range map[string]struct {
		hook config
		want string
	}{
		"a missing program": {config{Command: []string{"no-such-program"}}, "not found"},
		"a timeout":         {config{Command: []string{"sleep", "1000"}, Timeout: 1}, "it did not end in 1s"},
		"no object":         {config{Command: []string{"echo", "hello"}}, "read its answer"},
		"an unknown answer": {config{Command: []string{"echo", `{"decision":"ask"}`}}, `the decision "ask"`},
		"another status":    {config{Command: []string{"sh", "-c", "echo oh >&2; exit 1"}}, "it ended with status 1: oh"},
	} {
		tc.hook.Name = "h"
		for _, event := range Events() {
			u := open(t)
			held := func(one config) {
				t.Helper()
				data, err := json.Marshal(map[string]any{"hooks": map[Event][]config{event: {one}}})
				if err != nil {
					t.Fatal(err)
				}
				u.write(u.config, string(data))
			}
			held(tc.hook)
			got, refuses := u.run(Input{Event: event}), event == PreToolUse || event == UserPromptSubmit
			if len(got.Runs) != 1 || got.Runs[0].Outcome != agentsapi.HookFailed || !strings.Contains(got.Runs[0].Text, tc.want) || got.Halted != "" {
				t.Errorf("%s at %s says %+v", name, event, got)
			}
			if refuses != (got.Refused != "") || refuses && (!strings.HasPrefix(got.Refused, "h: "+u.config+" names it") || !strings.Contains(got.Refused, tc.want)) {
				t.Errorf("%s at %s refuses with %q", name, event, got.Refused)
			}
			held(config{Command: []string{"true"}})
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
			if len(h.Command) == 0 || h.patience() <= 0 || !slices.Contains(Events(), h.event) || h.name() == "" {
				t.Errorf("%q gives %+v", data, h)
			}
		}
	})
}

func TestTheNixModuleWritesHooks(t *testing.T) {
	data, err := os.ReadFile("../nix/hook-events.json")
	if err != nil {
		t.Fatal(err)
	}
	var events []Event
	if err := json.Unmarshal(data, &events); err != nil || !slices.Equal(events, Events()) {
		t.Errorf("the module knows the events %v, %v, want %v", events, err, Events())
	}
	hooks, err := load("../nix/testdata/hooks.json")
	if err != nil || len(hooks) != 2 || hooks[0].Name != "no-lockfile" || hooks[0].Timeout != 10 || hooks[1].event != Stop {
		t.Errorf("it writes %+v, %v", hooks, err)
	}
}
