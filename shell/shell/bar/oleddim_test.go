package bar

import (
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/upower/upowertest"
	"github.com/stubbedev/lys/lib/waittest"
)

type fakeDimmer struct {
	mu     sync.Mutex
	states []bool
}

func (d *fakeDimmer) SetOnBattery(on bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.states = append(d.states, on)
}

// last is the state the wallpaper was last told, and whether it was told
// any at all.
func (d *fakeDimmer) last() (bool, bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if len(d.states) == 0 {
		return false, false
	}
	return d.states[len(d.states)-1], true
}

func (d *fakeDimmer) count() int {
	d.mu.Lock()
	defer d.mu.Unlock()
	return len(d.states)
}

func (d *fakeDimmer) recorded() []bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	return slices.Clone(d.states)
}

func onLoop(fn func()) { fn() }

// TestTheWallpapersPowerSourceFollowsUPower tells the wallpaper what
// UPower publishes, and follows its PropertiesChanged.
func TestTheWallpapersPowerSourceFollowsUPower(t *testing.T) {
	bus := dbustest.Start(t)
	fake := upowertest.Serve(t, bus.Conn(t))
	fake.SetOnBattery(t, true)
	dim := &fakeDimmer{}
	stop := followPowerSourceForWallpaper(newOnBattery(bus.Conn(t)), dim.SetOnBattery, onLoop)
	defer stop()
	waittest.Until(t, func() bool { on, ok := dim.last(); return ok && on }, "the wallpaper told the machine is on its battery")

	fake.SetOnBattery(t, false)
	waittest.Until(t, func() bool { on, ok := dim.last(); return ok && !on }, "the wallpaper told the machine is back on mains")
}

// TestAMachineWithoutUPowerDimsNoWallpaper is the other half: an unknown
// power source is never taken for a battery, so nothing dims.
func TestAMachineWithoutUPowerDimsNoWallpaper(t *testing.T) {
	dim := &fakeDimmer{}
	stop := followPowerSourceForWallpaper(newOnBattery(dbustest.Start(t).Conn(t)), dim.SetOnBattery, onLoop)
	waittest.Until(t, func() bool { _, ok := dim.last(); return ok }, "the wallpaper told the power source is unknown")
	stop()
	if states := dim.recorded(); slices.Contains(states, true) {
		t.Errorf("a bus without UPower told the wallpaper it is on its battery: %v", states)
	}
}

// TestAStoppedWallpaperFollowReadsNothingMore is the defined end: the
// stop waits for the reader, and a change after it reaches no wallpaper.
func TestAStoppedWallpaperFollowReadsNothingMore(t *testing.T) {
	bus := dbustest.Start(t)
	fake := upowertest.Serve(t, bus.Conn(t))
	fake.SetOnBattery(t, true)
	dim := &fakeDimmer{}
	stop := followPowerSourceForWallpaper(newOnBattery(bus.Conn(t)), dim.SetOnBattery, onLoop)
	waittest.Until(t, func() bool { on, ok := dim.last(); return ok && on }, "the wallpaper told the machine is on its battery")
	stop()
	told := dim.count()
	fake.SetOnBattery(t, false)
	time.Sleep(quietWindow)
	if got := dim.count(); got != told {
		t.Errorf("a stopped follow told the wallpaper %d more times", got-told)
	}
}

// TestAWallpaperThereIsNoneOfIsNeverTold is the other half: without a
// wallpaper, the follow ends before it reads anything.
func TestAWallpaperThereIsNoneOfIsNeverTold(t *testing.T) {
	bus := dbustest.Start(t)
	fake := upowertest.Serve(t, bus.Conn(t))
	fake.SetOnBattery(t, true)
	followPowerSourceForWallpaper(newOnBattery(bus.Conn(t)), nil, func(func()) {
		t.Error("a follow with no wallpaper invoked on the loop")
	})()
}
