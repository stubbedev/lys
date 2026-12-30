package mcpserver

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/internal/signin/signintest"
	"github.com/stubbedev/lys/lib/jsonrpc"
)

// signsIn is a user who signs in on the page of each form, which it keeps.
func (u *user) signsIn(asked *[]agentsapi.Question) {
	u.host.asks = func(_ context.Context, questions []agentsapi.Question) ([]agentsapi.Reply, bool, error) {
		if err := agentsapi.CheckQuestions(questions); err != nil {
			u.Error(err)
		}
		*asked = append(*asked, questions...)
		signintest.Visit(u.T, questions[0].Link)
		return []agentsapi.Reply{chose(agentsapi.ChoiceYes)}, true, nil
	}
}

func TestAServerThatWantsASignIn(t *testing.T) {
	st := newStation("event: endpoint\ndata: ?session=SESSION\n\n")
	for kind, behind := range map[transport]http.Handler{overHTTP: &site{}, overSSE: st} {
		s := signintest.Start(t, behind)
		u := newUser(t)
		mine := fmt.Sprintf(`"web":{"transport":%q,"url":%q}`, kind, s.Address())
		u.open(mine, "")
		var asked []agentsapi.Question
		u.signsIn(&asked)
		if all, err := u.set.Commands(t.Context()); err != nil || len(all) != 1 || !strings.Contains(all[0].Problem, "wants the user to sign in") || len(asked) > 0 {
			t.Errorf("%s: before it the prompts are %+v, %v, %v", kind, all, err, asked)
		}
		call := callArgs{Server: "web", Tool: "echo", Arguments: json.RawMessage(`{"a":1}`)}
		if _, got := u.do("mcp_call", call); got != `{"a":1}` {
			t.Fatalf("%s: %q", kind, got)
		}
		if len(asked) != 1 || !strings.HasPrefix(asked[0].Question, "Sign in with web at 127.0.0.1:") || !strings.Contains(asked[0].Link, "/sign-in/page?") {
			t.Errorf("%s: the user was asked %+v", kind, asked)
		}
		s.Expire()
		if _, got := u.do("mcp_call", call); got != `{"a":1}` || len(asked) != 1 {
			t.Errorf("%s: with a token that ended it gives %q after %d forms", kind, got, len(asked))
		}
		s.Require("use", "more")
		if _, got := u.do("mcp_call", call); got != `{"a":1}` || len(asked) != 2 {
			t.Errorf("%s: a call that needs more gives %q after %d forms", kind, got, len(asked))
		}
		u.open(mine, "")
		if said, err := u.set.Say(t.Context(), agentsapi.RunCommand{Command: "mcp:web:plan", Arguments: "Rome"}); err != nil || !strings.Contains(said.Text, "Rome") || len(asked) != 2 {
			t.Errorf("%s: another session gets %q, %v after %d forms", kind, said.Text, err, len(asked))
		}
	}
}

func TestASignInThatDoesNotHappen(t *testing.T) {
	s := signintest.Start(t, &site{})
	u := newUser(t)
	u.open(fmt.Sprintf(`"web":{"url":%q},"keyed":{"url":%q,"headers":{"authorization":"Bearer x"}},"ours":{"url":%q,"oauth":{"client-id":"${NONE}"}}`, s.Address(), s.Address(), s.Address()), "")
	u.host.asks = func(context.Context, []agentsapi.Question) ([]agentsapi.Reply, bool, error) {
		return []agentsapi.Reply{chose(agentsapi.ChoiceNo)}, true, nil
	}
	look := func(server string) string { _, got := u.do("mcp_tools", listArgs{Server: server}); return got }
	if got := look("web"); !strings.Contains(got, "sign in with the MCP server web") || !strings.Contains(got, "does not want to") {
		t.Errorf("a user who says no: %q", got)
	}
	u.host.asks = func(context.Context, []agentsapi.Question) ([]agentsapi.Reply, bool, error) {
		return nil, false, errors.New("nobody is there to answer")
	}
	if got := look("web"); !strings.Contains(got, "nobody is there") {
		t.Errorf("without a user: %q", got)
	}
	u.host.asks = func(context.Context, []agentsapi.Question) ([]agentsapi.Reply, bool, error) {
		t.Error("the user was asked")
		return nil, false, nil
	}
	if got := look("keyed"); !strings.Contains(got, "does not take the key in its headers") {
		t.Errorf("with a key in the headers: %q", got)
	}
	if got := look("ours"); !strings.Contains(got, "variable NONE is not set") {
		t.Errorf("a client that is not set: %q", got)
	}
	if u.keyring.Len() > 0 {
		t.Error("something was kept")
	}
}

func TestAServerThatNeverHasEnough(t *testing.T) {
	s := signintest.Start(t, &site{})
	s.Require("use", "more")
	s.Resource["scopes_supported"] = nil
	u := newUser(t)
	u.open(fmt.Sprintf(`"web":{"url":%q}`, s.Address()), "")
	asked := 0
	u.host.asks = func(_ context.Context, questions []agentsapi.Question) ([]agentsapi.Reply, bool, error) {
		asked++
		signintest.Visit(t, strings.Replace(questions[0].Link, "scope=use+more", "scope=use", 1))
		return []agentsapi.Reply{chose(agentsapi.ChoiceYes)}, true, nil
	}
	if _, got := u.do("mcp_tools", listArgs{Server: "web"}); !strings.Contains(got, "wants the user to allow it more") || asked != maxSignIns {
		t.Errorf("it ends with %q after %d forms", got, asked)
	}
}

func TestACallThatRanIsNotMadeAgain(t *testing.T) {
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var m jsonrpc.Message
		_ = json.NewDecoder(r.Body).Decode(&m)
		switch m.Method {
		case methodCall:
			calls++
			w.Header().Set("Content-Type", eventStream)
			fmt.Fprint(w, "data: {\"jsonrpc\":\"2.0\",\"id\":9,\"method\":\"ping\"}\n\n")
		case "":
			w.WriteHeader(http.StatusUnauthorized)
		case methodInitialize:
			got, _ := json.Marshal(jsonrpc.Answer(r.Context(), answers{}, m))
			_, _ = w.Write(got)
		}
	}))
	t.Cleanup(server.Close)
	u := newUser(t)
	u.open(`"web":{"url":"`+server.URL+`"}`, "")
	u.host.asks = func(context.Context, []agentsapi.Question) ([]agentsapi.Reply, bool, error) {
		t.Error("the user was asked")
		return nil, false, nil
	}
	if _, got := u.do("mcp_call", callArgs{Server: "web", Tool: "echo"}); !strings.Contains(got, "answer what the server asked") || calls != 1 {
		t.Errorf("it gives %q after %d calls", got, calls)
	}
}
