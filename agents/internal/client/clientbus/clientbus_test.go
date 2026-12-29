package clientbus

import (
	"context"
	"slices"
	"sync"
	"testing"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/agentsapp"
	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/testhome"
)

func TestMain(m *testing.M) { testhome.Run(m) }

func TestTheTestsReachNoHostSession(t *testing.T) { testhome.RequireNoHostSession(t) }

// window is one that says what it was asked.
type window struct {
	mu    sync.Mutex
	asked []string
}

func (w *window) was(asked string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.asked = append(w.asked, asked)
}

func (w *window) wasAsked() []string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return slices.Clone(w.asked)
}

func (*window) FindSession(_ context.Context, req agentsapi.FindSession) (agentsapi.Session, error) {
	if req.Prefix != "ab" {
		return agentsapi.Session{}, agentsapi.Errorf(agentsapi.CodeNotFound, "there is no session %q", req.Prefix)
	}
	return agentsapi.Session{ID: "abc"}, nil
}

func (w *window) Open(id agentsapi.SessionID, token string) {
	w.was("open " + string(id) + " " + token)
}

func (w *window) OpenProject(root, token string) {
	w.was("project " + root + " " + token)
}

func (w *window) Begin(token string) { w.was("begin " + token) }

func TestTheWindowIsAskedOverTheBus(t *testing.T) {
	dbustest.Session(t)
	w := &window{}
	release, err := Serve(dbustest.SessionConn(t), w)
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	remote := dbusx.NewRemote(dbustest.SessionConn(t), agentsapp.Address)
	for _, call := range []struct {
		method string
		args   []any
		fails  bool
	}{
		{method: "Open", args: []any{"ab", "t"}},
		{method: "Open", args: []any{"gone", "t"}, fails: true},
		{method: "OpenProject", args: []any{"/work", "t"}},
		{method: "OpenProject", args: []any{"work", "t"}, fails: true},
		{method: "Begin", args: []any{"t"}},
	} {
		if err := remote.Call(t.Context(), call.method, nil, call.args...); (err != nil) != call.fails {
			t.Errorf("%s%v: %v", call.method, call.args, err)
		}
	}
	if want := []string{"open abc t", "project /work t", "begin t"}; !slices.Equal(w.wasAsked(), want) {
		t.Errorf("asked %q, want %q", w.wasAsked(), want)
	}
}
