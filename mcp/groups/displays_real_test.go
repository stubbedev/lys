package groups

import (
	"context"
	"errors"
	"testing"

	"github.com/stubbedev/lys/desktop/compositor"
	"github.com/stubbedev/lys/desktop/service/outputs"
	"github.com/stubbedev/lys/lib/waittest"
)

func viewOf(t *testing.T, d *RealDisplays, ctx context.Context) (outputs.View, error) {
	t.Helper()
	type result struct {
		v   outputs.View
		err error
	}
	done := make(chan result, 1)
	go func() {
		v, err := d.View(ctx)
		done <- result{v, err}
	}()
	r := waittest.For(t, done, "the displays' view")
	return r.v, r.err
}

func TestTheFirstViewTakesTheHeadsConnectAnnouncesWhileConnecting(t *testing.T) {
	heads := []outputs.Head{{Name: "DP-2", Enabled: true}}
	connects := 0
	d := &RealDisplays{kind: compositor.Unknown, connect: func(onHeads func([]outputs.Head)) (*outputs.Manager, error) {
		connects++
		onHeads(heads)
		return &outputs.Manager{}, nil
	}}
	for range 2 {
		v, err := viewOf(t, d, t.Context())
		if err != nil {
			t.Fatal(err)
		}
		if len(v.Heads) != 1 || v.Heads[0].Name != "DP-2" {
			t.Fatalf("the view's heads are %+v, want DP-2", v.Heads)
		}
	}
	if connects != 1 {
		t.Errorf("two views connected %d times, want once", connects)
	}
}

func TestAViewEndsWithItsContextAndAFailedConnectionIsTriedAgain(t *testing.T) {
	release := make(chan struct{})
	refused := errors.New("no output management")
	attempts := 0
	d := &RealDisplays{kind: compositor.Unknown, connect: func(func([]outputs.Head)) (*outputs.Manager, error) {
		attempts++
		<-release
		return nil, refused
	}}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := d.connectedOf(t, ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("a view whose context ended while connecting = %v, want context.Canceled", err)
	}
	close(release)
	if _, err := viewOf(t, d, t.Context()); !errors.Is(err, refused) {
		t.Fatalf("a view over a refused connection = %v, want its refusal", err)
	}
	if _, err := viewOf(t, d, t.Context()); !errors.Is(err, refused) {
		t.Fatalf("the next view = %v, want the refusal of a new attempt", err)
	}
	if attempts != 2 {
		t.Errorf("connected %d times, want once per view after a refusal", attempts)
	}
}

func (d *RealDisplays) connectedOf(t *testing.T, ctx context.Context) (*outputs.Manager, error) {
	t.Helper()
	type result struct {
		m   *outputs.Manager
		err error
	}
	done := make(chan result, 1)
	go func() {
		m, _, err := d.connected(ctx)
		done <- result{m, err}
	}()
	r := waittest.For(t, done, "the connection")
	return r.m, r.err
}
