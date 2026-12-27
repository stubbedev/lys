// H.263 decoder
// Copyright (c) 2001 Fabrice Bellard
// Copyright (c) 2002-2004 Michael Niedermayer <michaelni@gmx.at>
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
// Translated from h263dec.c to Go and changed for lys in 2026.
//
// SPDX-License-Identifier: LGPL-2.1-or-later

// Package msmpeg4 decodes the video of Microsoft's MPEG-4 versions 1 to 3,
// Windows Media Video 7 and Windows Media Video 8 in pure Go.
//
// Every size a stream states is checked against MaxWidth, MaxHeight and
// MaxPixels before anything is allocated for it. Data that breaks the
// format fails with ErrInvalidFrame, and what the package does not decode
// with an error wrapping errors.ErrUnsupported that names it.
//
//	d, err := msmpeg4.NewDecoder("WMV2", config, width, height)
//	pics, err := d.Decode(packet.Data, packet.PTS)
//	rest := d.Flush()
package msmpeg4

import (
	"errors"
	"fmt"
	"time"

	"github.com/stubbedev/lys/lib/media/internal/msmpeg4head"
	"github.com/stubbedev/lys/lib/media/yuv"
)

// ErrInvalidFrame is data that breaks the format; the errors of this
// package wrap it with what was wrong.
var ErrInvalidFrame = errors.New("invalid MS MPEG-4 data")

// The bounds of a picture Decode decodes: 8K UHD and any picture no
// larger.
const (
	MaxWidth  = 8192
	MaxHeight = 8192
	MaxPixels = 8192 * 4320
)

// Decoder decodes one stream. It belongs to one goroutine.
type Decoder struct {
	pic *picture
	// frames are the last picture and the one to decode the next into.
	frames [2]frame
	last   *frame
	pics   []*yuv.Picture
}

// NewDecoder makes a decoder of the FourCC, codec configuration and size a
// container states. Only version 8 has a configuration, of 4 bytes.
func NewDecoder(tag string, config []byte, width, height int) (*Decoder, error) {
	codec, ok := msmpeg4head.Of(tag)
	if !ok {
		return nil, fmt.Errorf("msmpeg4: FourCC %q: %w", tag, errors.ErrUnsupported)
	}
	if width < 1 || height < 1 || width > MaxWidth || height > MaxHeight || width*height > MaxPixels {
		return nil, fmt.Errorf("msmpeg4: %w", invalid("a size of %dx%d, past %dx%d and %d pixels", width, height, MaxWidth, MaxHeight, MaxPixels))
	}
	p := newPicture(codec, width, height)
	if codec == msmpeg4head.WMV2 {
		if err := p.h.configure(config, p.mbh); err != nil {
			return nil, fmt.Errorf("msmpeg4: %w", err)
		}
	}
	return &Decoder{pic: p}, nil
}

// Decode decodes a packet of the stream and returns the picture it holds.
// An empty packet, and one that says so, repeats the last picture. Pictures
// are valid until the next call. A packet that fails leaves the last
// picture in place.
func (d *Decoder) Decode(packet []byte, pts time.Duration) ([]*yuv.Picture, error) {
	d.pics = d.pics[:0]
	if len(packet) == 0 {
		d.show(d.last, pts)
		return d.pics, nil
	}
	if err := d.decode(packet, pts); err != nil {
		return nil, fmt.Errorf("msmpeg4: packet of %d bytes: %w", len(packet), err)
	}
	return d.pics, nil
}

// decode decodes a packet, or passes it over where the picture it refers to
// is not there, as after a seek.
func (d *Decoder) decode(packet []byte, pts time.Duration) error {
	p := d.pic
	p.allocate()
	p.r.Reset(packet)
	p.skipped = false
	if err := p.dialect.readHeader(p); err != nil {
		return err
	}
	if p.skipped {
		d.show(d.last, pts)
		return nil
	}
	if !p.h.intra && d.last == nil {
		return nil
	}
	next := &d.frames[0]
	if d.last == next {
		next = &d.frames[1]
	}
	next.layout(p)
	p.frame, p.ref = next, d.last
	if err := p.read(); err != nil {
		return err
	}
	d.last = next
	d.show(next, pts)
	return nil
}

// show returns a picture, if there is one.
func (d *Decoder) show(f *frame, pts time.Duration) {
	if f == nil {
		return
	}
	f.out.PTS = pts
	d.pics = append(d.pics, &f.out)
}

// Flush returns what is held back for reordering: nothing, as the codecs
// have no B pictures.
func (d *Decoder) Flush() []*yuv.Picture { return nil }

// Reset drops what was decoded, for a seek. Decoding goes on at the next
// I picture; packets before it return nothing.
func (d *Decoder) Reset() { d.last = nil }
