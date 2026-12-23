package supply

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// class is a power supply class directory in a scratch directory, each
// supply its attributes by name.
type class map[string]map[string]string

var (
	mainsOn    = map[string]string{"type": "Mains", "online": "1"}
	mainsOff   = map[string]string{"type": "Mains", "online": "0"}
	battery    = map[string]string{"type": "Battery"}
	mouse      = map[string]string{"type": "Battery", "scope": "Device"}
	emptyBay   = map[string]string{"type": "Battery", "present": "0"}
	inItsBay   = map[string]string{"type": "Battery", "present": "1", "scope": "System"}
	withoutAny = map[string]string{"scope": "System"}
)

func (c class) dir(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	for name, attrs := range c {
		if err := os.Mkdir(filepath.Join(root, name), 0o700); err != nil {
			t.Fatal(err)
		}
		for attr, value := range attrs {
			if err := os.WriteFile(filepath.Join(root, name, attr), []byte(value+"\n"), 0o600); err != nil {
				t.Fatal(err)
			}
		}
	}
	return root
}

func managed(t *testing.T, s Supply) Battery {
	t.Helper()
	supplies, err := s.Read()
	if err != nil || supplies.Battery == nil {
		t.Fatalf("Read() = %+v, %v; want a battery", supplies, err)
	}
	return *supplies.Battery
}

func TestASnapshotIsTheMainsTheBatteryAndTheSourceTheyMake(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name    string
		class   class
		mains   Mains
		battery string
		source  Source
	}{
		{"nothing listed", class{}, Unplugged, "", NoBattery},
		{"mains without a battery", class{"AC": mainsOn}, Plugged, "", NoBattery},
		{"on AC", class{"AC": mainsOn, "BAT0": battery}, Plugged, "BAT0", OnAC},
		{"unplugged", class{"AC": mainsOff, "BAT0": inItsBay}, Unplugged, "BAT0", OnBattery},
		{"a battery alone", class{"BAT0": battery}, Unplugged, "BAT0", OnBattery},
		{"on USB-C with the mains offline", class{"AC": mainsOff, "BAT0": battery, "ucsi-1": {"type": "USB", "online": "1"}}, Plugged, "BAT0", OnAC},
		{"on a programmable USB-C supply", class{"BAT0": battery, "tcpm-1": {"type": "USB", "online": "2"}}, Plugged, "BAT0", OnAC},
		{"every USB-C port idle", class{"AC": mainsOff, "BAT0": battery, "ucsi-1": {"type": "USB", "online": "0"}}, Unplugged, "BAT0", OnBattery},
		{"a source that does not say it is online", class{"AC": {"type": "Mains"}, "BAT0": battery}, Unplugged, "BAT0", OnBattery},
		{"another type is no mains", class{"BAT0": {"type": "Battery", "online": "1"}, "ups": {"type": "UPS", "online": "1"}}, Unplugged, "BAT0", OnBattery},
		{"BAT0 before an earlier name", class{"AAA0": battery, "BAT0": battery, "BAT1": battery}, Unplugged, "BAT0", OnBattery},
		{"the first without a BAT0", class{"BAT1": battery, "CMB0": battery}, Unplugged, "BAT1", OnBattery},
		{"a mouse beside the battery", class{"BAT0": mouse, "CMB0": battery}, Unplugged, "CMB0", OnBattery},
		{"a mouse alone", class{"AC": mainsOn, "hidpp_battery_0": mouse}, Plugged, "", NoBattery},
		{"an empty bay", class{"AC": mainsOn, "BAT0": emptyBay, "BAT1": inItsBay}, Plugged, "BAT1", OnAC},
	} {
		dir := tc.class.dir(t)
		got, err := Supply{Dir: dir}.Read()
		if err != nil {
			t.Errorf("%s: %v", tc.name, err)
			continue
		}
		if got.Mains != tc.mains || got.Source() != tc.source {
			t.Errorf("%s: mains %d, source %s; want %d and %s", tc.name, got.Mains, got.Source(), tc.mains, tc.source)
		}
		switch {
		case tc.battery == "" && got.Battery != nil:
			t.Errorf("%s: battery %s, want none", tc.name, got.Battery.Name)
		case tc.battery != "" && (got.Battery == nil || *got.Battery != Battery{Name: tc.battery, Path: filepath.Join(dir, tc.battery)}):
			t.Errorf("%s: battery %+v, want %s", tc.name, got.Battery, tc.battery)
		}
	}
}

func TestNothingReadIsNoSource(t *testing.T) {
	t.Parallel()
	got, err := Supply{Dir: filepath.Join(t.TempDir(), "gone")}.Read()
	if !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("Read of a missing class = %+v, %v; want ErrNotExist", got, err)
	}
	for _, source := range []Source{NoBattery, OnAC, OnBattery} {
		if got.Source() == source {
			t.Errorf("the source of a class that was not read is %s", source)
		}
	}
}

func TestASupplyThatVanishedWhileItWasReadIsLeftOut(t *testing.T) {
	t.Parallel()
	dir := class{"AC": mainsOn, "BAT0": battery}.dir(t)
	if err := os.Symlink("../devices/gone", filepath.Join(dir, "BAT1")); err != nil {
		t.Fatal(err)
	}
	if got, err := (Supply{Dir: dir}).Read(); err != nil || got.Source() != OnAC || got.Battery.Name != "BAT0" {
		t.Errorf("Read beside a supply that vanished = %+v, %v; want AC and BAT0", got, err)
	}
}

func TestAnAttributeThatCannotBeUnderstoodIsAnErrorNamingIt(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		class class
		names string
	}{
		"no type":              {class{"AC": mainsOn, "broken": withoutAny}, "broken/type"},
		"online not a number":  {class{"AC": {"type": "Mains", "online": "yes"}}, "AC/online"},
		"present not a number": {class{"BAT0": {"type": "Battery", "present": "maybe"}}, "BAT0/present"},
	} {
		if got, err := (Supply{Dir: tc.class.dir(t)}).Read(); err == nil || !strings.Contains(err.Error(), tc.names) {
			t.Errorf("%s: Read = %+v, %v; want an error naming %s", name, got, err, tc.names)
		}
	}
}
