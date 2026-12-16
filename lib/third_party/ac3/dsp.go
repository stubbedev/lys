package ac3

import "math"

// channelState is one channel's exponent, bit-allocation, delay and
// transform state, persisted across audio blocks and syncframes.
type channelState struct {
	exp      [nCoeffs]uint8
	bap      [nCoeffs]uint8
	psd      [nCoeffs]int16
	bndpsd   [50]int16
	mask     [50]int16
	endMant  int
	delay    [samplesPerBlock]float32
	coeffs   [nCoeffs]float32
	blksw    bool
	dithflag bool
	inCpl    bool
	dynrng   float32
	inSpx    bool

	spxCoord [18]float32
	spxNBl   [18]float32
	spxSBl   [18]float32

	spxAtten     bool
	spxAttenCode uint8
}

func newChannelState() channelState {
	c := channelState{}
	for i := range c.exp {
		c.exp[i] = 24
	}
	c.dynrng = 1
	return c
}

// ac3State is the state a decoder carries across syncframes: per-channel
// delay lines and exponents, coupling, rematrix and bit-allocation
// parameters, and the dither and spectral-extension LFSRs.
type ac3State struct {
	channels [maxChannels]channelState

	cplInUse   bool
	phsflginu  bool
	cplBegf    uint8
	cplEndf    uint8
	cplBegfM   int
	cplEndfM   int
	cplNsubbnd int
	cplNbnd    int
	cplBndstrc [18]bool
	cplCoord   [maxFBW][18]float32
	cplCoordOK [maxFBW]bool
	cplPhsflg  [18]bool

	rematflg [4]bool

	sdcycod        uint8
	fdcycod        uint8
	sgaincod       uint8
	dbpbcod        uint8
	floorcod       uint8
	snroffstCoarse uint8
	cplFsnroffst   uint8
	cplFgaincod    uint8
	cplFleak       uint8
	cplSleak       uint8
	fsnroffst      [maxFBW]uint8
	fgaincod       [maxFBW]uint8
	lfeFsnroffst   uint8
	lfeFgaincod    uint8

	deltnseg  [maxFBW + 1]int
	deltoffst [maxFBW + 1][8]uint8
	deltlen   [maxFBW + 1][8]uint8
	deltba    [maxFBW + 1][8]uint8

	spxInUse   bool
	spxStrtf   uint8
	spxBegin   int
	spxEnd     int
	spxBndstrc [18]bool
	spxNbnds   int
	spxBndsz   [18]int
	spxNoise   uint32

	ditherLFSR uint32
	blkidx     int
}

func newAC3State() ac3State {
	s := ac3State{spxNoise: 0x4a5b6c7d, ditherLFSR: 0x1234}
	for i := range s.channels {
		s.channels[i] = newChannelState()
	}
	s.clearDeltnseg()
	return s
}

func (s *ac3State) clearDeltnseg() {
	for i := range s.deltnseg {
		s.deltnseg[i] = 0
	}
}

// decodeExponents decodes ngrps groups of three difference-coded
// exponents (§7.1.3), seeded by absexp, each clamped to 0..24.
func decodeExponents(r *bitReader, absexp int, ngrps, _ int, out []int) error {
	prev := absexp
	for g := range ngrps {
		code := int(r.u(7))
		if r.err != nil {
			return r.err
		}
		m1, m2, m3 := code/25, (code%25)/5, code%5
		e0 := prev + m1 - 2
		e1 := e0 + m2 - 2
		e2 := e1 + m3 - 2
		out[g*3], out[g*3+1], out[g*3+2] = clampInt(e0, 0, 24), clampInt(e1, 0, 24), clampInt(e2, 0, 24)
		prev = e2
	}
	return nil
}

func clampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func logadd(a, b int) int {
	if a < b {
		a, b = b, a
	}
	addr := min(a-((a+b+1)>>1), 255)
	return a + int(latab[addr])
}

// calcLowcomp is §7.2.2.4's low-frequency compensation.
func calcLowcomp(a, b0, b1, bin int) int {
	switch {
	case bin < 7:
		if b0+256 == b1 {
			a = 384
		} else if b0 > b1 {
			a = max(a-64, 0)
		}
	case bin < 20:
		if b0+256 == b1 {
			a = 320
		} else if b0 > b1 {
			a = max(a-64, 0)
		}
	default:
		a = max(a-128, 0)
	}
	return a
}

// runBitAllocation is §7.2.2's parametric bit allocation over the
// mantissa bins [start,end) of channel ch.
func (s *ac3State) runBitAllocation(ch, start, end, fscod, fsnroffst, fgaincod int, coupling bool) {
	if end <= start || start < 0 || end > nCoeffs {
		return
	}
	c := &s.channels[ch]
	for bin := start; bin < end; bin++ {
		c.psd[bin] = int16(3072 - (int(c.exp[bin]) << 7))
	}
	bndstrt := int(masktab[start])
	bndend := int(masktab[end-1]) + 1
	for j, k := start, bndstrt; ; {
		lastbin := min(bndtab[k]+bndsz[k], end)
		c.bndpsd[k] = c.psd[j]
		j++
		for j < lastbin {
			c.bndpsd[k] = int16(logadd(int(c.bndpsd[k]), int(c.psd[j])))
			j++
		}
		k++
		if end <= lastbin {
			break
		}
	}

	sdecay, fdecay := slowdec[s.sdcycod], fastdec[s.fdcycod]
	sgain, dbknee := slowgain[s.sgaincod], dbpbtab[s.dbpbcod]
	floor, fgain := floortab[s.floorcod], fastgain[fgaincod]
	snroffset := (((int(s.snroffstCoarse) - 15) << 4) + fsnroffst) << 2

	fastleak, slowleak := 768, 768
	if coupling {
		fastleak += int(s.cplFleak) << 8
		slowleak += int(s.cplSleak) << 8
	}
	var excite [50]int
	var lowcomp int
	var begin int
	if coupling {
		begin = bndstrt
		for bin := bndstrt; bin < bndend; bin++ {
			fastleak -= fdecay
			fastleak = max(fastleak, int(c.bndpsd[bin])-fgain)
			slowleak -= sdecay
			slowleak = max(slowleak, int(c.bndpsd[bin])-sgain)
			excite[bin] = max(fastleak, slowleak)
		}
		_ = begin
	} else if bndstrt == 0 {
		lfeLast := end == 7
		bpsd := func(i int) int { return int(c.bndpsd[min(i, 49)]) }
		if bndend > 0 {
			lowcomp = calcLowcomp(lowcomp, bpsd(0), bpsd(1), 0)
			excite[0] = bpsd(0) - fgain - lowcomp
		}
		if bndend > 1 {
			lowcomp = calcLowcomp(lowcomp, bpsd(1), bpsd(2), 1)
			excite[1] = bpsd(1) - fgain - lowcomp
		}
		begin = min(7, bndend)
		for bin := 2; bin < min(7, bndend); bin++ {
			if !(lfeLast && bin == 6) {
				lowcomp = calcLowcomp(lowcomp, bpsd(bin), bpsd(bin+1), bin)
			}
			fastleak = bpsd(bin) - fgain
			slowleak = bpsd(bin) - sgain
			excite[bin] = fastleak - lowcomp
			if !(lfeLast && bin == 6) && bpsd(bin) <= bpsd(bin+1) {
				begin = bin + 1
				break
			}
		}
		for bin := begin; bin < min(22, bndend); bin++ {
			if !(lfeLast && bin == 6) {
				lowcomp = calcLowcomp(lowcomp, bpsd(bin), bpsd(bin+1), bin)
			}
			fastleak -= fdecay
			fastleak = max(fastleak, bpsd(bin)-fgain)
			slowleak -= sdecay
			slowleak = max(slowleak, bpsd(bin)-sgain)
			excite[bin] = max(fastleak-lowcomp, slowleak)
		}
		for bin := 22; bin < bndend; bin++ {
			fastleak -= fdecay
			fastleak = max(fastleak, bpsd(bin)-fgain)
			slowleak -= sdecay
			slowleak = max(slowleak, bpsd(bin)-sgain)
			excite[bin] = max(fastleak, slowleak)
		}
	} else {
		begin = bndstrt
		for bin := begin; bin < bndend; bin++ {
			fastleak -= fdecay
			fastleak = max(fastleak, int(c.bndpsd[bin])-fgain)
			slowleak -= sdecay
			slowleak = max(slowleak, int(c.bndpsd[bin])-sgain)
			excite[bin] = max(fastleak, slowleak)
		}
	}

	var mask [50]int
	hthRow := &hth[clampInt(fscod, 0, 2)]
	for bin := bndstrt; bin < bndend; bin++ {
		exc := excite[bin]
		if int(c.bndpsd[bin]) < dbknee {
			exc += (dbknee - int(c.bndpsd[bin])) >> 2
		}
		mask[bin] = max(exc, hthRow[bin])
	}

	isLFE := !coupling && ch > maxFBW
	dbaIdx := ch
	if coupling {
		dbaIdx = maxFBW
	}
	if !isLFE && s.deltnseg[dbaIdx] > 0 {
		band := 0
		for seg := 0; seg < s.deltnseg[dbaIdx] && seg < 8; seg++ {
			band += int(s.deltoffst[dbaIdx][seg])
			raw := int(s.deltba[dbaIdx][seg])
			delta := (raw - 4) << 7
			if raw >= 4 {
				delta = (raw - 3) << 7
			}
			for range int(s.deltlen[dbaIdx][seg]) {
				if band < 50 {
					mask[band] += delta
				}
				band++
			}
		}
	}
	for bin := bndstrt; bin < bndend; bin++ {
		c.mask[bin] = int16(mask[bin])
	}

	for i, j := start, bndstrt; ; {
		lastbin := min(bndtab[j]+bndsz[j], end)
		m := max(mask[j]-snroffset-floor, 0)
		m &= 0x1fe0
		m += floor
		for i < lastbin {
			addr := clampInt((int(c.psd[i])-m)>>5, 0, 63)
			c.bap[i] = baptab[addr]
			i++
		}
		if i >= end {
			break
		}
		j++
	}
}

// ditherLFSR produces the §7.3.4 dither for bap=0 bins.
func ditherLFSR(state *uint32) float32 {
	bit := ((*state >> 15) ^ (*state >> 13) ^ (*state >> 12) ^ (*state >> 10)) & 1
	*state = (*state << 1) | bit
	*state &= 0xffff
	return (float32(*state) - 0x8000) / 32768.0 * 0.707
}

type mantissaGroups struct {
	g1  [3]float32
	g1n int
	g2  [3]float32
	g2n int
	g4  [2]float32
	g4n int
}

// fetchMantissa reads one mantissa of bit-allocation pointer bap,
// drawing from the shared groups for the grouped levels.
func fetchMantissa(r *bitReader, bap uint8, g *mantissaGroups) (float32, error) {
	switch bap {
	case 0:
		return 0, nil
	case 1:
		if g.g1n == 0 {
			code := int(r.u(5))
			if r.err != nil {
				return 0, r.err
			}
			g.g1 = [3]float32{mantLevel3[clampInt(code/9, 0, 2)], mantLevel3[clampInt((code%9)/3, 0, 2)], mantLevel3[clampInt(code%3, 0, 2)]}
			g.g1n = 3
		}
		v := g.g1[3-g.g1n]
		g.g1n--
		return v, nil
	case 2:
		if g.g2n == 0 {
			code := int(r.u(7))
			if r.err != nil {
				return 0, r.err
			}
			g.g2 = [3]float32{mantLevel5[clampInt(code/25, 0, 4)], mantLevel5[clampInt((code%25)/5, 0, 4)], mantLevel5[clampInt(code%5, 0, 4)]}
			g.g2n = 3
		}
		v := g.g2[3-g.g2n]
		g.g2n--
		return v, nil
	case 3:
		code := int(r.u(3))
		if r.err != nil {
			return 0, r.err
		}
		return mantLevel7[min(code, 6)], nil
	case 4:
		if g.g4n == 0 {
			code := int(r.u(7))
			if r.err != nil {
				return 0, r.err
			}
			g.g4 = [2]float32{mantLevel11[clampInt(code/11, 0, 10)], mantLevel11[clampInt(code%11, 0, 10)]}
			g.g4n = 2
		}
		v := g.g4[2-g.g4n]
		g.g4n--
		return v, nil
	case 5:
		code := int(r.u(4))
		if r.err != nil {
			return 0, r.err
		}
		return mantLevel15[min(code, 14)], nil
	default:
		n := quantizationBits[bap]
		raw := int(r.u(n))
		if r.err != nil {
			return 0, r.err
		}
		if raw&(1<<(n-1)) != 0 {
			raw -= 1 << n
		}
		return float32(raw) * float32(math.Ldexp(1, -(n-1))), nil
	}
}

// unpackMantissas reads every channel's mantissas into coeffs as
// dequantised transform coefficients (§7.3).
func (s *ac3State) unpackMantissas(r *bitReader, nfchans int, lfeon bool) error {
	for i := range s.channels {
		clear(s.channels[i].coeffs[:])
	}
	var g mantissaGroups
	gotCpl := false
	for ch := range nfchans {
		c := &s.channels[ch]
		end := c.endMant
		dith := c.dithflag
		for bin := range end {
			bap := c.bap[bin]
			v, err := fetchMantissa(r, bap, &g)
			if err != nil {
				return err
			}
			if bap == 0 && dith {
				v = ditherLFSR(&s.ditherLFSR)
			}
			c.coeffs[bin] = v * float32(math.Ldexp(1, -int(c.exp[bin])))
		}
		if s.cplInUse && c.inCpl && !gotCpl {
			start, endC := s.cplBegfM, min(s.cplEndfM, nCoeffs)
			cc := &s.channels[couplingSlot]
			for bin := start; bin < endC; bin++ {
				v, err := fetchMantissa(r, cc.bap[bin], &g)
				if err != nil {
					return err
				}
				cc.coeffs[bin] = v * float32(math.Ldexp(1, -int(cc.exp[bin])))
			}
			gotCpl = true
		}
	}
	if lfeon {
		c := &s.channels[lfeSlot]
		for bin := range 7 {
			bap := c.bap[bin]
			v, err := fetchMantissa(r, bap, &g)
			if err != nil {
				return err
			}
			if bap == 0 && c.dithflag {
				v = ditherLFSR(&s.ditherLFSR)
			}
			c.coeffs[bin] = v * float32(math.Ldexp(1, -int(c.exp[bin])))
		}
	}
	return r.err
}

// rematBandCount is Table 5.15's number of rematrix bands.
func rematBandCount(cplinu bool, cplbegf int) int {
	if !cplinu || cplbegf > 2 {
		return 4
	}
	if cplbegf > 0 {
		return 3
	}
	return 2
}

// rematBandCountSPX is §E.3.3.2's number of rematrix bands.
func rematBandCountSPX(cplinu bool, cplbegf int, spxInUse bool, spxBegin int) int {
	if cplinu {
		return rematBandCount(true, cplbegf)
	}
	if spxInUse && spxBegin < 4 {
		return 3
	}
	return 4
}

func dynrngToLinear(w uint8) float32 {
	x := int((w >> 5) & 7)
	if x >= 4 {
		x -= 8
	}
	y := int(w & 0x1f)
	return float32(math.Ldexp(1, x+1)) * float32(32+y) / 64
}

func spxBandtable(subbnd int) int { return 25 + 12*subbnd }

func applySPXAtten(coeffs *[nCoeffs]float32, filtbin int, code uint8) {
	row := spxAttenTable[code&0x1f]
	taps := [5]float32{row[0], row[1], row[2], row[1], row[0]}
	for i, tap := range taps {
		if idx := filtbin + i; idx >= 0 && idx < nCoeffs {
			coeffs[idx] *= tap
		}
	}
}

func spxNoise(lfsr *uint32) float32 {
	x := *lfsr
	x ^= x << 13
	x ^= x >> 17
	x ^= x << 5
	*lfsr = x
	return (float32(float32(x)/float32(math.MaxUint32))*2 - 1) * 1.7320508
}

// applySpectralExtension regenerates each channel's spectral-extension
// region from its low-frequency coefficients (§E.3.6).
func (s *ac3State) applySpectralExtension(nfchans int) {
	if !s.spxInUse || s.spxNbnds == 0 {
		return
	}
	copystart := spxBandtable(int(s.spxStrtf))
	copyend := spxBandtable(s.spxBegin)
	spxBegin := copyend
	spxEnd := spxBandtable(s.spxEnd)
	if copyend <= copystart || spxEnd <= spxBegin {
		return
	}
	total := 0
	for bnd := range s.spxNbnds {
		total += s.spxBndsz[bnd]
	}
	var copyMap [18 * 24]int
	var wrapflag [18]bool
	mi := 0
	copyindex := copystart
	for bnd := range s.spxNbnds {
		bandsize := s.spxBndsz[bnd]
		wrapped := false
		if copyindex+bandsize > copyend {
			copyindex = copystart
			wrapped = true
		}
		for range bandsize {
			if copyindex == copyend {
				copyindex = copystart
				wrapped = true
			}
			if mi < len(copyMap) {
				copyMap[mi] = copyindex
				mi++
			}
			copyindex++
		}
		if bnd > 0 && wrapped {
			wrapflag[bnd] = true
		}
	}
	for ch := range nfchans {
		c := &s.channels[ch]
		if !c.inSpx {
			continue
		}
		for i := range mi {
			insert, src := spxBegin+i, copyMap[i]
			if insert < nCoeffs && src >= 0 && src < nCoeffs {
				c.coeffs[insert] = c.coeffs[src]
			}
		}
		if c.spxAtten {
			if spxBegin >= 2 {
				applySPXAtten(&c.coeffs, spxBegin-2, c.spxAttenCode)
			}
			bandStart := spxBegin
			for bnd := range s.spxNbnds {
				if bnd > 0 && wrapflag[bnd] && bandStart >= 2 {
					applySPXAtten(&c.coeffs, bandStart-2, c.spxAttenCode)
				}
				bandStart += s.spxBndsz[bnd]
			}
		}
		spxmant := spxBegin
		for bnd := range s.spxNbnds {
			bandsize := s.spxBndsz[bnd]
			lo, hi := spxmant, min(spxmant+bandsize, nCoeffs)
			var accum float64
			for bin := lo; bin < hi; bin++ {
				v := float64(c.coeffs[bin])
				accum += float64(v * v)
			}
			rms := float32(0)
			if bandsize > 0 && accum > 0 {
				rms = float32(math.Sqrt(accum / float64(bandsize)))
			}
			nblend, sblend := c.spxNBl[bnd], c.spxSBl[bnd]
			nscale, coord := rms*nblend, c.spxCoord[bnd]
			for bin := lo; bin < hi; bin++ {
				blended := float32(c.coeffs[bin]*sblend) + float32(spxNoise(&s.spxNoise)*nscale)
				c.coeffs[bin] = blended * coord * 32
			}
			spxmant += bandsize
		}
		c.endMant = max(c.endMant, spxEnd)
	}
}

// dspBlock runs decouple, rematrix, spectral extension, dynamic-range
// scaling and the inverse MDCT with overlap-add for one audio block.
func (s *ac3State) dspBlock(nfchans int, acmod uint8, lfeon bool) {
	if s.cplInUse {
		start, end := s.cplBegfM, min(s.cplEndfM, nCoeffs)
		nsub := min(s.cplNsubbnd, 18)
		var sbnd2bnd [18]int
		bnd := 0
		for sbnd := range nsub {
			if sbnd > 0 && !s.cplBndstrc[sbnd] {
				bnd++
			}
			sbnd2bnd[sbnd] = bnd
		}
		cplCh := &s.channels[couplingSlot]
		for ch := range nfchans {
			c := &s.channels[ch]
			if !c.inCpl {
				continue
			}
			for sbnd := range nsub {
				band := sbnd2bnd[sbnd]
				if band >= 18 {
					continue
				}
				coord := s.cplCoord[ch][band] * 8
				base := start + sbnd*12
				limit := min(base+12, end)
				for bin := base; bin < limit; bin++ {
					v := cplCh.coeffs[bin] * coord
					if acmod == 2 && ch == 1 && s.cplPhsflg[band] {
						v = -v
					}
					c.coeffs[bin] = v
				}
			}
		}
	}

	if acmod == 2 {
		lastHigh := 252
		if s.cplInUse {
			lastHigh = 36 + 12*int(s.cplBegf)
		}
		lastHiExcl := max(lastHigh+1, 61)
		bands := [4][2]int{{13, 25}, {25, 37}, {37, 61}, {61, lastHiExcl}}
		n := rematBandCountSPX(s.cplInUse, int(s.cplBegf), s.spxInUse, s.spxBegin)
		for i := range n {
			if !s.rematflg[i] {
				continue
			}
			lo, hi := bands[i][0], bands[i][1]
			end := min(min(s.channels[0].endMant, hi), min(s.channels[1].endMant, hi))
			for bin := lo; bin < end; bin++ {
				l, r := s.channels[0].coeffs[bin], s.channels[1].coeffs[bin]
				s.channels[0].coeffs[bin] = l + r
				s.channels[1].coeffs[bin] = l - r
			}
		}
	}

	s.applySpectralExtension(nfchans)

	for ch := range nfchans {
		c := &s.channels[ch]
		g := c.dynrng
		if absFloat(g-1) > 1e-6 {
			for bin := range c.endMant {
				c.coeffs[bin] *= g
			}
		}
	}
	for ch := range nfchans {
		s.synthChannel(&s.channels[ch], false)
	}
	if lfeon {
		s.synthChannel(&s.channels[lfeSlot], true)
	}
}

func absFloat(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}

// synthChannel runs the inverse MDCT, window and overlap-add and
// writes the 256 new samples to c.coeffs[0..256].
func (s *ac3State) synthChannel(c *channelState, lfe bool) {
	var time [512]float32
	if lfe || !c.blksw {
		imdct512(&c.coeffs, &time)
	} else {
		imdct256Pair(&c.coeffs, &time)
	}
	for n := range 256 {
		time[n] *= window[n]
		time[511-n] *= window[n]
	}
	var out [samplesPerBlock]float32
	for n := range 256 {
		out[n] = 2 * (time[n] + c.delay[n])
		c.delay[n] = time[256+n]
	}
	copy(c.coeffs[:samplesPerBlock], out[:])
}
