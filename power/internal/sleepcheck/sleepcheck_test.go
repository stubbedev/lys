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

func TestProbeReadsTheCountersTheMachineHas(t *testing.T) {
	sys, supplies := t.TempDir(), t.TempDir()
	write(t, sys, map[string]string{
		lpitPath:                            "123456\n",
		slpS0Path:                           "999\n",
		s0ixBlockPath:                       lunarLakeS0ixBlocker(0, 3, 0, 1200, 7, 0, 0),
		"class/wakeup/wakeup0/name":         "PNP0C0D:00\n",
		"class/wakeup/wakeup0/wakeup_count": "2\n",
		"class/wakeup/wakeup1/name":         "0000:00:14.0\n",
		"class/wakeup/wakeup1/wakeup_count": "7\n",
	})
	write(t, supplies, map[string]string{"BAT0/type": "Battery", "BAT0/energy_now": "41000000\n", "AC/type": "Mains", "AC/online": "0\n"})
	got, err := Probe{Sys: sys, Supply: supply.Supply{Dir: supplies}}.Snapshot(slept)
	if err != nil {
		t.Fatal(err)
	}
	want := Snapshot{
		At: slept, OnBattery: true, Residency: &Residency{CounterLPIT, 123456}, Energy: new(uint64(41000000)),
		Wakeups: map[string]uint64{"PNP0C0D:00": 2, "0000:00:14.0": 7},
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
