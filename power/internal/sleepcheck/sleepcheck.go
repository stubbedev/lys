// Package sleepcheck judges a sleep from snapshots of the machine, one as
// it goes to sleep, one as it wakes and, when it went on to hibernate,
// those a systemd-sleep hook took as it did and as it suspended again
// after a failed hibernation: the platform's deepest-state residency
// counter and the substate residencies beside it, the battery's energy, the
// kernel's wakeup sources, and the platform's S0ix blocker counters or the
// failed S0ix attempts the kernel logged. Assess and Judge are pure; Probe
// reads the snapshots from sysfs, debugfs and the kernel log under injected
// paths.
package sleepcheck

import (
	"cmp"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/stubbedev/lys/lib/intconv"

	"github.com/stubbedev/lys/power/sleep"
)

// Counter is the residency counter a reading comes from.
type Counter uint8

// The counters, in the order Probe prefers them: the ACPI LPIT system
// residency, then Intel pmc_core's SLP_S0 residency in debugfs.
const (
	CounterLPIT Counter = iota + 1
	CounterSLPS0
)

// Residency is the time the platform spent in its deepest idle state
// since boot, as one counter reads it.
type Residency struct {
	Counter Counter
	Micros  uint64
}

// Substates is the platform's S0ix substates as Intel pmc_core publishes
// them beside the system residency counter: the time each substate it has
// spent in since boot, and the LPM status registers it latched at its last
// attempt, where it latches them.
type Substates struct {
	Residency map[string]uint64
	Latched   []LPMStatus
}

// LPMStatus is one of Intel pmc_core's latched LPM status registers: the
// PMC it belongs to, its index, the value the latch holds and the elements
// whose status bit in it is set.
type LPMStatus struct {
	PMC   uint8
	Index uint8
	Value uint32
	Set   []string
}

// Idle is what the CPUs' idle driver offers: the driver the kernel
// registered, which is "none" where nothing registered, and the number of
// idle states the first CPU offers, which is none without a driver.
// Without one, cores never go deeper than hlt, the package never reaches a
// deep state and the platform cannot enter S0ix at all.
type Idle struct {
	Driver string
	States int
}

// Snapshot is the machine at one moment. Residency and Energy are nil
// where the platform has no such counter; Energy is in µWh. Wakeups maps
// each wakeup source to its wakeup count, GPEs each ACPI general purpose
// event to the times it fired, nil where the kernel publishes no such
// listing; S0ixBlocks each element the
// platform counts S0ix blocks of to the times it kept the platform out of
// S0ix; S0ixBlocks is nil where the platform keeps no such count. Where it
// does not, S0ixFailures are the failed S0ix attempts the kernel log
// holds, oldest first, nil where the kernel logs none. Substates are the
// platform's S0ix substates, nil where it publishes none.
type Snapshot struct {
	At           time.Time
	OnBattery    bool
	Residency    *Residency
	Energy       *uint64
	Wakeups      map[string]uint64
	GPEs         map[string]uint64
	Idle         *Idle
	Substates    *Substates
	S0ixBlocks   map[string]uint64
	S0ixFailures []S0ixFailure
}

// Hibernation is what the systemd-sleep hook kept of a sleep that went on
// to hibernate: the machine as it was about to hibernate, how long the
// attempt held the kernel suspended and, when the hibernation failed and
// the system suspended again, the machine as it did.
type Hibernation struct {
	Hibernating Snapshot
	Held        time.Duration
	Resuspended *Snapshot
}

// minHibernation is the least time a hibernation holds the kernel
// suspended: the time it is held covers writing the image, powering off,
// the firmware starting the machine again, booting a kernel and reading
// the image back. A failed attempt holds it for no more than the copy of
// memory into the image, or not at all.
const minHibernation = 10 * time.Second

// Judge reports the sleep from before to after. When h, taken between
// them, says the sleep went on to hibernate, the sleep is judged up to
// hibernating and the time the kernel was held suspended is the time
// hibernated; when that hibernation failed and the system suspended
// again, the suspend after it is a sleep of its own, from resuspending to
// after, and the failed attempt between them is in neither; when it
// failed and the system woke, the sleep is judged whole, none of it
// hibernated. A hibernation from outside the sleep is from another one.
func Judge(before Snapshot, h *Hibernation, after Snapshot) []sleep.Report {
	if h == nil || h.Hibernating.At.Before(before.At) || h.end().After(after.At) {
		return []sleep.Report{Assess(before, after)}
	}
	if h.Resuspended != nil {
		return []sleep.Report{Assess(before, h.Hibernating), Assess(*h.Resuspended, after)}
	}
	if h.Held < minHibernation {
		return []sleep.Report{Assess(before, after)}
	}
	r := Assess(before, h.Hibernating)
	r.Hibernated = h.Held.Truncate(time.Microsecond)
	return []sleep.Report{r}
}

func (h *Hibernation) end() time.Time {
	if h.Resuspended != nil {
		return h.Resuspended.At
	}
	return h.Hibernating.At
}

// Assess judges one stretch of sleep, from before to after.
func Assess(before, after Snapshot) sleep.Report {
	r := sleep.Report{
		Slept: before.At.UTC().Truncate(time.Microsecond),
		Woke:  after.At.UTC().Truncate(time.Microsecond),
	}
	asleep := r.Asleep()
	if asleep < sleep.MinSleep {
		return r
	}
	if depth, ok := depthOf(before, after, asleep); ok {
		r.Depth = depth
	}
	if r.Depth.TriedDeep() {
		r.Blockers = blockers(before, after)
	}
	r.Wake = wake(before.Wakeups, after.Wakeups, before.GPEs, after.GPEs, r.Depth)
	if before.OnBattery && after.OnBattery && before.Energy != nil && after.Energy != nil && *after.Energy <= *before.Energy {
		r.Drain = sleep.Drew(drainMilliwatts(*before.Energy-*after.Energy, asleep))
	}
	return r
}

// wake is what woke the sleep whose wakeup counts and ACPI GPE counts went
// from before to after while it slept at depth: the wakeup sources whose
// counts rose, else the GPEs that fired, else, where none did and the
// platform never entered its deepest state, that no counted source accounts
// for the wake. A GPE is named rather than left out because a wake can
// arrive on one without any device's wakeup count moving, which is what a
// platform whose only GPE fires through the whole sleep looks like.
func wake(before, after, gpesBefore, gpesAfter map[string]uint64, depth sleep.Depth) sleep.Wake {
	if before == nil {
		return sleep.Wake{}
	}
	if sources := risen(before, after); len(sources) > 0 {
		return sleep.Woken(sources...)
	}
	if fired := firedGPEs(gpesBefore, gpesAfter); len(fired) > 0 {
		return sleep.Woken(fired...)
	}
	if depth.Kind() == sleep.DepthNeverDeep {
		return sleep.Unaccounted()
	}
	return sleep.Unnamed()
}

// firedGPEs are the ACPI GPEs whose counts rose from before to after, most
// first, named the way the kernel's listing names them.
func firedGPEs(before, after map[string]uint64) []string {
	if before == nil || after == nil {
		return nil
	}
	type rise struct {
		name string
		by   uint64
	}
	var rises []rise
	for name, then := range before {
		if now := after[name]; now > then {
			rises = append(rises, rise{name, now - then})
		}
	}
	slices.SortFunc(rises, func(a, b rise) int {
		if a.by != b.by {
			return cmp.Compare(b.by, a.by)
		}
		return cmp.Compare(a.name, b.name)
	})
	named := make([]string, len(rises))
	for i, r := range rises {
		named[i] = gpeName(r.name)
	}
	return named
}

// gpeName names an ACPI general purpose event the way its owner reads: the
// embedded controller's own line is the one event an idle machine raises
// most, and naming it by its number hides which device it is.
func gpeName(name string) string {
	if strings.EqualFold(name, "gpe6E") {
		return "ACPI embedded controller (GPE 0x6E)"
	}
	return "ACPI " + strings.ToUpper(name)
}

// depthOf is how deeply the sleep from before to after slept: the system
// counter where it moved, and where it did not, the substate residencies
// beside it, which name the substates the platform tried where it reached
// none. A platform whose counter did not move and which publishes no
// substates still reads never deep, on the counter alone; one whose
// substates cannot be judged either way is unmeasured rather than never
// deep.
func depthOf(before, after Snapshot, asleep time.Duration) (sleep.Depth, bool) {
	share, measured := deepShare(before.Residency, after.Residency, asleep)
	if measured && share > 0 {
		return sleep.Measured(share), true
	}
	if noIdleDriver(before.Idle, after.Idle) {
		return sleep.NoIdleDriver(), true
	}
	if depth, judged := substateDepth(before.Substates, after.Substates, asleep); judged {
		return depth, true
	}
	if measured && !substateCounters(before.Substates, after.Substates) {
		return sleep.Measured(0), true
	}
	return sleep.Unmeasured(), false
}

// noIdleDriver is whether neither snapshot's kernel had an idle driver for
// its CPUs: with none, a core never leaves hlt, so the package cannot reach
// a deep state however long the machine sleeps and the sleep is not one the
// platform failed to go deep in. An idle driver that appeared or went away
// across the sleep judges nothing, and so does a machine that publishes no
// cpuidle state at all.
func noIdleDriver(before, after *Idle) bool {
	return before != nil && after != nil && before.Driver == "none" && after.Driver == "none"
}

// substateCounters is whether the platform publishes substate residencies in
// both snapshots, without which its substates judge nothing.
func substateCounters(before, after *Substates) bool {
	return before != nil && after != nil && len(before.Residency) > 0 && len(after.Residency) > 0
}

// substateDepth is how deeply the sleep slept, judged by the substates the
// platform publishes: the share of it they moved over, or, where they all
// stayed where they were, the never-deep verdict naming them.
func substateDepth(before, after *Substates, asleep time.Duration) (sleep.Depth, bool) {
	if !substateCounters(before, after) || len(before.Residency) != len(after.Residency) {
		return sleep.Depth{}, false
	}
	var moved uint64
	for name, micros := range after.Residency {
		was, ok := before.Residency[name]
		if !ok || micros < was {
			return sleep.Depth{}, false
		}
		moved += micros - was
	}
	if moved == 0 {
		return sleep.NeverDeep(slices.Sorted(maps.Keys(after.Residency))...), true
	}
	return sleep.Measured(min(float64(moved)/float64(asleep.Microseconds()), 1)), true
}

func deepShare(before, after *Residency, asleep time.Duration) (float64, bool) {
	if before == nil || after == nil || before.Counter != after.Counter || after.Micros < before.Micros {
		return 0, false
	}
	share := float64(after.Micros-before.Micros) / float64(asleep.Microseconds())
	return min(share, 1), true
}

func drainMilliwatts(microwattHours uint64, asleep time.Duration) uint64 {
	return microwattHours * uint64(time.Hour/time.Millisecond) / intconv.Must[uint64](asleep.Milliseconds()) / 1000
}

func blockers(before, after Snapshot) []string {
	if before.S0ixBlocks != nil {
		return risen(before.S0ixBlocks, after.S0ixBlocks)
	}
	return failedSince(before.S0ixFailures, after.S0ixFailures)
}

func failedSince(before, after []S0ixFailure) []string {
	if before == nil {
		return nil
	}
	fresh := after
	if n := len(before); n > 0 {
		last := before[n-1].Seq
		i := slices.IndexFunc(after, func(f S0ixFailure) bool { return f.Seq > last })
		if i < 0 {
			return nil
		}
		fresh = after[i:]
	}
	counts := map[string]uint64{}
	for _, f := range fresh {
		for _, b := range f.Blockers {
			counts[b]++
		}
	}
	return risen(map[string]uint64{}, counts)
}

func risen(before, after map[string]uint64) []string {
	if before == nil {
		return nil
	}
	type fired struct {
		name  string
		times uint64
	}
	var all []fired
	for name, n := range after {
		if prev := before[name]; n > prev {
			all = append(all, fired{name, n - prev})
		}
	}
	slices.SortFunc(all, func(a, b fired) int {
		return cmp.Or(cmp.Compare(b.times, a.times), cmp.Compare(a.name, b.name))
	})
	var names []string
	for _, f := range all {
		names = append(names, f.name)
	}
	return names
}
