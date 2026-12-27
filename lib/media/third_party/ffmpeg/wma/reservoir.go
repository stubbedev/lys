// WMA compatible decoder
// Copyright (c) 2002 The FFmpeg Project
//
// Wmapro compatible decoder
// Copyright (c) 2007 Baptiste Coudurier, Benjamin Larsson, Ulion
// Copyright (c) 2008 - 2011 Sascha Sommer, Benjamin Larsson
//
// Translated to Go from FFmpeg 9.1's wmadec.c and wmaprodec.c
// and changed for lys in 2026.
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
// SPDX-License-Identifier: LGPL-2.1-or-later

package wma

import (
	"fmt"

	"github.com/stubbedev/lys/lib/media/internal/msb"
)

// maxReservoir is the longest a frame that continues over blocks gets, in
// bytes.
const maxReservoir = 32768

// reservoir is the bits of a frame the blocks so far left unfinished. They keep
// their place in a byte, which version 1 aligns its channels by.
type reservoir struct {
	bytes []byte
	// start and end are the bits of bytes the frame's are.
	start, end int
}

func newReservoir() reservoir { return reservoir{bytes: make([]byte, 0, maxReservoir)} }

func (v *reservoir) empty() bool { return len(v.bytes) == 0 }

func (v *reservoir) clear() { v.bytes, v.start, v.end = v.bytes[:0], 0, 0 }

// keep replaces the bits by those of block from bit from.
func (v *reservoir) keep(block []byte, from int) error {
	rest := block[from>>3:]
	if len(rest) > maxReservoir {
		v.clear()
		return fmt.Errorf("frame of over %d bytes: %w", maxReservoir, ErrInvalid)
	}
	v.bytes = append(v.bytes[:0], rest...)
	v.start, v.end = from&7, 8*len(rest)
	return nil
}

// join appends the next n bits of r.
func (v *reservoir) join(r *msb.Reader, n int) error {
	if (v.end+n+7)>>3 > maxReservoir {
		return fmt.Errorf("frame of over %d bytes: %w", maxReservoir, ErrInvalid)
	}
	if used := v.end & 7; used != 0 && n > 0 {
		k := min(8-used, n)
		v.bytes[len(v.bytes)-1] |= byte(r.Read(uint(k)) << (8 - used - k))
		v.end += k
		n -= k
	}
	for ; n > 0; n -= 8 {
		k := min(n, 8)
		v.bytes = append(v.bytes, byte(r.Read(uint(k))<<(8-k)))
		v.end += k
	}
	return nil
}

// read starts r at the frame's first bit.
func (v *reservoir) read(r *msb.Reader) {
	r.Reset(v.bytes)
	r.Skip(uint(v.start))
}
