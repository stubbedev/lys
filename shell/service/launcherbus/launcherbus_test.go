package launcherbus

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/shellbus/shellbustest"
	"github.com/stubbedev/lys/lib/testbuild"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
)

type fakeLauncher struct {
	mu      sync.Mutex
	rows    []Row
	fails   error
	cleared int
}

func (f *fakeLauncher) fail(err error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.fails = err
}

func (f *fakeLauncher) failure() error {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.fails
}

func (f *fakeLauncher) clears() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.cleared
}

func (f *fakeLauncher) Search(_ context.Context, query string, limit uint32) ([]Row, error) {
	if query == "" {
		return nil, f.failure()
	}
	return f.rows[:min(len(f.rows), int(limit))], f.failure()
}

func (f *fakeLauncher) Run(_ context.Context, id string) (Result, error) {
	return Result{Did: Done, Message: "ran " + id}, f.failure()
}

func (f *fakeLauncher) History(_ context.Context, mode string) ([]string, error) {
	return []string{mode + " b", mode + " a"}, f.failure()
}

func (f *fakeLauncher) ClearHistory(context.Context) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.fails == nil {
		f.cleared++
	}
	return f.fails
}

func served(t *testing.T, launcher Launcher) *Client {
	t.Helper()
	bus := dbustest.Start(t)
	shellbustest.Serve(t, bus.Conn(t), func(conn *dbus.Conn) (func(), error) { return Export(conn, launcher) })
	return NewClient(bus.Conn(t))
}

func TestAClientGetsWhatTheLauncherAnswers(t *testing.T) {
	f := &fakeLauncher{rows: []Row{{ID: "apps/foot", Title: "Foot", Subtitle: "Terminal", Section: "Apps"}, {Title: "2", Section: "Answers"}}}
	c, ctx := served(t, f), t.Context()
	for query, want := range map[string][]Row{"foo": f.rows, "": {}} {
		if rows, err := c.Search(ctx, query, All); err != nil || !reflect.DeepEqual(rows, want) {
			t.Errorf("Search(%q) = %+v, %v; want %+v", query, rows, err, want)
		}
	}
	if rows, err := c.Search(ctx, "foo", 1); err != nil || !reflect.DeepEqual(rows, f.rows[:1]) {
		t.Errorf("Search of one = %+v, %v", rows, err)
	}
	if result, err := c.Run(ctx, "apps/foot"); err != nil || result != (Result{Did: Done, Message: "ran apps/foot"}) {
		t.Errorf("Run = %+v, %v", result, err)
	}
	if entries, err := c.History(ctx, "drun"); err != nil || !reflect.DeepEqual(entries, []string{"drun b", "drun a"}) {
		t.Errorf("History = %q, %v", entries, err)
	}
	if err := c.ClearHistory(ctx); err != nil || f.clears() != 1 {
		t.Errorf("ClearHistory = %v, cleared %d times", err, f.clears())
	}
}

func TestAFailureReachesTheClientByItsName(t *testing.T) {
	f := &fakeLauncher{}
	c, ctx := served(t, f), t.Context()
	calls := map[string]func() error{
		"Search":       func() error { _, err := c.Search(ctx, "", All); return err },
		"Run":          func() error { _, err := c.Run(ctx, "apps/foot"); return err },
		"History":      func() error { _, err := c.History(ctx, "drun"); return err },
		"ClearHistory": func() error { return c.ClearHistory(ctx) },
	}
	for _, want := range []*dbusx.NamedError{dbusx.ErrNotFound, dbusx.ErrCancelled, dbusx.ErrUnavailable, dbusx.ErrInvalidArgs} {
		f.fail(want.Errorf("because"))
		for name, call := range calls {
			if err := call(); !errors.Is(err, want) || !strings.Contains(err.Error(), "because") {
				t.Errorf("%s failed with %v, want %v", name, err, want)
			}
		}
	}
	f.fail(nil)
	if _, err := c.History(ctx, ""); !errors.Is(err, dbusx.ErrInvalidArgs) {
		t.Errorf("the history of no mode: %v", err)
	}
}

func TestWithoutAShellNothingRuns(t *testing.T) {
	for name, conn := range map[string]*dbus.Conn{"no shell": dbustest.Start(t).Conn(t), "no bus": nil} {
		if _, err := NewClient(conn).Run(t.Context(), "apps/foot"); !errors.Is(err, dbusx.ErrNotRunning) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestAClientLinksNoSearchOrUI(t *testing.T) {
	for _, pkg := range testbuild.Dependencies(t, ".") {
		for _, not := range []string{"ui/", "desktop/", "shell/service/launcher/"} {
			if strings.HasPrefix(pkg, "github.com/stubbedev/lys/"+not) {
				t.Errorf("the contract links %s", pkg)
			}
		}
	}
}
