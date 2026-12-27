// Common code between Nellymoser encoder and decoder
// Copyright (c) 2007 a840bda5870ba11f19698ff6eb9581dfb0f95fa5,
//                    539459aeb7d425140b62a3ec7dbf6dc8e408a306, and
//                    520e17cd55896441042b14df2566a6eb610ed444
// Copyright (c) 2007 Loic Minier <lool at dooz.org>
//                    Benjamin Larsson
//
// Permission is hereby granted, free of charge, to any person obtaining a
// copy of this software and associated documentation files (the "Software"),
// to deal in the Software without restriction, including without limitation
// the rights to use, copy, modify, merge, publish, distribute, sublicense,
// and/or sell copies of the Software, and to permit persons to whom the
// Software is furnished to do so, subject to the following conditions:
//
// The above copyright notice and this permission notice shall be included in
// all copies or substantial portions of the Software.
//
// THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
// IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
// FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL
// THE AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
// LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING
// FROM, OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER
// DEALINGS IN THE SOFTWARE.
//
// Translated to Go and changed for lys in 2026.
//
// SPDX-License-Identifier: MIT

package nellymoser

import "math/bits"

const (
	// widthLimit is the most bits a coefficient is coded in.
	widthLimit = 6
	stepFactor = 4228
	stepShift  = 19
	// tries bounds the search for the offset that spends detailBits.
	tries = 19
)

// allocate is how many bits each coefficient of a half is coded in, by its
// power over an offset that makes them detailBits together, which is never
// exceeded. The offset is searched for as the encoder does, in its 16 and
// 32-bit arithmetic, overflow included.
func allocate(powers *[coefficients]int32) (widths [coefficients]int) {
	peak := max(0, powers[0])
	for _, p := range powers {
		peak = max(peak, p)
	}
	_, room := normalize(peak)
	shift := room - 16
	var levels [coefficients]int16
	sum := int32(0)
	for i, p := range powers {
		l := int16(shifted(p, shift)) //nolint:gosec // wraps as the encoder's does
		levels[i] = int16(3 * int32(l) >> 2)
		sum += int32(levels[i])
	}

	shift += 11
	sum, room = normalize(sum - detailBits<<shift)
	offset := shifted(stepFactor*(sum>>16)>>15, 31-stepShift-room)

	spent := spend(&levels, shift, offset)
	if spent != detailBits {
		offset, spent = search(&levels, shift, offset, spent)
	}
	for i, l := range levels {
		widths[i] = width(l, shift, offset)
	}
	if spent <= detailBits {
		return widths
	}
	left := detailBits
	for i, w := range widths {
		widths[i] = min(w, left)
		left -= widths[i]
	}
	return widths
}

// search is the offset nearest offset whose widths come to detailBits, or
// the nearest to it the tries find, and what they come to.
func search(levels *[coefficients]int16, shift int, offset int32, spent int) (int32, int) {
	step, doubled := int32(spent-detailBits), 0 //nolint:gosec // a few hundred bits
	for ; max(step, -step) <= 1<<14-1; doubled++ {
		step *= 2
	}
	step = shifted(step*stepFactor>>15, shift-(stepShift+doubled-15))

	last, lastSpent, try := offset, spent, 1
	for ; try <= tries; try++ {
		last, lastSpent = offset, spent
		offset += step
		spent = spend(levels, shift, offset)
		if (spent-detailBits)*(lastSpent-detailBits) <= 0 {
			break
		}
	}
	high, highSpent, low, lowSpent := last, lastSpent, offset, spent
	if spent > detailBits {
		high, highSpent, low, lowSpent = offset, spent, last, lastSpent
	}
	for ; spent != detailBits && try <= tries; try++ {
		middle := (high + low) >> 1
		spent = spend(levels, shift, middle)
		if spent > detailBits {
			high, highSpent = middle, spent
		} else {
			low, lowSpent = middle, spent
		}
	}
	if max(highSpent-detailBits, detailBits-highSpent) >= max(lowSpent-detailBits, detailBits-lowSpent) {
		return low, lowSpent
	}
	return high, highSpent
}

// spend is how many bits the widths at offset come to.
func spend(levels *[coefficients]int16, shift int, offset int32) (total int) {
	for _, l := range levels {
		total += width(l, shift, offset)
	}
	return total
}

func width(level int16, shift int, offset int32) int {
	w := (int32(level)-int32(int16(offset)))>>(shift-1) + 1 //nolint:gosec // wraps as the encoder's does
	return int(min(max(w>>1, 0), widthLimit))
}

// normalize shifts v up until its highest bit is bit 30, by room bits.
func normalize(v int32) (normal int32, room int) {
	if v == 0 {
		return 0, 31
	}
	room = 31 - bits.Len32(uint32(max(v, -v))) //nolint:gosec // not negative
	return v << room, room
}

// shifted is v shifted up by n bits, or down for one below zero.
func shifted(v int32, n int) int32 {
	if n > 0 {
		return v << n
	}
	return v >> -n
}
