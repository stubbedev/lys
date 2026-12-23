package baripc

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/shellbus/shellbustest"
	"github.com/stubbedev/lys/lib/waittest"
)

// recordedBars has one bar, on DP-1.
type recordedBars struct{ asked dbustest.Var[[]string] }

func (b *recordedBars) ask(what, output string) error {
	if output != "" && output != "DP-1" {
		return dbusx.ErrNotFound.Errorf("no output %q has a bar", output)
	}
	b.asked.Update(func(asked []string) []string { return append(asked, what+" "+output) })
	return nil
}

func (b *recordedBars) Show(output string) error { return b.ask("show", output) }

func (b *recordedBars) Hide(output string) error { return b.ask("hide", output) }

func (b *recordedBars) Toggle(output string) error { return b.ask("toggle", output) }

func (b *recordedBars) Reveal(output string) error { return b.ask("reveal", output) }

func (b *recordedBars) Focus(output string) error { return b.ask("focus", output) }

func (b *recordedBars) ToggleDashboard(output string) error { return b.ask("dashboard", output) }

func TestEachMethodAsksTheBarsForItself(t *testing.T) {
	bus := dbustest.Start(t)
	client := NewClient(bus.Conn(t))
	methods := map[string]func(context.Context, string) error{
		"show": client.Show, "hide": client.Hide, "toggle": client.Toggle,
		"reveal": client.Reveal, "focus": client.Focus, "dashboard": client.ToggleDashboard,
	}
	for name, call := range methods {
		if err := call(t.Context(), ""); !errors.Is(err, dbusx.ErrNotRunning) {
			t.Errorf("%s without a shell: %v, want %v", name, err, dbusx.ErrNotRunning)
		}
	}
	conn := bus.Conn(t)
	shellbustest.Own(t, conn)
	if _, err := client.Outputs(t.Context()); !errors.Is(err, dbusx.ErrUnavailable) {
		t.Errorf("a shell without bars: %v, want %v", err, dbusx.ErrUnavailable)
	}
	bars := &recordedBars{}
	shellbustest.Serve(t, conn, NewDaemon(bars).Export)
	for name, call := range methods {
		bars.asked.Store(nil)
		if err := errors.Join(call(t.Context(), ""), call(t.Context(), "DP-1")); err != nil {
			t.Errorf("%s: %v", name, err)
		}
		if got, want := bars.asked.Load(), []string{name + " ", name + " DP-1"}; !slices.Equal(got, want) {
			t.Errorf("%s asked the bars to %q, want %q", name, got, want)
		}
		if err := call(t.Context(), "DP-9"); !errors.Is(err, dbusx.ErrNotFound) {
			t.Errorf("%s on an unknown output: %v, want %v", name, err, dbusx.ErrNotFound)
		}
	}
}

func TestTheOutputsAreReadAndFollowed(t *testing.T) {
	bus := dbustest.Start(t)
	daemon := NewDaemon(&recordedBars{})
	shellbustest.Serve(t, bus.Conn(t), daemon.Export)
	client := NewClient(bus.Conn(t))
	if got, err := client.Outputs(t.Context()); err != nil || len(got) != 0 {
		t.Errorf("before a bar shows: %v, %v", got, err)
	}
	seen := make(chan []Output, 4)
	watch, err := client.Follow(t.Context(), func(outputs []Output) { seen <- outputs }, func(err error) { t.Error(err) })
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = watch.Stop() })
	if got := waittest.For(t, seen, "the outputs as they are"); len(got) != 0 {
		t.Errorf("followed %v first", got)
	}
	want := []Output{{Name: "DP-1", Hidden: true}, {Name: "DP-2"}}
	daemon.SetOutputs(want)
	if got := waittest.For(t, seen, "the outputs to change"); !slices.Equal(got, want) {
		t.Errorf("followed %v, want %v", got, want)
	}
	if got, err := client.Outputs(t.Context()); err != nil || !slices.Equal(got, want) {
		t.Errorf("read %v, %v, want %v", got, err, want)
	}
}
