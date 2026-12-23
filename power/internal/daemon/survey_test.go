package daemon

import (
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/dbusx/dbusxtest"
	"github.com/stubbedev/lys/lib/systemd1"
	"github.com/stubbedev/lys/power/charge"
	"github.com/stubbedev/lys/power/device"
	"github.com/stubbedev/lys/power/internal/config"
	"github.com/stubbedev/lys/power/internal/history"
	"github.com/stubbedev/lys/power/internal/supply"
	"github.com/stubbedev/lys/power/powerbus"
)

func (l laptop) survey(cfg config.Config) *survey {
	return &survey{cfg: cfg, power: l.eval.devices.power}
}

func TestTheKnobsAreThoseOfTheHardwareNow(t *testing.T) {
	l := newLaptop(t)
	l.write(audio, "10")
	s := l.survey(l.eval.policy.Cfg)
	if _, err := s.Knobs(t.Context()); err == nil {
		t.Error("knobs were listed though nobody says whether a rival runs")
	}
	bus := l.onBus()
	s = l.survey(l.eval.policy.Cfg)
	l.write("ps/AC/online", "0")
	serveUnits(t, bus)
	usb := device.Knob{Kind: device.USBAutosuspend, Subject: "3-2 046d:c52b", Current: "on", Reason: device.Unconfigured}
	sound := device.Knob{Kind: device.AudioPowerSave, Subject: "snd_hda_intel", Current: "10", Want: "1", Reason: device.Managed}
	if got, err := s.Knobs(t.Context()); err != nil || !reflect.DeepEqual(got.Knobs, []device.Knob{usb, sound}) || got.Mode != device.ModeBattery || len(got.Rivals) != 0 {
		t.Errorf("on battery: got %+v, %v; want %+v and %+v", got, err, usb, sound)
	}
	l.write("ps/AC/online", "1")
	sound.Want = "10"
	if got, err := s.Knobs(t.Context()); err != nil || !reflect.DeepEqual(got.Knobs, []device.Knob{usb, sound}) {
		t.Errorf("on AC: got %+v, %v; want %+v and %+v", got, err, usb, sound)
	}
	l.write("ps/AC/online", "unplugged")
	if got, err := s.Knobs(t.Context()); err == nil {
		t.Errorf("without a power source to go by: got %+v, want an error", got)
	}
}

func TestARivalIsNamedAndLeftTheKnobs(t *testing.T) {
	l := newLaptop(t)
	l.write(audio, "10")
	serveUnits(t, l.onBus(), systemd1.ListedUnit{Name: "tlp.service", Active: "active", Path: "/", JobPath: "/"})
	got, err := l.survey(l.eval.policy.Cfg).Knobs(t.Context())
	want := device.Knob{Kind: device.AudioPowerSave, Subject: "snd_hda_intel", Current: "10", Reason: device.RivalActive}
	if err != nil || !reflect.DeepEqual(got.Rivals, []device.Rival{device.TLP}) || got.Knobs[len(got.Knobs)-1] != want {
		t.Errorf("got %+v, %v; want %+v beside TLP", got, err, want)
	}
}

func TestTheWakeSourcesAreReadWithoutTheBus(t *testing.T) {
	l := newLaptop(t)
	cfg := l.eval.policy.Cfg
	cfg.ProcDir = l.root
	l.write("acpi/wakeup", "Device\tS-state\t  Status   Sysfs node\nXHC\t  S3\t*enabled   pci:0000:00:14.0\nGLAN\t  S4\t*disabled  pci:0000:00:1f.6\n")
	got, err := l.survey(cfg).WakeSources(t.Context())
	want := device.WakeSources{USB: device.WakeBattery, Sources: []device.WakeSource{
		{Kind: device.WakeACPI, Name: "XHC", Deepest: "S3", Nodes: []string{"pci:0000:00:14.0"}},
		{Kind: device.WakeUSBRemovable, Name: "3-2"},
	}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, %v; want %+v", got, err, want)
	}
	l.write("acpi/wakeup", "no table")
	if got, err := l.survey(cfg).WakeSources(t.Context()); err == nil || !strings.Contains(err.Error(), "acpi/wakeup") {
		t.Errorf("a table that is none: got %+v, %v; want an error naming it", got, err)
	}
}

func TestAnEvaluationPublishesTheNextUnplugAndTheHealth(t *testing.T) {
	l := newLaptop(t)
	l.write("ps/BAT0/cycle_count", "104")
	cfg := l.eval.policy.Cfg
	bus := l.onBus()
	serveUnits(t, bus)
	l.eval.charges = newCharges(cfg, l.eval.conn, nil, Host{Log: l.eval.policy.Log})
	t.Cleanup(l.eval.charges.close)
	dbusxtest.Own(t, l.eval.conn, powerbus.Name)
	client := charge.NewClient(bus.Conn(t))
	require := func(want time.Time, when string) {
		t.Helper()
		l.eval.evaluate(t.Context(), evening)
		if at, err := client.NextUnplug(t.Context()); err != nil || !at.Equal(want) {
			t.Errorf("%s the next unplug is %s, %v; want %s", when, at, err, want)
		}
		if h, err := client.Health(t.Context()); err != nil || h.Cycles != 104 {
			t.Errorf("%s the health is %+v, %v; want 104 cycles", when, h, err)
		}
	}
	require(time.Time{}, "without a history")
	ahead := evening.Add(90 * time.Minute)
	for range config.MinSamples {
		if err := history.Add(cfg.HistoryPath(), history.At(ahead), config.HistMax); err != nil {
			t.Fatal(err)
		}
	}
	require(ahead, "with a habit")
}

func TestTheHealthIsReadAgainOnlyWhenThePowerSourceChanges(t *testing.T) {
	l := newLaptop(t)
	follow := func(source supply.Source) charge.Health {
		t.Helper()
		supplies, err := l.eval.supply.Read()
		if err != nil {
			t.Fatal(err)
		}
		l.eval.followHealth(source, supplies.Battery)
		return l.eval.health
	}
	l.write("ps/BAT0/cycle_count", "lots")
	if got := follow(supply.OnAC); got != (charge.Health{}) {
		t.Errorf("cycles that are no number: got %+v, want none", got)
	}
	l.write("ps/BAT0/cycle_count", "104")
	if got := follow(supply.OnAC); got.Cycles != 104 {
		t.Errorf("after a failed read: got %+v, want 104 cycles", got)
	}
	l.write("ps/BAT0/cycle_count", "105")
	if got := follow(supply.OnAC); got.Cycles != 104 {
		t.Errorf("the source did not change: got %+v, want no second read", got)
	}
	if got := follow(supply.OnBattery); got.Cycles != 105 {
		t.Errorf("unplugged: got %+v, want 105 cycles", got)
	}
	l.eval.followHealth(supply.NoBattery, nil)
	if got := l.eval.health; got != (charge.Health{}) {
		t.Errorf("without a battery: got %+v, want none", got)
	}
}
