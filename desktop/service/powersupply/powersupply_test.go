package powersupply

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

type tree struct {
	t   *testing.T
	dir string
}

func newTree(t *testing.T) tree {
	return tree{t: t, dir: t.TempDir()}
}

func (tr tree) set(name string, attrs ...string) {
	tr.t.Helper()
	if len(attrs)%2 != 0 {
		tr.t.Fatalf("attributes of %s are not pairs: %q", name, attrs)
	}
	for i := 0; i < len(attrs); i += 2 {
		path := filepath.Join(tr.dir, name, attrs[i])
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			tr.t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(attrs[i+1]+"\n"), 0o644); err != nil {
			tr.t.Fatal(err)
		}
	}
}

func (tr tree) ac(online bool) {
	value := "0"
	if online {
		value = "1"
	}
	tr.set("AC", "type", "Mains", "online", value)
}

func TestOnACReadsNoBattery(t *testing.T) {
	t.Parallel()
	tr := newTree(t)
	tr.set("BAT0", "type", "Battery")
	tr.set("ucsi-source-psy-1", "type", "USB", "online", "1")
	if on, err := OnAC(tr.dir); err != nil || !on {
		t.Errorf("OnAC = %v, %v; want online through USB despite a battery with no status", on, err)
	}
	tr.set("ucsi-source-psy-1", "online", "0")
	if on, err := OnAC(tr.dir); err != nil || on {
		t.Errorf("OnAC = %v, %v; want offline", on, err)
	}
}

func TestSystemBatteriesAreTheMachinesOwn(t *testing.T) {
	t.Parallel()
	tr := newTree(t)
	tr.set("hid-mouse-battery", "type", "Battery", "scope", "Device")
	tr.set("BAT0", "type", "Battery", "scope", "System")
	tr.set("BAT1", "type", "Battery", "present", "0")
	tr.set("CMB0", "type", "Battery")
	tr.ac(true)
	got, err := SystemBatteries(tr.dir)
	if err != nil || !slices.Equal(got, []string{"BAT0", "CMB0"}) {
		t.Errorf("SystemBatteries = %q, %v; want BAT0 and CMB0 without the mouse or the empty bay", got, err)
	}
	tr.set("broken", "scope", "System")
	if _, err := SystemBatteries(tr.dir); !errors.Is(err, ErrMissing) {
		t.Errorf("SystemBatteries over a supply without a type = %v, want ErrMissing", err)
	}
}

// TestTheClassIsOnlyTheMachinesPowerState pins what the package still reads
// from the kernel's class: whether a mains source is online, and which
// batteries power the machine. No level and no watch of its own, so a second
// reader of the embedded controller cannot appear here unnoticed.
func TestTheClassIsOnlyTheMachinesPowerState(t *testing.T) {
	t.Parallel()
	entries, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if strings.HasSuffix(entry, "_test.go") {
			continue
		}
		raw, err := os.ReadFile(entry)
		if err != nil {
			t.Fatal(err)
		}
		for _, read := range []string{"udevmonitor", "capacity", "status", "energy_now", "charge_now", "cycle_count"} {
			if strings.Contains(string(raw), read) {
				t.Errorf("%s names %q: the sample is UPower's, and this package reads presence alone", entry, read)
			}
		}
	}
}
