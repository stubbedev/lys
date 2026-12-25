package daemon

import (
	"bytes"
	"errors"
	"io"
	"io/fs"
	"log/slog"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/memory-go"
	"golang.org/x/sys/unix"

	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/dbusx/dbusxtest"
	"github.com/stubbedev/lys/lib/systemd1"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/power/device"
	"github.com/stubbedev/lys/power/internal/config"
	"github.com/stubbedev/lys/power/internal/devicepower"
	"github.com/stubbedev/lys/power/internal/supply"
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
		mouse + "idVendor": "046d", mouse + "idProduct": "c52b", mouse + "power/control": "on",
		"state/kept": "", "run/kept": "",
	} {
		l.write(name, value)
	}
	cfg := config.Config{
		SupplyDir: filepath.Join(l.root, "ps"), SysDir: filepath.Join(l.root, "sys"),
		StateDir: filepath.Join(l.root, "state"), RuntimeDir: filepath.Join(l.root, "run"),
		USBWake: device.WakeBattery,
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	knobs, err := LoadProfile(cfg, supply.Plugged)
	if err != nil {
		t.Fatal(err)
	}
	l.eval = &evaluator{
		supply:  supply.Supply{Dir: cfg.SupplyDir},
		policy:  Policy{Cfg: cfg, Log: log, Profile: knobs},
		devices: deviceFollower{power: NewDevicePower(cfg, nil, log), wake: newUSBWake(cfg)},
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

// unwritable has the kernel fail every write to name until fixed.
func (l laptop) unwritable(name string) (fixed func()) {
	l.t.Helper()
	if os.Getuid() == 0 {
		l.t.Skip("root writes a file whatever its mode")
	}
	path := filepath.Join(l.root, name)
	if err := os.Chmod(path, 0o400); err != nil {
		l.t.Fatal(err)
	}
	return func() {
		l.t.Helper()
		if err := os.Chmod(path, 0o600); err != nil {
			l.t.Fatal(err)
		}
	}
}

func (l laptop) requireRetry(want bool, when string) {
	l.t.Helper()
	if next := l.eval.evaluate(l.t.Context(), evening); next.Equal(evening.Add(config.Tick)) != want {
		l.t.Errorf("%s the next evaluation is at %s; retried one tick later: want %t", when, next, want)
	}
}

func (l laptop) require(name, want, when string) {
	l.t.Helper()
	if got := l.read(name); got != want {
		l.t.Errorf("%s %s reads %q, want %q", when, name, got, want)
	}
}

func TestUSBWakeIsTakenOnBatteryAndGivenBackOnACOnlyWhenOptedIn(t *testing.T) {
	const keyboard, quiet = "sys/bus/usb/devices/3-8/", "sys/bus/usb/devices/3-3/"
	l := newLaptop(t)
	for name, value := range map[string]string{
		keyboard + "power/wakeup": "enabled", keyboard + "bDeviceClass": "00", keyboard + "removable": "fixed",
		quiet + "power/wakeup": "disabled", quiet + "bDeviceClass": "00", quiet + "removable": "removable",
	} {
		l.write(name, value)
	}
	optedIn := l.eval.devices.wake
	l.eval.devices.wake = newUSBWake(config.Config{SysDir: l.eval.policy.Cfg.SysDir})
	l.write("ps/AC/online", "0")
	l.requireRetry(false, "without opting in")
	l.require(mouse+"power/wakeup", "enabled", "without opting in")

	l.eval.devices = deviceFollower{power: l.eval.devices.power, wake: optedIn}
	l.requireRetry(false, "on battery")
	l.require(mouse+"power/wakeup", "disabled", "on battery")
	l.require(keyboard+"power/wakeup", "enabled", "on battery")
	l.write("ps/AC/online", "1")
	l.requireRetry(false, "on AC")
	l.require(mouse+"power/wakeup", "enabled", "on AC")
	l.require(quiet+"power/wakeup", "disabled", "on AC, never touched,")
}

func TestAUSBWakeChangeThatFailedIsRetriedAlone(t *testing.T) {
	const receiver = "sys/bus/usb/devices/3-4/"
	l := newLaptop(t)
	l.write(receiver+"power/wakeup", "enabled")
	l.write(receiver+"bDeviceClass", "00")
	l.write(receiver+"removable", "removable")
	fixed := l.unwritable(mouse + "power/wakeup")
	l.write("ps/AC/online", "0")
	l.requireRetry(true, "after a failed write")
	l.require(receiver+"power/wakeup", "disabled", "beside a failed write")

	l.write(receiver+"power/wakeup", "enabled")
	l.requireRetry(true, "while the write fails")
	fixed()
	l.requireRetry(false, "after the retry")
	l.require(mouse+"power/wakeup", "disabled", "after the retry")
	l.require(receiver+"power/wakeup", "enabled", "set by hand before the retry,")

	fixed = l.unwritable(mouse + "power/wakeup")
	l.write("ps/AC/online", "1")
	l.requireRetry(true, "after a failed give-back")
	fixed()
	l.requireRetry(false, "after the give-back was retried")
	l.require(mouse+"power/wakeup", "enabled", "back on AC")
}

type unitLister struct{ active []systemd1.ListedUnit }

func (u unitLister) ListUnitsByNames([]string) ([]systemd1.ListedUnit, *dbus.Error) {
	return u.active, nil
}

func (l laptop) onBus() *dbustest.Bus {
	bus := dbustest.Start(l.t)
	l.eval.conn = bus.Conn(l.t)
	l.eval.devices.power = NewDevicePower(l.eval.policy.Cfg, l.eval.conn, l.eval.policy.Log)
	l.eval.devices.power.radio = func(fn func(devicepower.Radio) error) error { return fn(nil) }
	return bus
}

func serveUnits(t *testing.T, bus *dbustest.Bus, active ...systemd1.ListedUnit) {
	t.Helper()
	conn := bus.Conn(t)
	if err := conn.Export(unitLister{active}, systemd1.Path, systemd1.ManagerInterface); err != nil {
		t.Fatal(err)
	}
	dbusxtest.Own(t, conn, systemd1.BusName)
}

const (
	audio = "sys/module/snd_hda_intel/parameters/power_save"
	disk  = "sys/class/scsi_host/host0/link_power_management_policy"
)

func TestADevicePowerChangeThatFailedIsRetriedAlone(t *testing.T) {
	l := newLaptop(t)
	l.write(audio, "10")
	l.write(disk, "max_performance")
	bus := l.onBus()
	l.write("ps/AC/online", "0")
	l.requireRetry(true, "without an answer from systemd")
	l.require(audio, "10", "without an answer from systemd")
	l.require(disk, "max_performance", "without an answer from systemd")

	serveUnits(t, bus)
	fixed := l.unwritable(audio)
	l.requireRetry(true, "after a failed write")
	l.require(disk, "med_power_with_dipm", "beside a failed write")

	l.write(disk, "max_performance")
	fixed()
	l.requireRetry(false, "after the retry")
	l.require(audio, "1", "after the retry")
	l.require(disk, "max_performance", "set by hand before the retry,")
}

func TestDevicePowerIsNotRetriedWhereItCannotOrMayNotSucceed(t *testing.T) {
	for _, tc := range []struct {
		name string
		set  func(l laptop)
	}{
		{"without the bus", func(laptop) {}},
		{"beside TLP", func(l laptop) {
			serveUnits(l.t, l.onBus(), systemd1.ListedUnit{Name: "tlp.service", Active: "active", Path: "/", JobPath: "/"})
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			l := newLaptop(t)
			l.write(audio, "10")
			tc.set(l)
			l.write("ps/AC/online", "0")
			l.requireRetry(false, tc.name)
			l.require(audio, "10", tc.name)
		})
	}
}

// withoutKnobs takes every profile knob from the laptop, until put back.
func (l laptop) withoutKnobs() (back func()) {
	l.t.Helper()
	trees := []string{"sys/firmware", "sys/devices"}
	for _, tree := range trees {
		if err := os.Rename(filepath.Join(l.root, tree), filepath.Join(l.root, filepath.Base(tree))); err != nil {
			l.t.Fatal(err)
		}
	}
	l.eval.policy.Profile = nil
	return func() {
		l.t.Helper()
		for _, tree := range trees {
			if err := os.Rename(filepath.Join(l.root, filepath.Base(tree)), filepath.Join(l.root, tree)); err != nil {
				l.t.Fatal(err)
			}
		}
	}
}

func TestKnobsThatAppearAfterTheStartAreTakenUp(t *testing.T) {
	for _, tc := range []struct {
		name, kept, online string
		want               profile.Profile
	}{
		{"with no profile kept", "", "1", profile.Performance},
		{"with a profile kept", string(profile.Balanced), "1", profile.Balanced},
		{"with a profile kept before an unplug", string(profile.Performance), "0", profile.PowerSaver},
	} {
		t.Run(tc.name, func(t *testing.T) {
			l := newLaptop(t)
			back := l.withoutKnobs()
			l.eval.evaluate(t.Context(), evening)
			if l.eval.policy.Profile != nil {
				t.Fatal("a machine without knobs has a profile to keep")
			}
			if tc.kept != "" {
				if err := os.WriteFile(l.eval.policy.Cfg.ProfilePath(), []byte(tc.kept), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			l.write("ps/AC/online", tc.online)
			l.eval.evaluate(t.Context(), evening)
			back()
			l.eval.evaluate(t.Context(), evening)
			pp, ok := l.eval.policy.Profile.(*PowerProfile)
			if !ok || pp.Active() != tc.want {
				t.Fatalf("the profile taken up is %+v, want %s", l.eval.policy.Profile, tc.want)
			}
			if got := l.read(platformKnob); got != map[profile.Profile]string{profile.PowerSaver: "low-power", profile.Balanced: "balanced", profile.Performance: "performance"}[tc.want] {
				t.Errorf("the platform profile reads %q for %s", got, tc.want)
			}
		})
	}
}

func TestKnobsThatAppearBesideAnotherProfileDaemonAreLeftToIt(t *testing.T) {
	l := newLaptop(t)
	bus := l.onBus()
	back := l.withoutKnobs()
	rival := bus.Conn(t)
	dbusxtest.Own(t, rival, "net.hadess.PowerProfiles")
	back()
	l.eval.evaluate(t.Context(), evening)
	if l.eval.policy.Profile != nil {
		t.Error("took up the profile beside power-profiles-daemon")
	}
	l.require(platformKnob, "balanced", "beside power-profiles-daemon")
	if _, err := rival.ReleaseName("net.hadess.PowerProfiles"); err != nil {
		t.Fatal(err)
	}
	l.eval.evaluate(t.Context(), evening)
	l.require(platformKnob, "performance", "once power-profiles-daemon left")
}

func TestADamagedLastACFileIsLoggedOnceAndReplaced(t *testing.T) {
	for _, damaged := range []string{"", "2", "1\n", "\x00\x00\x00\x00", "10"} {
		t.Run(damaged, func(t *testing.T) {
			l := newLaptop(t)
			var logged bytes.Buffer
			l.eval.policy.Log = slog.New(slog.NewTextHandler(&logged, nil))
			path := l.eval.policy.Cfg.LastACPath()
			if err := os.WriteFile(path, []byte(damaged), 0o600); err != nil {
				t.Fatal(err)
			}
			l.eval.evaluate(t.Context(), evening)
			l.eval.evaluate(t.Context(), evening)
			if n := strings.Count(logged.String(), errDamagedLastAC.Error()); n != 1 || !strings.Contains(logged.String(), path) {
				t.Errorf("logged %d times, want once and naming %s:\n%s", n, path, logged.String())
			}
			if got, err := os.ReadFile(path); err != nil || string(got) != "1" {
				t.Errorf("last-ac reads %q, %v; want it replaced with the AC there is", got, err)
			}
			if _, err := os.Stat(l.eval.policy.Cfg.HistoryPath()); !errors.Is(err, fs.ErrNotExist) {
				t.Errorf("an unknown last source was recorded as an unplug: %v", err)
			}
		})
	}
}

func TestAMissingLastACFileIsNoDamage(t *testing.T) {
	l := newLaptop(t)
	var logged bytes.Buffer
	l.eval.policy.Log = slog.New(slog.NewTextHandler(&logged, nil))
	l.eval.evaluate(t.Context(), evening)
	if strings.Contains(logged.String(), errDamagedLastAC.Error()) {
		t.Errorf("a first start logged damage:\n%s", logged.String())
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
// its name under the root. It reads inotify itself: fsd reports no opens of
// directories.
func (l laptop) opens(work func(), trees ...string) map[string]int {
	l.t.Helper()
	fd, err := unix.InotifyInit1(unix.IN_CLOEXEC)
	if err != nil {
		l.t.Fatal(err)
	}
	defer func() { _ = unix.Close(fd) }()
	const last = "last"
	dirs := map[int32]string{}
	add := func(dir string) error {
		// The kernel merges equal events in a row: the closes keep two
		// opens of one file apart.
		wd, err := unix.InotifyAddWatch(fd, filepath.Join(l.root, dir), unix.IN_OPEN|unix.IN_CLOSE)
		dirs[int32(wd)] = dir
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
	buf := make([]byte, 64*(unix.SizeofInotifyEvent+unix.NAME_MAX+1))
	for {
		n, err := unix.Read(fd, buf)
		if err != nil {
			l.t.Fatal(err)
		}
		for read := buf[:n]; len(read) >= unix.SizeofInotifyEvent; {
			events, err := memory.BorrowRange[unix.InotifyEvent](read, 0, 1)
			if err != nil {
				l.t.Fatal(err)
			}
			e := events[0]
			end := unix.SizeofInotifyEvent + int(e.Len)
			raw, _, _ := bytes.Cut(read[unix.SizeofInotifyEvent:end], []byte{0})
			read = read[end:]
			if e.Mask&unix.IN_Q_OVERFLOW != 0 {
				l.t.Fatal("the kernel dropped events")
			}
			if e.Mask&unix.IN_OPEN == 0 || len(raw) == 0 {
				continue
			}
			name := filepath.Join(dirs[e.Wd], string(raw))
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
