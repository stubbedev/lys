// Copyright (C) 2002-2006 Jean-Marc Valin
//
// Translated to Go from libspeex 1.2.1's filters.c and sb_celp.c
// and changed for lys in 2026. The licence is in LICENSE.
//
// SPDX-License-Identifier: BSD-3-Clause

package speex

// joinReach is how many samples of a band one of the two joined is made of.
const joinReach = 32

// joinTaps are the taps of either phase of the filter that joins two bands,
// those of the second phase from the last.
var joinTaps = [joinReach]float32{
	3.596189e-05, -0.0001104587, 0.0002298438, -0.0003823631,
	0.0005308539, -0.0006243724, 0.0005743159, -0.0002584767,
	-0.0004857935, 0.001894714, -0.004313674, 0.00828756,
	-0.01485397, 0.026447, -0.05095487, 0.1382363,
	0.4600981, -0.09779096, 0.05543245, -0.03764973,
	0.02716055, -0.01994365, 0.01459396, -0.01050689,
	0.007367171, -0.004989147, 0.003235877, -0.001986177,
	0.00113826, -0.0005953563, 0.0002790277, -0.0001123515,
}

// joiner makes one signal of two that are its lower and upper half.
type joiner struct{ low, high [joinReach]float32 }

// join turns the lower and then the upper half of a band into the samples of
// the whole.
func (j *joiner) join(samples []float32) {
	half := len(samples) / 2
	var low, high [joinReach + maxLowSamples]float32
	fill := func(buffer, samples []float32, before *[joinReach]float32) {
		copy(buffer, before[:])
		copy(buffer[len(before):], samples)
		copy(before[:], buffer[len(samples):])
	}
	fill(low[:], samples[:half], &j.low)
	fill(high[:], samples[half:], &j.high)
	for i := range half {
		var first, second float32
		for t, tap := range joinTaps {
			l, h := low[joinReach+i-t], high[joinReach+i-t]
			first += float32(tap * (l - h))
			second += float32(joinTaps[joinReach-1-t] * (l + h))
		}
		samples[2*i], samples[2*i+1] = 2*first, 2*second
	}
}
