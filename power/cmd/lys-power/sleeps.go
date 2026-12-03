package main

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/stubbedev/lys/power/sleep"
)

func appendSleeps(out []byte, reports []sleep.Report, err error, loc *time.Location) []byte {
	switch {
	case err != nil:
		return fmt.Appendf(out, "sleeps:      %v\n", err)
	case len(reports) == 0:
		return fmt.Appendf(out, "sleeps:      none measured yet\n")
	}
	out = fmt.Appendf(out, "sleeps:      the last %d, newest first\n", len(reports))
	for _, r := range slices.Backward(reports) {
		out = appendSleep(out, r, loc)
	}
	return out
}

func appendSleep(out []byte, r sleep.Report, loc *time.Location) []byte {
	depth := r.Depth.String()
	switch r.Depth.Kind() {
	case sleep.DepthDeep, sleep.DepthShallow:
		share, _ := r.Depth.Share()
		depth = fmt.Sprintf("%s, %.0f%% in the deepest state", depth, math.Floor(share*100))
	case sleep.DepthNeverDeep:
		depth = fmt.Sprintf("%s, %s", depth, neverDeep(r.Depth))
	case sleep.DepthNoIdleDriver:
		depth = fmt.Sprintf("%s: the CPUs have no idle state deeper than hlt, so nothing can go deep until one registers", depth)
	}
	out = fmt.Appendf(out, "  %s for %s: %s", r.Slept.In(loc).Format("2006-01-02 15:04"), r.Asleep().Round(time.Minute), depth)
	if mw, ok := r.Drain.Milliwatts(); ok {
		out = fmt.Appendf(out, ", drew %d mW", mw)
	}
	if r.Hibernated > 0 {
		out = fmt.Appendf(out, ", then hibernated for %s", r.Hibernated.Round(time.Minute))
	}
	out = append(out, '\n')
	if len(r.Blockers) > 0 {
		out = fmt.Appendf(out, "    kept shallow by %s\n", strings.Join(r.Blockers, ", "))
	}
	switch r.Wake.Kind() {
	case sleep.WakeNamed:
		out = fmt.Appendf(out, "    woken by %s\n", strings.Join(r.Wake.Sources(), ", "))
	case sleep.WakeUnaccounted:
		out = fmt.Appendf(out, "    woke with no accounted source\n")
	}
	return out
}

// neverDeep is how a sleep the platform never entered a deep state during
// says so: naming the substates it tried where its substate residencies
// were read, and none where the platform publishes no substates.
func neverDeep(d sleep.Depth) string {
	substates := d.Substates()
	if len(substates) == 0 {
		return "the platform never entered the deepest state"
	}
	return fmt.Sprintf("it tried %s and reached none", strings.Join(substates, ", "))
}
