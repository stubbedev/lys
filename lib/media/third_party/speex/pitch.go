// Copyright (C) 2002-2006 Jean-Marc Valin
//
// Translated to Go from libspeex 1.2.1's ltp.c and nb_celp.c
// and changed for lys in 2026. The licence is in LICENSE.
//
// SPDX-License-Identifier: BSD-3-Clause

package speex

import "math"

// The pitch periods in samples.
const (
	minPitch = 17
	maxPitch = 144
	// pitchBits is how many bits code one of them.
	pitchBits = 7
)

// longTerm is how the part of the excitation that repeats the past is coded.
type longTerm struct {
	// gains is a codebook of the three taps' gains, nil for one tap with the
	// frame's gain, and gainBits how many bits choose its row.
	gains    []int8
	gainBits uint
	// framePitch says that the frame has one pitch for its subframes.
	framePitch bool
}

// pitchPeriod is how the past repeats in a subframe.
type pitchPeriod struct {
	period int
	gain   float32
}

// repeatOne sets each of past's samples from start on to the one a period
// before times the gain.
func repeatOne(past []float32, start int, p pitchPeriod) {
	from := past[start-p.period:]
	for i := range past[start:] {
		past[start+i] = from[i] * p.gain
	}
}

// read reads the taps of a subframe and adds what they take from the past
// before start to out, a subframe's samples of zero. pitch is the frame's, when
// it has one.
func (t *longTerm) read(out, past []float32, start, pitch int, l layer) pitchPeriod {
	if !t.framePitch {
		pitch = minPitch + l.bits.Int(pitchBits)
	}
	const gainColumns = 4
	row := t.gains[l.bits.Int(t.gainBits)*gainColumns:]
	var gain [3]float32
	for i := range gain {
		gain[i] = float32(float32(row[i])/64) + .5
	}
	for i := range gain {
		g, period := gain[2-i], pitch+1-i
		recent := min(len(out), period)
		for j, v := range past[start-period : start-period+recent] {
			out[j] += float32(g * v)
		}
		// Past the period there is nothing yet to repeat but the one before.
		if repeated := min(len(out), period+pitch); repeated > recent {
			from := start - period - pitch
			for j, v := range past[from+recent : from+repeated] {
				out[recent+j] += float32(g * v)
			}
		}
	}
	return pitchPeriod{pitch, singleGain(gain)}
}

// singleGain is the gain of one tap that is like the three.
func singleGain(gain [3]float32) float32 {
	outer := func(g float32) float64 {
		if g > 0 {
			return float64(g)
		}
		return -.5 * float64(g)
	}
	return float32(math.Abs(float64(gain[1])) + outer(gain[0]) + outer(gain[2]))
}

// limit keeps samples within bounds, so that no stream makes them grow until
// they are infinite.
func limit(samples []float32) {
	const most = 32000
	for i, v := range samples {
		if v != v {
			samples[i] = 0
			continue
		}
		samples[i] = max(-most, min(v, most))
	}
}

// better is the pitch of a frame that has best in the subframes so far and p in
// the next one, preferring the shortest of those that are multiples of another.
func (best pitchPeriod) better(p pitchPeriod) pitchPeriod {
	// multiple says that the long period is two to four times the short one.
	multiple := func(short, long int) bool {
		near := func(times int) bool { return abs(times*short-long) <= times }
		return near(2) || near(3) || near(4)
	}
	gain, bestGain := float64(p.gain), float64(best.gain)
	if p.gain > best.gain && !multiple(best.period, p.period) ||
		gain > .6*bestGain && multiple(p.period, best.period) ||
		.67*gain > bestGain && multiple(best.period, p.period) {
		return pitchPeriod{p.period, max(p.gain, best.gain)}
	}
	return best
}

func abs(v int) int { return max(v, -v) }
