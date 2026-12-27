// SPDX-License-Identifier: LGPL-2.1-or-later

package wma

import "github.com/stubbedev/lys/lib/media/internal/msb"

// lookupRoot is the bits of the first level of a lookup, enough for all but
// the rare codes.
const lookupRoot = 9

// lengthCode is a symbol of a codebook whose codes, in the order of the
// symbols, are the next free ones of their length.
type lengthCode struct {
	symbol uint16
	length uint8
}

// lookupEntry is the value and length of a code or, when more is not zero,
// where the second level of the longer codes that start alike is and how many
// bits index it.
type lookupEntry struct {
	value  uint32
	length uint8
	more   uint8
}

// lookup decodes the codes of a complete codebook.
type lookup struct {
	table []lookupEntry
	// longest is the length of the longest code, at least lookupRoot.
	longest uint
}

// newLookup builds the lookup of codes, lengths bits long, which stand for
// values.
func newLookup(codes []uint32, lengths []uint8, values []uint32) *lookup {
	l := &lookup{table: make([]lookupEntry, 1<<lookupRoot), longest: lookupRoot}
	var more [1 << lookupRoot]uint8
	for i, length := range lengths {
		l.longest = max(l.longest, uint(length))
		if length > lookupRoot {
			start := codes[i] >> (length - lookupRoot)
			more[start] = max(more[start], length-lookupRoot)
		}
	}
	for start, bits := range more {
		if bits != 0 {
			l.table[start] = lookupEntry{value: uint32(len(l.table)), more: bits}
			l.table = append(l.table, make([]lookupEntry, 1<<bits)...)
		}
	}
	for i, length := range lengths {
		at, index, free := 0, codes[i], lookupRoot-int(length)
		if free < 0 {
			long := l.table[codes[i]>>-free]
			at, index, free = int(long.value), codes[i]&(1<<-free-1), int(long.more)+free
		}
		first := at + int(index)<<free
		for j := range 1 << free {
			l.table[first+j] = lookupEntry{value: values[i], length: length}
		}
	}
	return l
}

// newLengthLookup builds the lookup of the codes, which stand for the values of
// their symbols.
func newLengthLookup(book []lengthCode, value func(symbol uint16) uint32) *lookup {
	const top = 32
	codes, lengths, values := make([]uint32, len(book)), make([]uint8, len(book)), make([]uint32, len(book))
	next := uint64(0)
	for i, c := range book {
		codes[i], lengths[i], values[i] = uint32(next>>(top-c.length)), c.length, value(c.symbol)
		next += 1 << (top - c.length)
	}
	return newLookup(codes, lengths, values)
}

func symbolValue(symbol uint16) uint32 { return uint32(symbol) }

// read consumes a code and returns its value.
func (l *lookup) read(r *msb.Reader) uint32 {
	ahead := r.Peek(l.longest)
	e := l.table[ahead>>(l.longest-lookupRoot)]
	if e.more != 0 {
		rest := ahead & (1<<(l.longest-lookupRoot) - 1)
		e = l.table[uint64(e.value)+rest>>(l.longest-lookupRoot-uint(e.more))]
	}
	r.Skip(uint(e.length))
	return e.value
}
