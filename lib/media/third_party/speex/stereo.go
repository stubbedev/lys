// Copyright (C) 2002 Jean-Marc Valin
//
// Translated to Go from libspeex 1.2.1's stereo.c
// and changed for lys in 2026. The licence is in LICENSE.
//
// SPDX-License-Identifier: BSD-3-Clause

package speex

import (
	"math"

	"github.com/stubbedev/lys/lib/media/internal/pcm"
	"github.com/stubbedev/lys/lib/third_party/gomath"
)

// stereo makes two channels of one.
type stereo struct{ left, right channel }

// channel is a channel's gain and how far the sound has come to it, which it
// does over a few milliseconds.
type channel struct{ gain, smooth float32 }

func newStereo() stereo { return stereo{channel{1, 1}, channel{1, 1}} }

// coherence is how much of the energy of the two channels their mean has.
var coherence = [4]float32{.25, .315, .397, .5}

// set reads the message of how loud the channels are: from the top the sign and
// the size of the balance between them and their coherence.
func (s *stereo) set(message uint8) {
	const sign, balanceShift, balanceMask, coherenceMask = 0x80, 2, 31, 3
	exponent := .25 * float64(message>>balanceShift&balanceMask)
	if message&sign != 0 {
		exponent = -exponent
	}
	balance := float32(gomath.Exp(exponent))
	energy := float64(coherence[message&coherenceMask]) * (1 + float64(balance))
	s.right.gain = 1 / float32(math.Sqrt(energy))
	s.left.gain = sqrt(balance) * s.right.gain
}

// next is the channel's sample of the common one v.
func (c *channel) next(v float32) int16 {
	c.smooth = float32(c.smooth*.98) + float32(c.gain*.02)
	return pcm.Int16(c.smooth * v)
}

// spread fills dst with the samples of the channels, interleaved. The reference
// goes through a frame from its end, and so does this.
func (s *stereo) spread(dst []int16, mono []float32) {
	for i := len(mono) - 1; i >= 0; i-- {
		dst[2*i], dst[2*i+1] = s.left.next(mono[i]), s.right.next(mono[i])
	}
}
