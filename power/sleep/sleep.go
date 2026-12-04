// Package sleep is lys-power's report on each sleep the system took: how
// much of it was spent in the platform's deepest idle state, the battery it
// drained, the devices that kept it shallow and those that woke it, how long
// it then hibernated, and the system-bus contract that publishes the last few reports as the Sleeps
// property of dev.stubbe.lys.Sleep1, with its PropertiesChanged.
package sleep

import (
	"fmt"
	"math"
	"slices"
	"time"

	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
)

const (
	ServiceName = "dev.stubbe.lys.Sleep1"
	ServicePath = dbus.ObjectPath("/dev/stubbe/lys/Sleep")
	Interface   = "dev.stubbe.lys.Sleep1"
	Property    = "Sleeps"
)

const (
	// MinSleep is the shortest sleep judged: below it the battery's energy
	// counter and the residency counter are too coarse to say anything.
	MinSleep = 10 * time.Minute
	// DeepShare is the least share of a sleep spent in the deepest idle
	// state that counts as deep.
	DeepShare = 0.9
	// Kept is how many reports lys-power keeps.
	Kept = 10
)

// DepthKind is the verdict a sleep's deepest-state residency counter gives
// on it.
type DepthKind uint8

// The kinds: DepthUnmeasured where the counter could not be read, and
// otherwise how much of the sleep it moved over. DepthNeverDeep is a sleep
// the counter did not move for at all: the platform stayed out of its
// deepest state for the whole of it.
const (
	DepthUnmeasured DepthKind = iota
	DepthNeverDeep
	DepthShallow
	DepthDeep
	DepthNoIdleDriver
)

var depthNames = [...]string{DepthUnmeasured: "unmeasured", DepthNeverDeep: "never deep", DepthShallow: "shallow", DepthDeep: "deep", DepthNoIdleDriver: "no idle driver"}

func (k DepthKind) String() string {
	if int(k) >= len(depthNames) {
		return fmt.Sprintf("DepthKind(%d)", uint8(k))
	}
	return depthNames[k]
}

// Depth is how deeply a sleep slept: its kind and, for a measured sleep,
// the share of it the counter moved. A never-deep sleep also names the
// substates the platform tried, where its substate residencies were read.
// Its zero value is a sleep the counter could not measure.
type Depth struct {
	kind      DepthKind
	share     float64
	substates []string
}

// Unmeasured is the depth of a sleep whose residency counter could not be
// read: none on the platform, one that started over, or a sleep too short
// to judge.
func Unmeasured() Depth { return Depth{} }

// Measured is the depth of a sleep whose counter moved share of it, which
// decides its kind: never deep where it did not move at all, shallow below
// DeepShare and deep from it up.
func Measured(share float64) Depth {
	s := min(max(share, 0), 1)
	switch {
	case s >= DeepShare:
		return Depth{kind: DepthDeep, share: s}
	case s > 0:
		return Depth{kind: DepthShallow, share: s}
	}
	return Depth{kind: DepthNeverDeep}
}

// NeverDeep is the depth of a sleep the platform stayed out of every deep
// substate during, substates naming those it publishes and reached none
// of. It is measured, its share zero, and a platform that names none reads
// as Measured(0) gives it.
func NeverDeep(substates ...string) Depth {
	slices.Sort(substates)
	return Depth{kind: DepthNeverDeep, substates: orNil(slices.Clone(substates))}
}

// NoIdleDriver is the depth of a sleep on a machine whose CPUs have no idle
// driver: they never enter a state deeper than hlt, so the package cannot
// reach a deep state and the platform can never enter S0ix. That is not a
// platform that tried and failed, and it is not an unmeasured sleep either:
// nothing can go deep until an idle driver registers, which is a firmware
// setting rather than anything a sleep can change.
func NoIdleDriver() Depth { return Depth{kind: DepthNoIdleDriver} }

// Kind is the depth's verdict.
func (d Depth) Kind() DepthKind { return d.kind }

// Share is the share of the sleep spent in the deepest state, and whether
// the sleep was measured at all: a machine with no idle driver has no share
// to give, since nothing could have gone deep however long it slept.
func (d Depth) Share() (float64, bool) {
	return d.share, d.kind != DepthUnmeasured && d.kind != DepthNoIdleDriver
}

// Substates are the deep substates the platform tried during a never-deep
// sleep and reached none of, and none where it names none: the system
// counter said the sleep stayed out of a deep state without saying which
// substates it could have been in.
func (d Depth) Substates() []string { return d.substates }

// TriedDeep reports whether the platform could have entered a deep state
// during the sleep: every measured sleep did try, whether it got there or
// not, and a sleep nobody measured or one whose CPUs have no idle driver
// did not, so nothing kept it out of a state it could not reach.
func (d Depth) TriedDeep() bool {
	switch d.kind {
	case DepthNeverDeep, DepthShallow, DepthDeep:
		return true
	}
	return false
}

func (d Depth) String() string { return d.kind.String() }

// ParseDepth reads a depth as String names it, at share of the sleep in the
// deepest state and, for a never-deep sleep, of substates naming those the
// platform tried.
func ParseDepth(name string, share float64, substates []string) (Depth, error) {
	if name == DepthUnmeasured.String() {
		if len(substates) > 0 {
			return Depth{}, fmt.Errorf("an unmeasured sleep names the substates %v", substates)
		}
		return Unmeasured(), nil
	}
	for _, k := range []DepthKind{DepthNeverDeep, DepthShallow, DepthDeep, DepthNoIdleDriver} {
		if name != k.String() {
			continue
		}
		if k == DepthNoIdleDriver {
			return NoIdleDriver(), nil
		}
		d := Measured(share)
		if k == DepthNeverDeep {
			if d.kind != DepthNeverDeep {
				return Depth{}, fmt.Errorf("a sleep of %q depth moved %v of it", name, share)
			}
			return NeverDeep(substates...), nil
		}
		if len(substates) > 0 {
			return Depth{}, fmt.Errorf("a %q sleep names the substates %v", name, substates)
		}
		return d, nil
	}
	return Depth{}, fmt.Errorf("sleep depth %q: want unmeasured, never deep, shallow or deep", name)
}

// WakeKind is the verdict on what woke a sleep.
type WakeKind uint8

// The kinds: WakeUnread where the wakeup counts were not read, WakeUnnamed
// where they read and no source's count rose, WakeNamed where sources rose,
// and WakeUnaccounted where none rose while the platform never entered its
// deepest state: the machine woke and no counted source explains it.
const (
	WakeUnread WakeKind = iota
	WakeUnnamed
	WakeNamed
	WakeUnaccounted
)

var wakeNames = [...]string{WakeUnread: "unread", WakeUnnamed: "unnamed", WakeNamed: "named", WakeUnaccounted: "unaccounted"}

func (k WakeKind) String() string {
	if int(k) >= len(wakeNames) {
		return fmt.Sprintf("WakeKind(%d)", uint8(k))
	}
	return wakeNames[k]
}

// Wake is what woke a sleep: the wakeup sources whose counts rose during it
// and, where none did, whether that leaves the wake accounted for. Its zero
// value is a sleep whose wakeup counts were not read, which claims nothing.
type Wake struct {
	kind    WakeKind
	sources []string
}

// Woken is a wake of sources, the wakeup sources whose counts rose during
// the sleep, most first; none of them is the unnamed wake.
func Woken(sources ...string) Wake {
	if len(sources) == 0 {
		return Unnamed()
	}
	return Wake{kind: WakeNamed, sources: slices.Clone(sources)}
}

// Unnamed is a wake whose counts were read and no source's rose, which
// names no source and claims no other.
func Unnamed() Wake { return Wake{kind: WakeUnnamed} }

// Unaccounted is a wake that no counted source explains, because none rose
// while the platform never entered its deepest state: what a GPE storm
// leaves behind.
func Unaccounted() Wake { return Wake{kind: WakeUnaccounted} }

// Kind is the wake's verdict.
func (w Wake) Kind() WakeKind { return w.kind }

// Sources are the wakeup sources whose counts rose during the sleep, most
// first.
func (w Wake) Sources() []string { return w.sources }

func (w Wake) String() string { return w.kind.String() }

func parseWake(name string, sources []string) (Wake, error) {
	if name == "" {
		if len(sources) == 0 {
			return Wake{}, nil
		}
		return Woken(sources...), nil
	}
	for _, k := range []WakeKind{WakeUnread, WakeUnnamed, WakeNamed, WakeUnaccounted} {
		if name != k.String() {
			continue
		}
		switch {
		case k == WakeNamed && len(sources) == 0:
			return Wake{}, fmt.Errorf("a sleep reads %q and names no source", name)
		case k == WakeNamed:
			return Woken(sources...), nil
		case len(sources) > 0:
			return Wake{}, fmt.Errorf("a sleep woken by %v reads %q", sources, name)
		}
		return Wake{kind: k}, nil
	}
	return Wake{}, fmt.Errorf("sleep wake %q: want unread, unnamed, named or unaccounted", name)
}

// Drain is the battery power a sleep drew, when it is known: the sleep
// started and ended on battery, long enough to measure.
type Drain struct {
	milliwatts uint64
	known      bool
}

// Drew is a known drain.
func Drew(milliwatts uint64) Drain { return Drain{milliwatts: milliwatts, known: true} }

// Milliwatts is the drain, and whether it is known.
func (d Drain) Milliwatts() (uint64, bool) { return d.milliwatts, d.known }

// Report is one sleep, from Slept until Woke, when the system woke or
// went on to hibernate. Depth is how deeply it slept, Blockers the elements
// that kept the platform out of its deepest state during it, Wake what woke
// it or, where nothing counted did, that no source accounts for it.
// Hibernated is how long the system then stayed hibernated, none after a
// sleep that woke.
type Report struct {
	Slept      time.Time
	Woke       time.Time
	Depth      Depth
	Drain      Drain
	Blockers   []string
	Wake       Wake
	Hibernated time.Duration
}

// Asleep is how long the sleep lasted, the hibernation after it left out.
func (r Report) Asleep() time.Duration { return r.Woke.Sub(r.Slept) }

// Drained is the drain of a sleep worth telling the user about: one that
// drew on the battery without reaching the deepest state, whether it tried
// and stayed shallow or could never go deep at all.
func (r Report) Drained() (milliwatts uint64, ok bool) {
	mw, known := r.Drain.Milliwatts()
	share, measured := r.Depth.Share()
	return mw, known && (r.Depth.Kind() == DepthNoIdleDriver || (measured && share < DeepShare))
}

// Wire is a report as it travels on the bus and is kept on disk, its
// times in microseconds.
type Wire struct {
	Slept           int64
	Woke            int64
	Depth           string
	DeepShare       float64
	Substates       []string
	DrainMilliwatts uint64
	DrainKnown      bool
	Blockers        []string
	WokenBy         []string
	Hibernated      int64
	Wake            string
}

// ToWire is r on the wire.
func ToWire(r Report) Wire {
	mw, known := r.Drain.Milliwatts()
	share, _ := r.Depth.Share()
	return Wire{
		Slept: r.Slept.UnixMicro(), Woke: r.Woke.UnixMicro(), Depth: r.Depth.String(), DeepShare: share,
		Substates:       nonNil(r.Depth.Substates()),
		DrainMilliwatts: mw, DrainKnown: known, Blockers: nonNil(r.Blockers), WokenBy: nonNil(r.Wake.Sources()),
		Hibernated: r.Hibernated.Microseconds(), Wake: r.Wake.Kind().String(),
	}
}

// FromWire reads a report off the wire.
func FromWire(w Wire) (Report, error) {
	depth, err := ParseDepth(w.Depth, w.DeepShare, w.Substates)
	if err != nil {
		return Report{}, err
	}
	wake, err := parseWake(w.Wake, w.WokenBy)
	if err != nil {
		return Report{}, err
	}
	slept, woke := time.UnixMicro(w.Slept).UTC(), time.UnixMicro(w.Woke).UTC()
	if woke.Before(slept) {
		return Report{}, fmt.Errorf("sleep woke at %s before it slept at %s", woke, slept)
	}
	if w.DeepShare < 0 || w.DeepShare > 1 {
		return Report{}, fmt.Errorf("sleep from %s: deep share %v is not between 0 and 1", slept, w.DeepShare)
	}
	if !w.DrainKnown && w.DrainMilliwatts != 0 {
		return Report{}, fmt.Errorf("sleep from %s: a drain of %d mW marked unknown", slept, w.DrainMilliwatts)
	}
	if w.Hibernated < 0 || w.Hibernated > time.Duration(math.MaxInt64).Microseconds() {
		return Report{}, fmt.Errorf("sleep from %s: hibernated for %d µs, not a duration", slept, w.Hibernated)
	}
	r := Report{
		Slept: slept, Woke: woke, Depth: depth, Blockers: orNil(w.Blockers), Wake: wake,
		Hibernated: time.Duration(w.Hibernated) * time.Microsecond,
	}
	if w.DrainKnown {
		r.Drain = Drew(w.DrainMilliwatts)
	}
	return r, nil
}

func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

func orNil(s []string) []string {
	if len(s) == 0 {
		return nil
	}
	return s
}

func toWires(rs []Report) []Wire {
	out := make([]Wire, len(rs))
	for i, r := range rs {
		out[i] = ToWire(r)
	}
	return out
}

func fromWires(ws []Wire) ([]Report, error) {
	out := make([]Report, len(ws))
	for i, w := range ws {
		r, err := FromWire(w)
		if err != nil {
			return nil, err
		}
		out[i] = r
	}
	return out, nil
}
