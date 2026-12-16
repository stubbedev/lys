package ac3

import (
	"fmt"
	"math"
)

// Decoder decodes AC-3 and E-AC-3 syncframes to interleaved signed
// 16-bit PCM. It carries the overlap-add delay lines, exponent reuse
// and coupling state from one packet to the next, so packets must be
// given in stream order; Reset returns it to the start of a stream.
// A Decoder belongs to one goroutine. Its working buffers are reused,
// so steady-state decoding does not allocate.
type Decoder struct {
	state ac3State
	eac3  eac3State
	rate  int
	chans int
	acmod uint8
	lfeon bool
	pcm   [ac3FrameSamples * maxChannels]float32
}

// NewDecoder returns a decoder of AC-3 or E-AC-3 syncframes.
func NewDecoder() (*Decoder, error) {
	prepareTwiddles()
	d := &Decoder{}
	d.Reset()
	return d, nil
}

// Reset discards all stream state: delay lines, exponents, coupling
// and dynamic-range history.
func (d *Decoder) Reset() {
	d.state = newAC3State()
	d.eac3.reset()
	d.rate, d.chans = 0, 0
}

// SampleRate is the sample rate in Hz of the last decoded syncframe.
func (d *Decoder) SampleRate() int { return d.rate }

// Channels is the number of output channels of the last decoded
// syncframe, full-bandwidth channels first and LFE last.
func (d *Decoder) Channels() int { return d.chans }

// Decode decodes one syncframe from packet and appends its interleaved
// 16-bit samples to dst. AC-3 packets produce 1536 frames; E-AC-3
// packets produce 256 times their number of audio blocks.
func (d *Decoder) Decode(dst []int16, packet []byte) ([]int16, error) {
	if len(packet) < 6 {
		return dst, fmt.Errorf("ac3: packet of %d bytes: %w", len(packet), ErrInvalidPacket)
	}
	if packet[0] != 0x0b || packet[1] != 0x77 {
		return dst, fmt.Errorf("ac3: syncword %04x: %w", uint16(packet[0])<<8|uint16(packet[1]), ErrInvalidPacket)
	}
	bsid := packet[5] >> 3
	var (
		samples int
		nchans  int
		rate    int
		err     error
	)
	switch {
	case bsid <= 8:
		samples, nchans, rate, err = d.decodeAC3(packet)
	case bsid >= 11 && bsid <= 16:
		samples, nchans, rate, err = d.decodeEAC3(packet)
	default:
		err = fmt.Errorf("ac3: reserved bsid %d: %w", bsid, ErrInvalidPacket)
	}
	if err != nil {
		return dst, err
	}
	d.rate, d.chans = rate, nchans
	n := samples * nchans
	dst = grow(dst, n)
	base := len(dst) - n
	order := outputOrder(d.acmod, d.lfeon, nchans)
	for i := range samples {
		for j := range nchans {
			v := d.pcm[i*nchans+order[j]] * 32767
			if v > 32767 {
				v = 32767
			} else if v < -32768 {
				v = -32768
			}
			dst[base+i*nchans+j] = int16(v)
		}
	}
	return dst, nil
}

// channelOrder is the order of a syncframe's bitstream channels in
// the output: AC-3's coding order remapped to the WAVE/SMPTE order
// FFmpeg and the windowing layouts use (Tables 5.8 and the A/52
// channel-order convention).
var channelOrder = [8][2][]int{
	{{0, 1}, {0, 1, 2}},
	{{0}, {0, 1}},
	{{0, 1}, {0, 1, 2}},
	{{0, 2, 1}, {0, 2, 1, 3}},
	{{0, 1, 2}, {0, 1, 3, 2}},
	{{0, 2, 1, 3}, {0, 2, 1, 4, 3}},
	{{0, 1, 2, 3}, {0, 1, 4, 2, 3}},
	{{0, 2, 1, 3, 4}, {0, 2, 1, 5, 3, 4}},
}

func outputOrder(acmod uint8, lfeon bool, nchans int) []int {
	l := 0
	if lfeon {
		l = 1
	}
	order := channelOrder[min(int(acmod), len(channelOrder)-1)][l]
	if len(order) == nchans {
		return order
	}
	return identityOrder[:nchans]
}

var identityOrder = [maxChannels]int{0, 1, 2, 3, 4, 5, 6}

func grow(dst []int16, n int) []int16 {
	if cap(dst)-len(dst) < n {
		return append(dst, make([]int16, n)...)
	}
	return dst[:len(dst)+n]
}

// ac3SyncInfo is the 5-byte AC-3 syncinfo.
type ac3SyncInfo struct {
	fscod      int
	frmsizecod int
	rate       int
	frameBytes int
}

func parseAC3SyncInfo(data []byte) (ac3SyncInfo, error) {
	if len(data) < 5 {
		return ac3SyncInfo{}, fmt.Errorf("ac3: syncinfo of %d bytes: %w", len(data), ErrInvalidPacket)
	}
	fscod := int(data[4] >> 6)
	frmsizecod := int(data[4] & 0x3f)
	if fscod > 2 {
		return ac3SyncInfo{}, fmt.Errorf("ac3: reserved fscod %d: %w", fscod, ErrInvalidPacket)
	}
	fl, ok := frameLength(fscod, frmsizecod)
	if !ok {
		return ac3SyncInfo{}, fmt.Errorf("ac3: invalid frmsizecod %d: %w", frmsizecod, ErrInvalidPacket)
	}
	return ac3SyncInfo{fscod: fscod, frmsizecod: frmsizecod, rate: sampleRates[fscod], frameBytes: fl}, nil
}

// ac3Bsi is the base AC-3 bit stream information.
type ac3Bsi struct {
	bsid     int
	bsmod    int
	acmod    uint8
	nfchans  int
	lfeon    bool
	nchans   int
	dialnorm int
}

// parseAC3BSI parses the BSI at the current position of r, leaving r at
// the first audio block's first bit.
func parseAC3BSI(r *bitReader, si ac3SyncInfo) (ac3Bsi, error) {
	var b ac3Bsi
	b.bsid = int(r.u(5))
	b.bsmod = int(r.u(3))
	b.acmod = uint8(r.u(3))
	b.nfchans = acmodNFchans[b.acmod]
	if b.acmod&1 != 0 && b.acmod != 1 {
		r.u(2) // cmixlev
	}
	if b.acmod&4 != 0 {
		r.u(2) // surmixlev
	}
	if b.acmod == 2 {
		r.u(2) // dsurmod
	}
	b.lfeon = r.flag()
	b.nchans = b.nfchans
	if b.lfeon {
		b.nchans++
	}
	b.dialnorm = int(r.u(5))
	if b.dialnorm == 0 {
		b.dialnorm = 31
	}
	if r.flag() { // compre
		r.u(8)
	}
	if r.flag() { // langcode
		r.u(8)
	}
	if r.flag() { // audprodie
		r.u(5)
		r.u(2)
	}
	if b.acmod == 0 {
		r.u(5)        // dialnorm2
		if r.flag() { // compr2e
			r.u(8)
		}
		if r.flag() { // langcod2e
			r.u(8)
		}
		if r.flag() { // audprodi2e
			r.u(5)
			r.u(2)
		}
	}
	r.u(1) // copyrightb
	r.u(1) // origbs
	if b.bsid == 6 {
		if r.flag() { // xbsi1e
			r.u(2)
			r.u(3)
			r.u(3)
			r.u(3)
			r.u(3)
		}
		if r.flag() { // xbsi2e
			r.u(2)
			r.u(2)
			r.u(1)
			r.u(8)
			r.u(1)
		}
	} else {
		if r.flag() { // timecod1e
			r.u(14)
		}
		if r.flag() { // timecod2e
			r.u(14)
		}
	}
	if r.flag() { // addbsie
		n := int(r.u(6)) + 1
		r.skip(n * 8)
	}
	if r.err != nil {
		return b, r.err
	}
	if b.bsid > 8 {
		return b, fmt.Errorf("ac3: bsid %d in base AC-3 BSI: %w", b.bsid, ErrInvalidPacket)
	}
	_ = si
	return b, nil
}

// decodeAC3 decodes one base AC-3 syncframe into d.pcm.
func (d *Decoder) decodeAC3(packet []byte) (samples, nchans, rate int, err error) {
	si, err := parseAC3SyncInfo(packet)
	if err != nil {
		return 0, 0, 0, err
	}
	if len(packet) < si.frameBytes {
		return 0, 0, 0, fmt.Errorf("ac3: frame of %d bytes in packet of %d: %w", si.frameBytes, len(packet), ErrInvalidPacket)
	}
	frame := packet[:si.frameBytes]
	r := &bitReader{}
	r.reset(frame[5:])
	bsi, err := parseAC3BSI(r, si)
	if err != nil {
		return 0, 0, 0, err
	}
	d.state.clearDeltnseg()
	for blk := range blocksPerFrame {
		d.state.blkidx = blk
		if err := d.parseAC3Block(r, si, &bsi); err != nil {
			return 0, 0, 0, fmt.Errorf("ac3: block %d: %w", blk, err)
		}
		base := blk * samplesPerBlock * bsi.nchans
		for n := range samplesPerBlock {
			for ch := range bsi.nfchans {
				d.pcm[base+n*bsi.nchans+ch] = d.state.channels[ch].coeffs[n]
			}
			if bsi.lfeon {
				d.pcm[base+n*bsi.nchans+bsi.nfchans] = d.state.channels[lfeSlot].coeffs[n]
			}
		}
	}
	d.acmod, d.lfeon = bsi.acmod, bsi.lfeon
	return ac3FrameSamples, bsi.nchans, si.rate, nil
}

func (d *Decoder) parseAC3Block(r *bitReader, si ac3SyncInfo, bsi *ac3Bsi) error {
	s := &d.state
	nfchans, acmod := bsi.nfchans, bsi.acmod
	for ch := range nfchans {
		s.channels[ch].blksw = r.flag()
	}
	for ch := range nfchans {
		s.channels[ch].dithflag = r.flag()
	}
	if r.flag() { // dynrnge
		w := uint8(r.u(8))
		g := dynrngToLinear(w)
		for ch := range nfchans {
			s.channels[ch].dynrng = g
		}
	} else if s.blkidx == 0 {
		for ch := range nfchans {
			s.channels[ch].dynrng = 1
		}
	}
	if acmod == 0 {
		if r.flag() { // dynrng2e
			g := dynrngToLinear(uint8(r.u(8)))
			s.channels[1].dynrng = g
		} else if s.blkidx == 0 {
			s.channels[1].dynrng = 1
		}
	}
	if r.flag() { // cplstre
		s.cplInUse = r.flag()
		if s.cplInUse {
			for ch := range nfchans {
				s.channels[ch].inCpl = r.flag()
			}
			if acmod == 2 {
				s.phsflginu = r.flag()
			} else {
				s.phsflginu = false
			}
			s.cplBegf = uint8(r.u(4))
			s.cplEndf = uint8(r.u(4))
			nsub := 3 + int(s.cplEndf) - int(s.cplBegf)
			if nsub < 1 || nsub > 18 {
				return fmt.Errorf("coupling sub-bands %d: %w", nsub, ErrInvalidPacket)
			}
			s.cplNsubbnd = nsub
			s.cplBndstrc[0] = false
			for bnd := 1; bnd < nsub; bnd++ {
				s.cplBndstrc[bnd] = r.flag()
			}
			nbnd := nsub
			for bnd := 1; bnd < nsub; bnd++ {
				if s.cplBndstrc[bnd] {
					nbnd--
				}
			}
			s.cplNbnd = nbnd
			s.cplBegfM = 37 + 12*int(s.cplBegf)
			s.cplEndfM = 37 + 12*(int(s.cplEndf)+3)
		}
	}
	if s.cplInUse {
		any := false
		for ch := range nfchans {
			if !s.channels[ch].inCpl {
				continue
			}
			if r.flag() { // cplcoe
				any = true
				mstr := int(r.u(2))
				for bnd := range s.cplNbnd {
					if bnd >= 18 {
						break
					}
					exp := int(r.u(4))
					comant := int(r.u(4))
					mant := float32(comant+16) / 32
					if exp == 15 {
						mant = float32(comant) / 16
					}
					s.cplCoord[ch][bnd] = mant * pow2(-(exp + 3*mstr))
				}
				s.cplCoordOK[ch] = true
			}
		}
		if acmod == 2 && s.phsflginu && any {
			for bnd := range s.cplNbnd {
				if bnd >= 18 {
					break
				}
				s.cplPhsflg[bnd] = r.flag()
			}
		}
	}
	if acmod == 2 {
		if r.flag() { // rematstr
			n := rematBandCount(s.cplInUse, int(s.cplBegf))
			for i := range n {
				s.rematflg[i] = r.flag()
			}
		}
	}
	var cplexpstr uint8
	if s.cplInUse {
		cplexpstr = uint8(r.u(2))
	}
	var chexpstr [maxFBW]uint8
	for ch := range nfchans {
		chexpstr[ch] = uint8(r.u(2))
	}
	var lfeexpstr uint8
	if bsi.lfeon {
		lfeexpstr = uint8(r.u(1))
	}
	if r.err != nil {
		return r.err
	}
	var chbwcod [maxFBW]uint8
	for ch := range nfchans {
		if chexpstr[ch] != 0 && !s.channels[ch].inCpl {
			chbwcod[ch] = uint8(r.u(6))
			if chbwcod[ch] > 60 {
				return fmt.Errorf("chbwcod %d: %w", chbwcod[ch], ErrInvalidPacket)
			}
		}
	}
	if s.cplInUse && cplexpstr != 0 {
		cplabsexp := int(r.u(4))
		grpsize := expGroupSize(cplexpstr)
		ncplgrps := (s.cplEndfM - s.cplBegfM) / (grpsize * 3)
		var raw [nCoeffs]int
		if err := decodeExponents(r, cplabsexp<<1, ncplgrps, int(cplexpstr), raw[:ncplgrps*3]); err != nil {
			return err
		}
		for i, e := range raw[:ncplgrps*3] {
			idx := s.cplBegfM + i*grpsize
			for j := range grpsize {
				if idx+j < nCoeffs {
					s.channels[couplingSlot].exp[idx+j] = uint8(clampInt(e, 0, 24))
				}
			}
		}
	}
	for ch := range nfchans {
		if chexpstr[ch] == 0 {
			if s.blkidx == 0 {
				return fmt.Errorf("channel %d has no exponents in block 0: %w", ch, ErrInvalidPacket)
			}
			continue
		}
		end := 37 + 3*(int(chbwcod[ch])+12)
		if s.channels[ch].inCpl {
			end = s.cplBegfM
		}
		s.channels[ch].endMant = end
		absexp := int(r.u(4))
		grpsize := expGroupSize(chexpstr[ch])
		nchgrps := 0
		switch chexpstr[ch] {
		case 1:
			nchgrps = (end - 1) / 3
		case 2:
			nchgrps = (end - 1 + 3) / 6
		case 3:
			nchgrps = (end - 1 + 9) / 12
		}
		var raw [nCoeffs]int
		if err := decodeExponents(r, absexp, nchgrps, int(chexpstr[ch]), raw[:nchgrps*3]); err != nil {
			return err
		}
		s.channels[ch].exp[0] = uint8(clampInt(absexp, 0, 24))
		for i, e := range raw[:nchgrps*3] {
			base := i*grpsize + 1
			for j := range grpsize {
				if base+j < end && base+j < nCoeffs {
					s.channels[ch].exp[base+j] = uint8(clampInt(e, 0, 24))
				}
			}
		}
		r.u(2) // gainrng
	}
	if bsi.lfeon {
		c := &s.channels[lfeSlot]
		c.endMant = 7
		if lfeexpstr != 0 {
			absexp := int(r.u(4))
			var raw [6]int
			if err := decodeExponents(r, absexp, 2, 1, raw[:]); err != nil {
				return err
			}
			c.exp[0] = uint8(clampInt(absexp, 0, 24))
			for i := range 6 {
				if i+1 < 7 {
					c.exp[i+1] = uint8(clampInt(raw[i], 0, 24))
				}
			}
		}
	}
	if r.flag() { // baie
		s.sdcycod = uint8(r.u(2))
		s.fdcycod = uint8(r.u(2))
		s.sgaincod = uint8(r.u(2))
		s.dbpbcod = uint8(r.u(2))
		s.floorcod = uint8(r.u(3))
	}
	if r.flag() { // snroffste
		s.snroffstCoarse = uint8(r.u(6))
		if s.cplInUse {
			s.cplFsnroffst = uint8(r.u(4))
			s.cplFgaincod = uint8(r.u(3))
		}
		for ch := range nfchans {
			s.fsnroffst[ch] = uint8(r.u(4))
			s.fgaincod[ch] = uint8(r.u(3))
		}
		if bsi.lfeon {
			s.lfeFsnroffst = uint8(r.u(4))
			s.lfeFgaincod = uint8(r.u(3))
		}
	}
	if s.cplInUse {
		if r.flag() { // cplleake
			s.cplFleak = uint8(r.u(3))
			s.cplSleak = uint8(r.u(3))
		}
	}
	if r.flag() { // deltbaie
		var cplDeltbae uint32
		if s.cplInUse {
			cplDeltbae = r.u(2)
		}
		var deltbae [maxFBW]uint32
		for ch := range nfchans {
			deltbae[ch] = r.u(2)
		}
		if s.cplInUse {
			parseDelta(s, couplingSlot, cplDeltbae, r)
		}
		for ch := range nfchans {
			parseDelta(s, ch, deltbae[ch], r)
		}
	} else if s.blkidx == 0 {
		s.clearDeltnseg()
	}
	if r.flag() { // skiple
		r.skip(int(r.u(9)) * 8)
	}
	if r.err != nil {
		return r.err
	}
	for ch := range nfchans {
		s.runBitAllocation(ch, 0, s.channels[ch].endMant, si.fscod, int(s.fsnroffst[ch]), int(s.fgaincod[ch]), false)
	}
	if s.cplInUse {
		s.runBitAllocation(couplingSlot, s.cplBegfM, s.cplEndfM, si.fscod, int(s.cplFsnroffst), int(s.cplFgaincod), true)
	}
	if bsi.lfeon {
		s.runBitAllocation(lfeSlot, 0, 7, si.fscod, int(s.lfeFsnroffst), int(s.lfeFgaincod), false)
	}
	if err := s.unpackMantissas(r, nfchans, bsi.lfeon); err != nil {
		return err
	}
	s.dspBlock(nfchans, acmod, bsi.lfeon)
	return nil
}

func expGroupSize(strategy uint8) int {
	switch strategy {
	case 2:
		return 2
	case 3:
		return 4
	}
	return 1
}

func parseDelta(s *ac3State, ch int, mode uint32, r *bitReader) {
	switch mode {
	case 1:
		nseg := min(int(r.u(3))+1, 8)
		s.deltnseg[ch] = nseg
		for seg := range nseg {
			s.deltoffst[ch][seg] = uint8(r.u(5))
			s.deltlen[ch][seg] = uint8(r.u(4))
			s.deltba[ch][seg] = uint8(r.u(3))
		}
	case 2:
		s.deltnseg[ch] = 0
	}
}

func pow2(exp int) float32 {
	if exp < -149 {
		return 0
	}
	return float32(math.Ldexp(1, exp))
}
