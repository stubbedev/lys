package nmwake

import (
	"context"
	"log/slog"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/logind/logindtest"
	"github.com/stubbedev/lys/lib/networkmanager"
	"github.com/stubbedev/lys/lib/networkmanager/networkmanagertest"
	"github.com/stubbedev/lys/lib/testhome"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/waittest"
)

func TestMain(m *testing.M) { testhome.Run(m) }

func TestTheTestsReachNoHostSession(t *testing.T) { testhome.RequireNoHostSession(t) }

type machine struct {
	logind *logindtest.Logind
	nm     *networkmanagertest.Fake
}

func boot(t *testing.T) machine {
	t.Helper()
	fake := logindtest.Start(t, logindtest.Config{})
	return machine{logind: fake, nm: networkmanagertest.Serve(t, fake.Bus.Conn(t))}
}

func (m machine) manager(t *testing.T) networkmanager.Manager {
	return networkmanager.NewManager(m.logind.Bus.Conn(t))
}

func TestANetworkManagerLeftAsleepIsWoken(t *testing.T) {
	m := boot(t)
	m.nm.SetSleeping(true)
	if got, err := Wake(t.Context(), m.manager(t)); err != nil || got != Woken {
		t.Fatalf("Wake = %s, %v; want woken", got, err)
	}
	if m.nm.Sleeping() {
		t.Error("NetworkManager still sleeps")
	}
	if got := m.nm.SleepCalls(); !slices.Equal(got, []bool{false}) {
		t.Errorf("Sleep calls %v, want [false]", got)
	}
}

func TestAnAwakeNetworkManagerIsNotCalled(t *testing.T) {
	m := boot(t)
	if got, err := Wake(t.Context(), m.manager(t)); err != nil || got != Awake {
		t.Fatalf("Wake = %s, %v; want awake", got, err)
	}
	if got := m.nm.SleepCalls(); len(got) != 0 {
		t.Errorf("Sleep calls %v, want none", got)
	}
}

func TestDisabledNetworkingStaysDisabled(t *testing.T) {
	m := boot(t)
	m.nm.SetNetworkingEnabled(false)
	if got, err := Wake(t.Context(), m.manager(t)); err != nil || got != NetworkingDisabled {
		t.Fatalf("Wake = %s, %v; want networking-disabled", got, err)
	}
	if got := m.nm.SleepCalls(); len(got) != 0 {
		t.Errorf("Sleep calls %v, want none", got)
	}
}

func TestANetworkManagerThatWokeMeanwhileIsAwake(t *testing.T) {
	m := boot(t)
	m.nm.SetSleeping(true)
	m.nm.Refuse(dbus.NewError(networkmanager.ErrAlreadyAsleepOrAwake, []any{"already awake"}))
	if got, err := Wake(t.Context(), m.manager(t)); err != nil || got != Awake {
		t.Fatalf("Wake = %s, %v; want awake", got, err)
	}
}

func TestARefusedWakeIsTheError(t *testing.T) {
	m := boot(t)
	m.nm.SetSleeping(true)
	m.nm.Refuse(dbus.NewError("org.freedesktop.NetworkManager.PermissionDenied", []any{"not authorized"}))
	_, err := Wake(t.Context(), m.manager(t))
	if err == nil || !strings.Contains(err.Error(), "waking NetworkManager, asleep after the resume") || !strings.Contains(err.Error(), "not authorized") {
		t.Fatalf("Wake = %v, want the refusal with what was attempted", err)
	}
	if !m.nm.Sleeping() {
		t.Error("a refused wake left NetworkManager awake")
	}
}

func TestNoNetworkManagerIsAbsent(t *testing.T) {
	fake := logindtest.Start(t, logindtest.Config{})
	if got, err := Wake(t.Context(), networkmanager.NewManager(fake.Bus.Conn(t))); err != nil || got != Absent {
		t.Fatalf("Wake = %s, %v; want absent", got, err)
	}
}

type records chan slog.Record

func (records) Enabled(context.Context, slog.Level) bool { return true }

func (r records) Handle(_ context.Context, rec slog.Record) error {
	select {
	case r <- rec:
	default:
	}
	return nil
}

func (r records) WithAttrs([]slog.Attr) slog.Handler { return r }

func (r records) WithGroup(string) slog.Handler { return r }

func outcomeOf(rec slog.Record) string {
	var outcome string
	rec.Attrs(func(a slog.Attr) bool {
		if a.Key == "outcome" {
			outcome = a.Value.String()
		}
		return true
	})
	return outcome
}

func run(t *testing.T, m machine) records {
	t.Helper()
	logs := make(records, 1024)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	conn := m.logind.Bus.Conn(t)
	go func() { done <- Run(ctx, conn, slog.New(logs)) }()
	t.Cleanup(func() {
		cancel()
		if err := waittest.For(t, done, "the wake check to end"); err != nil {
			t.Errorf("the wake check ended with %v", err)
		}
	})
	waittest.Until(t, func() bool {
		return slices.ContainsFunc(dbustest.MatchRules(t, conn), func(rule string) bool {
			return strings.Contains(rule, "member='PrepareForSleep'")
		})
	}, "the run following logind's resumes")
	return logs
}

// resume has logind announce one resume and hands back the record of
// the check it starts.
func resume(t *testing.T, m machine, logs records) slog.Record {
	t.Helper()
	m.logind.PrepareForSleep(t, false)
	return waittest.For(t, (<-chan slog.Record)(logs), "the check after the resume")
}

func TestARunWakesANetworkManagerAResumeLeftAsleep(t *testing.T) {
	m := boot(t)
	m.nm.SetSleeping(true)
	logs := run(t, m)
	if rec := resume(t, m, logs); rec.Level != slog.LevelWarn {
		t.Errorf("the check logged %q at %v, want the wake warned", rec.Message, rec.Level)
	}
	if m.nm.Sleeping() {
		t.Error("NetworkManager still sleeps after the resume")
	}
	if got := m.nm.SleepCalls(); !slices.Equal(got, []bool{false}) {
		t.Errorf("Sleep calls %v, want one wake", got)
	}
}

func TestARunLeavesANetworkManagerWithNetworkingDisabledAsleep(t *testing.T) {
	m := boot(t)
	logs := run(t, m)
	if got := outcomeOf(resume(t, m, logs)); got != Awake.String() {
		t.Fatalf("the first check found %q, want awake", got)
	}
	m.nm.SetSleeping(true)
	m.nm.SetNetworkingEnabled(false)
	m.logind.PrepareForSleep(t, true)
	if got := outcomeOf(resume(t, m, logs)); got != NetworkingDisabled.String() {
		t.Errorf("the check after the resume found %q, want networking-disabled", got)
	}
	if !m.nm.Sleeping() {
		t.Error("NetworkManager woken with its networking disabled")
	}
	if got := m.nm.SleepCalls(); len(got) != 0 {
		t.Errorf("Sleep calls %v, want none: disabled networking stays disabled", got)
	}
}
