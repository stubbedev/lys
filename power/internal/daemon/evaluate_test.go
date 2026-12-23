package daemon

import (
	"io"
	"io/fs"
	"log/slog"
	"maps"
	"os"
	"path/filepath"
	"testing"
	"time"

	"golang.org/x/sys/unix"

	"github.com/stubbedev/lys/lib/inotify"
	"github.com/stubbedev/lys/power/internal/config"
	"github.com/stubbedev/lys/power/internal/supply"
	"github.com/stubbedev/lys/power/internal/wakesource"
	"github.com/stubbedev/lys/power/profile"
)

var evening = time.Date(2026, 1, 5, 16, 0, 0, 0, time.UTC)

const (
	mouse        = "sys/bus/usb/devices/3-2/"
	platformKnob = "sys/firmware/acpi/platform_profile"
	policy0      = "sys/devices/system/cpu/cpufreq/policy0/"
	policy4      = "sys/devices/system/cpu/cpufreq/policy4/"
	preference   = "energy_performance_preference"
	preferences  = "energy_performance_available_preferences"
)

// laptop is a machine with mains and a battery, two cpufreq policies, a
// platform profile and a mouse that may wake it, under a scratch directory.
type laptop struct {
	t    *testing.T
	root string
	eval *evaluator
}

func newLaptop(t *testing.T) laptop {
	t.Helper()
	l := laptop{t: t, root: t.TempDir()}
	for name, value := range map[string]string{
		"ps/AC/type": "Mains", "ps/AC/online": "1",
		"ps/BAT0/type": "Battery", "ps/BAT0/scope": "System", "ps/BAT0/present": "1",
		"ps/BAT0/charge_control_start_threshold": "75", "ps/BAT0/charge_control_end_threshold": "80",
		platformKnob: "balanced", platformKnob + "_choices": "low-power balanced performance",
		policy0 + preference: "default", policy0 + preferences: "default performance power",
		policy4 + preference: "default", policy4 + preferences: "default performance power",
		mouse + "power/wakeup": "enabled", mouse + "bDeviceClass": "00", mouse + "removable": "removable",
		"state/kept": "", "run/kept": "",
	} {
		l.write(name, value)
	}
	cfg := config.Config{
		SupplyDir: filepath.Join(l.root, "ps"), SysDir: filepath.Join(l.root, "sys"),
		StateDir: filepath.Join(l.root, "state"), RuntimeDir: filepath.Join(l.root, "run"),
		USBWake: wakesource.ModeBattery,
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	knobs, err := LoadProfile(cfg, supply.Plugged)
	if err != nil {
		t.Fatal(err)
	}
	l.eval = &evaluator{
		supply:  supply.Supply{Dir: cfg.SupplyDir},
		policy:  Policy{Cfg: cfg, Log: log, Profile: knobs},
		devices: deviceFollower{power: DevicePower{Cfg: cfg, Log: log}, wake: NewUSBWake(cfg)},
		sources: make(chan supply.Source, 1),
	}
	return l
}

func (l laptop) write(name, value string) {
	l.t.Helper()
	path := filepath.Join(l.root, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		l.t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(value), 0o600); err != nil {
		l.t.Fatal(err)
	}
}

func (l laptop) read(name string) string {
	l.t.Helper()
	raw, err := os.ReadFile(filepath.Join(l.root, name))
	if err != nil {
		l.t.Fatal(err)
	}
	return string(raw)
}

// fed is the source the energy attribution was last told of, zero when it
// was told of none since.
func (l laptop) fed() supply.Source {
	select {
	case source := <-l.eval.sources:
		return source
	default:
		return 0
	}
}

func TestPowerSuppliesThatCannotBeReadLeaveEverythingAsItWas(t *testing.T) {
	l := newLaptop(t)
	l.write("ps/AC/online", "0")
	l.eval.evaluate(t.Context(), evening)
	if got := l.read(mouse + "power/wakeup"); got != "disabled" || l.fed() != supply.OnBattery {
		t.Fatalf("on battery the mouse's wakeup is %q, want it disabled and the attribution told", got)
	}
	l.write("ps/AC/online", "unplugged")
	if next := l.eval.evaluate(t.Context(), evening); !next.Equal(evening.Add(config.Tick)) {
		t.Errorf("supplies that cannot be read are read again at %s, want one tick later", next)
	}
	if got := l.read(mouse + "power/wakeup"); got != "disabled" {
		t.Errorf("without a source the mouse's wakeup became %q", got)
	}
	if got := l.fed(); got != 0 {
		t.Errorf("without a source the attribution was told of %s", got)
	}
	l.write("ps/AC/online", "1")
	l.eval.evaluate(t.Context(), evening)
	if got := l.read(mouse + "power/wakeup"); got != "enabled" || l.fed() != supply.OnAC {
		t.Errorf("back on AC the mouse's wakeup is %q, want it enabled and the attribution told", got)
	}
}

func TestAPolicyThatFailsKeepsNobodyFromFollowingTheSource(t *testing.T) {
	l := newLaptop(t)
	l.write("ps/AC/online", "0")
	l.write("state/"+filepath.Base(l.eval.policy.Cfg.LimitPath()), "87")
	if next := l.eval.evaluate(t.Context(), evening); !next.Equal(evening.Add(config.Tick)) {
		t.Errorf("a policy that failed is retried at %s, want one tick later", next)
	}
	if got := l.read(mouse + "power/wakeup"); got != "disabled" || l.fed() != supply.OnBattery {
		t.Errorf("beside a failed policy the mouse's wakeup is %q, want it disabled and the attribution told", got)
	}
}

func TestASettledEvaluationReadsEachAttributeAndKnobOnce(t *testing.T) {
	l := newLaptop(t)
	l.eval.evaluate(t.Context(), evening)
	if got := l.read(policy4 + preference); got != string(profile.Performance) {
		t.Fatalf("on AC the preference is %q", got)
	}
	got := l.opens(func() { l.eval.evaluate(t.Context(), evening) }, "ps", "sys/devices", "sys/firmware")
	want := map[string]int{
		"ps": 1, "ps/AC/type": 1, "ps/AC/online": 1, "ps/BAT0/type": 1, "ps/BAT0/scope": 1, "ps/BAT0/present": 1,
		"ps/BAT0/charge_control_start_threshold": 1,
		// Opened to be read, and to learn whether it can be written.
		"ps/BAT0/charge_control_end_threshold": 2,
		platformKnob:                           1, filepath.Dir(filepath.Dir(policy0 + preference)): 1, policy0 + preference: 1, policy4 + preference: 1,
	}
	if !maps.Equal(got, want) {
		t.Errorf("a settled evaluation opened\n%v, want\n%v", got, want)
	}
}

// opens counts how often work opens each file and directory under trees, by
// its name under the root.
func (l laptop) opens(work func(), trees ...string) map[string]int {
	l.t.Helper()
	watch, err := inotify.New()
	if err != nil {
		l.t.Fatal(err)
	}
	defer func() { _ = watch.Close() }()
	const opened, last = unix.IN_OPEN, "last"
	dirs := map[inotify.Descriptor]string{}
	add := func(dir string) error {
		// The kernel merges equal events in a row: the closes keep two
		// opens of one file apart.
		wd, err := watch.Add(filepath.Join(l.root, dir), opened|unix.IN_CLOSE)
		dirs[wd] = dir
		return err
	}
	for _, tree := range trees {
		if err := add(filepath.Dir(tree)); err != nil {
			l.t.Fatal(err)
		}
		if err := fs.WalkDir(os.DirFS(l.root), tree, func(name string, d fs.DirEntry, err error) error {
			if err != nil || !d.IsDir() {
				return err
			}
			return add(name)
		}); err != nil {
			l.t.Fatal(err)
		}
	}
	const start = "start"
	l.write(start, "")
	work()
	l.write(last, "")
	counting := false
	counts := map[string]int{}
	for {
		events, err := watch.Read()
		if err != nil {
			l.t.Fatal(err)
		}
		for e := range events {
			if e.Lost() {
				l.t.Fatal("the kernel dropped events")
			}
			if e.Mask&opened == 0 || len(e.Name) == 0 {
				continue
			}
			name := filepath.Join(dirs[e.Watch], string(e.Name))
			switch {
			case name == last:
				return counts
			case name == start:
				counting = true
			case counting:
				counts[name]++
			}
		}
	}
}
