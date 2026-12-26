package appnap_test

import (
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"slices"
	"testing"

	"github.com/stubbedev/lys/lib/testbuild"
	"github.com/stubbedev/lys/lib/wmipc"
	"github.com/stubbedev/lys/power/nap"
	"github.com/stubbedev/lys/shell/service/appnap"
)

const shellPID int32 = 1

func unitsUnder(t *testing.T, proc string) *appnap.Units {
	t.Helper()
	units, err := appnap.NewUnits(appnap.ProcCgroup(proc), shellPID)
	if err != nil {
		t.Fatal(err)
	}
	return units
}

type processes struct {
	units map[int32]string
	reads []int32
}

func (p *processes) cgroup(pid int32) ([]byte, error) {
	p.reads = append(p.reads, pid)
	unit, ok := p.units[pid]
	if !ok {
		return nil, fs.ErrNotExist
	}
	if unit == "" {
		return nil, fs.ErrPermission
	}
	return fmt.Appendf(nil, "0::/user.slice/user-1000.slice/user@1000.service/app.slice/%s\n", unit), nil
}

func (p *processes) take() []int32 {
	reads := p.reads
	p.reads = nil
	return reads
}

func tenApps(t *testing.T) (*processes, []wmipc.Window, *appnap.Units) {
	t.Helper()
	p := &processes{units: map[int32]string{shellPID: "lys-shell.service"}}
	var windows []wmipc.Window
	for i := range int32(10) {
		pid := 100 + i
		p.units[pid] = fmt.Sprintf("app-x-%d.scope", pid)
		windows = append(windows, wmipc.Window{ID: wmipc.WindowID(pid), PID: pid})
	}
	units, err := appnap.NewUnits(p.cgroup, shellPID)
	if err != nil {
		t.Fatal(err)
	}
	p.take()
	return p, windows, units
}

func sourcesOf(windows *[]wmipc.Window, units *appnap.Units) appnap.Sources {
	return appnap.Sources{
		Windows: func() []wmipc.Window { return *windows },
		Streams: func() []int32 { return nil },
		Holds:   func() []appnap.Hold { return nil },
		Supply:  func() nap.Supply { return nap.SupplyBattery },
		Levels:  func() (map[string]nap.Level, error) { return nil, nil },
		Units:   units,
	}
}

func TestAProcessIsReadOnceUntilItsLastWindowCloses(t *testing.T) {
	p, windows, units := tenApps(t)
	src := sourcesOf(&windows, units)
	expect := func(what string, want ...int32) {
		t.Helper()
		in, err := src.Inputs()
		if err != nil {
			t.Fatalf("%s: %v", what, err)
		}
		if got := p.take(); !slices.Equal(got, want) {
			t.Errorf("%s read the cgroups of %v, want %v", what, got, want)
		}
		for _, w := range windows {
			if got := string(in.Units[w.PID]); got != p.units[w.PID] {
				t.Errorf("%s: process %d is in %q, want %q", what, w.PID, got, p.units[w.PID])
			}
		}
		if len(in.Units) != len(windows) {
			t.Errorf("%s: %d units of %d processes", what, len(in.Units), len(windows))
		}
	}
	expect("the first plan", 100, 101, 102, 103, 104, 105, 106, 107, 108, 109)
	expect("a plan of the same windows")

	closed := windows[0]
	windows = windows[1:]
	expect("a closed window")
	p.units[200] = "app-new-200.scope"
	windows = append(windows, wmipc.Window{ID: 200, PID: 200})
	expect("another app's window", 200)

	p.units[closed.PID] = "app-moved-100.scope"
	windows = append(windows, closed)
	expect("a window of a process that had none left", closed.PID)
}

func TestAnAppStillInTheShellsUnitIsReadAgainUntilItIsMoved(t *testing.T) {
	p, _, units := tenApps(t)
	p.units[300] = "lys-shell.service"
	read := func() nap.Unit {
		t.Helper()
		got, err := units.Of([]int32{300})
		if err != nil {
			t.Fatal(err)
		}
		return got[300]
	}
	if got := read(); got != "lys-shell.service" {
		t.Fatalf("before the move: %q", got)
	}
	p.units[300] = "app-lys-300.scope"
	if got := read(); got != "app-lys-300.scope" {
		t.Errorf("after the move: %q", got)
	}
	p.take()
	read()
	if got := p.take(); len(got) != 0 {
		t.Errorf("a moved app was read again: %v", got)
	}
}

func TestAProcessThatCannotBeReadLeavesTheOthersAndIsAskedAgain(t *testing.T) {
	p, _, units := tenApps(t)
	p.units[101] = ""
	got, err := units.Of([]int32{100, 101, 999, 0})
	if !errors.Is(err, fs.ErrPermission) {
		t.Errorf("an unreadable cgroup is %v", err)
	}
	if want := map[int32]nap.Unit{100: "app-x-100.scope"}; !maps.Equal(got, want) {
		t.Errorf("units %v, want %v", got, want)
	}
	p.units[101], p.units[999] = "app-x-101.scope", "app-x-999.scope"
	if got, err := units.Of([]int32{100, 101, 999}); err != nil || len(got) != 3 {
		t.Errorf("once they can be read: %v, %v", got, err)
	}
}

func TestAPlanOfKnownProcessesAllocatesNothingPerWindow(t *testing.T) {
	testbuild.SkipAllocBudget(t)
	p, windows, units := tenApps(t)
	src := sourcesOf(&windows, units)
	if n := testbuild.AllocsPerRun(100, func() {
		if _, err := src.Inputs(); err != nil {
			t.Fatal(err)
		}
	}); n > 5 {
		t.Errorf("a plan of ten known processes allocates %v times", n)
	}
	if got := p.take(); len(got) != len(windows) {
		t.Errorf("read %d cgroups over all the plans, want each once", len(got))
	}
}
