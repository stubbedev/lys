// API for creating VLC trees
// Copyright (c) 2000, 2001 Fabrice Bellard
// Copyright (c) 2002-2004 Michael Niedermayer <michaelni@gmx.at>
// Copyright (c) 2010 Loren Merritt
//
// This file is part of FFmpeg.
//
// FFmpeg is free software; you can redistribute it and/or
// modify it under the terms of the GNU Lesser General Public
// License as published by the Free Software Foundation; either
// version 2.1 of the License, or (at your option) any later version.
//
// FFmpeg is distributed in the hope that it will be useful,
// but WITHOUT ANY WARRANTY; without even the implied warranty of
// MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE.  See the GNU
// Lesser General Public License for more details.
//
// You should have received a copy of the GNU Lesser General Public
// License along with FFmpeg; if not, write to the Free Software
// Foundation, Inc., 51 Franklin Street, Fifth Floor, Boston, MA 02110-1301 USA
//
// Translated from vlc.c, rl.c, get_bits.h and msmpeg4dec.c to Go and
// changed for lys in 2026.
//
// SPDX-License-Identifier: LGPL-2.1-or-later

package msmpeg4

import (
	"sync"

	"github.com/stubbedev/lys/lib/media/internal/msb"
)

// code is one variable-length code: its bits, and how many there are.
type code struct {
	bits uint32
	size uint8
}

// sizedCode is a symbol and the length of its code, in a set whose codes
// are consecutive.
type sizedCode struct{ symbol, size uint8 }

const (
	// codeWindow is the bits a code is looked up in, more than the longest
	// has.
	codeWindow = 32
	// lookupBits is the most bits one lookup of a code takes.
	lookupBits = 9
	// noCode is what bits that are no code of a set read as.
	noCode = -1
)

// entry is what the bits of a lookup stand for: a value and the bits its
// code has of them, or where a size is negative the start of the table the
// next so many bits are looked up in. The zero entry is no code.
type entry struct {
	value int16
	size  int8
}

// vlc decodes a set of codes in lookups of at most lookupBits.
type vlc []entry

// valued is a code from the top of its word, and what it stands for.
type valued struct {
	bits  uint32
	size  uint
	value int16
}

func newVLC(codes []code) vlc {
	set := make([]valued, 0, len(codes))
	for i, c := range codes {
		if c.size > 0 {
			set = append(set, valued{c.bits << (codeWindow - uint(c.size)), uint(c.size), int16(i)})
		}
	}
	return valuedVLC(set)
}

// consecutiveVLC makes the table of codes that count upwards, sizes long.
func consecutiveVLC(n int, at func(i int) (value int16, size uint8)) vlc {
	set := make([]valued, n)
	next := uint32(0)
	for i := range set {
		value, size := at(i)
		set[i] = valued{next, uint(size), value}
		next += 1 << (codeWindow - uint(size))
	}
	return valuedVLC(set)
}

func sizedVLC(codes []sizedCode) vlc {
	return consecutiveVLC(len(codes), func(i int) (int16, uint8) { return int16(codes[i].symbol), codes[i].size })
}

func valuedVLC(set []valued) vlc {
	var t vlc
	t.add(set, lookupBits)
	return t
}

// add appends the table that looks set up by bits, with those behind it,
// and returns where it starts.
func (t *vlc) add(set []valued, bits uint) int16 {
	start := len(*t)
	*t = append(*t, make(vlc, 1<<bits)...)
	longer := make([][]valued, 1<<bits)
	for _, c := range set {
		at := c.bits >> (codeWindow - bits)
		if c.size > bits {
			longer[at] = append(longer[at], valued{c.bits << bits, c.size - bits, c.value})
			continue
		}
		for i := range uint32(1) << (bits - c.size) {
			(*t)[start+int(at+i)] = entry{c.value, int8(c.size)}
		}
	}
	for at, rest := range longer {
		if rest == nil {
			continue
		}
		longest := uint(0)
		for _, c := range rest {
			longest = max(longest, c.size)
		}
		longest = min(longest, lookupBits)
		next := t.add(rest, longest)
		(*t)[start+at] = entry{next, -int8(longest)}
	}
	return int16(start)
}

// read consumes a code and returns what it stands for, or noCode.
func (t vlc) read(r *msb.Reader) int {
	w := uint32(r.Peek(codeWindow))
	e, taken, bits := t[w>>(codeWindow-lookupBits)], uint(0), uint(lookupBits)
	for e.size < 0 {
		w <<= bits
		taken += bits
		bits = uint(-e.size)
		e = t[int(e.value)+int(w>>(codeWindow-bits))]
	}
	if e.size == 0 {
		return noCode
	}
	r.Skip(taken + uint(e.size))
	return int(e.value)
}

// ternary reads a number up to 2.
func ternary(r *msb.Reader) int {
	if !r.Flag() {
		return 0
	}
	return r.Int(1) + 1
}

// A coefficient's run counts itself, and lastRun more where it is the last
// of its block.
const (
	lastRun     = 192
	maxLevel    = 64
	maxRun      = 64
	runMask     = maxRun - 1
	lastRunBits = 7
)

// acEntry is entry for a coefficient: its level and run. A level of 0 is
// the escape, or with a size of 0 no code.
type acEntry struct {
	level int16
	run   uint8
	size  int8
}

// acSet is a set of codes for coefficients, and for its escapes the highest
// level by run and the highest run by level, each for the coefficients
// before the last and for the last.
type acSet struct {
	codes     []acEntry
	topLevels [2][maxRun + 1]uint8
	topRuns   [2][maxLevel + 1]uint8
}

func newACSet(codes []code, runs, levels []uint8, last int) *acSet {
	s := &acSet{}
	for i, run := range runs {
		k := 0
		if i >= last {
			k = 1
		}
		s.topLevels[k][run] = max(s.topLevels[k][run], levels[i])
		s.topRuns[k][levels[i]] = max(s.topRuns[k][levels[i]], run)
	}
	t := newVLC(codes)
	s.codes = make([]acEntry, len(t))
	for i, e := range t {
		c := acEntry{size: e.size}
		switch {
		case e.size < 0:
			c.level = e.value
		case e.size > 0 && int(e.value) < len(runs):
			c.level, c.run = int16(levels[e.value]), runs[e.value]+1
			if int(e.value) >= last {
				c.run += lastRun
			}
		}
		s.codes[i] = c
	}
	return s
}

// at is the coefficient the bits of w start with, and the bits of its code.
func (s *acSet) at(w uint32) (acEntry, uint) {
	e := s.codes[w>>(codeWindow-lookupBits)]
	if e.size >= 0 {
		return e, uint(e.size)
	}
	e = s.codes[int(e.level)+int(w<<lookupBits>>(codeWindow+int(e.size)))]
	return e, lookupBits + uint(e.size)
}

// tables are the decoding tables of all the codes.
type tables struct {
	interPatterns [len(interPatterns)]vlc
	intraPattern  vlc
	// lumaAC are for the luma of intra blocks, and ac for all others.
	lumaAC, ac [3]*acSet
	dc         [2][2]vlc
	motion     [2]vlc

	oldTypes, oldIntraChroma   vlc
	h263Types, h263IntraChroma vlc
	h263Luma, h263Motion       vlc
	oldDC                      [2]vlc

	x8AC     [2][2][8]vlc
	x8DC     [2][8]vlc
	x8Orient [2][4]vlc
}

var shared struct {
	once   sync.Once
	tables *tables
}

// sharedTables builds the tables on the first decoder's behalf, so a program
// that links the package and decodes none of its codecs pays nothing.
func sharedTables() *tables {
	shared.once.Do(func() { shared.tables = newTables() })
	return shared.tables
}

func newTables() *tables {
	t := &tables{
		intraPattern: newVLC(intraPattern[:]),
		lumaAC: [3]*acSet{
			newACSet(lowMotionLumaCodes[:], lowMotionLumaRuns[:], lowMotionLumaLevels[:], lowMotionLumaLast),
			newACSet(highMotionLumaCodes[:], highMotionLumaRuns[:], highMotionLumaLevels[:], highMotionLumaLast),
			newACSet(midRateLumaCodes[:], midRateLumaRuns[:], midRateLumaLevels[:], midRateLumaLast),
		},
		ac: [3]*acSet{
			newACSet(lowMotionCodes[:], lowMotionRuns[:], lowMotionLevels[:], lowMotionLast),
			newACSet(highMotionCodes[:], highMotionRuns[:], highMotionLevels[:], highMotionLast),
			newACSet(midRateCodes[:], midRateRuns[:], midRateLevels[:], midRateLast),
		},
		oldTypes:        newVLC(oldTypes[:]),
		oldIntraChroma:  newVLC(oldIntraChroma[:]),
		h263Types:       newVLC(h263Types[:]),
		h263IntraChroma: newVLC(h263IntraChroma[:]),
		h263Luma:        newVLC(h263Luma[:]),
		h263Motion:      newVLC(h263Motion[:]),
		oldDC:           [2]vlc{newVLC(complements(mpeg4LumaDC[:])), newVLC(complements(mpeg4ChromaDC[:]))},
	}
	for i := range interPatterns {
		t.interPatterns[i] = newVLC(interPatterns[i][:])
	}
	for i := range t.motion {
		t.dc[i] = [2]vlc{newVLC(dcCodes[i][0][:]), newVLC(dcCodes[i][1][:])}
		t.motion[i] = consecutiveVLC(len(motionSymbols[i]), func(k int) (int16, uint8) {
			return int16(motionSymbols[i][k]), motionSizes[i][k]
		})
	}
	t.addX8()
	return t
}

func (t *tables) addX8() {
	for fine := range t.x8AC {
		for pair := range t.x8AC[fine] {
			for i := range t.x8AC[fine][pair] {
				t.x8AC[fine][pair][i] = sizedVLC(x8ACCodes[fine][pair][i][:])
			}
		}
		for i := range t.x8DC[fine] {
			t.x8DC[fine][i] = sizedVLC(x8DCCodes[fine][i][:])
		}
	}
	for i := range x8CoarseOrients {
		t.x8Orient[0][i] = sizedVLC(x8CoarseOrients[i][:])
	}
	for i := range x8FineOrients {
		t.x8Orient[1][i] = sizedVLC(x8FineOrients[i][:])
	}
}

// complements are codes with all their bits inverted.
func complements(codes []code) []code {
	inverted := make([]code, len(codes))
	for i, c := range codes {
		inverted[i] = code{c.bits ^ (1<<c.size - 1), c.size}
	}
	return inverted
}
