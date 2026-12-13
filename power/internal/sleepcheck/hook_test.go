package sleepcheck

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/power/internal/supply"
)

func TestTheHookMarksOnlyTheStartAndEndOfAHibernation(t *testing.T) {
	for _, tc := range []struct {
		args   []string
		action string
		want   HookStep
	}{
		{[]string{"pre", "suspend-then-hibernate"}, "hibernate", HookHibernating},
		{[]string{"pre", "hibernate"}, "hibernate", HookHibernating},
		{[]string{"pre", "suspend-then-hibernate"}, "suspend-after-failed-hibernate", HookHibernationFailed},
		{[]string{"pre", "suspend-then-hibernate"}, "suspend", HookNothing},
		{[]string{"pre", "suspend"}, "suspend", HookNothing},
		{[]string{"pre", "hybrid-sleep"}, "hybrid-sleep", HookNothing},
		{[]string{"pre", "hybrid-sleep"}, "suspend-after-failed-hybrid-sleep", HookNothing},
		{[]string{"post", "suspend-then-hibernate"}, "hibernate", HookHibernated},
		{[]string{"post", "hibernate"}, "hibernate", HookHibernated},
		{[]string{"post", "suspend-then-hibernate"}, "suspend-after-failed-hibernate", HookNothing},
		{[]string{"post", "suspend-then-hibernate"}, "suspend", HookNothing},
		{[]string{"post", "hybrid-sleep"}, "hybrid-sleep", HookNothing},
	} {
		if got, err := ParseHook(tc.args, tc.action); err != nil || got != tc.want {
			t.Errorf("ParseHook(%q, %q) = %d, %v; want %d", tc.args, tc.action, got, err, tc.want)
		}
	}
	for _, tc := range []struct {
		args   []string
		action string
	}{
		{nil, "hibernate"},
		{[]string{"pre"}, "hibernate"},
		{[]string{"during", "hibernate"}, "hibernate"},
		{[]string{"pre", "hibernate", "now"}, "hibernate"},
		{[]string{"pre", "hibernate"}, ""},
		{[]string{"post", "hibernate"}, "freeze"},
	} {
		if got, err := ParseHook(tc.args, tc.action); err == nil {
			t.Errorf("ParseHook(%q, %q) = %d, want an error", tc.args, tc.action, got)
		}
	}
}

func hookProbe(t *testing.T) Probe {
	t.Helper()
	sys, supplies := t.TempDir(), t.TempDir()
	write(t, sys, map[string]string{lpitPath: "5000\n", s0ixBlockPath: lunarLakeS0ixBlocker(0, 3, 0, 1200, 7, 0, 0)})
	write(t, supplies, map[string]string{"BAT0/type": "Battery", "BAT0/energy_now": "47600000\n", "AC/type": "Mains", "AC/online": "0\n"})
	return Probe{Sys: sys, Supply: supply.Supply{Dir: supplies}}
}

const bootSuspended = 3 * time.Minute

func TestTheSnapshotAsTheMachineHibernatesIsKeptForTheReport(t *testing.T) {
	probe := hookProbe(t)
	path := filepath.Join(t.TempDir(), "state", "hibernating")
	if err := Hook(HookHibernating, probe, path, Moment{At: slept, Suspended: bootSuspended}); err != nil {
		t.Fatal(err)
	}
	if err := Hook(HookHibernated, probe, path, Moment{At: slept.Add(2 * time.Hour), Suspended: bootSuspended + 2*time.Hour - time.Minute}); err != nil {
		t.Fatal(err)
	}
	if err := Hook(HookHibernated, probe, path, Moment{At: slept.Add(2 * time.Hour), Suspended: bootSuspended + 2*time.Hour}); err == nil {
		t.Error("a hibernation ended twice")
	}
	want, err := probe.Snapshot(slept)
	if err != nil {
		t.Fatal(err)
	}
	got, err := TakeHibernation(path)
	if err != nil || got == nil || !got.Hibernating.At.Equal(want.At) {
		t.Fatalf("TakeHibernation = %+v, %v; want %+v", got, err, want)
	}
	if got.Hibernating.At = want.At; !reflect.DeepEqual(*got, Hibernation{Hibernating: want, Held: 2*time.Hour - time.Minute}) {
		t.Errorf("TakeHibernation = %+v, want %+v held for 1h59m", *got, want)
	}
	if got, err := TakeHibernation(path); got != nil || err != nil {
		t.Errorf("a second TakeHibernation = %+v, %v; want the snapshot taken once", got, err)
	}
}

func TestAHibernationThatNeverEndedIsAnError(t *testing.T) {
	probe := hookProbe(t)
	path := filepath.Join(t.TempDir(), "hibernating")
	if err := Hook(HookHibernated, probe, path, Moment{At: slept, Suspended: bootSuspended}); err == nil {
		t.Error("the end of a hibernation that never began succeeded")
	}
	if err := Hook(HookHibernating, probe, path, Moment{At: slept, Suspended: bootSuspended}); err != nil {
		t.Fatal(err)
	}
	if err := Hook(HookHibernationFailed, probe, path, Moment{At: slept.Add(time.Minute), Suspended: bootSuspended}); err == nil {
		t.Error("a suspend after a hibernation that never ended succeeded")
	}
	if err := Hook(HookHibernated, probe, path, Moment{At: slept.Add(time.Minute), Suspended: bootSuspended - time.Second}); err == nil {
		t.Error("a hibernation the kernel was suspended less after than before succeeded")
	}
	if got, err := TakeHibernation(path); err == nil || !strings.Contains(err.Error(), "never ended") {
		t.Errorf("TakeHibernation of a hibernation that never ended = %+v, %v; want an error", got, err)
	}
	if _, err := os.Stat(path); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the unfinished hibernation is left to fail the next sleep too: %v", err)
	}
}

func TestAFailedHibernationKeepsTheSnapshotAsTheSystemSuspendsAgain(t *testing.T) {
	probe := hookProbe(t)
	path := filepath.Join(t.TempDir(), "hibernating")
	if err := Hook(HookNothing, probe, path, Moment{At: slept, Suspended: bootSuspended}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("a suspend kept a snapshot: %v", err)
	}
	if err := Hook(HookHibernationFailed, probe, path, Moment{At: slept, Suspended: bootSuspended}); err == nil {
		t.Error("a failed hibernation with no snapshot of its start succeeded")
	}
	resuspended := slept.Add(time.Minute)
	if err := Hook(HookHibernating, probe, path, Moment{At: slept, Suspended: bootSuspended}); err != nil {
		t.Fatal(err)
	}
	if err := Hook(HookHibernated, probe, path, Moment{At: resuspended, Suspended: bootSuspended}); err != nil {
		t.Fatal(err)
	}
	if err := Hook(HookHibernationFailed, probe, path, Moment{At: resuspended, Suspended: bootSuspended}); err != nil {
		t.Fatal(err)
	}
	if err := Hook(HookHibernationFailed, probe, path, Moment{At: resuspended.Add(time.Minute), Suspended: bootSuspended}); err == nil {
		t.Error("a second failed hibernation of one sleep succeeded")
	}
	got, err := TakeHibernation(path)
	if err != nil || got == nil || !got.Hibernating.At.Equal(slept) || got.Resuspended == nil || !got.Resuspended.At.Equal(resuspended) {
		t.Fatalf("after a failed hibernation TakeHibernation = %+v, %v; want the snapshots from %s and %s", got, err, slept, resuspended)
	}
	if got.Held != 0 {
		t.Errorf("the failed hibernation held the kernel suspended %s, want none", got.Held)
	}
	if got.Resuspended.Energy == nil || *got.Resuspended.Energy != 47_600_000 {
		t.Errorf("the snapshot as the system suspended again reads %+v, want the machine's", got.Resuspended)
	}
	if err := Hook(0, probe, path, Moment{At: slept, Suspended: bootSuspended}); err == nil {
		t.Error("Hook of no step succeeded")
	}
}

func TestASnapshotThatCannotBeReadIsAnErrorAndDropped(t *testing.T) {
	path := filepath.Join(t.TempDir(), "hibernating")
	for _, bad := range []string{
		"{",
		`{"Hibernating":{"At":"2026-11-20T23:00:00Z","Residency":{"Counter":9,"Micros":1}}}`,
		`{"At":"2026-11-20T23:00:00Z"}`,
		`{"Hibernating":{}}`,
		`{"Hibernating":{"At":"2026-11-20T23:00:00Z"},"Held":0,"Resuspended":{"At":"2026-11-20T22:00:00Z"}}`,
		`{"Hibernating":{"At":"2026-11-20T23:00:00Z"},"Held":0,"Resuspended":{"At":"2026-11-20T23:01:00Z","Residency":{"Counter":9,"Micros":1}}}`,
		`{"Hibernating":{"At":"2026-11-20T23:00:00Z"},"Held":-1}`,
		`{"Hibernating":{"At":"2026-11-20T23:00:00Z"},"Suspended":-1,"Held":0}`,
	} {
		if err := os.WriteFile(path, []byte(bad), 0o600); err != nil {
			t.Fatal(err)
		}
		if got, err := TakeHibernation(path); err == nil || !strings.Contains(err.Error(), path) {
			t.Errorf("TakeHibernation of %q = %+v, %v; want an error naming %s", bad, got, err, path)
		}
		if _, err := os.Stat(path); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("an unreadable snapshot %q is left to fail the next sleep too: %v", bad, err)
		}
	}
}
