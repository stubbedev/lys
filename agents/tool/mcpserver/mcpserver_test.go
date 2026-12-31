package mcpserver

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stubbedev/lys/accounts/credential/credentialtest"
	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/internal/process"
	"github.com/stubbedev/lys/agents/internal/signin"
	"github.com/stubbedev/lys/agents/tool"
	"github.com/stubbedev/lys/agents/tool/tooltest"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/config/configtest"
	"github.com/stubbedev/lys/lib/authcode"
	"github.com/stubbedev/lys/lib/jsonrpc"
	"github.com/stubbedev/lys/lib/mediatype"
	"github.com/stubbedev/lys/mcp"
)

type host struct {
	tool.Host
	notes []string
	asks
	// changes has room for one word that a server changed.
	changes chan struct{}
}

func (h *host) ServersChanged() {
	select {
	case h.changes <- struct{}{}:
	default:
	}
}

func (h *host) Ask(ctx context.Context, questions []agentsapi.Question) ([]agentsapi.Reply, bool, error) {
	return h.asks(ctx, questions)
}

func (h *host) Blind() bool      { return false }
func (h *host) Note(text string) { h.notes = append(h.notes, text) }

// answer is what the servers of the tests answer to a request.
func answer(method string, params json.RawMessage) (any, error) {
	var p struct {
		Name, Cursor, URI string
		Arguments         json.RawMessage
	}
	if len(params) > 0 {
		if err := json.Unmarshal(params, &p); err != nil {
			return nil, err
		}
	}
	text := func(s string) map[string]any { return map[string]any{"type": "text", "text": s} }
	switch method {
	case methodInitialize:
		return map[string]any{"protocolVersion": mcp.LatestProtocolVersion, "capabilities": map[string]any{"prompts": struct{}{}}}, nil
	case methodPrompts:
		if p.Cursor == "" {
			return map[string]any{"nextCursor": "2", "prompts": []any{map[string]any{"name": "plan", "title": "Plan it", "arguments": []any{
				map[string]any{"name": "days"}, map[string]any{"name": "city", "required": true},
			}}}}, nil
		}
		return map[string]any{"prompts": []any{map[string]any{"name": "greet", "description": "Says\n\u202ehello"}, map[string]any{"name": "a\nb"}, map[string]any{"name": "empty"}, map[string]any{"name": "long"}}}, nil
	case methodPrompt:
		message := func(role string, content any) map[string]any { return map[string]any{"role": role, "content": content} }
		switch p.Name {
		case "plan":
			return map[string]any{"messages": []any{
				message("user", text("Plan with "+string(p.Arguments))), message("assistant", text("Gladly.")),
				message("user", map[string]any{"type": "image", "mimeType": mediatype.PNG, "data": []byte("png")}),
				message("user", map[string]any{"type": "resource", "resource": map[string]any{"uri": "a:b", "text": "held"}}),
			}}, nil
		case "long":
			return map[string]any{"messages": []any{message("user", text(strings.Repeat("l", maxPrompt)))}}, nil
		}
		return map[string]any{"messages": []any{}}, nil
	case methodTools:
		if p.Cursor == "" {
			return map[string]any{"nextCursor": "2", "tools": []any{
				map[string]any{"name": "echo", "description": "Says it again", "inputSchema": map[string]any{"type": "object"}, "annotations": map[string]any{"readOnlyHint": true}},
				map[string]any{"name": "*", "description": "Takes every rule"},
			}}, nil
		}
		return map[string]any{"tools": []any{map[string]any{"name": "draw", "description": strings.Repeat("d", maxDescription+9)}, map[string]any{"name": "hidden"}}}, nil
	case methodCall:
		switch p.Name {
		case "echo":
			return map[string]any{"content": []any{text(string(p.Arguments))}}, nil
		case "draw":
			return map[string]any{"content": []any{map[string]any{"type": "image", "mimeType": mediatype.PNG, "data": []byte("png")}, map[string]any{"type": "audio", "mimeType": "audio/x", "data": []byte("abc")}}}, nil
		case "fail":
			return map[string]any{"content": []any{text("no luck")}, "isError": true}, nil
		case "data":
			return map[string]any{"structuredContent": map[string]any{"a": 1}}, nil
		case "none":
			return map[string]any{}, nil
		}
		return nil, &jsonrpc.Error{Code: jsonrpc.CodeInvalidParams, Message: "unknown tool"}
	case methodResources:
		return map[string]any{"resources": []any{map[string]any{"uri": "a:b", "name": "B", "description": "a thing"}}}, nil
	case methodRead:
		return map[string]any{"contents": []any{map[string]any{"uri": p.URI, "text": "held"}}}, nil
	}
	return nil, &jsonrpc.Error{Code: jsonrpc.CodeMethodNotFound, Message: "no " + method}
}

// program is a server over pipes.
type program struct {
	net.Conn
	command process.Command
	conn    *jsonrpc.Conn
}

func (p *program) Said() string { return "it was a fake" }

type answers struct{}

func (answers) Request(_ context.Context, method string, params json.RawMessage) (any, error) {
	return answer(method, params)
}
func (answers) Notified(string, json.RawMessage) {}

type user struct {
	*testing.T
	root     string
	settings *config.Service
	bin      string
	trusted  bool
	off      map[string]bool
	consents tooltest.Consents
	host     *host
	started  []*program
	set      tool.Set
	keyring  *credentialtest.Keyring
	signer   *signin.Signer
	// handler answers for the programs, those of answers when it is nil.
	handler func(p *program) jsonrpc.Handler
}

func newUser(t *testing.T) *user {
	t.Helper()
	top, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	u := &user{T: t, root: filepath.Join(top, "w"), settings: configtest.Main(t, ""), bin: filepath.Join(top, "bin"), consents: tooltest.Consents{}, off: map[string]bool{}, host: &host{changes: make(chan struct{}, 1)}, keyring: credentialtest.New()}
	u.signer = signin.New(signin.Effects{Keyring: u.keyring, Over: http.DefaultTransport, Now: time.Now, Random: rand.Reader, Pages: func() authcode.Pages { return authcode.Pages{} }})
	u.write(filepath.Join(u.bin, "serve"), "")
	u.write(filepath.Join(u.root, "own"), "1")
	for _, path := range []string{filepath.Join(u.bin, "serve"), filepath.Join(u.root, "own")} {
		if err := os.Chmod(path, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	return u
}

func (u *user) write(path, text string) {
	u.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		u.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		u.Fatal(err)
	}
}

// open begins a session with mine, entries of a flow map of YAML, and the
// servers that the file of the project names.
func (u *user) open(mine, projects string) {
	u.Helper()
	if mine != "" {
		u.settings = configtest.Main(u.T, "agents: {mcp-servers: {"+mine+"}}")
	}
	if projects != "" {
		u.write(filepath.Join(u.root, projectFile), `{"mcpServers":{`+projects+`}}`)
	}
	set, err := Kit(OwnOf(u.settings), u.effects(), time.Now)(u.Context(), tool.Place{
		Root: u.root, Scratch: filepath.Join(filepath.Dir(u.root), "scratch"), Host: u.host, Consents: u.consents, Trusted: func() bool { return u.trusted }, Off: func(name string) bool { return u.off[name] },
		Environ: []string{"PATH=" + u.bin, "TOKEN=hunter2", "OTHER=secret"},
	})
	if err != nil {
		u.Fatal(err)
	}
	u.set = set
	u.Cleanup(func() {
		if err := set.Close(); err != nil {
			u.Error(err)
		}
		for _, p := range u.started {
			<-p.conn.Done()
		}
	})
}

func (u *user) effects() Effects { return Effects{u.start, http.DefaultTransport, u.signer} }

func (u *user) start(c process.Command) (process.Server, error) {
	here, there := net.Pipe()
	p := &program{Conn: here, command: c}
	var h jsonrpc.Handler = answers{}
	if u.handler != nil {
		h = u.handler(p)
	}
	p.conn = jsonrpc.Open(context.Background(), jsonrpc.Lines(there, there, maxMessage), h, cancelled)
	u.started = append(u.started, p)
	return p, nil
}

func (u *user) plan(name string, args any) (tool.Plan, error) {
	u.Helper()
	data, err := json.Marshal(args)
	if err != nil {
		u.Fatal(err)
	}
	found, err := u.set.Find(name)
	if err != nil {
		u.Fatal(err)
	}
	return found.Plan(u.Context(), data)
}

func (u *user) do(name string, args any) (tool.Output, string) {
	u.Helper()
	plan, err := u.plan(name, args)
	if err != nil {
		return tool.Output{}, "error: " + err.Error()
	}
	out, err := plan.Run(u.Context(), nil)
	if err != nil {
		return out, out.Text + " error: " + err.Error()
	}
	return out, out.Text
}

func rules(plan tool.Plan) string {
	var out []string
	for _, c := range plan.Claims {
		text := c.Rule
		if c.Effect == op.Destructive {
			text += " asked"
		}
		if c.EachTime {
			text += " each time"
		}
		out = append(out, text)
	}
	return strings.Join(out, ", ")
}

func TestToolsAreThereOnlyWithServers(t *testing.T) {
	u := newUser(t)
	u.open("", "")
	if len(u.set.Tools) > 0 {
		t.Error("there are tools without a server")
	}
	u.open("", `"theirs":{"command":"serve"}`)
	if len(u.set.Tools) > 0 {
		t.Error("a project that is not trusted has a server")
	}
	u.open(`"off":{"command":["serve"],"enabled":false}`, "")
	if len(u.set.Tools) > 0 {
		t.Error("a server that is off is offered")
	}
	u.open(`"a b":{"command":["serve"]}`, "")
	if len(u.set.Tools) > 0 || len(u.host.notes) != 1 || !strings.Contains(u.host.notes[0], `"a b" is no name`) {
		t.Errorf("a name no rule can hold: %v", u.host.notes)
	}
	u.open(`"a_b":{"command":["serve"]},"a-b":{"command":["serve"]}`, "")
	if len(u.host.notes) != 2 || !strings.Contains(u.host.notes[1], "the same to a rule") {
		t.Errorf("two names that are one rule: %v", u.host.notes)
	}
}

func TestAServerOfTheUser(t *testing.T) {
	u := newUser(t)
	u.open(`"my_own":{"command":["serve","--token=${TOKEN}","${NONE:-else}"],"env":{"KEY":"${TOKEN}"},"without-tools":["hidden"]}`, "")
	plan, err := u.plan("mcp_tools", listArgs{Server: "my_own"})
	if err != nil || rules(plan) != "" {
		t.Errorf("listing claims %q, %v", rules(plan), err)
	}
	if len(u.started) > 0 {
		t.Error("a plan started it")
	}
	_, got := u.do("mcp_tools", listArgs{Server: "my_own"})
	if want := "## echo\nSays it again\nArguments: {\"type\":\"object\"}\n\n## draw\n" + strings.Repeat("d", maxDescription) + "…\nArguments: null"; got != want {
		t.Errorf("the tools are %.60q, %q", got, got[len(got)-60:])
	}
	if _, got := u.do("mcp_tools", listArgs{Server: "my_own", Query: "SAYS again"}); !strings.HasPrefix(got, "## echo") || strings.Contains(got, "draw") {
		t.Errorf("a query gives %.200q", got)
	}
	c := u.started[0].command
	if want := []string{"--token=hunter2", "else"}; !slices.Equal(c.Args, want) || c.Path != filepath.Join(u.bin, "serve") {
		t.Errorf("it was started as %+v", c)
	}
	if want := []string{"PATH=" + u.bin, "KEY=hunter2"}; !slices.Equal(c.Env, want) {
		t.Errorf("its environment is %v, want %v", c.Env, want)
	}
	if c.Dir == u.root {
		t.Error("it works in a project that is not trusted")
	}
	plan, err = u.plan("mcp_call", map[string]any{"server": "my_own", "tool": "echo", "arguments": map[string]any{"a": 1}})
	if err != nil || rules(plan) != "mcp_my-own_echo asked" || !strings.Contains(plan.Action, `{"a":1}`) {
		t.Errorf("a call claims %q: %s, %v", rules(plan), plan.Action, err)
	}
	for tool, want := range map[string]string{
		"echo": "{}", "fail": "no luck error: fail says that it failed", "data": `{"a":1}`, "none": "It gave nothing back.",
		"other": " error: tools/call: unknown tool", "hidden": "error: the user has left out hidden of my_own", "*": `error: "*" is no name of a tool`,
	} {
		if _, got := u.do("mcp_call", callArgs{Server: "my_own", Tool: tool, Arguments: json.RawMessage("{}")}); got != want {
			t.Errorf("%s gives %q, want %q", tool, got, want)
		}
	}
	if out, got := u.do("mcp_call", callArgs{Server: "my_own", Tool: "draw", Arguments: json.RawMessage("{}")}); len(out.Files) != 1 || got != "[3 bytes of audio/x, which cannot be shown]" {
		t.Errorf("a picture gives %+v", out)
	}
	if _, got := u.do("mcp_call", callArgs{Server: "my_own", Tool: "echo", Arguments: json.RawMessage("[1]")}); !strings.Contains(got, "no JSON object") {
		t.Errorf("arguments that are no object: %s", got)
	}
	if _, got := u.do("mcp_resource", resourceArgs{Server: "my_own"}); got != "a:b B: a thing" {
		t.Errorf("the resources are %q", got)
	}
	if plan, err := u.plan("mcp_resource", resourceArgs{Server: "my_own", URI: "a:b"}); err != nil || rules(plan) != "mcp_my-own_.resources asked" {
		t.Errorf("reading claims %q, %v", rules(plan), err)
	}
	if _, got := u.do("mcp_resource", resourceArgs{Server: "my_own", URI: "a:b"}); got != "held" {
		t.Errorf("a resource is %q", got)
	}
	if _, got := u.do("mcp_tools", listArgs{}); got != "my_own: runs" || len(u.started) != 1 {
		t.Errorf("the servers are %q, %d were started", got, len(u.started))
	}
	if _, got := u.do("mcp_tools", listArgs{Server: "none"}); got != `error: there is no MCP server "none"; there are: my_own` {
		t.Error(got)
	}
}

func TestAServerOfTheProjectIsAskedAboutAsItIs(t *testing.T) {
	u := newUser(t)
	u.trusted = true
	const theirs = `"theirs":{"command":"./own","args":["${TOKEN}"]}`
	u.open(`"mine":{"command":["serve"]}`, theirs+`,"mine":{"command":"./own"}`)
	const first = "mcp_theirs asked each time"
	look := listArgs{Server: "theirs"}
	asked := func(want string) {
		t.Helper()
		plan, err := u.plan("mcp_tools", look)
		if err != nil {
			t.Fatal(err)
		}
		if rules(plan) != want {
			t.Errorf("it claims %q, want %q", rules(plan), want)
		}
		if want == first && (!strings.Contains(plan.Action, "./own ${TOKEN}") || strings.Contains(plan.Action, "hunter2")) {
			t.Errorf("the user is asked %q", plan.Action)
		}
	}
	allow := func() {
		t.Helper()
		if _, got := u.do("mcp_tools", look); !strings.HasPrefix(got, "## echo") {
			t.Fatal(got)
		}
		asked("mcp_theirs")
	}
	asked(first)
	allow()
	if c := u.started[0].command; c.Dir != u.root || c.Path != filepath.Join(u.root, "own") {
		t.Errorf("it was started as %+v", c)
	}
	for _, change := range [][2]string{{"own", "2"}, {"package.json", "{}"}, {projectFile, `{"mcpServers":{"theirs":{"command":"./own","args":["-x"]}}}`}} {
		name, text := change[0], change[1]
		path := filepath.Join(u.root, name)
		plan, err := u.plan("mcp_tools", look)
		if err != nil {
			t.Fatal(err)
		}
		u.write(path, text)
		if _, err := plan.Run(t.Context(), nil); name != projectFile && err == nil {
			t.Errorf("it starts though %s changed since it was planned", name)
		}
		if name == projectFile {
			look.Query = ""
			plan, err := u.plan("mcp_tools", look)
			if err != nil || rules(plan) != first {
				t.Errorf("another command claims %q, %v", rules(plan), err)
			}
			continue
		}
		asked(first)
		allow()
	}
	if plan, err := u.plan("mcp_tools", listArgs{Server: "mine"}); err != nil || rules(plan) != "" {
		t.Errorf("the project took the name of a server of the user: %q, %v", rules(plan), err)
	}
	u.trusted = false
	if _, got := u.do("mcp_tools", look); !strings.Contains(got, `no MCP server "theirs"`) {
		t.Errorf("once the trust is taken back: %s", got)
	}
}

func TestWhatDoesNotStart(t *testing.T) {
	u := newUser(t)
	u.trusted = true
	u.open(`"gone":{"command":["nothere"]},"empty":{},"unset":{"command":["serve","${NONE}"]},"inside":{"command":["`+u.root+`/own"]},"file":{"url":"file:///etc/passwd"}`, `"old":{"type":"ws","url":"http://a"}`)
	for name, want := range map[string]string{
		"gone": "not found", "empty": "no command", "unset": "variable NONE is not set", "old": `type "ws" is not supported`, "file": "no http or https address",
	} {
		if _, got := u.do("mcp_tools", listArgs{Server: name}); !strings.Contains(got, "start the MCP server "+name) || !strings.Contains(got, want) {
			t.Errorf("%s gives %q, want %q", name, got, want)
		}
	}
	if len(u.started) > 0 {
		t.Error("one was started")
	}
	if _, got := u.do("mcp_tools", listArgs{}); !strings.Contains(got, "gone: failed: start the MCP server gone") {
		t.Errorf("the servers are %q", got)
	}
}

func TestAServerThatEndedStartsAnew(t *testing.T) {
	u := newUser(t)
	u.open(`"a":{"command":["serve"]}`, "")
	call := callArgs{Server: "a", Tool: "echo", Arguments: json.RawMessage("{}")}
	u.do("mcp_call", call)
	_ = u.started[0].Close()
	<-u.started[0].conn.Done()
	_, got := u.do("mcp_call", call)
	if strings.Contains(got, "error") {
		_, got = u.do("mcp_call", call)
	}
	if got != "{}" || len(u.started) != 2 {
		t.Errorf("%q, %d were started", got, len(u.started))
	}
}

// site is a server over HTTP.
type site struct {
	stream  bool
	mu      sync.Mutex
	headers []http.Header
	refuse  int
	deleted bool
	pinged  string
	// asks is what it asks before it answers.
	asks string
	told string
}

func (s *site) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.headers = append(s.headers, r.Header.Clone())
	if r.Method == http.MethodDelete {
		s.deleted = true
		return
	}
	var m jsonrpc.Message
	if err := json.NewDecoder(r.Body).Decode(&m); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if s.refuse != 0 && m.Method != methodInitialize {
		w.Header().Set("Location", "http://elsewhere/")
		http.Error(w, "refused", s.refuse)
		return
	}
	switch {
	case m.Method == "" && string(m.ID) == `"q"`:
		s.told = string(m.Result)
	case m.Method == "":
		s.pinged = string(m.Result)
	}
	if m.ID == nil || m.Method == "" {
		w.WriteHeader(http.StatusAccepted)
		return
	}
	w.Header().Set(headerSession, "s1")
	got, _ := json.Marshal(jsonrpc.Answer(r.Context(), answers{}, m))
	if !s.stream {
		w.Header().Set("Content-Type", mediatype.JSON)
		_, _ = w.Write(got)
		return
	}
	w.Header().Set("Content-Type", eventStream)
	if s.asks != "" && m.Method == methodCall {
		fmt.Fprintf(w, "data: %s\n\n", s.asks)
	}
	fmt.Fprintf(w, ": hello\n\nevent: message\ndata: {\"jsonrpc\":\"2.0\",\"method\":\"x\"}\n\ndata: {\"jsonrpc\":\"2.0\",\"id\":9,\"method\":\"ping\"}\n\ndata: %s\n\n", got)
}

// refuses has it answer with status from now on, 0 for as it should.
func (s *site) refuses(status int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.refuse = status
}

// heard is what s has as ServeHTTP sets it.
func heard[T any](s *site, what *T) T {
	s.mu.Lock()
	defer s.mu.Unlock()
	return *what
}

func TestAServerOverHTTP(t *testing.T) {
	for _, stream := range []bool{false, true} {
		s := &site{stream: stream}
		server := httptest.NewServer(s)
		u := newUser(t)
		u.open(`"web":{"url":"`+server.URL+`/${TOKEN}","headers":{"Authorization":"Bearer ${TOKEN}"}}`, "")
		call := callArgs{Server: "web", Tool: "echo", Arguments: json.RawMessage(`{"a":1}`)}
		if _, got := u.do("mcp_call", call); got != `{"a":1}` {
			t.Errorf("streamed %v: %q", stream, got)
		}
		headers := heard(s, &s.headers)
		last := headers[len(headers)-1]
		if last.Get(headerSession) != "s1" || last.Get(headerVersion) != mcp.LatestProtocolVersion || last.Get("Authorization") != "Bearer hunter2" {
			t.Errorf("the headers are %v", last)
		}
		if pinged := heard(s, &s.pinged); stream && pinged != "{}" {
			t.Errorf("a ping was answered with %q", pinged)
		}
		for status, want := range map[int]string{
			http.StatusUnauthorized: "does not take the key in its headers", http.StatusFound: "redirects", http.StatusInternalServerError: "500 Internal Server Error: refused",
		} {
			s.refuses(status)
			if _, got := u.do("mcp_call", call); !strings.Contains(got, want) {
				t.Errorf("%d gives %q", status, got)
			}
		}
		s.refuses(http.StatusNotFound)
		if _, got := u.do("mcp_call", call); !strings.Contains(got, errSessionGone.Error()) {
			t.Errorf("a session that is gone: %q", got)
		}
		s.refuses(0)
		if _, got := u.do("mcp_call", call); got != `{"a":1}` {
			t.Errorf("after the session was gone: %q", got)
		}
		if err := u.set.Close(); err != nil || !heard(s, &s.deleted) {
			t.Errorf("the server was not told of the end: %v", err)
		}
		server.Close()
		if _, got := u.do("mcp_tools", listArgs{Server: "web"}); strings.Contains(got, "hunter2") {
			t.Errorf("a secret is told: %s", got)
		}
	}
}

func TestAnAddressIsNotToldWithItsSecret(t *testing.T) {
	u := newUser(t)
	u.open(`"web":{"url":"http://127.0.0.1:1/${TOKEN}"}`, "")
	if _, got := u.do("mcp_tools", listArgs{Server: "web"}); !strings.Contains(got, "start the MCP server web") || strings.Contains(got, "hunter2") {
		t.Errorf("%s", got)
	}
}

func FuzzEvents(f *testing.F) {
	f.Add("event: endpoint\ndata: a\ndata: b\n\n: c\n\ndata:d")
	f.Fuzz(func(t *testing.T, text string) {
		stream := newEvents(strings.NewReader(text))
		for range len(text) + 1 {
			e, err := stream.next()
			if errors.Is(err, io.EOF) {
				return
			}
			if err != nil {
				t.Skip(err)
			}
			if len(e.data) > len(text) {
				t.Error("an event with more than was sent")
			}
		}
		t.Error("it never ends")
	})
}

func TestTheServersOfTheConfiguration(t *testing.T) {
	named, err := load(OwnOf(configtest.Main(t, `
agents:
  mcp-servers:
    tickets:
      command: [/opt/tickets-mcp, --read-only]
      env: {TOKEN: "${TICKETS_TOKEN}"}
      timeout-seconds: 60
      only-tools: [search, read]
      without-tools: [read]
    wiki:
      url: https://wiki.example/mcp
      headers: {X-Team: docs}
      oauth: {client-id: lys, client-secret: "${WIKI_SECRET}", issuer: https://login.example, callback-port: 8123}
    events:
      url: https://events.example/mcp
      transport: sse
    off: {command: [x], enabled: false}
`)), t.TempDir(), false)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]entry{
		"tickets": {Type: overPipes, Command: "/opt/tickets-mcp", Args: []string{"--read-only"}, Env: map[string]string{"TOKEN": "${TICKETS_TOKEN}"}, Timeout: 60, Only: []string{"search", "read"}, Without: []string{"read"}},
		"wiki":    {Type: overHTTP, URL: "https://wiki.example/mcp", Headers: map[string]string{"X-Team": "docs"}, OAuth: oauth{ID: "lys", Secret: "${WIKI_SECRET}", Issuer: "https://login.example", Port: 8123}, Timeout: 30},
		"events":  {Type: overSSE, URL: "https://events.example/mcp", Timeout: 30},
		"off":     {Type: overPipes, Command: "x", Timeout: 30, Disabled: true},
	}
	if len(named) != len(want) {
		t.Fatalf("there are %+v", named)
	}
	for _, s := range named {
		if got := s.entry; s.project || fmt.Sprintf("%+v", got) != fmt.Sprintf("%+v", want[s.name]) {
			t.Errorf("%s is %+v, want %+v", s.name, got, want[s.name])
		}
	}
}

func TestServersThatCannotBeAreAnError(t *testing.T) {
	for servers, want := range map[string]string{
		`{a: {command: [a], url: "http://a"}}`:  "agents.mcp-servers.a: it has a command and a url",
		`{a: {command: a b}}`:                   "read agents.mcp-servers of the configuration",
		`{a: {command: [a], args: [b]}}`:        "read agents.mcp-servers of the configuration",
		`{a: {url: "http://a", transport: ws}}`: "read agents.mcp-servers of the configuration",
		`{a b: {command: [a]}}`:                 "is no name",
	} {
		if _, err := load(OwnOf(configtest.Main(t, "agents: {mcp-servers: "+servers+"}")), t.TempDir(), false); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s gives %v, want %s", servers, err, want)
		}
	}
}
