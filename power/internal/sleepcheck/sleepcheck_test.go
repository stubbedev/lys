package sleepcheck

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/power/internal/supply"
	"github.com/stubbedev/lys/power/sleep"
)

var slept = time.Date(2026, 11, 20, 23, 0, 0, 0, time.UTC)

func snap(at time.Time, residency uint64, energy uint64) Snapshot {
	return Snapshot{At: at, OnBattery: true, Residency: &Residency{Counter: CounterLPIT, Micros: residency}, Energy: &energy, Wakeups: map[string]uint64{}}
}

func TestADeepSleepIsDeepWithItsDrainAndNothingToReport(t *testing.T) {
	woke := slept.Add(8 * time.Hour)
	before := snap(slept, 1_000_000, 50_000_000)
	after := snap(woke, 1_000_000+uint64((7*time.Hour+50*time.Minute).Microseconds()), 49_200_000)
	r := Assess(before, after)
	if r.Depth.Kind() != sleep.DepthDeep {
		t.Fatalf("a sleep 98%% in the deepest state is %s", r.Depth)
	}
	if mw, ok := r.Drain.Milliwatts(); !ok || mw != 100 {
		t.Errorf("800 mWh over 8 h drew %d mW (known %v), want 100", mw, ok)
	}
	if mw, ok := r.Drained(); ok {
		t.Errorf("a deep sleep is worth a report of %d mW", mw)
	}
	if !r.Slept.Equal(slept) || !r.Woke.Equal(woke) || r.Asleep() != 8*time.Hour {
		t.Errorf("slept %s to %s", r.Slept, r.Woke)
	}
}

func TestAShallowSleepOnBatteryIsReportedWithItsDrainRate(t *testing.T) {
	before := snap(slept, 5_000_000, 50_000_000)
	before.Wakeups = map[string]uint64{"PNP0C0D:00": 3, "0000:00:14.0": 10, "ACPI0003:00": 1}
	after := snap(slept.Add(4*time.Hour), 5_000_000+uint64(time.Hour.Microseconds()), 44_000_000)
	after.Wakeups = map[string]uint64{"PNP0C0D:00": 4, "0000:00:14.0": 13, "ACPI0003:00": 1, "rtc0": 1}
	before.S0ixBlocks = map[string]uint64{"XHCI_D3_STS": 40, "USB3_PLL_OFF_STS": 7, "CSE_PGD0_PG_STS": 3}
	after.S0ixBlocks = map[string]uint64{"XHCI_D3_STS": 52, "USB3_PLL_OFF_STS": 7, "CSE_PGD0_PG_STS": 4, "pmc1/XHCI_D3_STS": 2}
	r := Assess(before, after)
	if r.Depth.Kind() != sleep.DepthShallow {
		t.Fatalf("a sleep a quarter in the deepest state is %s", r.Depth)
	}
	if share, measured := r.Depth.Share(); !measured || share != 0.25 {
		t.Errorf("a sleep a quarter in the deepest state reads a share of %v (%v)", share, measured)
	}
	if mw, ok := r.Drained(); !ok || mw != 1500 {
		t.Errorf("Drained = %d, %v; want 6 Wh over 4 h, 1500 mW", mw, ok)
	}
	if want := []string{"0000:00:14.0", "PNP0C0D:00", "rtc0"}; !slices.Equal(r.Wake.Sources(), want) {
		t.Errorf("woken by %v, want %v, the most often first", r.Wake.Sources(), want)
	}
	if want := []string{"XHCI_D3_STS", "pmc1/XHCI_D3_STS", "CSE_PGD0_PG_STS"}; !slices.Equal(r.Blockers, want) {
		t.Errorf("kept shallow by %v, want %v: the elements that blocked S0ix during the sleep, the most often first", r.Blockers, want)
	}
}

func TestOnlyBlocksCountedAcrossTheSleepAreBlockers(t *testing.T) {
	long := slept.Add(4 * time.Hour)
	blocked := map[string]uint64{"XHCI_D3_STS": 9, "AON3_OFF_STS": 2}
	for _, tc := range []struct {
		name          string
		before, after map[string]uint64
	}{
		{"read only after waking", nil, blocked},
		{"no counter on the platform", nil, nil},
		{"nothing blocked during the sleep", blocked, blocked},
		{"the counters started over", map[string]uint64{"XHCI_D3_STS": 90, "AON3_OFF_STS": 20}, blocked},
	} {
		t.Run(tc.name, func(t *testing.T) {
			before, after := snap(slept, 0, 50_000_000), snap(long, 0, 49_000_000)
			before.S0ixBlocks, after.S0ixBlocks = tc.before, tc.after
			if r := Assess(before, after); r.Blockers != nil {
				t.Errorf("kept shallow by %v, want nothing", r.Blockers)
			}
		})
	}
}

func TestASuspendThenHibernateIsJudgedUpToTheHibernation(t *testing.T) {
	hibernated := slept.Add(time.Hour)
	woke := hibernated.Add(160 * time.Minute)
	before := snap(slept, 0, 50_000_000)
	before.S0ixBlocks = map[string]uint64{"XHCI_D3_STS": 1}
	hibernating := snap(hibernated, 0, 47_600_000)
	hibernating.Wakeups = map[string]uint64{"alarmtimer.0.auto": 1}
	hibernating.S0ixBlocks = map[string]uint64{"XHCI_D3_STS": 30}
	after := snap(woke, 0, 47_500_000)
	after.Wakeups = map[string]uint64{"alarmtimer.0.auto": 1, "PNP0C0C:00": 1}
	after.S0ixBlocks = map[string]uint64{}

	rs := Judge(before, &Hibernation{Hibernating: hibernating, Held: 160 * time.Minute}, after)
	if len(rs) != 1 {
		t.Fatalf("a suspend-then-hibernate is %d sleeps, want one", len(rs))
	}
	r := rs[0]
	if !r.Slept.Equal(slept) || !r.Woke.Equal(hibernated) || r.Asleep() != time.Hour || r.Hibernated != 160*time.Minute {
		t.Errorf("slept %s to %s, then hibernated %s; want the hour of suspend, then 160 min hibernated", r.Slept, r.Woke, r.Hibernated)
	}
	if mw, ok := r.Drained(); !ok || mw != 2400 || r.Depth.Kind() != sleep.DepthNeverDeep {
		t.Errorf("drained %d mW (%v) at %s, want the suspend's 2.4 Wh over its hour, its counter never moving", mw, ok, r.Depth)
	}
	if !slices.Equal(r.Wake.Sources(), []string{"alarmtimer.0.auto"}) || !slices.Equal(r.Blockers, []string{"XHCI_D3_STS"}) {
		t.Errorf("woken by %v, kept shallow by %v; want the suspend's", r.Wake.Sources(), r.Blockers)
	}

	plain := []sleep.Report{Assess(before, after)}
	if got := Judge(before, nil, after); !reflect.DeepEqual(got, plain) || plain[0].Asleep() != woke.Sub(slept) || plain[0].Hibernated != 0 {
		t.Errorf("without a hibernation the sleep is %+v; want the whole span and none hibernated", got)
	}
	for name, at := range map[string]time.Time{"before the sleep": slept.Add(-time.Hour), "after it": woke.Add(time.Minute)} {
		stale := hibernating
		stale.At = at
		if got := Judge(before, &Hibernation{Hibernating: stale, Held: 160 * time.Minute}, after); !reflect.DeepEqual(got, plain) {
			t.Errorf("a hibernation %s changes the report to %+v, want %+v", name, got, plain)
		}
	}
}

func TestAHibernationThatFailedAndWokeIsNoneHibernated(t *testing.T) {
	hibernated := slept.Add(time.Hour)
	woke := hibernated.Add(20 * time.Second)
	before := snap(slept, 0, 50_000_000)
	hibernating := snap(hibernated, 0, 47_600_000)
	after := snap(woke, 0, 47_550_000)
	plain := []sleep.Report{Assess(before, after)}
	for _, held := range []time.Duration{0, 1500 * time.Millisecond, minHibernation - time.Microsecond} {
		got := Judge(before, &Hibernation{Hibernating: hibernating, Held: held}, after)
		if !reflect.DeepEqual(got, plain) || got[0].Hibernated != 0 {
			t.Errorf("a hibernation that held the kernel suspended %s reads %+v; want the whole sleep, none hibernated", held, got)
		}
	}
	got := Judge(before, &Hibernation{Hibernating: hibernating, Held: minHibernation}, after)
	if len(got) != 1 || !got[0].Woke.Equal(hibernated) || got[0].Hibernated != minHibernation {
		t.Errorf("a hibernation that held the kernel suspended %s reads %+v; want the hour up to it, then that long hibernated", minHibernation, got)
	}
}

func TestTheSuspendAfterAFailedHibernationIsASleepOfItsOwn(t *testing.T) {
	hibernated := slept.Add(time.Hour)
	resuspended := hibernated.Add(2 * time.Minute)
	woke := resuspended.Add(2 * time.Hour)
	before := snap(slept, 0, 50_000_000)
	hibernating := snap(hibernated, 0, 47_600_000)
	again := snap(resuspended, 0, 47_000_000)
	again.Wakeups = map[string]uint64{"alarmtimer.0.auto": 1}
	after := snap(woke, uint64((2 * time.Hour).Microseconds()), 46_800_000)
	after.Wakeups = map[string]uint64{"alarmtimer.0.auto": 1, "PNP0C0D:00": 1}

	rs := Judge(before, &Hibernation{Hibernating: hibernating, Resuspended: &again}, after)
	if len(rs) != 2 {
		t.Fatalf("a suspend-then-hibernate whose hibernation failed is %d sleeps, want the suspend and the one after", len(rs))
	}
	first, second := rs[0], rs[1]
	if !first.Slept.Equal(slept) || !first.Woke.Equal(hibernated) || first.Hibernated != 0 {
		t.Errorf("the first sleep is %s to %s, hibernated %s; want the hour up to the failed hibernation, none hibernated", first.Slept, first.Woke, first.Hibernated)
	}
	if mw, ok := first.Drained(); !ok || mw != 2400 {
		t.Errorf("the first sleep drained %d mW (%v), want its own 2.4 Wh over its hour", mw, ok)
	}
	if !second.Slept.Equal(resuspended) || !second.Woke.Equal(woke) || second.Hibernated != 0 || second.Depth.Kind() != sleep.DepthDeep {
		t.Errorf("the second sleep is %s to %s at %s, hibernated %s; want the deep two hours after the failed attempt", second.Slept, second.Woke, second.Depth, second.Hibernated)
	}
	if mw, ok := second.Drain.Milliwatts(); !ok || mw != 100 || !slices.Equal(second.Wake.Sources(), []string{"PNP0C0D:00"}) {
		t.Errorf("the second sleep drew %d mW (%v), woken by %v; want 200 mWh over two hours and the lid alone", mw, ok, second.Wake.Sources())
	}

	late := again
	late.At = woke.Add(time.Minute)
	if got, want := Judge(before, &Hibernation{Hibernating: hibernating, Resuspended: &late}, after), []sleep.Report{Assess(before, after)}; !reflect.DeepEqual(got, want) {
		t.Errorf("a resuspend after the wake changes the report to %+v, want %+v", got, want)
	}
}

func TestWhatCannotBeJudgedIsNeverReported(t *testing.T) {
	long := slept.Add(4 * time.Hour)
	shallow := uint64(time.Hour.Microseconds())
	for _, tc := range []struct {
		name          string
		before, after Snapshot
		depth         sleep.DepthKind
		drain         bool
	}{
		{"too short to judge", snap(slept, 0, 50_000_000), snap(slept.Add(sleep.MinSleep-time.Second), 0, 49_000_000), sleep.DepthUnmeasured, false},
		{"no residency counter", Snapshot{At: slept, OnBattery: true, Energy: new(uint64(50_000_000))}, Snapshot{At: long, OnBattery: true, Energy: new(uint64(40_000_000))}, sleep.DepthUnmeasured, true},
		{"the counter started over, as after hibernation", snap(slept, 9_000_000_000, 50_000_000), snap(long, 1_000, 49_000_000), sleep.DepthUnmeasured, true},
		{"counters from two sources", snap(slept, 0, 50_000_000), func() Snapshot {
			s := snap(long, shallow, 40_000_000)
			s.Residency.Counter = CounterSLPS0
			return s
		}(), sleep.DepthUnmeasured, true},
		{"slept on AC", func() Snapshot { s := snap(slept, 0, 50_000_000); s.OnBattery = false; return s }(), snap(long, shallow, 40_000_000), sleep.DepthShallow, false},
		{"charged while asleep", snap(slept, 0, 40_000_000), snap(long, shallow, 50_000_000), sleep.DepthShallow, false},
		{"no energy counter", Snapshot{At: slept, OnBattery: true, Residency: &Residency{CounterLPIT, 0}}, Snapshot{At: long, OnBattery: true, Residency: &Residency{CounterLPIT, shallow}}, sleep.DepthShallow, false},
		{"woke before it slept", snap(slept, 0, 50_000_000), snap(slept.Add(-time.Hour), shallow, 40_000_000), sleep.DepthUnmeasured, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := Assess(tc.before, tc.after)
			if r.Depth.Kind() != tc.depth {
				t.Errorf("depth %s, want %s", r.Depth, tc.depth)
			}
			if _, ok := r.Drain.Milliwatts(); ok != tc.drain {
				t.Errorf("drain known %v, want %v", ok, tc.drain)
			}
			if mw, ok := r.Drained(); ok {
				t.Errorf("reported a drain of %d mW", mw)
			}
		})
	}
}

func TestASleepItsResidencyCounterNeverMovedIsThePlatformStayingShallow(t *testing.T) {
	before, after := snap(slept, 0, 50_000_000), snap(slept.Add(4*time.Hour), 0, 44_000_000)
	r := Assess(before, after)
	if r.Depth.Kind() != sleep.DepthNeverDeep {
		t.Fatalf("a sleep the counter did not move for is %s, want never deep: the platform stayed shallow, which is measured", r.Depth)
	}
	if share, measured := r.Depth.Share(); !measured || share != 0 {
		t.Errorf("the sleep reads a share of %v (%v), want the measured zero the counter moved", share, measured)
	}
	if mw, ok := r.Drained(); !ok || mw != 1500 {
		t.Errorf("Drained = %d, %v; want the 6 Wh over 4 h a shallow sleep drew", mw, ok)
	}
}

func TestASleepItsCounterMovedThroughReadsDeepOrShallow(t *testing.T) {
	for _, tc := range []struct {
		name  string
		share time.Duration
		want  sleep.DepthKind
	}{
		{"all of it", 4 * time.Hour, sleep.DepthDeep},
		{"a tenth of it", 24 * time.Minute, sleep.DepthShallow},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := Assess(snap(slept, 0, 50_000_000), snap(slept.Add(4*time.Hour), uint64(tc.share.Microseconds()), 49_000_000))
			if r.Depth.Kind() != tc.want {
				t.Errorf("a sleep %s in the deepest state reads %s, want %s", tc.share, r.Depth, tc.want)
			}
		})
	}
}

func TestASleepThePlatformStayedOutOfEverySubstateIsNeverDeepNamingThem(t *testing.T) {
	before, after := snap(slept, 0, 50_000_000), snap(slept.Add(4*time.Hour), 0, 44_000_000)
	before.Substates = &Substates{Residency: map[string]uint64{"S0i2.0": 0, "S0i2.1": 0, "S0i2.2": 0}}
	after.Substates = &Substates{Residency: map[string]uint64{"S0i2.0": 0, "S0i2.1": 0, "S0i2.2": 0}}
	r := Assess(before, after)
	if r.Depth.Kind() != sleep.DepthNeverDeep {
		t.Fatalf("a sleep no substate moved for is %s, want never deep", r.Depth)
	}
	if want := []string{"S0i2.0", "S0i2.1", "S0i2.2"}; !slices.Equal(r.Depth.Substates(), want) {
		t.Errorf("the sleep tried %v, want %v: the substates the platform publishes", r.Depth.Substates(), want)
	}
	if share, measured := r.Depth.Share(); !measured || share != 0 {
		t.Errorf("the sleep reads a share of %v (%v), want the measured zero", share, measured)
	}
	if mw, ok := r.Drained(); !ok || mw != 1500 {
		t.Errorf("Drained = %d, %v; want the 6 Wh over 4 h a never-deep sleep drew", mw, ok)
	}
}

func TestASleepTheSubstatesMovedForIsDeepOrShallowOnTheirShare(t *testing.T) {
	before, after := snap(slept, 0, 50_000_000), snap(slept.Add(4*time.Hour), 0, 49_000_000)
	before.Substates = &Substates{Residency: map[string]uint64{"S0i2.0": 9000, "S0i2.1": 9000, "S0i2.2": 9000}}
	for _, tc := range []struct {
		name  string
		moved map[string]uint64
		want  sleep.DepthKind
	}{
		{"all of it", map[string]uint64{"S0i2.0": 9000, "S0i2.1": 9000 + uint64((4 * time.Hour).Microseconds()), "S0i2.2": 9000}, sleep.DepthDeep},
		{"a tenth of it", map[string]uint64{"S0i2.0": 9000, "S0i2.1": 9000 + uint64((24 * time.Minute).Microseconds()), "S0i2.2": 9000}, sleep.DepthShallow},
	} {
		t.Run(tc.name, func(t *testing.T) {
			after.Substates = &Substates{Residency: tc.moved}
			r := Assess(before, after)
			if r.Depth.Kind() != tc.want {
				t.Errorf("a sleep a substate moved %s for reads %s, want %s", tc.name, r.Depth, tc.want)
			}
			if len(r.Depth.Substates()) != 0 {
				t.Errorf("a %s sleep names the substates %v, want none: one was reached", r.Depth, r.Depth.Substates())
			}
			if share, measured := r.Depth.Share(); !measured || share == 0 {
				t.Errorf("a %s sleep reads a share of %v (%v), want the share the substates moved", r.Depth, share, measured)
			}
		})
	}
}

func TestASleepNeitherTheSystemCounterNorTheSubstatesMeasureIsUnmeasured(t *testing.T) {
	long := slept.Add(4 * time.Hour)
	for _, tc := range []struct {
		name          string
		before, after Snapshot
	}{
		{"no residencies", Snapshot{At: slept, OnBattery: true}, Snapshot{At: long, OnBattery: true}},
		{"a substate that started over", func() Snapshot {
			s := snap(slept, 0, 50_000_000)
			s.Substates = &Substates{Residency: map[string]uint64{"S0i2.0": 9000, "S0i2.1": 9000}}
			return s
		}(), func() Snapshot {
			s := snap(long, 0, 49_000_000)
			s.Substates = &Substates{Residency: map[string]uint64{"S0i2.0": 1, "S0i2.1": 9000}}
			return s
		}()},
		{"a substate the platform no longer publishes", func() Snapshot {
			s := snap(slept, 0, 50_000_000)
			s.Substates = &Substates{Residency: map[string]uint64{"S0i2.0": 9000, "S0i2.1": 9000}}
			return s
		}(), func() Snapshot {
			s := snap(long, 0, 49_000_000)
			s.Substates = &Substates{Residency: map[string]uint64{"S0i2.0": 9000}}
			return s
		}()},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if r := Assess(tc.before, tc.after); r.Depth.Kind() != sleep.DepthUnmeasured {
				t.Errorf("%s reads %s, want unmeasured", tc.name, r.Depth)
			}
		})
	}
	still := snap(long, 0, 49_000_000)
	if r := Assess(snap(slept, 0, 50_000_000), still); r.Depth.Kind() != sleep.DepthNeverDeep || len(r.Depth.Substates()) != 0 {
		t.Errorf("a counter that held still with no substates beside it reads %s naming %v, want never deep naming none", r.Depth, r.Depth.Substates())
	}
	latched := snap(slept, 0, 50_000_000)
	latched.Substates = &Substates{Latched: []LPMStatus{{PMC: 0, Index: 0, Value: 0x1, Set: []string{"MPFPW1_0_PLL_OFF_STS"}}}}
	if r := Assess(latched, still); r.Depth.Kind() != sleep.DepthNeverDeep || len(r.Depth.Substates()) != 0 {
		t.Errorf("a platform that latches statuses but publishes no residencies reads %s naming %v, want never deep on its counter, naming none", r.Depth, r.Depth.Substates())
	}
}

func TestASleepWhoseCounterIsMissingOrStartsOverIsUnmeasured(t *testing.T) {
	for _, tc := range []struct {
		name          string
		before, after Snapshot
	}{
		{"no residency counter", Snapshot{At: slept, OnBattery: true}, snap(slept.Add(4*time.Hour), 1000, 49_000_000)},
		{"a counter that started over", snap(slept, 9_000_000_000, 50_000_000), snap(slept.Add(4*time.Hour), 1000, 49_000_000)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := Assess(tc.before, tc.after)
			if r.Depth.Kind() != sleep.DepthUnmeasured {
				t.Errorf("%s reads %s, want unmeasured: nothing measured the sleep", tc.name, r.Depth)
			}
			if share, measured := r.Depth.Share(); measured || share != 0 {
				t.Errorf("%s reads a share of %v (%v), want none", tc.name, share, measured)
			}
		})
	}
}

func TestAWakeNoSourceAccountsForIsSaidSo(t *testing.T) {
	before := snap(slept, 0, 50_000_000)
	before.Wakeups = map[string]uint64{"PNP0C0D:00": 4}
	after := snap(slept.Add(3*time.Hour), 0, 49_990_000)
	after.Wakeups = map[string]uint64{"PNP0C0D:00": 4}
	r := Assess(before, after)
	if r.Wake.Kind() != sleep.WakeUnaccounted {
		t.Fatalf("a sleep nothing counted woke and no deep state measured reads a wake of %s, want unaccounted", r.Wake)
	}
	if len(r.Wake.Sources()) != 0 {
		t.Errorf("the unaccounted wake names %v, want no source", r.Wake.Sources())
	}
}

func TestAWakeASourceNamesIsToldOfIt(t *testing.T) {
	before := snap(slept, 0, 50_000_000)
	before.Wakeups = map[string]uint64{"PNP0C0D:00": 4, "rtc0": 1}
	after := snap(slept.Add(3*time.Hour), 0, 49_990_000)
	after.Wakeups = map[string]uint64{"PNP0C0D:00": 4, "rtc0": 2}
	if r := Assess(before, after); r.Wake.Kind() != sleep.WakeNamed || !slices.Equal(r.Wake.Sources(), []string{"rtc0"}) {
		t.Errorf("a sleep rtc0 woke reads a wake of %s naming %v, want it named alone", r.Wake, r.Wake.Sources())
	}
}

func TestAWakeAGeneralPurposeEventCarriedIsToldOfIt(t *testing.T) {
	before := snap(slept, 0, 50_000_000)
	before.Wakeups = map[string]uint64{"PNP0C0D:00": 4}
	before.GPEs = map[string]uint64{"gpe6D": 6, "gpe6E": 345_050, "gpe6F": 1}
	after := snap(slept.Add(3*time.Hour), 0, 49_990_000)
	after.Wakeups = map[string]uint64{"PNP0C0D:00": 4}
	after.GPEs = map[string]uint64{"gpe6D": 8, "gpe6E": 345_385, "gpe6F": 1}
	r := Assess(before, after)
	if r.Wake.Kind() != sleep.WakeNamed || !slices.Equal(r.Wake.Sources(), []string{"ACPI embedded controller (GPE 0x6E)", "ACPI GPE6D"}) {
		t.Errorf("a sleep whose only counted event is the sixth GPE block's reads a wake of %s naming %v, want 6E then 6D", r.Wake, r.Wake.Sources())
	}
}

func TestAWakeADevicesOwnSourceNamesBeatsTheEventsBehindIt(t *testing.T) {
	before := snap(slept, 0, 50_000_000)
	before.Wakeups = map[string]uint64{"rtc0": 1}
	before.GPEs = map[string]uint64{"gpe6E": 345_050}
	after := snap(slept.Add(3*time.Hour), 0, 49_990_000)
	after.Wakeups = map[string]uint64{"rtc0": 2}
	after.GPEs = map[string]uint64{"gpe6E": 345_385}
	if r := Assess(before, after); r.Wake.Kind() != sleep.WakeNamed || !slices.Equal(r.Wake.Sources(), []string{"rtc0"}) {
		t.Errorf("a sleep the alarm woke reads a wake of %s naming %v, want the alarm alone", r.Wake, r.Wake.Sources())
	}
}

func TestAWakeNoEventAndNoSourceAccountsForIsSaidSo(t *testing.T) {
	before := snap(slept, 0, 50_000_000)
	before.Wakeups = map[string]uint64{"PNP0C0D:00": 4}
	before.GPEs = map[string]uint64{"gpe6E": 345_050}
	after := snap(slept.Add(3*time.Hour), 0, 49_990_000)
	after.Wakeups = map[string]uint64{"PNP0C0D:00": 4}
	after.GPEs = map[string]uint64{"gpe6E": 345_050}
	if r := Assess(before, after); r.Wake.Kind() != sleep.WakeUnaccounted || len(r.Wake.Sources()) != 0 {
		t.Errorf("a sleep neither a source nor an event accounts for reads a wake of %s naming %v, want unaccounted and unnamed", r.Wake, r.Wake.Sources())
	}
}

func TestASleepOnMachinesWithNoIdleDriverSaysSo(t *testing.T) {
	before := snap(slept, 0, 50_000_000)
	before.Idle = &Idle{Driver: "none"}
	before.S0ixBlocks = map[string]uint64{"XHCI_D3_STS": 40, "PSF0": 12}
	after := snap(slept.Add(3*time.Hour), 0, 49_990_000)
	after.Idle = &Idle{Driver: "none"}
	after.S0ixBlocks = map[string]uint64{"XHCI_D3_STS": 52, "PSF0": 18}
	r := Assess(before, after)
	if r.Depth.Kind() != sleep.DepthNoIdleDriver {
		t.Fatalf("a sleep on a machine whose CPUs have no idle driver reads %s, want no idle driver", r.Depth)
	}
	if share, measured := r.Depth.Share(); measured || share != 0 {
		t.Errorf("the verdict reads a share of %v (%v), want none", share, measured)
	}
	if r.Blockers != nil {
		t.Errorf("kept from deep sleep by %v, want nothing: nothing could have taken it deep", r.Blockers)
	}
	if mw, ok := r.Drained(); !ok || mw != 3 {
		t.Errorf("Drained = %d, %v; want 10 mWh over 3 h, 3 mW: the sleep drew on the battery although it could not go deep", mw, ok)
	}
}

func TestASleepOnMachinesWithAnIdleDriverIsJudgedByItsCounters(t *testing.T) {
	before := snap(slept, 0, 50_000_000)
	before.Idle = &Idle{Driver: "intel_idle", States: 4}
	after := snap(slept.Add(3*time.Hour), 0, 49_990_000)
	after.Idle = &Idle{Driver: "intel_idle", States: 4}
	if r := Assess(before, after); r.Depth.Kind() != sleep.DepthNeverDeep {
		t.Errorf("a sleep on a machine with an idle driver reads %s, want never deep", r.Depth)
	}
	moved := snap(slept.Add(3*time.Hour), uint64((3 * time.Hour).Microseconds()), 49_990_000)
	moved.Idle = &Idle{Driver: "intel_idle", States: 4}
	if r := Assess(before, moved); r.Depth.Kind() != sleep.DepthDeep {
		t.Errorf("a deep sleep on a machine with an idle driver reads %s, want deep", r.Depth)
	}
}

func TestASleepWhoseIdleDriverWasNotReadIsJudgedByItsCounters(t *testing.T) {
	r := Assess(snap(slept, 0, 50_000_000), snap(slept.Add(3*time.Hour), 0, 49_990_000))
	if r.Depth.Kind() == sleep.DepthNoIdleDriver {
		t.Errorf("a sleep with no idle reading reads %s, want a verdict its counters alone decide", r.Depth)
	}
}

func TestAWakeWithNoSourceBeforeItsCountersWereReadIsNotAccountedFor(t *testing.T) {
	before := snap(slept, 0, 50_000_000)
	before.Wakeups = nil
	if r := Assess(before, snap(slept.Add(3*time.Hour), 0, 49_990_000)); r.Wake.Kind() != sleep.WakeUnread {
		t.Errorf("a sleep whose wakeup counts were not read before it reads a wake of %s, want unread", r.Wake)
	}
	deep := snap(slept.Add(3*time.Hour), uint64((3 * time.Hour).Microseconds()), 49_990_000)
	if r := Assess(snap(slept, 0, 50_000_000), deep); r.Wake.Kind() != sleep.WakeUnnamed {
		t.Errorf("a deep sleep no source woke reads a wake of %s, want unnamed and not unaccounted", r.Wake)
	}
	if r := Assess(snap(slept, 0, 50_000_000), snap(slept.Add(sleep.MinSleep-time.Second), 0, 49_990_000)); r.Wake.Kind() == sleep.WakeUnaccounted || len(r.Wake.Sources()) != 0 {
		t.Errorf("a sleep too short to judge reads a wake of %s, want neither a source nor an unaccounted wake", r.Wake)
	}
}

const s0ixBlockerLine = "PMC%d:%-30s %-30d\n"

func lunarLakeS0ixBlocker(counts ...int32) string {
	elements := []string{"XHCI_PGD0_PG_STS", "Memory", "PSF0", "XHCI_D3_STS", "USB3_PLL_OFF_STS", "D2D_NOC_DISP_EDP_QACTIVE_REQ_STS_31", "Int_Timer_SS_Wake5_STS"}
	var b strings.Builder
	for i, e := range elements {
		fmt.Fprintf(&b, s0ixBlockerLine, 0, e, counts[i])
	}
	return b.String()
}

func TestTheS0ixBlocksAreReadPerElementWithCleanNames(t *testing.T) {
	got, err := ParseS0ixBlocks(lunarLakeS0ixBlocker(0, 3, 0, 1200, 7, 0, -2) + fmt.Sprintf(s0ixBlockerLine, 2, "XHCI_D3_STS", 5))
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]uint64{
		"XHCI_PGD0_PG_STS": 0, "Memory": 3, "PSF0": 0, "XHCI_D3_STS": 1200, "USB3_PLL_OFF_STS": 7,
		"D2D_NOC_DISP_EDP_QACTIVE_REQ_STS_31": 0, "Int_Timer_SS_Wake5_STS": 1<<32 - 2, "pmc2/XHCI_D3_STS": 5,
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("ParseS0ixBlocks = %v, want %v", got, want)
	}
	if got, err := ParseS0ixBlocks(""); err != nil || len(got) != 0 {
		t.Errorf("an empty s0ix_blocker = %v, %v; want no elements", got, err)
	}
	for _, bad := range []string{
		"PMC0:XHCI_D3_STS\n",
		"XHCI_D3_STS 3\n",
		"PMC0: 3\n",
		"PMCx:XHCI_D3_STS 3\n",
		"PMC0:XHCI_D3_STS many\n",
		"PMC0:XHCI_D3_STS 4294967295\n",
		"PMC0:XHCI_D3_STS 3\n\n",
		"PMC0:XHCI_D3_STS 3\nPMC0:XHCI_D3_STS 4\n",
	} {
		if got, err := ParseS0ixBlocks(bad); err == nil {
			t.Errorf("ParseS0ixBlocks(%q) = %v, want an error", bad, got)
		}
	}
}

func write(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for name, data := range files {
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

func readCapture(t *testing.T, name string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("testdata", "lunarlake", name))
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func TestALunarlakeLaptopsOwnCaptureReadsAsItsElementsAndCounts(t *testing.T) {
	blocks, err := ParseS0ixBlocks(readCapture(t, "s0ix_blocker"))
	if err != nil {
		t.Fatalf("the capture does not read: %v", err)
	}
	for element, want := range map[string]uint64{
		"XHCI_PGD0_PG_STS":                    46,
		"Memory":                              0,
		"PSF0":                                0,
		"XHCI_D3_STS":                         46,
		"USB3_PLL_OFF_STS":                    0,
		"Int_Timer_SS_Wake5_STS":              46,
		"D2D_NOC_DISP_EDP_QACTIVE_REQ_STS_31": 0,
	} {
		got, ok := blocks[element]
		if !ok || got != want {
			t.Errorf("%s counts %d, %v; want %d: the names the kernel prints carry no pmc prefix", element, got, ok, want)
		}
	}
	if len(blocks) != 105 {
		t.Errorf("the capture reads %d elements, want 105", len(blocks))
	}
	required, err := ParseRequiredElements(readCapture(t, "substate_requirements"))
	if err != nil {
		t.Fatalf("the requirement table does not read: %v", err)
	}
	for element, want := range map[string]bool{"XHCI_PGD0_PG_STS": true, "Int_Timer_SS_Wake5_STS": true, "AON4_OFF_STS": true, "Memory": false} {
		if got := required[element]; got != want {
			t.Errorf("%s required %v, want %v", element, got, want)
		}
	}
}

func TestALunarLakeLaptopsSubstateCaptureReadsAsItsSubstatesAndRegisters(t *testing.T) {
	residency, err := ParseSubstateResidencies(readCapture(t, "substate_residencies"))
	if err != nil {
		t.Fatalf("the substate residencies do not read: %v", err)
	}
	if want := map[string]uint64{"S0i2.0": 0, "S0i2.1": 0, "S0i2.2": 0}; !reflect.DeepEqual(residency, want) {
		t.Errorf("the capture reads %v, want %v: a platform that entered no substate", residency, want)
	}
	latched, err := ParseSubstateStatusRegisters(readCapture(t, "substate_status_registers"))
	if err != nil {
		t.Fatalf("the LPM status registers do not read: %v", err)
	}
	if len(latched) != 14 {
		t.Fatalf("the capture reads %d registers, want 14", len(latched))
	}
	for i, reg := range latched {
		if reg.PMC != 0 || int(reg.Index) != i {
			t.Errorf("register %d reads PMC%d:LPM_STATUS_%d, want the primary PMC's in order", i, reg.PMC, reg.Index)
		}
	}
	set := func(index int, element string) bool { return slices.Contains(latched[index].Set, element) }
	for _, tc := range []struct {
		index   int
		element string
		set     bool
	}{
		{0, "MPFPW1_0_PLL_OFF_STS", true},
		{0, "AON2_OFF_STS", false},
		{12, "D2D_NOC_DISP_EDP_QACTIVE_REQ_STS_31", true},
		{12, "Int_Timer_SS_Wake5_STS", false},
		{13, "Int_Timer_SS_Wake5_STS", true},
		{13, "D2D_NOC_DISP_EDP_QACTIVE_REQ_STS_31", false},
	} {
		if got := set(tc.index, tc.element); got != tc.set {
			t.Errorf("LPM_STATUS_%d holds %s = %v, want %v", tc.index, tc.element, got, tc.set)
		}
	}
	if len(latched[0].Set) != 6 || latched[0].Value != 0x1288140 {
		t.Errorf("LPM_STATUS_0 reads 0x%x with %d elements set, want 0x1288140 with 6", latched[0].Value, len(latched[0].Set))
	}
}

func TestTheSubstateTablesThatAreNotTheKernelsAreRefused(t *testing.T) {
	for _, bad := range []string{
		"",
		"S0i2.0 0\n",
		"Substate Residency\n",
		"Substate Residency\nS0i2.0\n",
		"Substate Residency\nS0i4.0 0\n",
		"Substate Residency\nS0i2.0\n",
		"Substate Residency\nS0i2.0 lots\n",
		"Substate Residency\nS0i2.0 0\nS0i2.0 0\n",
		"Substate Residency          0\n",
	} {
		if got, err := ParseSubstateResidencies(bad); err == nil {
			t.Errorf("ParseSubstateResidencies(%q) = %v, want an error", bad, got)
		}
	}
	for _, bad := range []string{
		"",
		"PMC0:AON2_OFF_STS 0\n",
		"PMC0:LPM_STATUS_0:\nPMC0:AON2_OFF_STS 0\n",
		"PMC0:LPM_STATUS_0:\t0x1288140\nPMC0:AON2_OFF_STS 0\nPMC1:AON2_OFF_STS 1\n",
		"PMC0:LPM_STATUS_0:\t0x1288140\nPMC0:AON2_OFF_STS 2\n",
		"PMC0:LPM_STATUS_0:\t0x1\nPMC0:AON2_OFF_STS 1\nPMC0:AON3_OFF_STS 1\n",
		"PMC0:LPM_STATUS_0:\t0x3\nPMC0:AON2_OFF_STS 1\nPMC0:AON2_OFF_STS 1\n",
		"PMC0:LPM_STATUS_x:\t0x3\nPMC0:AON2_OFF_STS 1\n",
		"PMC0:LPM_STATUS_0:\t0x3\nPONGO:AON2_OFF_STS 1\n",
	} {
		if got, err := ParseSubstateStatusRegisters(bad); err == nil {
			t.Errorf("ParseSubstateStatusRegisters(%q) = %v, want an error", bad, got)
		}
	}
}

func TestProbeReadsTheSubstatesBesideTheCounters(t *testing.T) {
	sys := t.TempDir()
	write(t, sys, map[string]string{
		residenciesPath: readCapture(t, "substate_residencies"),
		lpmStatusPath:   readCapture(t, "substate_status_registers"),
	})
	got, err := (Probe{Sys: sys, Supply: supply.Supply{Dir: t.TempDir()}}).Snapshot(slept)
	if err != nil {
		t.Fatal(err)
	}
	if got.Substates == nil {
		t.Fatal("the platform's substates read as none")
	}
	if want := map[string]uint64{"S0i2.0": 0, "S0i2.1": 0, "S0i2.2": 0}; !reflect.DeepEqual(got.Substates.Residency, want) {
		t.Errorf("the substate residencies read %v, want %v", got.Substates.Residency, want)
	}
	if len(got.Substates.Latched) != 14 {
		t.Errorf("the LPM status registers read %d, want 14", len(got.Substates.Latched))
	}

	for name, files := range map[string]map[string]string{
		"residencies that are not the kernel's": {residenciesPath: "Substate Residency\nS0x 1\n"},
		"registers that are not the kernel's":   {lpmStatusPath: "PMC0:XHCI_D3_STS 9\n"},
		"an empty substate table":               {residenciesPath: ""},
	} {
		broken := t.TempDir()
		write(t, broken, files)
		if got, err := (Probe{Sys: broken, Supply: supply.Supply{Dir: t.TempDir()}}).Snapshot(slept); err == nil {
			t.Errorf("%s read as %+v, want an error", name, got.Substates)
		}
	}
	if got, err := (Probe{Sys: t.TempDir(), Supply: supply.Supply{Dir: t.TempDir()}}).Snapshot(slept); err != nil || got.Substates != nil {
		t.Errorf("a platform without substate tables reads %+v, %v; want none", got.Substates, err)
	}
}

func TestProbeReadsTheCountersTheMachineHas(t *testing.T) {
	sys, supplies := t.TempDir(), t.TempDir()
	write(t, sys, map[string]string{
		lpitPath:                                    "123456\n",
		slpS0Path:                                   "999\n",
		s0ixBlockPath:                               lunarLakeS0ixBlocker(0, 3, 0, 1200, 7, 0, 0),
		"class/wakeup/wakeup0/name":                 "PNP0C0D:00\n",
		"class/wakeup/wakeup0/wakeup_count":         "2\n",
		"class/wakeup/wakeup1/name":                 "0000:00:14.0\n",
		"class/wakeup/wakeup1/wakeup_count":         "7\n",
		"firmware/acpi/interrupts/gpe6D":            "      12      12         disabled     unmasked\n",
		"firmware/acpi/interrupts/gpe6E":            " 582311  582311  EN     enabled      unmasked\n",
		"firmware/acpi/interrupts/gpe6F":            "       1       1         disabled     unmasked\n",
		"firmware/acpi/interrupts/gpe_all":          " 582326  582326\n",
		"firmware/acpi/interrupts/sci":              " 582326  582326\n",
		"firmware/acpi/interrupts/sci_not":          "    272     272\n",
		"firmware/acpi/interrupts/ff_rt_clk":        "      5       5     STS disabled     unmasked\n",
		"devices/system/cpu/cpuidle/current_driver": "none\n",
	})
	write(t, supplies, map[string]string{"BAT0/type": "Battery", "BAT0/energy_now": "41000000\n", "AC/type": "Mains", "AC/online": "0\n"})
	got, err := Probe{Sys: sys, Supply: supply.Supply{Dir: supplies}}.Snapshot(slept)
	if err != nil {
		t.Fatal(err)
	}
	want := Snapshot{
		At: slept, OnBattery: true, Residency: &Residency{CounterLPIT, 123456}, Energy: new(uint64(41000000)),
		Wakeups: map[string]uint64{"PNP0C0D:00": 2, "0000:00:14.0": 7},
		GPEs:    map[string]uint64{"gpe6D": 12, "gpe6E": 582311, "gpe6F": 1},
		Idle:    &Idle{Driver: "none"},
		S0ixBlocks: map[string]uint64{
			"XHCI_PGD0_PG_STS": 0, "Memory": 3, "PSF0": 0, "XHCI_D3_STS": 1200, "USB3_PLL_OFF_STS": 7,
			"D2D_NOC_DISP_EDP_QACTIVE_REQ_STS_31": 0, "Int_Timer_SS_Wake5_STS": 0,
		},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Snapshot = %+v, want %+v", got, want)
	}

	if err := os.Remove(filepath.Join(sys, lpitPath)); err != nil {
		t.Fatal(err)
	}
	if got, err := (Probe{Sys: sys, Supply: supply.Supply{Dir: supplies}}).Snapshot(slept); err != nil || *got.Residency != (Residency{CounterSLPS0, 999}) {
		t.Errorf("without LPIT the residency is %+v, %v; want pmc_core's SLP_S0", got.Residency, err)
	}
}

func TestProbeOnAMachineWithoutCountersMeasuresNothing(t *testing.T) {
	supplies := t.TempDir()
	write(t, supplies, map[string]string{"AC/type": "Mains", "AC/online": "1\n"})
	got, err := Probe{Sys: t.TempDir(), Supply: supply.Supply{Dir: supplies}}.Snapshot(slept)
	if err != nil {
		t.Fatal(err)
	}
	if got.Residency != nil || got.Energy != nil || got.OnBattery || len(got.Wakeups) != 0 || got.S0ixBlocks != nil {
		t.Errorf("a desktop without counters reads %+v", got)
	}
}

func TestProbeFailsOnACounterItCannotRead(t *testing.T) {
	sys := t.TempDir()
	write(t, sys, map[string]string{lpitPath: "lots\n"})
	if _, err := (Probe{Sys: sys, Supply: supply.Supply{Dir: t.TempDir()}}).Snapshot(slept); err == nil || !strings.Contains(err.Error(), lpitPath) {
		t.Errorf("an unreadable residency counter = %v, want an error naming it", err)
	}
}

func TestTheHistoryKeepsTheLastFewSleeps(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sleeps")
	got, err := Load(path)
	if err != nil || got != nil {
		t.Fatalf("Load without a file = %v, %v", got, err)
	}
	var kept []sleep.Report
	for i := range sleep.Kept + 3 {
		r := Assess(snap(slept.Add(time.Duration(i)*24*time.Hour), 0, 50_000_000), snap(slept.Add(time.Duration(i)*24*time.Hour+time.Hour), 1000, 49_000_000))
		if kept, err = Record(path, kept, r); err != nil {
			t.Fatal(err)
		}
	}
	if len(kept) != sleep.Kept || !kept[0].Slept.Equal(slept.Add(3*24*time.Hour)) {
		t.Fatalf("kept %d sleeps from %s, want the last %d", len(kept), kept[0].Slept, sleep.Kept)
	}
	loaded, err := Load(path)
	if err != nil || !reflect.DeepEqual(loaded, kept) {
		t.Errorf("Load = %+v, %v; want %+v", loaded, err, kept)
	}
	if err := os.WriteFile(path, []byte(`[{"Depth":"sound"}]`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(path); err == nil || !strings.Contains(err.Error(), `"sound"`) {
		t.Errorf("a report of no known depth = %v", err)
	}
}

func TestTheSleepsOfOneWakeAreRecordedTogether(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sleeps")
	var kept []sleep.Report
	day := func(i int) sleep.Report {
		at := slept.Add(time.Duration(i) * 24 * time.Hour)
		return Assess(snap(at, 0, 50_000_000), snap(at.Add(time.Hour), 0, 49_000_000))
	}
	for i := range sleep.Kept {
		var err error
		if kept, err = Record(path, kept, day(i)); err != nil {
			t.Fatal(err)
		}
	}
	kept, err := Record(path, kept, day(sleep.Kept), day(sleep.Kept+1))
	if err != nil {
		t.Fatal(err)
	}
	if len(kept) != sleep.Kept || !kept[0].Slept.Equal(day(2).Slept) || !kept[len(kept)-1].Slept.Equal(day(sleep.Kept+1).Slept) {
		t.Errorf("kept %d sleeps from %s to %s, want the last %d, both new ones among them", len(kept), kept[0].Slept, kept[len(kept)-1].Slept, sleep.Kept)
	}
	if loaded, err := Load(path); err != nil || !reflect.DeepEqual(loaded, kept) {
		t.Errorf("Load = %+v, %v; want %+v", loaded, err, kept)
	}
}
