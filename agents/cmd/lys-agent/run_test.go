package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/agentsock"
	"github.com/stubbedev/lys/agents/daemon"
	"github.com/stubbedev/lys/agents/model"
	"github.com/stubbedev/lys/agents/model/modeltest"
	"github.com/stubbedev/lys/desktop/identity"
	"github.com/stubbedev/lys/lib/buildinfo"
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
	runs   int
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

type ran struct {
	code           int
	err            error
	stdout, stderr string
}

func (m *machine) agent(ctx context.Context, stdin string, args ...string) ran {
	m.Helper()
	m.runs++
	var stdout, stderr bytes.Buffer
	at := invocation{
		dir: m.work, environ: []string{"PATH=" + os.Getenv("PATH"), "FROM_CLIENT=yes"}, stdout: &stdout, stderr: &stderr, connect: func() (agentsapi.Service, error) { return m.client, nil },
		newRun: func() agentsapi.RunID { return agentsapi.RunID(fmt.Sprint("run", m.runs)) },
	}
	if stdin != "" {
		at.stdin = strings.NewReader(stdin)
	}
	if len(args) > 1 && args[0] == "run" && !slices.Contains(args, "-s") {
		args = slices.Insert(slices.Clone(args), 1, "-small-model", "local/small")
	}
	code, err := at.command(ctx, args)
	return ran{code, err, stdout.String(), stderr.String()}
}

func (r ran) String() string {
	return fmt.Sprintf("exit status %d, %v, stdout %q, stderr %q", r.code, r.err, r.stdout, r.stderr)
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

func TestRunWorksInTheProject(t *testing.T) {
	m := boot(t, script())
	got := m.agent(t.Context(), "and this", "run", "-approve-all", "change it")
	if got.code != exitOK || got.err != nil || got.stdout != "Looking.\nIt is done.\n" {
		t.Error(got)
	}
	if n := strings.Count(got.stderr, "> "); n != 3 || strings.Contains(got.stderr, "< ") {
		t.Errorf("stderr %q", got.stderr)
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

func TestRunTellsEverythingAsJSON(t *testing.T) {
	m := boot(t, script())
	got := m.agent(t.Context(), "", "run", "--json", "--approve-all", "-m", "local/large", "change it")
	if got.code != exitOK || got.err != nil || got.stderr != "" {
		t.Error(got)
	}
	var types []string
	var all []line
	for text := range strings.Lines(got.stdout) {
		var l line
		if err := json.Unmarshal([]byte(text), &l); err != nil {
			t.Fatal(err)
		}
		types = append(types, l.Type)
		all = append(all, l)
	}
	if want := []string{"session", "text", "tool-call", "tool-call", "tool-call", "usage", "tool-result", "tool-result", "tool-result", "text", "usage", "outcome"}; !slices.Equal(types, want) {
		t.Fatalf("printed %v", types)
	}
	if o := all[len(all)-1].Outcome; o.Run != "run1" || o.Text != "It is done.\n" || o.Usage.Input != 300 {
		t.Errorf("outcome %+v", o)
	}
	if u := all[5].Usage; u.Output != 10 {
		t.Errorf("usage %+v", u)
	}

	id := string(all[0].Session.ID)
	again := m.agent(t.Context(), "", "run", "-q", "-s", id[:8], "more")
	if again.code != exitOK || again.stdout != "Again.\n" || again.stderr != "" {
		t.Errorf("going on gives %v", again)
	}
	messages, err := m.client.Messages(t.Context(), agentsapi.ListMessages{Session: all[0].Session.ID, Limit: 100})
	if err != nil || len(messages) != 6 {
		t.Errorf("the session holds %d messages, %v", len(messages), err)
	}
}

func TestRunDeniesWhatNobodyApproves(t *testing.T) {
	m := boot(t, script())
	got := m.agent(t.Context(), "", "run", "change it")
	if got.code != exitOK || !strings.Contains(got.stderr, "< denied: ") {
		t.Error(got)
	}
	if _, err := os.Stat(filepath.Join(m.work, "b.txt")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the command ran: %v", err)
	}
}

func TestTheSettingSaysWhatAScriptMay(t *testing.T) {
	const never = "agents:\n  approvals: never\n"
	m := boot(t, script(), never)
	if got := m.agent(t.Context(), "", "run", "change it"); got.code != exitOK || strings.Contains(got.stderr, "< denied: ") {
		t.Error(got)
	}
	m.holds("b.txt", "yes\n")

	m = boot(t, script(), never, "mcp:\n  deny:\n    tools: [\"agent_shell_*\"]\n")
	if got := m.agent(t.Context(), "", "run", "-approve-all", "change it"); got.code != exitOK || !strings.Contains(got.stderr, "< denied: ") {
		t.Error(got)
	}
	m.holds("a.txt", "one\n2\n")
	if _, err := os.Stat(filepath.Join(m.work, "b.txt")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("what is denied ran: %v", err)
	}
}

func TestRunFails(t *testing.T) {
	m := boot(t, modeltest.New(modeltest.Answer{Err: errors.New("bad request")}))
	if got := m.agent(t.Context(), "", "run", "x"); got.code != exitFailed || !errors.Is(got.err, &agentsapi.Error{Code: agentsapi.CodeModel}) {
		t.Error(got)
	}
	for name, tc := range map[string]struct {
		args []string
		code int
	}{
		"no command":      {nil, exitUsage},
		"another command": {[]string{"walk"}, exitUsage},
		"no prompt":       {[]string{"run"}, exitUsage},
		"no such flag":    {[]string{"run", "-zzz", "x"}, exitUsage},
		"half a model":    {[]string{"run", "-m", "large", "x"}, exitUsage},
		"no such effort":  {[]string{"run", "-reasoning-effort", "huge", "x"}, exitUsage},
		"no such model":   {[]string{"run", "-m", "local/gone", "x"}, exitFailed},
		"no such session": {[]string{"run", "-s", "zzzzzz", "x"}, exitFailed},
		"no such place":   {[]string{"run", "-C", "gone", "x"}, exitFailed},
		"help":            {[]string{"--help"}, exitOK},
		"help of run":     {[]string{"run", "-h"}, exitOK},
	} {
		if got := m.agent(t.Context(), "", tc.args...); got.code != tc.code {
			t.Errorf("%s: %v", name, got)
		}
	}
	m.stop()
	if got := m.agent(t.Context(), "", "run", "x"); got.code != exitFailed || !errors.Is(got.err, agentsock.ErrNotRunning) {
		t.Errorf("without the service: %v", got)
	}
}

func TestAnInterruptCancelsTheTurn(t *testing.T) {
	told := make(chan struct{})
	held := modeltest.Say("Begun")
	held.Hold, held.Told = make(chan struct{}), told
	m := boot(t, modeltest.New(held))
	ctx, interrupt := context.WithCancel(t.Context())
	go func() {
		<-told
		interrupt()
	}()
	if got := m.agent(ctx, "", "run", "x"); got.code != exitCancelled {
		t.Error(got)
	}
	sessions, err := m.client.Sessions(t.Context(), agentsapi.ListSessions{})
	if err != nil || len(sessions) != 1 {
		t.Fatalf("%+v, %v", sessions, err)
	}
	var view agentsapi.View
	if err := agentsapi.Keep(t.Context(), m.client, sessions[0].ID, &view, func(agentsapi.What) error {
		if view.Turn == nil {
			return errDone
		}
		return nil
	}); !errors.Is(err, errDone) {
		t.Fatal(err)
	}
	if o := view.Outcomes; len(o) != 1 || !o[0].Cancelled {
		t.Errorf("the turn ended as %+v", o)
	}
}

func TestWhatNeedsNoService(t *testing.T) {
	unreachable := errors.New("no session")
	for arg, want := range map[string]struct {
		code int
		err  error
		out  string
	}{
		"--version": {code: exitOK, out: agentsapi.CLIProgram + " " + buildinfo.Version() + "\n"},
		"--help":    {code: exitOK, out: usage},
		"run":       {code: exitFailed, err: unreachable},
	} {
		var out strings.Builder
		at := invocation{stdin: strings.NewReader("x"), stdout: &out, stderr: io.Discard, connect: func() (agentsapi.Service, error) { return nil, unreachable }}
		if code, err := at.command(t.Context(), []string{arg}); code != want.code || !errors.Is(err, want.err) || out.String() != want.out {
			t.Errorf("%s: %d, %v, %q", arg, code, err, out.String())
		}
	}
}

func TestWithoutArgumentsATerminalHasItsClient(t *testing.T) {
	for name, tc := range map[string]struct {
		terminal  bool
		failed    error
		args      []string
		approvals agentsapi.Approvals
		shows     int
		code      int
	}{
		"in a terminal": {terminal: true, shows: 1, code: exitOK},
		"it fails":      {terminal: true, failed: errors.New("no screen"), shows: 1, code: exitFailed},
		"never asking":  {terminal: true, args: []string{"-approve-all"}, approvals: agentsapi.ApproveAll, shows: 1, code: exitOK},
		"spelled long":  {terminal: true, args: []string{"--approve-all"}, approvals: agentsapi.ApproveAll, shows: 1, code: exitOK},
		"in a pipe":     {code: exitUsage},
		"never, a pipe": {args: []string{"-approve-all"}, code: exitUsage},
		"with a word":   {terminal: true, args: []string{"--version"}, code: exitOK},
	} {
		t.Run(name, func(t *testing.T) {
			shown := 0
			at := invocation{stdout: io.Discard, stderr: io.Discard, connect: func() (agentsapi.Service, error) { return nil, nil }}
			if tc.terminal {
				at.terminal = func(_ context.Context, _ agentsapi.Service, approvals agentsapi.Approvals) error {
					shown++
					if approvals != tc.approvals {
						t.Errorf("it begins with %q", approvals)
					}
					return tc.failed
				}
			}
			if code, err := at.command(t.Context(), tc.args); code != tc.code || !errors.Is(err, tc.failed) || shown != tc.shows {
				t.Errorf("it ends with %d, %v and showed the client %d times", code, err, shown)
			}
		})
	}
}
