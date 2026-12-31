package mcpserver

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/internal/signin/signintest"
	"github.com/stubbedev/lys/agents/tool"
	"github.com/stubbedev/lys/lib/jsonrpc"
	"github.com/stubbedev/lys/lib/mediatype"
)

// stands is how the server called name stands, the empty one when it is not
// listed.
func (u *user) stands(name string) agentsapi.ContextServer {
	u.Helper()
	all, err := u.set.ContextServers(u.Context())
	if err != nil {
		u.Fatal(err)
	}
	for _, one := range all {
		if one.Name == name {
			return one
		}
	}
	return agentsapi.ContextServer{}
}

// until waits for the changes of the servers after which name stands as ok
// has it.
func (u *user) until(name string, ok func(agentsapi.ContextServer) bool) agentsapi.ContextServer {
	u.Helper()
	for {
		s := u.stands(name)
		if ok(s) {
			return s
		}
		select {
		case <-u.host.changes:
		case <-u.Context().Done():
			u.Fatalf("%s stands as %+v", name, s)
		}
	}
}

func counts(s agentsapi.ContextServer) bool { return s.Tools > 0 }

// allowing has the rules answer with err, and tells what was claimed.
func allowing(err error, claimed *string) tool.Allows {
	return func(_ context.Context, plan tool.Plan) error {
		*claimed = rules(plan)
		return err
	}
}

func (u *user) reconnect(name string, err error) (claimed string, _ error) {
	got := u.set.ReconnectServer(u.Context(), name, allowing(err, &claimed))
	return claimed, got
}

func (u *user) read(server, uri string, err error) (claimed string, f agentsapi.File, _ error) {
	f, got := u.set.ReadResource(u.Context(), server, uri, allowing(err, &claimed))
	return claimed, f, got
}

// saying is a server that answers as the others do, but for what its test
// gives it by the method.
type saying struct {
	mu      sync.Mutex
	answers map[string]any
}

func (s *saying) says(method string, answer any) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.answers[method] = answer
}

func (s *saying) Request(_ context.Context, method string, params json.RawMessage) (any, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	switch own := s.answers[method].(type) {
	case nil:
		return answer(method, params)
	case error:
		return nil, own
	default:
		return own, nil
	}
}

func (*saying) Notified(string, json.RawMessage) {}

func TestHowTheMCPServersStand(t *testing.T) {
	u := newUser(t)
	s := &saying{answers: map[string]any{}}
	u.handler = func(*program) jsonrpc.Handler { return s }
	u.open(`"mine":{"command":["serve"]},"web":{"url":"http://127.0.0.1:1"},"gone":{"command":["none"]},"no":{"command":["serve"],"enabled":false}`, `"theirs":{"command":"serve"}`)
	if got := u.stands("mine"); got != (agentsapi.ContextServer{Name: "mine", State: agentsapi.ServerIdle}) {
		t.Errorf("one that was not needed stands as %+v", got)
	}
	if got := u.stands("web"); !got.Remote || got.State != agentsapi.ServerIdle {
		t.Errorf("one that is reached stands as %+v", got)
	}
	if u.stands("no").Name != "" || u.stands("theirs").Name != "" {
		t.Error("one that is disabled, or of a project that is not trusted, is listed")
	}
	u.trusted = true
	if got := u.stands("theirs"); got.State != agentsapi.ServerIdle || !strings.Contains(got.Problem, "have not let the server theirs") {
		t.Errorf("one of the project stands as %+v", got)
	}
	if all, err := u.set.Resources(t.Context()); err != nil || len(all) > 0 || len(u.started) > 0 {
		t.Errorf("looking started %d servers and gives %+v, %v", len(u.started), all, err)
	}
	u.do("mcp_tools", listArgs{Server: "gone"})
	if got := u.stands("gone"); got.State != agentsapi.ServerFailed || !strings.Contains(got.Problem, "start the MCP server gone") {
		t.Errorf("one that does not start stands as %+v", got)
	}
	u.do("mcp_tools", listArgs{Server: "mine"})
	got := u.until("mine", counts)
	if want := (agentsapi.ContextServer{Name: "mine", State: agentsapi.ServerReady, Tools: 3, Prompts: 4, Resources: 1, Since: got.Since}); got != want || got.Since.IsZero() {
		t.Errorf("one that runs stands as %+v, want %+v", got, want)
	}
	if all, err := u.set.Resources(t.Context()); err != nil || !reflect.DeepEqual(all, []agentsapi.Resource{{Server: "mine", URI: "a:b", Name: "B"}}) {
		t.Errorf("its resources are %+v, %v", all, err)
	}
	s.says(methodTools, map[string]any{"tools": []any{map[string]any{"name": "one"}}})
	s.says(methodResources, &jsonrpc.Error{Code: jsonrpc.CodeMethodNotFound, Message: "none"})
	for _, method := range []string{methodNewTools, methodNewReading} {
		if err := u.started[0].conn.Notify(t.Context(), method, nil); err != nil {
			t.Fatal(err)
		}
	}
	u.until("mine", func(s agentsapi.ContextServer) bool { return s.Tools == 1 && s.Resources == 0 && s.Problem == "" })
	s.says(methodPrompts, &jsonrpc.Error{Code: jsonrpc.CodeInternalError, Message: "out of ink"})
	if err := u.started[0].conn.Notify(t.Context(), methodNewPrompts, nil); err != nil {
		t.Fatal(err)
	}
	if got := u.until("mine", func(s agentsapi.ContextServer) bool { return s.Problem != "" }); got.State != agentsapi.ServerReady || !strings.Contains(got.Problem, "out of ink") || got.Tools != 1 {
		t.Errorf("one that cannot list its prompts stands as %+v", got)
	}
	if err := u.started[0].Close(); err != nil {
		t.Fatal(err)
	}
	if got := u.until("mine", func(s agentsapi.ContextServer) bool { return s.State != agentsapi.ServerReady }); got.State != agentsapi.ServerFailed || !strings.Contains(got.Problem, "it was a fake") || counts(got) {
		t.Errorf("one that ended by itself stands as %+v", got)
	}
}

func TestAnMCPServerIsReconnectedByTheUser(t *testing.T) {
	u := newUser(t)
	u.trusted = true
	u.open(`"mine":{"command":["serve"]}`, `"theirs":{"command":"serve"}`)
	if _, err := u.reconnect("none", nil); !errors.Is(err, agentsapi.ErrNotFound) {
		t.Errorf("one there is not gives %v", err)
	}
	denied := errors.New("denied")
	if _, err := u.reconnect("mine", denied); !errors.Is(err, denied) || len(u.started) > 0 {
		t.Errorf("one that the rules deny gives %v", err)
	}
	for i := range 2 {
		if _, err := u.reconnect("mine", nil); err != nil || len(u.started) != i+1 || u.stands("mine").State != agentsapi.ServerReady {
			t.Errorf("time %d gives %v, %d started", i, err, len(u.started))
		}
	}
	<-u.started[0].conn.Done()
	if _, err := u.reconnect("theirs", nil); !errors.Is(err, agentsapi.ErrInvalid) || len(u.started) != 2 {
		t.Errorf("one of the project that the user did not let start gives %v", err)
	}
	u.do("mcp_tools", listArgs{Server: "theirs"})
	if claimed, err := u.reconnect("theirs", nil); err != nil || claimed != "mcp_theirs" || len(u.started) != 4 {
		t.Errorf("one that they let start claims %q and gives %v", claimed, err)
	}
	u.trusted = false
	if _, err := u.reconnect("theirs", nil); !errors.Is(err, agentsapi.ErrNotFound) || len(u.started) != 4 {
		t.Errorf("once the project is not trusted it gives %v", err)
	}
}

func TestReconnectingAsksForASignIn(t *testing.T) {
	s := signintest.Start(t, &site{})
	u := newUser(t)
	u.open(fmt.Sprintf(`"web":{"url":%q}`, s.Address()), "")
	if _, err := u.set.Commands(t.Context()); err != nil {
		t.Fatal(err)
	}
	if got := u.stands("web"); got.State != agentsapi.ServerSignsIn || !strings.Contains(got.Problem, "sign in") {
		t.Errorf("one that wants a sign-in stands as %+v", got)
	}
	u.host.asks = func(context.Context, []agentsapi.Question) ([]agentsapi.Reply, bool, error) {
		return []agentsapi.Reply{chose(agentsapi.ChoiceNo)}, true, nil
	}
	if _, err := u.reconnect("web", nil); err == nil {
		t.Error("it is connected without a sign-in")
	}
	if got := u.stands("web"); got.State != agentsapi.ServerSignsIn || !strings.Contains(got.Problem, "does not want to") {
		t.Errorf("after a refusal it stands as %+v", got)
	}
	var asked []agentsapi.Question
	u.signsIn(&asked)
	if _, err := u.reconnect("web", nil); err != nil || len(asked) != 1 || asked[0].Link == "" {
		t.Errorf("it gives %v after %+v", err, asked)
	}
	if got := u.until("web", counts); got.State != agentsapi.ServerReady {
		t.Errorf("signed in it stands as %+v", got)
	}
}

func TestAnMCPServerIsSwitchedOff(t *testing.T) {
	u := newUser(t)
	u.open(`"mine":{"command":["serve"]}`, "")
	u.do("mcp_tools", listArgs{Server: "mine"})
	u.off["mine"] = true
	for _, servers := range u.set.Servers() {
		servers.Switched("mine")
	}
	<-u.started[0].conn.Done()
	if got := u.stands("mine"); got.State != agentsapi.ServerOff || counts(got) {
		t.Errorf("off it stands as %+v", got)
	}
	if _, got := u.do("mcp_tools", listArgs{Server: "mine"}); !strings.Contains(got, "switched mine off") {
		t.Errorf("off its tools are %q", got)
	}
	if _, got := u.do("mcp_tools", listArgs{}); got != "mine: switched off by the user" {
		t.Errorf("the model is told %q", got)
	}
	prompts, err := u.set.Commands(t.Context())
	resources, errResources := u.set.Resources(t.Context())
	if len(prompts)+len(resources) > 0 || err != nil || errResources != nil {
		t.Errorf("off it has %+v and %+v, %v, %v", prompts, resources, err, errResources)
	}
	if _, err := u.reconnect("mine", nil); !errors.Is(err, agentsapi.ErrInvalid) || len(u.started) != 1 {
		t.Errorf("off it is reconnected: %v", err)
	}
	u.off["mine"] = false
	if _, got := u.do("mcp_tools", listArgs{Server: "mine"}); !strings.HasPrefix(got, "## echo") || len(u.started) != 2 {
		t.Errorf("on again its tools are %.40q", got)
	}
}

func TestAResourceIsReadByTheUser(t *testing.T) {
	u := newUser(t)
	s := &saying{answers: map[string]any{}}
	u.handler = func(*program) jsonrpc.Handler { return s }
	u.open(`"mine":{"command":["serve"]}`, "")
	if _, _, err := u.read("mine", "a:b", nil); !errors.Is(err, agentsapi.ErrInvalid) || len(u.started) > 0 {
		t.Errorf("one of a server that does not run gives %v", err)
	}
	if _, _, err := u.read("none", "a:b", nil); !errors.Is(err, agentsapi.ErrNotFound) {
		t.Errorf("one of no server gives %v", err)
	}
	u.do("mcp_tools", listArgs{Server: "mine"})
	denied := errors.New("denied")
	if claimed, _, err := u.read("mine", "a:b", denied); !errors.Is(err, denied) || claimed != "mcp_mine_.resources asked" {
		t.Errorf("one that the rules deny claims %q and gives %v", claimed, err)
	}
	if _, _, err := u.read("mine", "", nil); !errors.Is(err, agentsapi.ErrInvalid) {
		t.Errorf("one without a name gives %v", err)
	}
	text := func(s string) any { return map[string]any{"uri": "a:b", "text": s} }
	blob := func(mime string, n int) any {
		return map[string]any{"uri": "a:b", "mimeType": mime, "blob": make([]byte, n)}
	}
	for name, tc := range map[string]struct {
		parts []any
		want  agentsapi.File
	}{
		"text":          {[]any{text("one")}, agentsapi.File{MIME: mediatype.Text, Data: []byte("one")}},
		"texts":         {[]any{text("one"), text("two")}, agentsapi.File{MIME: mediatype.Text, Data: []byte("one\n\ntwo")}},
		"nothing":       {[]any{}, agentsapi.File{MIME: mediatype.Text, Data: []byte{}}},
		"a picture":     {[]any{blob(mediatype.PNG, 2)}, agentsapi.File{MIME: mediatype.PNG, Data: []byte{0, 0}}},
		"bytes":         {[]any{blob("", 1)}, agentsapi.File{MIME: mediatype.Bytes, Data: []byte{0}}},
		"several files": {[]any{text("one"), blob("", 1)}, agentsapi.File{}},
		"too large":     {[]any{blob("", agentsapi.MaxFile+1)}, agentsapi.File{}},
	} {
		s.says(methodRead, map[string]any{"contents": tc.parts})
		if tc.want.MIME != "" {
			tc.want.Name = "a:b"
		}
		if _, got, err := u.read("mine", "a:b", nil); !reflect.DeepEqual(got, tc.want) || errors.Is(err, agentsapi.ErrInvalid) != (tc.want.MIME == "") {
			t.Errorf("%s is %s of %d bytes, %v", name, got.MIME, len(got.Data), err)
		}
	}
}
