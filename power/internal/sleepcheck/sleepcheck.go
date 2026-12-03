// Package sleepcheck judges a sleep from snapshots of the machine, one as
// it goes to sleep, one as it wakes and, when it went on to hibernate,
// those a systemd-sleep hook took as it did and as it suspended again
// after a failed hibernation: the platform's deepest-state residency
// counter, the battery's energy, the kernel's wakeup sources, and the
// platform's S0ix blocker counters or the failed S0ix attempts the kernel
// logged. Assess and Judge are pure; Probe reads the snapshots from sysfs,
// debugfs and the kernel log under injected paths.
package sleepcheck

import (
	"cmp"
	"slices"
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

// Snapshot is the machine at one moment. Residency and Energy are nil
// where the platform has no such counter; Energy is in µWh. Wakeups maps
// each wakeup source to its wakeup count, S0ixBlocks each element the
// platform counts S0ix blocks of to the times it kept the platform out of
// S0ix; S0ixBlocks is nil where the platform keeps no such count. Where it
// does not, S0ixFailures are the failed S0ix attempts the kernel log
// holds, oldest first, nil where the kernel logs none.
type Snapshot struct {
	At           time.Time
	OnBattery    bool
	Residency    *Residency
	Energy       *uint64
	Wakeups      map[string]uint64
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
		Slept:    before.At.UTC().Truncate(time.Microsecond),
		Woke:     after.At.UTC().Truncate(time.Microsecond),
		Blockers: blockers(before, after),
	}
	asleep := r.Asleep()
	if asleep < sleep.MinSleep {
		return r
	}
	if share, ok := deepShare(before.Residency, after.Residency, asleep); ok {
		r.Depth = sleep.Measured(share)
	}
	r.Wake = wake(before.Wakeups, after.Wakeups, r.Depth)
	if before.OnBattery && after.OnBattery && before.Energy != nil && after.Energy != nil && *after.Energy <= *before.Energy {
		r.Drain = sleep.Drew(drainMilliwatts(*before.Energy-*after.Energy, asleep))
	}
	return r
}

// wake is what woke the sleep whose wakeup counts went from before to after
// while it slept at depth: the sources whose counts rose, or, where none did
// and the platform never entered its deepest state, that no counted source
// accounts for the wake.
func wake(before, after map[string]uint64, depth sleep.Depth) sleep.Wake {
	if before == nil {
		return sleep.Wake{}
	}
	if sources := risen(before, after); len(sources) > 0 {
		return sleep.Woken(sources...)
	}
	if depth.Kind() == sleep.DepthNeverDeep {
		return sleep.Unaccounted()
	}
	return sleep.Unnamed()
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
