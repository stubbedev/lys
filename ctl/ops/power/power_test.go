package power

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/ctl/cli/clitest"
	"github.com/stubbedev/lys/ctl/ops/opstest"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/testbuild"
	"github.com/stubbedev/lys/lib/testhome"
)

func TestMain(m *testing.M) {
	time.Local = time.FixedZone("CET", 60*60)
	testhome.Run(m)
}

func TestTheTestsReachNoHostSession(t *testing.T) { testhome.RequireNoHostSession(t) }

func TestImportingCostsNothing(t *testing.T) { testbuild.RequireNoInit(t) }

func TestLinksOnlyItsClients(t *testing.T) {
	opstest.RequireLinks(t,
		"lib/busauth", "lib/logind", "lib/polkit",
		"power/charge", "power/device", "power/energy", "power/pause", "power/powerbus", "power/profile", "power/sleep",
	)
}

type fakePower struct {
	profile Profile
	charge  Charge
	energy  Energy
	units   []Unit
	slept   []Sleep
	health  Health
	devices Devices
	wakers  Wakers
	failing map[string]error
	asked   []string
}

func (f *fakePower) Profile(context.Context) (Profile, error) {
	return f.profile, f.failing[partProfile]
}

func (f *fakePower) SetProfile(_ context.Context, p Profile) error {
	f.asked = append(f.asked, "profile "+string(p))
	return f.failing[partProfile]
}

func (f *fakePower) Charge(context.Context) (Charge, error) { return f.charge, f.failing[partCharge] }

func (f *fakePower) SetLimit(_ context.Context, percent uint64) error {
	f.asked = append(f.asked, fmt.Sprintf("limit %d", percent))
	f.charge.LimitPercent = int(percent)
	return f.failing[partCharge]
}

func (f *fakePower) ChargeFull(context.Context) error {
	f.asked = append(f.asked, "full")
	f.charge.Reason = "requested"
	return f.failing[partCharge]
}

func (f *fakePower) Energy(context.Context) (Energy, error) { return f.energy, f.failing[partEnergy] }

func (f *fakePower) Measure(_ context.Context, over time.Duration) (Energy, error) {
	f.asked = append(f.asked, "measure "+over.String())
	return f.energy, f.failing[partEnergy]
}

func (f *fakePower) Units(context.Context) ([]Unit, error) {
	return slices.Clone(f.units), f.failing[partPaused]
}

func (f *fakePower) Resume(context.Context) error {
	f.asked = append(f.asked, "resume")
	return f.failing[partPaused]
}

func (f *fakePower) Sleeps(context.Context) ([]Sleep, error) { return f.slept, f.failing[partSleep] }

func (f *fakePower) Health(context.Context) (Health, error) {
	return f.health, f.failing[partHealth]
}

const partDevices = "devices"

func (f *fakePower) Devices(context.Context) (Devices, error) {
	return f.devices, f.failing[partDevices]
}

func (f *fakePower) Wakers(context.Context) (Wakers, error) { return f.wakers, f.failing[partDevices] }

func laptop() *fakePower {
	at := func(hour int) time.Time { return time.Date(2026, 12, 23, hour, 0, 0, 0, time.UTC) }
	return &fakePower{
		profile: "balanced",
		charge:  Charge{LimitPercent: 80, ResumePercent: 75, Reason: "unplug", FullBy: at(16), Dock: "docked", NextUnplug: at(17)},
		energy: Energy{CoveredSeconds: 10, MeasuredBy: "battery", Watts: new(12.5), Panels: []Panel{}, Apps: []App{
			{Command: "firefox", Unit: "firefox.scope", PIDs: []uint32{7}, Watts: new(4.25), CPUPercent: 41, GPUPercent: 9.5, WakeupsPerSecond: 300.4, ImpactPercent: 56},
			{Command: "foot", Unit: "foot.scope", PIDs: []uint32{8}, Watts: new(0.1), CPUPercent: 0.4, ImpactPercent: 0.4},
		}},
		health: Health{Percent: 85.39, Full: 48.67, Design: 57, Unit: "Wh", Cycles: 104},
		devices: Devices{Policy: "battery", Rivals: []string{}, Knobs: []Knob{
			{Kind: "runtime-pm", Device: "0000:00:14.3 iwlwifi", Current: "on", Want: "auto", Reason: "managed", Explanation: "managed"},
			{Kind: "usb-autosuspend", Device: "1-1 046d:c31c", Current: "on", Reason: "input", Explanation: "input device, never autosuspended"},
			{Kind: "audio-power-save", Device: "snd_hda_intel", Current: "1", Want: "1", Reason: "managed", Explanation: "managed"},
			{Kind: "nvme-apst", Device: "nvme0", Reason: "apst-on", Explanation: "enabled"},
		}},
		wakers: Wakers{USBPolicy: "keep", Devices: []Waker{
			{Kind: "acpi", Name: "XHC", WakesFrom: "S3", StandsFor: []string{"pci:0000:00:14.0"}},
			{Kind: "usb-removable", Name: "3-2", Product: "USB Receiver"},
		}},
		units: []Unit{
			{Name: "docker.service", Scope: "system", Status: "paused"},
			{Name: "sync.service", Scope: "user", Status: "pause-failed", Error: "no such unit"},
			{Name: "backup.timer", Scope: "user", Status: "picked"},
		},
		slept: []Sleep{
			{Slept: at(1), Woke: at(7), Depth: "deep", DeepPercent: new(97.6), Wake: "named", WokenBy: []string{"PNP0C0D:00"}},
			{Slept: at(0), Woke: at(1), Depth: "never deep", DeepPercent: new(0.0), DrainMilliwatts: new(uint64(900)), Wake: "unaccounted", Blockers: []string{"USB", "NVMe"}, HibernatedSeconds: 60},
		},
	}
}

func run(c clitest.Console, p *fakePower, args ...string) clitest.Outcome {
	return c.Run(noun(clitest.Service[power](p)), append([]string{"power"}, args...)...)
}

const (
	charging = "Limit\t80%\nResumes under\t75%\nCharge\tunplug\nFull by\t2026-12-23 17:00\nDock\tdocked\nNext unplug\t2026-12-23 18:00\n"
	units    = "docker.service\tsystem\tpaused\t\nsync.service\tuser\tpause-failed\tno such unit\nbackup.timer\tuser\tpicked\t\n"
)

func TestCommands(t *testing.T) {
	for _, tc := range []struct {
		args  []string
		want  clitest.Outcome
		asked []string
	}{
		{args: []string{"status"}, want: clitest.Outcome{Out: "Profile\tbalanced\nCharge\t80%, unplug, full by 2026-12-23 17:00\nNext unplug\t2026-12-23 18:00\nBattery health\t85%, 48.67 of 57.00 Wh, 104 cycles\nEnergy\t12.5 W\nPaused\tdocker.service, sync.service\nLast sleep\t6h0m0s, deep\n"}},
		{args: []string{"profile"}, want: clitest.Outcome{Out: "balanced\n"}},
		{args: []string{"profile", "power-saver", "--json"}, want: clitest.Outcome{Out: `{"profile":"power-saver"}` + "\n"}, asked: []string{"profile power-saver"}},
		{args: []string{"profile", "next"}, want: clitest.Outcome{Out: "performance\n"}, asked: []string{"profile performance"}},
		{args: []string{"limit"}, want: clitest.Outcome{Out: charging}},
		{args: []string{"limit", "95", "--json"}, want: clitest.Outcome{Out: `{"limit_percent":95,"resume_percent":75,"reason":"unplug","full_by":"2026-12-23T16:00:00Z","dock":"docked","next_unplug":"2026-12-23T17:00:00Z"}` + "\n"}, asked: []string{"limit 95"}},
		{args: []string{"full", "--json"}, want: clitest.Outcome{Out: `{"limit_percent":80,"resume_percent":75,"reason":"requested","full_by":"2026-12-23T16:00:00Z","dock":"docked","next_unplug":"2026-12-23T17:00:00Z"}` + "\n"}, asked: []string{"full"}},
		{args: []string{"energy"}, want: clitest.Outcome{Out: "firefox\t4.2 W\t41.0%\t9.5%\t300.4\t56.0%\tfirefox.scope\nfoot\t0.1 W\t0.4%\t0.0%\t0.0\t0.4%\tfoot.scope\n"}, asked: []string{"measure 10s"}},
		{args: []string{"energy", "--for", "5s"}, want: clitest.Outcome{Out: "firefox\t4.2 W\t41.0%\t9.5%\t300.4\t56.0%\tfirefox.scope\nfoot\t0.1 W\t0.4%\t0.0%\t0.0\t0.4%\tfoot.scope\n"}, asked: []string{"measure 5s"}},
		{args: []string{"paused"}, want: clitest.Outcome{Out: units}},
		{args: []string{"resume"}, want: clitest.Outcome{Out: units}, asked: []string{"resume"}},
		{args: []string{"devices"}, want: clitest.Outcome{Out: "Policy\tbattery\nLeft to\t\n" +
			"runtime-pm\t0000:00:14.3 iwlwifi\ton -> auto\tmanaged\nusb-autosuspend\t1-1 046d:c31c\ton\tinput device, never autosuspended\n" +
			"audio-power-save\tsnd_hda_intel\t1\tmanaged\nnvme-apst\tnvme0\t\tenabled\n"}},
		{args: []string{"wakers"}, want: clitest.Outcome{Out: "USB policy\tkeep\nacpi\tXHC\t\tS3\tpci:0000:00:14.0\nusb-removable\t3-2\tUSB Receiver\t\t\n"}},
		{args: []string{"sleeps"}, want: clitest.Outcome{Out: "2026-12-23 02:00\t6h0m0s\tdeep\t98%\t\tPNP0C0D:00\t\t\n2026-12-23 01:00\t1h0m0s\tnever deep\t0%\t900 mW\tunaccounted\tUSB, NVMe\t1m0s\n"}},
	} {
		fake := laptop()
		if got := run(clitest.Console{}, fake, tc.args...); got != tc.want || !slices.Equal(fake.asked, tc.asked) {
			t.Errorf("%q: got %+v after %q, want %+v after %q", tc.args, got, fake.asked, tc.want, tc.asked)
		}
	}
}

func TestAnUnmeasuredMachineShowsNoFigures(t *testing.T) {
	fake := &fakePower{profile: "balanced", charge: Charge{LimitPercent: 80, Reason: "unmanaged"}}
	want := clitest.Outcome{Out: "Profile\tbalanced\nCharge\t80%, unmanaged\nNext unplug\t\nBattery health\t\nEnergy\t\nPaused\t\nLast sleep\t\n"}
	if got := run(clitest.Console{}, fake, "status"); got != want {
		t.Errorf("got %+v, want %+v", got, want)
	}
	for args, empty := range map[string]string{"energy": "No app was busy.\n", "paused": "No units are picked to pause.\n", "sleeps": "No sleep has been measured yet.\n"} {
		if got := run(clitest.Console{}, fake, args); got != (clitest.Outcome{Err: empty}) {
			t.Errorf("%s: got %+v, want %q", args, got, empty)
		}
	}
}

func TestABatteryShowsWhatItReports(t *testing.T) {
	for want, battery := range map[string]Health{
		"84%, 4.20 of 5.00 Ah": {Percent: 84, Full: 4.2, Design: 5, Unit: "Ah"},
		"7 cycles":             {Cycles: 7},
		"":                     {},
	} {
		if got := run(clitest.Console{}, &fakePower{health: battery}, "status").Out; !strings.Contains(got, "\nBattery health\t"+want+"\n") {
			t.Errorf("%+v: got %q, want the health %q", battery, got, want)
		}
	}
	if got := run(clitest.Console{}, &fakePower{}, "status", "--json").Out; strings.Contains(got, "health") {
		t.Errorf("a battery that reports nothing: got %q, want none", got)
	}
}

func TestKnobsLeftToARivalNameIt(t *testing.T) {
	fake := &fakePower{devices: Devices{Policy: "battery", Rivals: []string{"tlp", "tuned"}}}
	want := clitest.Outcome{Out: "Policy\tbattery\nLeft to\ttlp, tuned\n", Err: "No device has a power setting.\n"}
	if got := run(clitest.Console{}, fake, "devices"); got != want {
		t.Errorf("got %+v, want %+v", got, want)
	}
	want = clitest.Outcome{Out: "USB policy\tbattery\n", Err: "No device may wake the machine.\n"}
	if got := run(clitest.Console{}, &fakePower{wakers: Wakers{USBPolicy: "battery"}}, "wakers"); got != want {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

func TestStatusShowsEachPartThatIsOff(t *testing.T) {
	off := fmt.Errorf("it runs without that: %w", dbusx.ErrUnavailable)
	for part, want := range map[string]string{
		partProfile: "Profile\toff\nCharge\t80%, unplug, full by 2026-12-23 17:00\nNext unplug\t2026-12-23 18:00\nBattery health\t85%, 48.67 of 57.00 Wh, 104 cycles\nEnergy\t12.5 W\nPaused\tdocker.service, sync.service\nLast sleep\t6h0m0s, deep\n",
		partCharge:  "Profile\tbalanced\nCharge\toff\nNext unplug\toff\nBattery health\t85%, 48.67 of 57.00 Wh, 104 cycles\nEnergy\t12.5 W\nPaused\tdocker.service, sync.service\nLast sleep\t6h0m0s, deep\n",
		partHealth:  "Profile\tbalanced\nCharge\t80%, unplug, full by 2026-12-23 17:00\nNext unplug\t2026-12-23 18:00\nBattery health\toff\nEnergy\t12.5 W\nPaused\tdocker.service, sync.service\nLast sleep\t6h0m0s, deep\n",
		partEnergy:  "Profile\tbalanced\nCharge\t80%, unplug, full by 2026-12-23 17:00\nNext unplug\t2026-12-23 18:00\nBattery health\t85%, 48.67 of 57.00 Wh, 104 cycles\nEnergy\toff\nPaused\tdocker.service, sync.service\nLast sleep\t6h0m0s, deep\n",
		partPaused:  "Profile\tbalanced\nCharge\t80%, unplug, full by 2026-12-23 17:00\nNext unplug\t2026-12-23 18:00\nBattery health\t85%, 48.67 of 57.00 Wh, 104 cycles\nEnergy\t12.5 W\nPaused\toff\nLast sleep\t6h0m0s, deep\n",
		partSleep:   "Profile\tbalanced\nCharge\t80%, unplug, full by 2026-12-23 17:00\nNext unplug\t2026-12-23 18:00\nBattery health\t85%, 48.67 of 57.00 Wh, 104 cycles\nEnergy\t12.5 W\nPaused\tdocker.service, sync.service\nLast sleep\toff\n",
	} {
		fake := laptop()
		fake.failing = map[string]error{part: off}
		if got := run(clitest.Console{}, fake, "status"); got != (clitest.Outcome{Out: want}) {
			t.Errorf("without %s: got %+v, want %q", part, got, want)
		}
	}
	fake := &fakePower{failing: map[string]error{partProfile: off, partCharge: off, partHealth: off, partEnergy: off, partPaused: off, partSleep: off}}
	want := clitest.Outcome{Out: `{"paused":[],"off":["profile","charge","health","energy","paused","sleep"]}` + "\n"}
	if got := run(clitest.Console{}, fake, "status", "--json"); got != want {
		t.Errorf("without any: got %+v, want %+v", got, want)
	}
}

func TestEveryCommandReportsAFailure(t *testing.T) {
	for _, tc := range []struct{ verb, part string }{
		{"status", partSleep},
		{"profile", partProfile},
		{"limit", partCharge},
		{"full", partCharge},
		{"energy", partEnergy},
		{"paused", partPaused},
		{"resume", partPaused},
		{"sleeps", partSleep},
		{"devices", partDevices},
		{"wakers", partDevices},
	} {
		fake := laptop()
		fake.failing = map[string]error{tc.part: errors.New("broken pipe")}
		want := clitest.Outcome{Status: 1, Err: "lysctl power " + tc.verb + ": the fake service: broken pipe\n"}
		if got := run(clitest.Console{}, fake, tc.verb); got != want {
			t.Errorf("%s: got %+v, want %+v", tc.verb, got, want)
		}
	}
}

func TestMisuse(t *testing.T) {
	for _, args := range [][]string{{"profile", "turbo"}, {"limit", "70"}, {"energy", "--for", "0s"}, {"energy", "--for", "1m"}} {
		fake := laptop()
		if got := run(clitest.Console{}, fake, args...); got.Status != 2 || got.Out != "" || len(fake.asked) != 0 {
			t.Errorf("%q: got %+v after %q, want a misuse that asks nothing", args, got, fake.asked)
		}
	}
}

func TestOnATerminal(t *testing.T) {
	c := clitest.Terminal
	c.Width = 140
	off := laptop()
	off.failing = map[string]error{partCharge: dbusx.ErrUnavailable}
	clitest.Golden(t, "status.golden", run(c, off, "status").Out)
	for _, verb := range []string{"limit", "energy", "paused", "sleeps", "devices", "wakers"} {
		clitest.Golden(t, verb+".golden", run(c, laptop(), verb).Out)
	}
}
