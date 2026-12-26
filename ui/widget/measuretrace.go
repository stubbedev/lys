package widget

import (
	"cmp"
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/stubbedev/lys/lib/debug"
	"github.com/stubbedev/lys/lib/render"
)

var trace = struct {
	mu                        sync.Mutex
	measureMisses, styleBumps map[string]int
	boundsDamage              map[wholeDamage]int
}{measureMisses: map[string]int{}, styleBumps: map[string]int{}, boundsDamage: map[wholeDamage]int{}}

// wholeDamage is a widget that owed its whole bounds, w by h, and why.
type wholeDamage struct {
	w, h   int
	widget string
	why    string
}

func (d wholeDamage) String() string { return fmt.Sprintf("%dx%d %s %s", d.w, d.h, d.widget, d.why) }

func (d wholeDamage) compare(other wholeDamage) int {
	return cmp.Or(
		cmp.Compare(other.w*other.h, d.w*d.h),
		cmp.Compare(d.w, other.w),
		cmp.Compare(d.widget, other.widget),
		cmp.Compare(d.why, other.why),
	)
}

// noteMeasureMiss records why n's measure along axis at forSize missed
// its cache.
func noteMeasureMiss(n *node, axis Axis, forSize int) {
	var reason string
	switch {
	case !n.measureFresh:
		reason = "uncached"
	case n.measureDirty:
		reason = "dirty"
	case n.styleDirty:
		reason = "style"
	case n.styleSeen != styleGen.Load():
		reason = "stylegen"
	case n.subStyle:
		reason = "substyle"
	default:
		var seen []string
		for _, e := range n.measures {
			if e.ok {
				seen = append(seen, fmt.Sprintf("%v@%d", e.axis, e.forSize))
			}
		}
		reason = fmt.Sprintf("new size (%v@%d, cached %s)", axis, forSize, strings.Join(seen, " | "))
	}
	kind := "unparented"
	if n.self != nil {
		kind = fmt.Sprintf("%T", n.self)
	}
	trace.mu.Lock()
	defer trace.mu.Unlock()
	trace.measureMisses[reason+" "+kind]++
}

// MeasureMissReport returns the measure-cache misses since the last
// call, most frequent first ("12 uncached *widget.Box, ..."), and clears
// them; "" when there were none or the build lacks the lysdebug tag.
// The app logs it per frame under LYS_DEBUG=measure.
func MeasureMissReport() string {
	if !debug.Enabled {
		return ""
	}
	trace.mu.Lock()
	defer trace.mu.Unlock()
	measureMisses := trace.measureMisses
	if len(measureMisses) == 0 {
		return ""
	}
	keys := slices.SortedFunc(maps.Keys(measureMisses), func(a, b string) int {
		if d := measureMisses[b] - measureMisses[a]; d != 0 {
			return d
		}
		return strings.Compare(a, b)
	})
	parts := make([]string, 0, min(len(keys), 12))
	for _, k := range keys[:min(len(keys), 12)] {
		parts = append(parts, fmt.Sprintf("%d %s", measureMisses[k], k))
	}
	clear(measureMisses)
	return strings.Join(parts, ", ")
}

// damageReasons is why n would owe its whole bounds now, read before
// takeDamage clears the marks.
func damageReasons(n *node) string {
	if n == nil {
		return ""
	}
	var why []string
	if n.invalid {
		why = append(why, "invalid")
	}
	if n.subInvalid {
		why = append(why, "descendant")
	}
	if n.themeSeen != themeGen.Load() {
		why = append(why, "theme")
	}
	if n.styleDmg != styleGen.Load() {
		why = append(why, "stylegen")
	}
	if n.paintScale != scaleGen.Load() {
		why = append(why, "scale")
	}
	return strings.Join(why, "+")
}

// stampStyleGen stamps every widget's style stale and owes the repaint
// on the calling loop; why names the change in the LYS_DEBUG=damage
// report. Each tree restyles whole at its next layout
// (treeState.settleStyles), and what the restyle changes relayouts and
// repaints.
func stampStyleGen(why string) { stampGen(styleGen, why) }

func stampGen(gen *atomic.Uint64, why string) {
	gen.Add(1)
	markDamage()
	if debug.Enabled {
		trace.mu.Lock()
		trace.styleBumps[why]++
		trace.mu.Unlock()
	}
}

// noteDamage records that w owed its whole bounds this frame, and why.
func noteDamage(w Widget, bounds render.Rect, why string) {
	key := wholeDamage{w: bounds.W, h: bounds.H, widget: fmt.Sprintf("%T", w), why: why}
	trace.mu.Lock()
	defer trace.mu.Unlock()
	trace.boundsDamage[key]++
}

// DamageReport returns the widgets that owed their whole bounds since
// the last call, largest first ("1920x1080 *widget.Box invalid, ..."),
// and clears them; "" when there were none or the build lacks the
// lysdebug tag. The app logs it per frame under LYS_DEBUG=damage.
func DamageReport() string {
	if !debug.Enabled {
		return ""
	}
	trace.mu.Lock()
	defer trace.mu.Unlock()
	boundsDamage, styleBumps := trace.boundsDamage, trace.styleBumps
	if len(boundsDamage) == 0 && len(styleBumps) == 0 {
		return ""
	}
	keys := slices.SortedFunc(maps.Keys(boundsDamage), wholeDamage.compare)
	parts := make([]string, 0, min(len(keys), 8))
	for _, k := range keys[:min(len(keys), 8)] {
		part := k.String()
		if c := boundsDamage[k]; c > 1 {
			part = fmt.Sprintf("%s (x%d)", part, c)
		}
		parts = append(parts, part)
	}
	clear(boundsDamage)
	if len(styleBumps) > 0 {
		bumps := make([]string, 0, len(styleBumps))
		for _, k := range slices.Sorted(maps.Keys(styleBumps)) {
			bumps = append(bumps, fmt.Sprintf("%s (x%d)", k, styleBumps[k]))
		}
		clear(styleBumps)
		parts = append(parts, "stylegen bumped by: "+strings.Join(bumps, ", "))
	}
	return strings.Join(parts, ", ")
}
