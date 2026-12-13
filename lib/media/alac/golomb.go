package alac

import "math/bits"

// The adaptive Golomb coding of the residuals, as Apple's ag_dec.c
// decodes it, its arithmetic in uint32 as there.
const (
	qbShift   = 9
	qb        = 1 << qbShift
	mmulShift = 2
	mdenShift = qbShift - mmulShift - 1
	moff      = 1 << (mdenShift - 2)
	bitOff    = 24
	// maxPrefix is the ones that escape a value to its plain bits.
	maxPrefix = 9
	// runBits is the plain bits of an escaped run of zeros.
	runBits   = 16
	meanClamp = 0xffff
	// maxZeroRun is the run of zeros after which the next value is not
	// biased by one.
	maxZeroRun = 65535
	// maxRunK bounds the parameter of a run's code: a stream's history
	// is under 128 where a run is coded, which makes it at most 8.
	maxRunK = 16
)

// riceParams are the adaptive Golomb coding's parameters for one
// channel of an element: pb, mb and kb.
type riceParams struct {
	historyMult, initialHistory, limit uint32
}

// decompress decodes the residuals of one channel of an element into
// pred, each of escapeBits bits where it is escaped. It fails a run of
// zeros past the samples, or a run's code past its bound, with false.
func (r *bitReader) decompress(pred []int32, p riceParams, escapeBits uint) bool {
	mb := p.initialHistory
	wb := uint32(1)<<p.limit - 1
	zmode := uint32(0)
	for c := 0; c < len(pred); {
		if r.atEnd() {
			return false
		}
		k := min(lg3a(mb>>qbShift), p.limit)
		n := r.golomb(uint32(1)<<k-1, k, escapeBits)
		nd := n + zmode
		sign := uint32(-int32(nd&1) | 1)        //nolint:gosec // the sign's two's complement bits
		pred[c] = int32(((nd + 1) >> 1) * sign) //nolint:gosec // the residual's two's complement bits
		c++
		mb = p.historyMult*nd + mb - (p.historyMult*mb)>>qbShift
		if n > meanClamp {
			mb = meanClamp
		}
		zmode = 0
		if mb<<mmulShift >= qb || c >= len(pred) {
			continue
		}
		zmode = 1
		runK := bits.LeadingZeros32(mb) - bitOff + int((mb+moff)>>mdenShift)
		if runK < 1 || runK > maxRunK {
			return false
		}
		k = uint32(runK)
		run := int(r.golomb((uint32(1)<<k-1)&wb, k, runBits))
		if run > len(pred)-c {
			return false
		}
		clear(pred[c : c+run])
		c += run
		if run >= maxZeroRun {
			zmode = 0
		}
		mb = 0
	}
	return true
}

// golomb reads one value coded with parameter k, k at least 1, and m
// its 2^k-1: up to maxPrefix ones, then a zero and k bits holding the
// remainder plus one, or k-1 zero bits for a remainder of zero; or
// maxPrefix ones and the value in escapeBits bits.
func (r *bitReader) golomb(m, k uint32, escapeBits uint) uint32 {
	pre := r.ones(maxPrefix)
	if pre >= maxPrefix {
		return r.read(escapeBits)
	}
	r.skip(1)
	v := r.peek(uint(k))
	if v < 2 {
		r.skip(int(k) - 1)
		return pre * m
	}
	r.skip(int(k))
	return pre*m + v - 1
}

// lg3a is the floor of log2(x+3).
func lg3a(x uint32) uint32 { return uint32(bits.Len32(x+3)) - 1 } //nolint:gosec // at most 32
