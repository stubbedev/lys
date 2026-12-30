package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"syscall"
	"testing"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/agentsock"
	"github.com/stubbedev/lys/agents/daemon"
	"github.com/stubbedev/lys/agents/model"
	"github.com/stubbedev/lys/agents/model/modeltest"
	"github.com/stubbedev/lys/ctl/cli/clitest"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/desktop/identity"
	"github.com/stubbedev/lys/lib/sockdir"
	"github.com/stubbedev/lys/lib/xdg"
)

// machine is a user's session with a service that runs in it and asks a
// scripted model.
type machine struct {
	*testing.T
	work   string
	large  *modeltest.Model
	client *agentsock.Client
	stop   func()
}

// lines keeps the log of the service until the test ends.
type lines struct {
	mu  sync.Mutex
	all []string
}

func (l *lines) logf(format string, args ...any) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.all = append(l.all, fmt.Sprintf(format, args...))
}

func boot(t *testing.T, large *modeltest.Model, settings ...string) *machine {
	t.Helper()
	home := t.TempDir()
	small := modeltest.Func(func(int, model.Request) modeltest.Answer { return modeltest.Say("A title") })
	provider := httptest.NewServer(modeltest.Ollama(map[string]*modeltest.Model{"large": large, "small": small}))
	t.Cleanup(provider.Close)
	env := map[string]string{
		"HOME": home, xdg.ConfigHomeEnv: filepath.Join(home, "config"), xdg.DataHomeEnv: filepath.Join(home, "data"),
		xdg.CacheHomeEnv: filepath.Join(home, "cache"), xdg.StateHomeEnv: filepath.Join(home, "state"), xdg.RuntimeDirEnv: sockdir.Dir(t),
	}
	m := &machine{T: t, work: filepath.Join(home, "work"), large: large}
	files := map[string]string{
		filepath.Join(home, "config", identity.Name, "config.yaml"): "launcher:\n  search:\n    ai:\n      providers:\n        local:\n          type: ollama\n          base-url: " + provider.URL + "\n          models: [{id: large}, {id: small}]\n" + strings.Join(settings, ""),
		filepath.Join(m.work, "a.txt"):                              "one\ntwo\n",
	}
	for path, text := range files {
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	getenv := func(name string) string { return env[name] }
	path, err := agentsock.SocketPath(getenv)
	if err != nil {
		t.Fatal(err)
	}
	m.client = agentsock.NewClient(path)
	ctx, cancel := context.WithCancel(context.Background())
	ended := make(chan error, 1)
	var log lines
	go func() {
		ended <- daemon.Run(ctx, getenv, func() []string { return []string{"PATH=" + os.Getenv("PATH")} }, log.logf)
	}()
	m.stop = sync.OnceFunc(func() {
		cancel()
		if err := <-ended; err != nil {
			t.Error(err)
		}
		if t.Failed() {
			t.Log(strings.Join(log.all, "\n"))
		}
	})
	t.Cleanup(m.stop)
	for {
		_, err := m.client.Models(t.Context(), agentsapi.None{})
		if err == nil {
			return m
		}
		if !errors.Is(err, agentsock.ErrNotRunning) {
			t.Fatal(err)
		}
		select {
		case err := <-ended:
			t.Fatalf("the service ended: %v", err)
		default:
		}
	}
}

// ask runs `lysctl agent run` with the arguments, in the folder of the project.
func (m *machine) ask(input string, args ...string) clitest.Outcome {
	m.Helper()
	m.Chdir(m.work)
	if !slices.Contains(args, "--session") {
		args = append([]string{"--small-model", "local/small"}, args...)
	}
	return clitest.Console{Input: input}.Run(m.noun(), append([]string{"agent", "run"}, args...)...)
}

func (m *machine) noun() op.Noun {
	on, asking := clitest.Service[sessions](m.client), clitest.Service[asker](m.client)
	on.Kind, asking.Kind = kindOf, kindOf
	return noun(on, asking)
}

func call(id, name string, args map[string]any) agentsapi.Call {
	data, err := json.Marshal(args)
	if err != nil {
		panic(err)
	}
	return agentsapi.Call{ID: agentsapi.CallID(id), Tool: name, Args: string(data)}
}

func script() *modeltest.Model {
	first := modeltest.Use(
		call("a", "read", map[string]any{"file_path": "a.txt"}),
		call("b", "edit", map[string]any{"file_path": "a.txt", "edits": []map[string]any{{"old_string": "two", "new_string": "2"}}}),
		call("c", "shell", map[string]any{"command": "cat a.txt; echo $FROM_CLIENT > b.txt"}),
	)
	first.Parts = append(agentsapi.Parts{agentsapi.Text{Text: "Looking."}}, first.Parts...)
	first.Usage = agentsapi.Usage{Input: 100, Output: 10}
	last := modeltest.Say("It is done.\n")
	last.Usage = agentsapi.Usage{Input: 200, Output: 5}
	return modeltest.New(first, last, modeltest.Say("Again."))
}

func (m *machine) holds(name, want string) {
	m.Helper()
	if data, err := os.ReadFile(filepath.Join(m.work, name)); err != nil || string(data) != want {
		m.Errorf("%s holds %q, %v, want %q", name, data, err, want)
	}
}

func TestAnAgentWorksInTheProject(t *testing.T) {
	m := boot(t, script())
	t.Setenv("FROM_CLIENT", "yes")
	got := m.ask("and this", "--approve-all", "change it", "-")
	if got.Status != 0 || got.Out != "Looking.\nIt is done.\n" {
		t.Error(got)
	}
	if n := strings.Count(got.Err, "> "); n != 3 || strings.Contains(got.Err, "< ") {
		t.Errorf("it told of %q", got.Err)
	}
	m.holds("a.txt", "one\n2\n")
	m.holds("b.txt", "yes\n")
	if t.Failed() {
		return
	}
	asked := m.large.Requests()[0]
	if last := asked.Messages[len(asked.Messages)-1].Parts[0].(agentsapi.Text).Text; last != "change it\n\nand this" {
		t.Errorf("asked %q", last)
	}
	var tools []string
	for _, o := range asked.Tools {
		tools = append(tools, o.Name)
	}
	slices.Sort(tools)
	if want := []string{"agent", "agents", "edit", "fetch", "jobs", "lsp", "memory", "read", "search", "shell", "todos", "type", "write"}; !slices.Equal(tools, want) {
		t.Errorf("offered %v, want %v", tools, want)
	}
}

func TestEverythingIsToldAsJSON(t *testing.T) {
	m := boot(t, script())
	got := m.ask("change it", "--json", "--approve-all", "-m", "local/large", "-")
	if got.Status != 0 || got.Err != "" {
		t.Error(got)
	}
	var types []EventType
	var all []Event
	for text := range strings.Lines(got.Out) {
		var e Event
		if err := json.Unmarshal([]byte(text), &e); err != nil {
			t.Fatal(err)
		}
		types = append(types, e.Type)
		all = append(all, e)
	}
	if want := []EventType{"session", "text", "tool-call", "tool-call", "tool-call", "usage", "tool-result", "tool-result", "tool-result", "text", "usage", "outcome"}; !slices.Equal(types, want) {
		t.Fatalf("printed %v", types)
	}
	if o := all[len(all)-1]; o.Text != "It is done.\n" || o.Usage.Input != 300 {
		t.Errorf("outcome %+v", o)
	}
	if u := all[5].Usage; u.Output != 10 {
		t.Errorf("usage %+v", u)
	}
	if s := all[0].Session; s.Project != m.work || s.Model != "local/large" {
		t.Errorf("session %+v", s)
	}

	id := all[0].Session.ID
	if again := m.ask("", "-q", "--session", id[:8], "more"); again != (clitest.Outcome{Out: "Again.\n"}) {
		t.Errorf("going on gives %+v", again)
	}
	messages, err := m.client.Messages(t.Context(), agentsapi.ListMessages{Session: agentsapi.SessionID(id), Limit: 100})
	if err != nil || len(messages) != 6 {
		t.Errorf("the session holds %d messages, %v", len(messages), err)
	}
}

func TestWhatNobodyApprovesIsDenied(t *testing.T) {
	m := boot(t, script())
	if got := m.ask("", "change it"); got.Status != 0 || !strings.Contains(got.Err, "< denied: ") {
		t.Error(got)
	}
	if _, err := os.Stat(filepath.Join(m.work, "b.txt")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the command ran: %v", err)
	}
}

func TestTheSettingSaysWhatAScriptMay(t *testing.T) {
	const never = "agents:\n  approvals: never\n"
	m := boot(t, script(), never)
	if got := m.ask("", "change it"); got.Status != 0 || strings.Contains(got.Err, "< denied: ") {
		t.Error(got)
	}
	m.holds("b.txt", "\n")

	m = boot(t, script(), never, "mcp:\n  deny-tools: [\"agent_shell_*\"]\n")
	if got := m.ask("", "--approve-all", "change it"); got.Status != 0 || !strings.Contains(got.Err, "< denied: ") {
		t.Error(got)
	}
	m.holds("a.txt", "one\n2\n")
	if _, err := os.Stat(filepath.Join(m.work, "b.txt")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("what is denied ran: %v", err)
	}
}

func TestWhyAnAgentCannotBeAsked(t *testing.T) {
	m := boot(t, modeltest.New(modeltest.Answer{Err: errors.New("bad request")}))
	for name, tc := range map[string]struct {
		args []string
		kind op.Kind
		says string
	}{
		"the model fails":     {[]string{"x"}, op.Failed, "bad request"},
		"no prompt":           {nil, op.Misused, "PROMPT is missing"},
		"an empty prompt":     {[]string{" "}, op.Misused, "there is no prompt"},
		"half a model":        {[]string{"-m", "large", "x"}, op.Misused, "provider/model"},
		"no such effort":      {[]string{"--effort", "huge", "x"}, op.Misused, "minimal"},
		"no such model":       {[]string{"-m", "local/gone", "x"}, op.Failed, "gone"},
		"no such session":     {[]string{"--session", "zzzzzz", "x"}, op.Failed, "zzzzzz"},
		"a session elsewhere": {[]string{"--session", "zzzzzz", "--project", ".", "x"}, op.Misused, "project already"},
		"no such folder":      {[]string{"--project", "gone", "x"}, op.Failed, "gone"},
	} {
		if got := m.ask("", tc.args...); got.Status != int(tc.kind) || got.Out != "" || !strings.Contains(got.Err, tc.says) {
			t.Errorf("%s: %+v, want status %d and %q", name, got, tc.kind, tc.says)
		}
	}
	m.stop()
	if got := m.ask("", "x"); got.Status != int(op.NotRunning) {
		t.Errorf("without the service: %+v", got)
	}
}

func TestAnInterruptStopsTheSession(t *testing.T) {
	told := make(chan struct{})
	held := modeltest.Say("Begun")
	held.Hold, held.Told = make(chan struct{}), told
	m := boot(t, modeltest.New(held))
	go func() {
		<-told
		if err := syscall.Kill(os.Getpid(), syscall.SIGINT); err != nil {
			t.Error(err)
		}
	}()
	if got := m.ask("", "x"); got.Status != int(op.Refused) || !strings.Contains(got.Err, "cancelled") {
		t.Error(got)
	}
	sessions, err := m.client.Sessions(t.Context(), agentsapi.ListSessions{})
	if err != nil || len(sessions) != 1 {
		t.Fatalf("%+v, %v", sessions, err)
	}
	var view agentsapi.View
	if err := agentsapi.Keep(t.Context(), m.client, sessions[0].ID, &view, func(agentsapi.What) error {
		if view.Turn == nil {
			return errEnded
		}
		return nil
	}); !errors.Is(err, errEnded) {
		t.Fatal(err)
	}
	if o := view.Outcomes; len(o) != 1 || !o[0].Cancelled {
		t.Errorf("the turn ended as %+v", o)
	}
}
