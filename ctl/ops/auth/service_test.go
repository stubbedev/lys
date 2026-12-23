package auth

import (
	"context"
	"errors"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stubbedev/lys/ctl/dial"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/polkit/retained"
)

type revoker struct {
	revoked chan string
	failure atomic.Pointer[error]
}

func (r *revoker) answer(id string) error {
	r.revoked <- id
	if failure := r.failure.Load(); failure != nil {
		return *failure
	}
	return nil
}

func (r *revoker) RevokeAll(context.Context) error { return r.answer("all") }

func (r *revoker) Revoke(_ context.Context, id string) error { return r.answer(id) }

func reach(t *testing.T) (op.Service[agent], agent) {
	t.Helper()
	connections := dial.New()
	t.Cleanup(func() { _ = connections.Close() })
	on := onPolkit1(connections)
	a, err := on.Dial(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	return on, a
}

func TestTheServiceOverPolkit1(t *testing.T) {
	bus := dbustest.Start(t)
	bus.UseAsSessionBus(t)
	polkitd := &revoker{revoked: make(chan string, 3)}
	server, release, err := retained.Serve(bus.Conn(t), polkitd)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(release)
	want := Authorization{ID: "tmpauthz1", Action: "org.example.mount", Obtained: time.Unix(100, 0).UTC(), Expires: time.Unix(400, 0).UTC()}
	server.Publish([]retained.Authorization{{ID: want.ID, ActionID: want.Action, Obtained: want.Obtained, Expires: want.Expires}})
	_, a := reach(t)

	if got, err := a.Retained(t.Context()); err != nil || !slices.Equal(got, []Authorization{want}) {
		t.Errorf("retained: got %+v, %v; want %+v", got, err, want)
	}
	if err := errors.Join(a.Revoke(t.Context(), want.ID), a.RevokeAll(t.Context())); err != nil {
		t.Error(err)
	}
	if first, then := <-polkitd.revoked, <-polkitd.revoked; first != want.ID || then != "all" {
		t.Errorf("polkitd was asked to revoke %q, then %q", first, then)
	}
	gone := errors.New("polkitd is gone")
	polkitd.failure.Store(&gone)
	if err := a.RevokeAll(t.Context()); err == nil {
		t.Error("a failure to revoke was not reported")
	}
}

func TestNoAgentIsNotRunning(t *testing.T) {
	dbustest.Start(t).UseAsSessionBus(t)
	on, a := reach(t)
	_, err := a.Retained(t.Context())
	if err == nil || on.Kind(err) != op.NotRunning {
		t.Errorf("got %v, want an error that says the agent is not running", err)
	}
}
