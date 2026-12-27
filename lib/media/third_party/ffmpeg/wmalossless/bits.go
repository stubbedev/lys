// Windows Media Audio Lossless decoder
// Copyright (c) 2007 Baptiste Coudurier, Benjamin Larsson, Ulion
// Copyright (c) 2008 - 2011 Sascha Sommer, Benjamin Larsson
// Copyright (c) 2011 Andreas Öman
// Copyright (c) 2011 - 2012 Mashiat Sarker Shakkhar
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
// Translated to Go and changed for lys in 2026.
//
// SPDX-License-Identifier: LGPL-2.1-or-later

package wmalossless

import "github.com/stubbedev/lys/lib/media/internal/msb"

// window reads the bits of some bytes up to end.
type window struct {
	msb.Reader
	start, end int
}

func (w *window) open(b []byte, start, end int) {
	w.Reader.Reset(b)
	w.Seek(start)
	w.start, w.end = start, end
}

// left is the bits not yet read, negative past the end.
func (w *window) left() int { return w.end - w.Pos() }

// read is the bits read since the start.
func (w *window) read() int { return w.Pos() - w.start }

// reservoir holds the bits of frames whose end is in a later block, from
// bit start of b to bit end, at most limit bytes.
type reservoir struct {
	b          []byte
	start, end int
	limit      int
}

func (s *reservoir) clear() { s.b, s.start, s.end = s.b[:0], 0, 0 }

// tooLong is a frame of more bytes than the reservoir may hold.
func (s *reservoir) tooLong() error { return invalid("a frame of more than %d bytes", s.limit) }

// set makes the bits of block from bit pos on what the reservoir holds.
func (s *reservoir) set(block []byte, pos int) error {
	s.clear()
	rest := block[pos>>3:]
	if len(rest) > s.limit {
		return s.tooLong()
	}
	s.b, s.start, s.end = append(s.b, rest...), pos&7, 8*len(rest)
	return nil
}

// append adds the next n bits of r.
func (s *reservoir) append(r *msb.Reader, n int) error {
	if (s.end+n+7)>>3 > s.limit {
		return s.tooLong()
	}
	for n > 0 {
		room := 8 - s.end&7
		k := min(room, n)
		v := byte(r.Read(uint(k)) << (room - k))
		if room == 8 {
			s.b = append(s.b, v)
		} else {
			s.b[len(s.b)-1] |= v
		}
		s.end += k
		n -= k
	}
	return nil
}

func (s *reservoir) open(w *window) { w.open(s.b, s.start, s.end) }
