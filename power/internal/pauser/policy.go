// Package pauser runs lys-power's pausing of chosen units on battery:
// the pure decision of which units to pause and resume, the record of
// what it paused that survives a restart, and the systemd managers it
// freezes, thaws, stops and starts them through.
package pauser

import (
	"slices"

	"github.com/stubbedev/lys/power/internal/supply"
	"github.com/stubbedev/lys/power/pause"
)

type Plan struct {
	Pause  []pause.Unit
	Resume []pause.Unit
}

// held are the picks that stay paused from source: all of them on
// battery, unless the user resumed them since the unplug, else none.
func (s stored) held(source supply.Source) []pause.Unit {
	if source != supply.OnBattery || s.Resumed {
		return nil
	}
	return s.Picks
}

// Decide resumes the paused units no longer held and pauses the running
// held ones not paused yet.
func Decide(held, paused []pause.Unit, running map[pause.Unit]bool) Plan {
	var p Plan
	for _, u := range paused {
		if !slices.Contains(held, u) {
			p.Resume = append(p.Resume, u)
		}
	}
	for _, u := range held {
		if running[u] && !slices.Contains(paused, u) {
			p.Pause = append(p.Pause, u)
		}
	}
	return p
}

// Candidates are the held units not paused yet, whose running state
// Decide needs.
func Candidates(held, paused []pause.Unit) []pause.Unit {
	var out []pause.Unit
	for _, u := range held {
		if !slices.Contains(paused, u) {
			out = append(out, u)
		}
	}
	return out
}
