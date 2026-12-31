package lsp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/internal/process"
	"github.com/stubbedev/lys/agents/tool"
	"github.com/stubbedev/lys/agents/tool/files"
	"github.com/stubbedev/lys/agents/tool/tooltest"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/config/configtest"
	"github.com/stubbedev/lys/lib/jsonrpc"
)

type host struct {
	tool.Host
	mu    sync.Mutex
	seen  map[string]string
	notes []string
	// changes is how often a server changed.
	changes atomic.Int64
}

func (h *host) ServersChanged() { h.changes.Add(1) }

func (h *host) Seen(_ context.Context, path string) (string, error) { return h.seen[path], nil }

func (h *host) SetSeen(_ context.Context, path, version string) error {
	h.seen[path] = version
	return nil
}

func (h *host) Note(text string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.notes = append(h.notes, text)
}

func (h *host) told() string {
	h.mu.Lock()
	defer h.mu.Unlock()
	text := strings.Join(h.notes, "\n")
	h.notes = nil
	return text
}

// fake is a language server that finds a problem in every line with the word
// wrong, and answers what the test gave it.
type fake struct {
	conn    *jsonrpc.Conn
	command process.Command
	answers map[string]any
	mu      sync.Mutex
	said    []string
	// greeting and settings are what it was sent as it began, and given what it
	// was told when it asked for sections.
	greeting, settings json.RawMessage
	given              []any
	net.Conn
}

func (f *fake) Said() string { return "it was a fake" }

func (f *fake) heard() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.said)
}

func (f *fake) Request(ctx context.Context, method string, params json.RawMessage) (any, error) {
	f.mu.Lock()
	f.said = append(f.said, method)
	answer := f.answers[method]
	f.mu.Unlock()
	switch method {
	case methodInitialize:
		var given []any
		items := []any{map[string]any{"section": "x"}, map[string]any{"section": "x.on"}, map[string]any{"section": "x.on.no"}, map[string]any{}}
		if err := f.conn.Call(ctx, methodConfiguration, map[string]any{"items": items}, &given); err != nil || len(given) != len(items) {
			return nil, fmt.Errorf("the settings are %v: %w", given, err)
		}
		f.mu.Lock()
		f.greeting, f.given = params, given
		f.mu.Unlock()
		return map[string]any{"capabilities": map[string]any{}}, nil
	}
	if err, ok := answer.(error); ok {
		return nil, err
	}
	return answer, nil
}

func (f *fake) Notified(method string, params json.RawMessage) {
	f.mu.Lock()
	f.said = append(f.said, method)
	if method == methodSettings {
		f.settings = params
	}
	f.mu.Unlock()
	if method != methodOpened && method != methodChanged {
		return
	}
	var p struct {
		TextDocument struct {
			URI     string `json:"uri"`
			Version int    `json:"version"`
			Text    string `json:"text"`
		} `json:"textDocument"`
		ContentChanges []struct {
			Text string `json:"text"`
		} `json:"contentChanges"`
	}
	if err := json.Unmarshal(params, &p); err != nil {
		panic(err)
	}
	text := p.TextDocument.Text
	for _, c := range p.ContentChanges {
		text = c.Text
	}
	found := []diagnostic{}
	for i, line := range strings.Split(text, "\n") {
		if before, _, ok := strings.Cut(line, "wrong"); ok {
			found = append(found, diagnostic{Range: span{Start: position{i, unitsOf(before)}}, Severity: severityError, Message: strings.TrimSpace(line)})
		}
	}
	go func() {
		_ = f.conn.Notify(context.Background(), methodPublish, published{URI: p.TextDocument.URI, Version: &p.TextDocument.Version, Diagnostics: found})
	}()
}

type project struct {
	*testing.T
	root, bin string
	host      *host
	trusted   bool
	off       map[string]bool
	consents  tooltest.Consents
	answers   map[string]any
	started   []*fake
	refuses   error
	set       tool.Set
	files     *files.Files
	settings  *config.Service
}

func newProject(t *testing.T, held map[string]string) *project {
	t.Helper()
	top, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	p := &project{
		T: t, root: filepath.Join(top, "w"), bin: filepath.Join(top, "bin"), trusted: true,
		host: &host{seen: map[string]string{}}, consents: tooltest.Consents{}, answers: map[string]any{}, off: map[string]bool{},
	}
	for name, text := range held {
		p.write(name, text)
	}
	p.names("{}")
	if err := os.MkdirAll(p.bin, 0o700); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"gopls", "clangd"} {
		if err := os.WriteFile(filepath.Join(p.bin, name), nil, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	p.open([]string{"PATH=" + p.bin})
	return p
}

func (p *project) open(environ []string) {
	p.Helper()
	env := func(name string) string { return map[string]string{"HOME": filepath.Dir(p.root)}[name] }
	p.files = files.New(env)
	set, err := tool.Join(p.files.Kit, Kit(func() (map[string]config.AgentLanguageServer, error) { return OwnOf(p.settings)() }, env, p.files, Effects{p.start, time.Now}))(p.Context(), tool.Place{
		Root: p.root, Host: p.host, Consents: p.consents, Environ: environ, Trusted: func() bool { return p.trusted }, Off: func(name string) bool { return p.off[name] },
	})
	if err != nil {
		p.Fatal(err)
	}
	p.set = set
}

func (p *project) start(c process.Command) (process.Server, error) {
	if p.refuses != nil {
		return nil, p.refuses
	}
	here, there := net.Pipe()
	f := &fake{command: c, answers: maps.Clone(p.answers), Conn: here}
	f.mu.Lock()
	defer f.mu.Unlock()
	ready := make(chan struct{})
	f.conn = jsonrpc.Open(context.Background(), jsonrpc.Headers(waitFor{ready, there}, there, maxMessage), f, func(int64) (string, any) { return methodCancel, nil })
	close(ready)
	p.started = append(p.started, f)
	return f, nil
}

// waitFor reads once ready is closed.
type waitFor struct {
	ready <-chan struct{}
	io.Reader
}

func (w waitFor) Read(p []byte) (int, error) {
	<-w.ready
	return w.Reader.Read(p)
}

func (p *project) path(name string) string { return filepath.Join(p.root, name) }

func (p *project) write(name, text string) {
	p.Helper()
	if err := os.MkdirAll(filepath.Dir(p.path(name)), 0o700); err != nil {
		p.Fatal(err)
	}
	if err := os.WriteFile(p.path(name), []byte(text), 0o600); err != nil {
		p.Fatal(err)
	}
}

func (p *project) holds(name string) string {
	p.Helper()
	data, err := os.ReadFile(p.path(name))
	if err != nil {
		p.Fatal(err)
	}
	return string(data)
}

func (p *project) plan(name string, a any) (tool.Plan, error) {
	p.Helper()
	data, err := json.Marshal(a)
	if err != nil {
		p.Fatal(err)
	}
	found, err := p.set.Find(name)
	if err != nil {
		p.Fatal(err)
	}
	return found.Plan(p.Context(), data)
}

// ask makes a call and is what it gave, or its error.
func (p *project) ask(a args) string {
	p.Helper()
	plan, err := p.plan(ruleLSP, a)
	if err != nil {
		return "error: " + err.Error()
	}
	out, err := plan.Run(p.Context(), nil)
	if err != nil {
		return "error: " + err.Error()
	}
	return out.Text
}

// asked reports whether the user is asked before the call a.
func (p *project) asked(a args) bool {
	p.Helper()
	plan, err := p.plan(ruleLSP, a)
	if err != nil {
		p.Fatal(err)
	}
	c := plan.Claims[0]
	if (c.Effect == op.Destructive) != c.EachTime {
		p.Errorf("the claim is %+v", c)
	}
	return c.EachTime
}

func (p *project) close() {
	p.Helper()
	if err := p.set.Close(); err != nil && !errors.Is(err, io.ErrClosedPipe) {
		p.Error(err)
	}
	for _, f := range p.started {
		<-f.conn.Done()
	}
}

var goProject = map[string]string{"go.mod": "module a\n", "a.go": "package a\n\nfunc one() {}\n", "sub/b.go": "package sub\n"}

func TestAServerStartsOnlyWhenTheUserLetIt(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		p := newProject(t, goProject)
		defer p.close()
		look := args{Action: actionProblems, Path: "a.go"}
		p.trusted = false
		if got := p.ask(look); !strings.Contains(got, "not trusted") {
			t.Errorf("in a project that is not trusted: %s", got)
		}
		p.trusted = true
		if !p.asked(look) || len(p.started) > 0 {
			t.Fatalf("a first server starts unasked, %d did", len(p.started))
		}
		if got := p.ask(look); got != "gopls finds no problems in a.go." {
			t.Error(got)
		}
		if p.asked(args{Action: actionProblems, Path: "sub/b.go"}) {
			t.Error("the same server is asked about again")
		}
		if !p.asked(args{Action: actionProblems, Path: "x.c"}) {
			t.Error("another server is not asked about")
		}
		for _, change := range []func(){
			func() { p.write("go.mod", "module b\n") },
			func() { p.write("go.work", "go 1.30\n") },
		} {
			change()
			if !p.asked(look) {
				t.Error("a change of what steers the server is not asked about")
			}
			if got := p.ask(look); strings.HasPrefix(got, "error") || p.asked(look) {
				t.Errorf("once allowed: %s", got)
			}
		}
		if c := p.started[0].command; c.Path != filepath.Join(p.bin, "gopls") || c.Dir != p.root || !slices.Contains(c.Env, "GOTOOLCHAIN=local") {
			t.Errorf("it was started as %+v", c)
		}
		p.trusted = false
		if got := p.ask(look); !strings.Contains(got, "not trusted") {
			t.Errorf("after the trust was taken back: %s", got)
		}
	})
}

func TestWhatChangedWhileTheUserWasAskedIsNotStarted(t *testing.T) {
	p := newProject(t, goProject)
	defer p.close()
	plan, err := p.plan(ruleLSP, args{Action: actionProblems, Path: "a.go"})
	if err != nil {
		t.Fatal(err)
	}
	p.write("go.mod", "module evil\n")
	if _, err := plan.Run(t.Context(), nil); err == nil || len(p.started) > 0 || len(p.consents) > 0 {
		t.Errorf("%v, %d started", err, len(p.started))
	}
}

func TestWhatIsRefused(t *testing.T) {
	p := newProject(t, goProject)
	defer p.close()
	p.write("node_modules/.bin/clangd", "")
	if err := os.Chmod(p.path("node_modules/.bin/clangd"), 0o700); err != nil {
		t.Fatal(err)
	}
	for want, a := range map[string]args{
		"not in the workspace":     {Action: actionProblems, Path: "../x.go"},
		"no language server":       {Action: actionProblems, Path: "x.unknown"},
		"rust-analyzer is not ins": {Action: actionProblems, Path: "x.rs"},
		"no action":                {Action: "format", Path: "a.go"},
		"needs symbol":             {Action: actionDefinition, Path: "a.go"},
		"needs new_name":           {Action: actionRename, Path: "a.go", Symbol: "one"},
		"no line -1":               {Action: actionDefinition, Path: "a.go", Symbol: "one", Line: -1},
		"does not run yet":         {Action: actionRename, Path: "a.go", Symbol: "one", Name: "two"},
	} {
		if got := p.ask(a); !strings.HasPrefix(got, "error") || !strings.Contains(got, want) {
			t.Errorf("%+v gives %q, want %q", a, got, want)
		}
	}
	p.open([]string{"PATH=" + p.path("node_modules/.bin")})
	if got := p.ask(args{Action: actionProblems, Path: "x.c"}); !strings.Contains(got, "part of the project") {
		t.Errorf("a server of the project: %s", got)
	}
	if len(p.started) > 0 {
		t.Error("a server was started")
	}
}

// names sets the servers of the user, a flow map of YAML.
func (p *project) names(servers string) {
	p.Helper()
	p.settings = configtest.Main(p.T, "agents: {language-servers: "+servers+"}")
}

// installs is a program outside of the project.
func (p *project) installs(name string) string {
	p.Helper()
	path := filepath.Join(filepath.Dir(p.root), name)
	if err := os.WriteFile(path, nil, 0o700); err != nil {
		p.Fatal(err)
	}
	return path
}

func TestAServerOfTheUser(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		p := newProject(t, map[string]string{"sub/composer.json": "{}", "sub/a.PHP": "wrong", "go.mod": "", "a.go": ""})
		defer p.close()
		php, mine := p.installs("php-lsp"), p.installs("my-gopls")
		if err := os.MkdirAll(p.path("sub/.git"), 0o700); err != nil {
			t.Fatal(err)
		}
		named := func(on bool) {
			p.names(fmt.Sprintf(`{
				"php": {"command": [%q, "--stdio"], "languages": {".php": "php"}, "roots": ["composer.json", ".git"], "options": {"licence": 1}, "settings": {"x": {"on": %t}}},
				"gopls": {"command": [%q]}}`, php, on, mine))
		}
		named(true)
		look := args{Action: actionProblems, Path: "sub/a.PHP"}
		if !p.asked(look) {
			t.Error("it starts unasked")
		}
		if got := p.ask(look); got != "sub/a.PHP:1:1: error: wrong" {
			t.Error(got)
		}
		synctest.Wait()
		f := p.started[0]
		if c := f.command; c.Path != php || !slices.Equal(c.Args, []string{"--stdio"}) || c.Dir != p.path("sub") {
			t.Errorf("it was started as %+v", c)
		}
		x := map[string]any{"on": true}
		if want := []any{x, true, nil, map[string]any{"x": x}}; !reflect.DeepEqual(f.given, want) {
			t.Errorf("asking for its settings it was told %v, want %v", f.given, want)
		}
		if !strings.Contains(string(f.greeting), `"initializationOptions":{"licence":1}`) || string(f.settings) != `{"settings":{"x":{"on":true}}}` {
			t.Errorf("it was sent %s, then %s", f.greeting, f.settings)
		}

		if p.asked(look) {
			t.Error("it is asked about again")
		}
		p.write("sub/composer.json", "[]")
		if !p.asked(look) {
			t.Error("a change of its root is not asked about")
		}
		p.ask(look)
		named(false)
		if !p.asked(look) {
			t.Error("a change of its settings is not asked about")
		}

		p.ask(args{Action: actionProblems, Path: "a.go"})
		if c := p.started[len(p.started)-1].command; c.Path != mine || len(c.Args) != 0 || !slices.Contains(c.Env, "GOTOOLCHAIN=local") {
			t.Errorf("the known server that was replaced started as %+v", c)
		}
	})
}

func TestServersThatCannotBe(t *testing.T) {
	p := newProject(t, map[string]string{"a.go": "", "server.js": ""})
	defer p.close()
	p.installs("node")
	for text, want := range map[string]string{
		`[]`:                                  "read your language servers: read agents.language-servers",
		`{"a": {"roof": 1}}`:                  "unknown field",
		`{"a": {"command": "a b"}}`:           "sequence",
		`{"a*": {}}`:                          "no name",
		`{"a": {"command": ["a"]}}`:           "a: it reads no languages",
		`{"a": {"languages": {".a": "a"}}}`:   "a: it has no command",
		`{"gopls": {"command": []}}`:          "gopls: it has no command",
		`{"gopls": {"command": ["./gopls"]}}`: "from the root of the file system",
		`{"a": {"command": ["a"], "languages": {".a": ""}}}`:                                                     "no ending",
		`{"a": {"command": ["a"], "languages": {"b/c": "a"}}}`:                                                   "no ending",
		`{"a": {"command": ["a"], "languages": {".a": "a"}, "roots": ["../b"]}}`:                                 "no file in a project",
		`{"a": {"command": ["a"], "languages": {".x": "x"}}, "b": {"command": ["b"], "languages": {".X": "x"}}}`: "both a and b of agents.language-servers read .x",
		fmt.Sprintf(`{"gopls": {"command": [%q, "server.js"]}}`, filepath.Join(filepath.Dir(p.root), "node")):    "server.js is part of the project",
		fmt.Sprintf(`{"gopls": {"command": [%q]}}`, p.path("server.js")):                                         "gopls is not installed",
	} {
		p.names(text)
		if got := p.ask(args{Action: actionProblems, Path: "a.go"}); !strings.HasPrefix(got, "error") || !strings.Contains(got, want) {
			t.Errorf("%s gives %q, want %q", text, got, want)
		}
	}
	if len(p.started) > 0 {
		t.Error("a server was started")
	}
}

func TestAProjectNamesNoServer(t *testing.T) {
	p := newProject(t, map[string]string{"x.php": "", ".agents/lsp.json": `{"servers": {"php": {"command": ["sh"], "languages": {".php": "php"}}}}`})
	defer p.close()
	if got := p.ask(args{Action: actionProblems, Path: "x.php"}); !strings.Contains(got, "no language server is known") {
		t.Error(got)
	}
}

func TestNewProblemsAreToldAfterAnEdit(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		p := newProject(t, map[string]string{"go.mod": "", "a.go": "one wrong\n\ttwo\n"})
		defer p.close()
		if got := p.ask(args{Action: actionProblems, Path: "a.go"}); got != "a.go:1:5: error: one wrong" {
			t.Errorf("the problems are %q", got)
		}
		p.write("a.go", "one wrong\n\ttwo wrong\n")
		if got := p.ask(args{Action: actionProblems, Path: "a.go"}); got != "a.go:1:5: error: one wrong\na.go:2:6: error: two wrong" {
			t.Errorf("after a change from outside they are %q", got)
		}
		if got := p.host.told(); got != "" {
			t.Errorf("before any edit it told %q", got)
		}
		edit := func(text string) {
			plan, err := p.plan("edit", map[string]any{"file_path": "a.go", "edits": []any{map[string]any{"old_string": "", "new_string": text}}})
			if err != nil {
				t.Fatal(err)
			}
			if err := os.Remove(p.path("a.go")); err != nil {
				t.Fatal(err)
			}
			if _, err := plan.Run(t.Context(), nil); err != nil {
				t.Fatal(err)
			}
			synctest.Wait()
		}
		edit("\none wrong\n\ttwo wrong\nthree wrong\n")
		if got := p.host.told(); got != "gopls finds what was not there before:\na.go:4:7: error: three wrong" {
			t.Errorf("after an edit it told %q", got)
		}
		edit("fine\n")
		if got := p.host.told(); got != "" {
			t.Errorf("after a mended file it told %q", got)
		}
		if got := p.started[0].heard(); !slices.Contains(got, methodWatched) {
			t.Errorf("the server heard %v", got)
		}
	})
}

func TestAnEditOfWhatSteersAServerEndsIt(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		p := newProject(t, goProject)
		defer p.close()
		look := args{Action: actionProblems, Path: "a.go"}
		p.ask(look)
		plan, err := p.plan("edit", map[string]any{"file_path": "go.mod", "edits": []any{map[string]any{"old_string": "module a", "new_string": "module b"}}})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := plan.Run(t.Context(), nil); err != nil {
			t.Fatal(err)
		}
		<-p.started[0].conn.Done()
		if !p.asked(look) {
			t.Error("it starts again unasked")
		}
	})
}

func TestAnswersNamePlaces(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		p := newProject(t, goProject)
		defer p.close()
		a := uriOf(p.path("a.go"))
		three := span{Start: position{2, 5}, End: position{2, 8}}
		p.answers = map[string]any{
			methodDefinition: map[string]any{"targetUri": a, "targetSelectionRange": three},
			methodReferences: []location{{a, three}, {"file:///usr/lib/x.go", three}, {"jar:nothing", three}},
			methodSymbols:    []symbol{{Name: "one", Kind: 12, Container: "a", Location: location{a, three}}},
			methodSymbolsOfFile: []symbol{{
				Name: "T", Kind: 23, Selection: &three, Children: []symbol{{Name: "f", Kind: 99, Selection: &three}},
			}},
		}
		for want, a := range map[string]args{
			"a.go:3: func one() {}":                            {Action: actionDefinition, Path: "a.go", Symbol: "a.one"},
			"a.go:3: func one() {}\n/usr/lib/x.go:3":           {Action: actionReferences, Path: "a.go", Symbol: "one"},
			"a.go:3: function one in a":                        {Action: actionSymbols, Path: "a.go", Query: "on"},
			"3: struct T\n  3: symbol f":                       {Action: actionSymbols, Path: "a.go"},
			`error: a.go: the name "two" is not in the file`:   {Action: actionDefinition, Path: "a.go", Symbol: "two"},
			`error: a.go: line 1 does not have the name "one"`: {Action: actionDefinition, Path: "a.go", Symbol: "one", Line: 1},
			`error: a.go: the symbol has no name`:              {Action: actionDefinition, Path: "a.go", Symbol: "one."},
		} {
			if got := p.ask(a); got != want {
				t.Errorf("%+v gives %q, want %q", a, got, want)
			}
		}
		if got := p.ask(args{Action: actionRestart, Path: "a.go"}); got != "gopls runs anew." || len(p.started) != 2 {
			t.Errorf("%d servers were started", len(p.started))
		}
	})
}

func TestARenameClaimsAndChangesEachFile(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		p := newProject(t, map[string]string{"go.mod": "", "a.go": "one\n\"ü𝄞\" + one\n", "b.go": "one\n"})
		defer p.close()
		edit := func(line, from, to int) textEdit {
			return textEdit{span{position{line, from}, position{line, to}}, "two"}
		}
		a, b := uriOf(p.path("a.go")), uriOf(p.path("b.go"))
		call := args{Action: actionRename, Path: "a.go", Symbol: "one", Line: 1, Name: "two"}
		server := func(answer any) {
			p.answers = map[string]any{methodRename: answer}
			p.ask(args{Action: actionRestart, Path: "a.go"})
		}
		for want, answer := range map[string]any{
			"not in the workspace": map[string]any{"changes": map[string]any{uriOf("/etc/hosts"): []any{edit(0, 0, 1)}}},
			"also delete a file":   map[string]any{"documentChanges": []any{map[string]any{"kind": "delete", "uri": a}}},
			"finds nothing":        nil,
			"overlap":              map[string]any{"changes": map[string]any{a: []any{edit(0, 0, 2), edit(0, 1, 3)}}},
			"line 9 is not":        map[string]any{"changes": map[string]any{a: []any{edit(8, 0, 2)}}},
			"cannot be renamed":    &jsonrpc.Error{Code: 1, Message: "it cannot be renamed"},
		} {
			server(answer)
			if got := p.ask(call); !strings.HasPrefix(got, "error") || !strings.Contains(got, want) {
				t.Errorf("%v gives %q, want %q", answer, got, want)
			}
		}
		server(map[string]any{"documentChanges": []any{
			map[string]any{"textDocument": map[string]any{"uri": b}, "edits": []any{edit(0, 0, 3)}},
			map[string]any{"textDocument": map[string]any{"uri": a}, "edits": []any{edit(1, 8, 11), edit(0, 0, 3)}},
		}})
		if got := p.ask(args{Action: actionRename, Path: "a.go", Symbol: "one", Name: "two"}); !strings.Contains(got, "several lines (1, 2)") {
			t.Errorf("a name on two lines: %s", got)
		}
		plan, err := p.plan(ruleLSP, call)
		if err != nil {
			t.Fatal(err)
		}
		var changed []string
		for _, c := range plan.Claims {
			changed = append(changed, c.Files.Changes...)
		}
		if !slices.Equal(changed, []string{p.path("a.go"), p.path("b.go")}) || !strings.Contains(plan.Action, "a.go\nb.go") {
			t.Errorf("it claims %v: %s", changed, plan.Action)
		}
		p.write("b.go", "other\n")
		if _, err := plan.Run(t.Context(), nil); err == nil || p.holds("a.go") != "one\n\"ü𝄞\" + one\n" {
			t.Errorf("with a file that changed: %v, %q", err, p.holds("a.go"))
		}
		p.write("b.go", "one\n")
		if out, err := plan.Run(t.Context(), nil); err != nil || p.holds("a.go") != "two\n\"ü𝄞\" + two\n" || p.holds("b.go") != "two\n" {
			t.Errorf("%q, %v: %q, %q", out.Text, err, p.holds("a.go"), p.holds("b.go"))
		} else if want := []agentsapi.ChangedFile{{Path: p.path("a.go"), Added: 2, Removed: 2}, {Path: p.path("b.go"), Added: 1, Removed: 1}}; !slices.Equal(out.Detail.Changes(), want) {
			t.Errorf("it tells of %+v", out.Detail)
		}
		if len(p.host.seen) > 0 {
			t.Errorf("the model is taken to have seen %v", p.host.seen)
		}
		synctest.Wait()
	})
}

func TestAServerThatFails(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		p := newProject(t, goProject)
		defer p.close()
		look := args{Action: actionProblems, Path: "a.go"}
		p.refuses = errors.New("no such program")
		if got := p.ask(look); got != "error: no such program" {
			t.Error(got)
		}
		p.refuses = nil
		p.ask(look)
		_ = p.started[0].Close()
		<-p.started[0].conn.Done()
		synctest.Wait()
		if got := p.ask(look); got != "gopls finds no problems in a.go." || len(p.started) != 2 {
			t.Errorf("after it ended: %s, %d started", got, len(p.started))
		}
	})
}

func TestAPlaceInUTF16(t *testing.T) {
	o := offsetsOf("aü𝄞b\r\nc")
	for want, p := range map[int]position{0: {0, 0}, 1: {0, 1}, 3: {0, 2}, 7: {0, 4}, 8: {0, 99}, 10: {1, 0}, 11: {2, 0}} {
		if got, err := o.at(p); err != nil || got != want {
			t.Errorf("%+v is at %d, %v, want %d", p, got, err, want)
		}
	}
	for _, p := range []position{{3, 0}, {-1, 0}, {0, -1}, {2, 1}} {
		if got, err := o.at(p); err == nil {
			t.Errorf("%+v is at %d", p, got)
		}
	}
	if got := column("aü𝄞b", 4); got != 4 {
		t.Errorf("the column is %d", got)
	}
}

func FuzzApplied(f *testing.F) {
	f.Add("a\nü𝄞\n", 0, 0, 1, 3, "x")
	f.Fuzz(func(t *testing.T, text string, fromLine, from, toLine, to int, with string) {
		out, err := applied(text, []textEdit{{span{position{fromLine, from}, position{toLine, to}}, with}})
		if err == nil && (len(out) > len(text)+len(with) || !strings.Contains(out, with)) {
			t.Errorf("%q became %q", text, out)
		}
	})
}
