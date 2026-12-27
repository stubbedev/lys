// Copyright (C) 2002-2006 Jean-Marc Valin
//
// Translated to Go from libspeex 1.2.1's cb_search.c, modes.c and modes_wb.c
// and changed for lys in 2026. The licence is in LICENSE.
//
// SPDX-License-Identifier: BSD-3-Clause

package speex

// innovation is how the part of the excitation the past does not have is
// coded: a subframe as rows of a codebook one after another.
type innovation struct {
	codebook []int8
	// width is how many samples a row has, and rowBits how many bits choose
	// one.
	width   int
	rowBits uint
	// signed says that a bit before those turns the row upside down.
	signed bool
}

func (c *innovation) read(out []float32, l layer) {
	for ; len(out) >= c.width; out = out[c.width:] {
		unit := float32(1. / 32)
		if c.signed && l.bits.Flag() {
			unit = -unit
		}
		row := l.bits.Int(c.rowBits) * c.width
		for i, v := range c.codebook[row : row+c.width] {
			out[i] = unit * float32(v)
		}
	}
}

// readScaled reads the innovation of a subframe times the gain, and when the
// submode codes it twice adds the second reading times second and the gain.
func (c *innovation) readScaled(out []float32, gain float32, twice bool, second float32, l layer) {
	c.read(out, l)
	for i := range out {
		out[i] *= gain
	}
	if !twice {
		return
	}
	var again [subframeSamples]float32
	c.read(again[:], l)
	gain *= second
	for i, v := range again {
		out[i] += float32(gain * v)
	}
}

// narrowSubmode is a way to code a frame of the narrow band.
type narrowSubmode struct {
	lsp      []lspStage
	longTerm longTerm
	// innovation is without a codebook for noise.
	innovation innovation
	twice      bool
	// subframeGains are the gains of a subframe over the frame's, chosen by
	// gainBits.
	subframeGains []float32
	gainBits      uint
	// enhance is how much the pitch of the decoded excitation is emphasized.
	enhance float32
}

// narrowSubmodes are the ways to code a frame by number. The one that has no
// line spectral pairs is silence, and the first other a vocoder for the noise
// between words.
var narrowSubmodes = [...]narrowSubmode{
	1: {
		lsp:           lspStagesNarrowLow,
		longTerm:      longTerm{framePitch: true},
		subframeGains: noSubframeGains,
	},
	2: {
		lsp:           lspStagesNarrowLow,
		longTerm:      longTerm{gains: pitchGains32, gainBits: 5, framePitch: true},
		innovation:    innovation{codebook: innovation10x16, width: 10, rowBits: 4},
		subframeGains: noSubframeGains,
		enhance:       .6,
	},
	3: {
		lsp:           lspStagesNarrowLow,
		longTerm:      longTerm{gains: pitchGains32, gainBits: 5},
		innovation:    innovation{codebook: innovation10x32, width: 10, rowBits: 5},
		subframeGains: subframeGains2,
		gainBits:      1,
		enhance:       .55,
	},
	4: {
		lsp:           lspStagesNarrowLow,
		longTerm:      longTerm{gains: pitchGains32, gainBits: 5},
		innovation:    innovation{codebook: innovation8x128, width: 8, rowBits: 7},
		subframeGains: subframeGains2,
		gainBits:      1,
		enhance:       .45,
	},
	5: {
		lsp:           lspStagesNarrow,
		longTerm:      longTerm{gains: pitchGains128, gainBits: 7},
		innovation:    innovation{codebook: innovation5x64, width: 5, rowBits: 6},
		subframeGains: subframeGains8,
		gainBits:      3,
		enhance:       .25,
	},
	6: {
		lsp:           lspStagesNarrow,
		longTerm:      longTerm{gains: pitchGains128, gainBits: 7},
		innovation:    innovation{codebook: innovation5x256, width: 5, rowBits: 8},
		subframeGains: subframeGains8,
		gainBits:      3,
		enhance:       .15,
	},
	7: {
		lsp:           lspStagesNarrow,
		longTerm:      longTerm{gains: pitchGains128, gainBits: 7},
		innovation:    innovation{codebook: innovation5x64, width: 5, rowBits: 6},
		twice:         true,
		subframeGains: subframeGains8,
		gainBits:      3,
		enhance:       .05,
	},
	8: {
		lsp:           lspStagesNarrowLow,
		longTerm:      longTerm{framePitch: true},
		innovation:    innovation{codebook: innovation20x32, width: 20, rowBits: 5},
		subframeGains: noSubframeGains,
		enhance:       .5,
	},
}

const (
	silenceSubmode = 0
	vocoderSubmode = 1
)

var (
	noSubframeGains = []float32{1}
	subframeGains2  = []float32{0.70469, 1.05127}
	subframeGains8  = []float32{0.061130, 0.163546, 0.310413, 0.428220, 0.555887, 0.719055, 0.938694, 1.326874}
)

// highSubmode is a way to code a frame of a high band.
type highSubmode struct {
	// innovation is without a codebook for the band below folded up.
	innovation innovation
	twice      bool
}

// highSubmodes are the ways to code a frame by number, the first of them
// silence.
var highSubmodes = [...]highSubmode{
	1: {},
	2: {innovation: innovation{codebook: highInnovation10x32, width: 10, rowBits: 5}},
	3: {innovation: innovation{codebook: highInnovation8x128, width: 8, rowBits: 7, signed: true}},
	4: {innovation: innovation{codebook: highInnovation8x128, width: 8, rowBits: 7, signed: true}, twice: true},
}
