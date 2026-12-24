package search

import (
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/shell/service/launcher"
	"github.com/stubbedev/lys/shell/service/launcher/launchertest"
	"github.com/stubbedev/lys/shell/service/userunits"
)

// fakeUserUnits is a user manager recording the jobs it was asked for;
// a unit it does not list is gone.
type fakeUserUnits struct {
	mu    sync.Mutex
	units []userunits.Unit
	err   error
	jobs  []string
}

func (f *fakeUserUnits) Units(context.Context) ([]userunits.Unit, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.units), f.err
}

func (f *fakeUserUnits) job(what, name string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if !slices.ContainsFunc(f.units, func(u userunits.Unit) bool { return u.Name == name }) {
		return fmt.Errorf("%s %s: %w", what, name, userunits.ErrUnitGone)
	}
	f.jobs = append(f.jobs, what+" "+name)
	return nil
}

func (f *fakeUserUnits) Start(_ context.Context, name string) error   { return f.job("start", name) }
func (f *fakeUserUnits) Stop(_ context.Context, name string) error    { return f.job("stop", name) }
func (f *fakeUserUnits) Restart(_ context.Context, name string) error { return f.job("restart", name) }

func userUnitsFixture() *fakeUserUnits {
	return &fakeUserUnits{units: []userunits.Unit{
		{Name: "backup.service", Description: "Nightly backup", Active: userunits.ActiveFailed, Sub: "failed"},
		{Name: "sync-mail.service", Description: "Mail sync", Active: "inactive", Sub: "dead"},
		{Name: "syncthing.service", Description: "Syncthing", Active: "active", Sub: "running"},
	}}
}

func serviceRow(t *testing.T, p *UserServices, title string) Entry {
	t.Helper()
	var rows []Entry
	p.Load(context.Background(), func(e []Entry) { rows = e })
	i := slices.IndexFunc(rows, func(e Entry) bool { return e.Title == title })
	if i < 0 {
		t.Fatalf("no row %q among %d", title, len(rows))
	}
	return rows[i]
}

func TestFailedUserServicesComeFirstAndAreMarked(t *testing.T) {
	f := userUnitsFixture()
	f.units = append(f.units, userunits.Unit{Name: "sync-backup.service", Active: "active", Sub: "running"})
	s := &sink{}
	e := start(t, s, nil, NewUserServices(f, func() []string { return []string{"syncthing.service"} }, Env{}))
	e.SetQuery("syn", 1)
	untilHas(t, s, "sync-mail", "syncthing", "sync-backup")
	e.SetQuery("back", 2)
	until(t, s, "#"+SectionServices.Title(), "backup", "sync-backup")
	p := NewUserServices(f, func() []string { return []string{"syncthing.service"} }, Env{})
	backup := serviceRow(t, p, "backup")
	if backup.Subtitle != shelllocale.T("launcher-service-failed")+" · Nightly backup" || backup.Icon != iconServiceFailed {
		t.Errorf("a failed service: %q, %v", backup.Subtitle, backup.Icon)
	}
	syncthing := serviceRow(t, p, "syncthing")
	if syncthing.Subtitle != shelllocale.T("launcher-service-paused")+" · Syncthing" || syncthing.Icon != iconServicePaused {
		t.Errorf("a paused service: %q, %v", syncthing.Subtitle, syncthing.Icon)
	}
	running := serviceRow(t, NewUserServices(f, nil, Env{}), "syncthing")
	if running.Subtitle != shelllocale.T("launcher-service-state", i18n.Str("active", "active"), i18n.Str("sub", "running"))+" · Syncthing" || running.Icon != iconService {
		t.Errorf("a running service: %q, %v", running.Subtitle, running.Icon)
	}
}

func TestAServicesActionsFollowItsState(t *testing.T) {
	f := userUnitsFixture()
	p := NewUserServices(f, nil, Env{})
	restart, stop, startTitle, log := shelllocale.T("launcher-action-restart-service"), shelllocale.T("launcher-action-stop-service"), shelllocale.T("launcher-action-start-service"), shelllocale.T("launcher-action-show-log")
	for title, want := range map[string][]string{
		"syncthing": {restart, stop, log},
		"backup":    {restart, startTitle, log},
		"sync-mail": {startTitle, restart, log},
	} {
		actions := p.Actions(serviceRow(t, p, title))
		if got := actionTitles(actions); !slices.Equal(got, want) {
			t.Errorf("%s: actions %q, want %q", title, got, want)
			continue
		}
		closes(t, actions[0].Run(context.Background()))
	}
	slices.Sort(f.jobs)
	if want := []string{"restart backup.service", "restart syncthing.service", "start sync-mail.service"}; !slices.Equal(f.jobs, want) {
		t.Errorf("jobs %q, want %q", f.jobs, want)
	}
}

func TestAServiceGoneSinceItWasListedSaysSo(t *testing.T) {
	f := userUnitsFixture()
	p := NewUserServices(f, nil, Env{})
	row := serviceRow(t, p, "syncthing")
	f.units = f.units[:2]
	o, ok := p.Actions(row)[0].Run(context.Background()).(Failed)
	if !ok || o.Summary != shelllocale.T("launcher-service-gone", i18n.Str("service", "syncthing.service")) || !errors.Is(o.Err, userunits.ErrUnitGone) {
		t.Errorf("restart of a gone service: %#v", o)
	}
}

func TestShowLogFollowsTheUnitsJournalInTheTerminal(t *testing.T) {
	launchertest.OnlyOnPath(t)
	ran := &spawned{}
	env := ran.env()
	env.Terminal = launcher.FindTerminal("term", os.Getenv)
	p := NewUserServices(userUnitsFixture(), nil, env)
	closes(t, runAction(t, p.Actions(serviceRow(t, p, "syncthing")), shelllocale.T("launcher-action-show-log")))
	want := [][]string{{"term", "-e", "journalctl", "--user", "--unit=syncthing.service", "--lines=200", "--follow"}}
	if !slices.EqualFunc(ran.argv, want, slices.Equal) {
		t.Errorf("spawned %q, want %q", ran.argv, want)
	}
}

func TestAUserManagerThatCannotBeAskedShowsNoServices(t *testing.T) {
	f := &fakeUserUnits{err: errors.New(dbusx.NameServiceUnknown)}
	var rows []Entry
	published := false
	NewUserServices(f, nil, Env{}).Load(context.Background(), func(e []Entry) { rows, published = e, true })
	if published || len(rows) != 0 {
		t.Errorf("rows %v", rows)
	}
}

func TestTheUserServicesSourceFollowsTheConfigAndItsService(t *testing.T) {
	cfg := config.DefaultsLauncher().Search
	cfg.Providers = []config.LauncherSearchProvider{config.SearchUserServices}
	if got := len(NewRoot(cfg, config.DefaultsPower(), Deps{Getenv: os.Getenv, Now: time.Now, UserUnits: userUnitsFixture()}, t.TempDir()).Providers); got != 1 {
		t.Errorf("providers %d with a manager", got)
	}
	if got := len(NewRoot(cfg, config.DefaultsPower(), Deps{Getenv: os.Getenv, Now: time.Now}, t.TempDir()).Providers); got != 0 {
		t.Errorf("providers %d without one", got)
	}
}
