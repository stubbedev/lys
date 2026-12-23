package bar

import (
	"testing"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/service/lyswm"
	"github.com/stubbedev/lys/desktop/service/lyswm/lyswmtest"
	"github.com/stubbedev/lys/lib/dbustest"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/upower"
	"github.com/stubbedev/lys/lib/upower/upowertest"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/lib/wmipc"
	"github.com/stubbedev/lys/power/nap"
)

func TestEveryConfiguredNapLevelIsALevelAppNapKnows(t *testing.T) {
	configured := map[string]config.NapLevel{}
	for _, l := range config.NapLevels() {
		configured[string(l)] = l
	}
	got, err := napLevels(configured)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != len(nap.Levels()) {
		t.Fatalf("the config names %d levels and App Nap knows %d", len(got), len(nap.Levels()))
	}
	for name, l := range got {
		if l.String() != name {
			t.Errorf("%s became %v", name, l)
		}
	}
	if _, err := napLevels(map[string]config.NapLevel{"x": "deep"}); err == nil {
		t.Error("an unknown level was taken")
	}
}

func TestAppNapTakesThePowerSourceFromWhatUPowerAnnounces(t *testing.T) {
	bus := dbustest.Start(t)
	fake := upowertest.Serve(t, bus.Conn(t))
	fake.Add(t, upowertest.BatteryPath, upowertest.Battery(80, upower.StateDischarging))
	fake.SetOnBattery(t, true)
	supply, ticks, stop, err := followSupply(t.Context(), bus.Conn(t))
	if err != nil {
		t.Fatalf("following UPower: %v", err)
	}
	defer func() { _ = stop() }()
	if got := supply(); got != nap.SupplyBattery {
		t.Fatalf("a machine on its battery naps as on %v", got)
	}
	asked := fake.Asked()
	fake.Set(t, upowertest.BatteryPath, map[string]any{"Percentage": 79.0})
	fake.SetOnBattery(t, false)
	waittest.For(t, ticks, "the power source change")
	if got := supply(); got != nap.SupplyMains {
		t.Errorf("a machine back on mains naps as on %v", got)
	}
	if len(ticks) != 0 {
		t.Error("the battery's percentage asked for a plan")
	}
	if n := fake.Asked() - asked; n != 0 {
		t.Errorf("a change asked UPower %d times", n)
	}
}

func TestAppNapWithoutUPowerNapsAsOnMainsPower(t *testing.T) {
	for name, system := range map[string]*dbus.Conn{
		"no UPower on the bus": dbustest.Start(t).Conn(t),
		"no system bus":        nil,
	} {
		supply, ticks, stop, err := followSupply(t.Context(), system)
		if err != nil {
			t.Fatalf("%s: App Nap gave up: %v", name, err)
		}
		if got := supply(); got != nap.SupplyMains {
			t.Errorf("%s: App Nap reads %v, want mains", name, got)
		}
		if system == nil && ticks != nil {
			t.Errorf("%s: App Nap follows a power source that is not there", name)
		}
		if err := stop(); err != nil {
			t.Errorf("%s: stopping the follow: %v", name, err)
		}
	}
}

func TestAppNapHearsOfUPowerComingLate(t *testing.T) {
	bus := dbustest.Start(t)
	supply, ticks, stop, err := followSupply(t.Context(), bus.Conn(t))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = stop() }()
	upowertest.Serve(t, bus.Conn(t)).SetOnBattery(t, true)
	waittest.For(t, ticks, "the power source of a UPower that came late")
	if got := supply(); got != nap.SupplyBattery {
		t.Errorf("a machine on its battery naps as on %v", got)
	}
}

func TestOnlyWhatAPlanReadsOfAWindowAsksForOne(t *testing.T) {
	f := lyswmtest.Start(t)
	f.Result(wmipc.KindWindows, `[{"id":7,"app_id":"foot","pid":70}]`)
	wm := f.Client()
	w, err := lyswm.WatchWindows(t.Context(), wm, napChanges...)
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	after, err := lyswm.Watch(t.Context(), wm, wmipc.EventStack)
	if err != nil {
		t.Fatal(err)
	}
	defer after.Close()
	for range 100 {
		f.Events <- `{"event":"title","window":7,"title":"x"}`
		f.Events <- `{"event":"rect","window":7,"output":"DP-1","rect":{"x":1,"y":2,"width":3,"height":4}}`
	}
	f.Events <- `{"event":"stack","window":7,"stack":0}`
	waittest.For(t, after.Ticks(), "the event after the titles and rects")
	if len(w.Ticks()) != 0 {
		t.Error("a title or a rect asked for a plan")
	}
	for _, e := range []string{
		`{"event":"asleep","window":7,"asleep":true}`,
		`{"event":"focus","window":7}`,
		`{"event":"app_id","window":7,"app_id":"mpv"}`,
		`{"event":"open","window":{"id":8,"app_id":"foot","pid":80}}`,
		`{"event":"close","window":8}`,
	} {
		f.Events <- e
		waittest.For(t, w.Ticks(), "a plan after "+e)
	}
	if got := w.Windows(); len(got) != 1 || !got[0].Asleep || !got[0].Focused || got[0].AppID != "mpv" {
		t.Errorf("the plan reads %+v", got)
	}
}
