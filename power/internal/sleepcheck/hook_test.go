package sleepcheck

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/stubbedev/lys/power/internal/supply"
)

func TestTheHookMarksOnlyTheStartOfAHibernation(t *testing.T) {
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
		{[]string{"post", "suspend-then-hibernate"}, "hibernate", HookNothing},
		{[]string{"post", "suspend-then-hibernate"}, "suspend", HookNothing},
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

func TestTheSnapshotAsTheMachineHibernatesIsKeptForTheReport(t *testing.T) {
	probe := hookProbe(t)
	path := filepath.Join(t.TempDir(), "state", "hibernating")
	if err := Hook(HookHibernating, probe, path, slept); err != nil {
		t.Fatal(err)
	}
	want, err := probe.Snapshot(slept)
	if err != nil {
		t.Fatal(err)
	}
	got, err := TakeHibernating(path)
	if err != nil || got == nil || !got.At.Equal(want.At) {
		t.Fatalf("TakeHibernating = %+v, %v; want %+v", got, err, want)
	}
	if got.At = want.At; !reflect.DeepEqual(*got, want) {
		t.Errorf("TakeHibernating = %+v, want %+v", *got, want)
	}
	if got, err := TakeHibernating(path); got != nil || err != nil {
		t.Errorf("a second TakeHibernating = %+v, %v; want the snapshot taken once", got, err)
	}
}

func TestAFailedHibernationOrAnyOtherStepKeepsNoSnapshot(t *testing.T) {
	probe := hookProbe(t)
	path := filepath.Join(t.TempDir(), "hibernating")
	if err := Hook(HookNothing, probe, path, slept); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("a suspend kept a snapshot: %v", err)
	}
	if err := Hook(HookHibernating, probe, path, slept); err != nil {
		t.Fatal(err)
	}
	if err := Hook(HookHibernationFailed, probe, path, slept); err != nil {
		t.Fatal(err)
	}
	if got, err := TakeHibernating(path); got != nil || err != nil {
		t.Errorf("after a failed hibernation TakeHibernating = %+v, %v; want nothing", got, err)
	}
	if err := Hook(HookHibernationFailed, probe, path, slept); err != nil {
		t.Errorf("a failed hibernation with no snapshot kept = %v", err)
	}
	if err := Hook(0, probe, path, slept); err == nil {
		t.Error("Hook of no step succeeded")
	}
}

func TestASnapshotThatCannotBeReadIsAnErrorAndDropped(t *testing.T) {
	path := filepath.Join(t.TempDir(), "hibernating")
	for _, bad := range []string{"{", `{"Residency":{"Counter":9,"Micros":1}}`} {
		if err := os.WriteFile(path, []byte(bad), 0o600); err != nil {
			t.Fatal(err)
		}
		if got, err := TakeHibernating(path); err == nil || !strings.Contains(err.Error(), path) {
			t.Errorf("TakeHibernating of %q = %+v, %v; want an error naming %s", bad, got, err, path)
		}
		if _, err := os.Stat(path); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("an unreadable snapshot %q is left to fail the next sleep too: %v", bad, err)
		}
	}
}
