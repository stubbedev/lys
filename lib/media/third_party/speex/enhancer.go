// Copyright (C) 2002-2006 Jean-Marc Valin
//
// Translated to Go from libspeex 1.2.1's filters.c
// and changed for lys in 2026. The licence is in LICENSE.
//
// SPDX-License-Identifier: BSD-3-Clause

package speex

const (
	// enhancedSamples is how much is enhanced at a time.
	enhancedSamples = narrowSamples / 2
	// interpolationTaps is how many samples one between them is made of, and
	// interpolationReach how many of them lie on either side.
	interpolationTaps  = 7
	interpolationReach = interpolationTaps / 2
)

// interpolation are filters that delay by a fraction of a sample.
var interpolation = [3][interpolationTaps]float32{
	{-0.011915, 0.046995, -0.152373, 0.614108, 0.614108, -0.152373, 0.046995},
	{-0.0324855, 0.0859768, -0.2042986, 0.9640297, 0.2086420, -0.0302054, -0.0063646},
	{-0.0063646, -0.0302054, 0.2086420, 0.9640297, -0.2042986, 0.0859768, -0.0324855},
}

// periodic sets out to what is most like the excitation from start on of what
// lies about a pitch before it, or after when it is negative.
func periodic(out, excitation []float32, start, pitch int) {
	from := start - pitch - interpolationReach
	now := excitation[start : start+len(out)]
	var likeness [interpolationTaps]float32
	for i := range likeness {
		likeness[i] = dot(now, excitation[from+i:])
	}
	most, shift := likeness[0], 0
	var filter *[interpolationTaps]float32
	for i, v := range likeness {
		if v > most {
			most, shift = v, i
		}
	}
	for f := range interpolation {
		for i := range likeness {
			var v float32
			for k := max(interpolationReach-i, 0); k < min(interpolationTaps+interpolationReach-i, interpolationTaps); k++ {
				v += float32(interpolation[f][k] * likeness[i+k-interpolationReach])
			}
			if v > most {
				most, shift, filter = v, i, &interpolation[f]
			}
		}
	}
	if filter == nil {
		copy(out, excitation[from+shift:])
		return
	}
	for i := range out {
		var v float32
		for k, x := range excitation[from+shift+i-interpolationReach:][:interpolationTaps] {
			v += float32(x * filter[k])
		}
		out[i] = v
	}
}

// enhance sets out to the excitation from start on with its pitch emphasized,
// as loud as it was.
func enhance(out, excitation []float32, start, pitch int, strength float32) {
	// farPitch is the shortest pitch that is taken from two periods before
	// and not from one after.
	const farPitch = 41
	var before, other [enhancedSamples]float32
	now := excitation[start : start+enhancedSamples]
	periodic(before[:], excitation, start, pitch)
	weightBefore, weightOther := .6, .6
	if pitch >= farPitch {
		periodic(other[:], excitation, start, 2*pitch)
		weightBefore, weightOther = .7, .3
	} else {
		periodic(other[:], excitation, start, -pitch)
	}

	least := float32(float64(.4*float64(strength)) + .07)
	steep := float32(.5 + float64(1.72*(float64(least)-.07)))
	loudness := sqrt(1 + dot(now, now))
	// gain is how much of a period is added, the more the less it is like the
	// excitation.
	gain := func(period []float32, weight float64) float32 {
		loudnessThen := sqrt(1000 + dot(period, period))
		likeness := max(dot(period, now), 0)
		alike := float32(1)
		if likeness <= loudnessThen*loudness {
			alike = likeness / loudness / loudnessThen
		}
		g := least / max(1-float32(float32(steep*alike)*alike), least)
		return float32(weight * float64(g*(loudness/loudnessThen)))
	}
	gainBefore, gainOther := gain(before[:], weightBefore), gain(other[:], weightOther)
	for i, v := range now {
		out[i] = v + (float32(gainBefore*before[i]) + float32(gainOther*other[i]))
	}
	louder := max(rms(out), 1)
	level := min(max(rms(now), 1), louder) / louder
	for i := range out {
		out[i] *= level
	}
}
