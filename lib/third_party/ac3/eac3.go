package ac3

import (
	"fmt"
	"math"
)

type eac3State struct{}

func (e *eac3State) reset() {}

type eac3Bsi struct {
	strmtyp    uint8
	frmsiz     int
	fscod      uint8
	numblkscod uint8
	numBlocks  int
	acmod      uint8
	nfchans    int
	lfeon      bool
	nchans     int
	bsid       uint8
	rate       int
	frameBytes int
}

type eac3Audfrm struct {
	expstre      bool
	ahte         bool
	snroffststr  uint8
	transproce   bool
	blkswe       bool
	dithflage    bool
	bamode       bool
	frmfgaincode bool
	dbaflde      bool
	skipflde     bool
	spxattene    bool

	cplinu  [maxBlocksPerFrame]bool
	cplstre [maxBlocksPerFrame]bool

	cplexpstr [maxBlocksPerFrame]uint8
	chexpstr  [maxBlocksPerFrame][maxFBW]uint8
	lfeexpstr [maxBlocksPerFrame]uint8

	frmcsnroffst uint8
	frmfsnroffst uint8

	spxAtten     [maxFBW]bool
	spxAttenCode [maxFBW]uint8
}

// decodeEAC3 decodes one E-AC-3 syncframe from packet into d.pcm.
func (d *Decoder) decodeEAC3(packet []byte) (samples, nchans, rate int, err error) {
	r := &bitReader{}
	r.reset(packet[2:])
	bsi, err := parseEAC3BSI(r)
	if err != nil {
		return 0, 0, 0, err
	}
	if bsi.frameBytes > len(packet) {
		return 0, 0, 0, fmt.Errorf("eac3: frame of %d bytes in packet of %d: %w", bsi.frameBytes, len(packet), ErrInvalidPacket)
	}
	if bsi.strmtyp == 1 { // dependent
		return 0, 0, 0, fmt.Errorf("eac3: dependent substream: %w", ErrUnsupported)
	}
	aud, err := parseEAC3Audfrm(r, &bsi)
	if err != nil {
		return 0, 0, 0, err
	}
	if aud.ahte {
		return 0, 0, 0, fmt.Errorf("eac3: adaptive hybrid transform: %w", ErrUnsupported)
	}
	d.acmod, d.lfeon = bsi.acmod, bsi.lfeon
	return d.decodeEAC3Blocks(r, &bsi, &aud)
}

func parseEAC3BSI(r *bitReader) (eac3Bsi, error) {
	var b eac3Bsi
	b.strmtyp = uint8(r.u(2))
	if b.strmtyp == 3 {
		return b, fmt.Errorf("eac3: reserved strmtyp 3: %w", ErrInvalidPacket)
	}
	r.u(3) // substreamid
	b.frmsiz = int(r.u(11))
	b.frameBytes = (b.frmsiz + 1) * 2
	if b.frameBytes < 8 {
		return b, fmt.Errorf("eac3: frame of %d bytes: %w", b.frameBytes, ErrInvalidPacket)
	}
	b.fscod = uint8(r.u(2))
	if b.fscod == 3 {
		fscod2 := uint8(r.u(2))
		if fscod2 == 3 {
			return b, fmt.Errorf("eac3: reserved fscod2 3: %w", ErrInvalidPacket)
		}
		b.rate = [...]int{24000, 22050, 16000}[fscod2]
		b.numblkscod = 3
	} else {
		b.rate = sampleRates[b.fscod]
		b.numblkscod = uint8(r.u(2))
	}
	b.numBlocks = [...]int{1, 2, 3, 6}[b.numblkscod]
	b.acmod = uint8(r.u(3))
	b.nfchans = acmodNFchans[b.acmod]
	b.lfeon = r.flag()
	b.nchans = b.nfchans
	if b.lfeon {
		b.nchans++
	}
	b.bsid = uint8(r.u(5))
	if b.bsid == 9 || b.bsid == 10 || b.bsid > 16 {
		return b, fmt.Errorf("eac3: reserved or invalid bsid %d: %w", b.bsid, ErrInvalidPacket)
	}
	if b.bsid <= 10 {
		return b, fmt.Errorf("eac3: bsid %d is base AC-3: %w", b.bsid, ErrUnsupported)
	}
	r.u(5)        // dialnorm
	if r.flag() { // compre
		r.u(8)
	}
	if b.acmod == 0 {
		r.u(5)
		if r.flag() { // compr2e
			r.u(8)
		}
	}
	if b.strmtyp == 1 { // dependent chanmap
		if r.flag() {
			r.u(16)
		}
	}
	if r.flag() { // mixmdate
		parseEAC3Mixing(r, &b)
	}
	if r.flag() { // infomdate
		parseEAC3Informational(r, &b)
	}
	if r.flag() { // addbsie
		n := int(r.u(6)) + 1
		r.skip(n * 8)
	}
	if r.err != nil {
		return b, r.err
	}
	return b, nil
}

func parseEAC3Mixing(r *bitReader, b *eac3Bsi) {
	if b.acmod > 2 {
		r.u(2) // dmixmod
	}
	if b.acmod&1 != 0 && b.acmod > 2 {
		r.u(3)
		r.u(3)
	}
	if b.acmod&4 != 0 {
		r.u(3)
		r.u(3)
	}
	if b.lfeon {
		if r.flag() { // lfemixlevcode
			r.u(5)
		}
	}
	if b.strmtyp == 0 {
		if r.flag() { // pgmscle
			r.u(6)
		}
		if b.acmod == 0 {
			if r.flag() { // pgmscl2e
				r.u(6)
			}
		}
		if r.flag() { // extpgmscle
			r.u(6)
		}
		switch r.u(2) { // mixdef
		case 0:
		case 1:
			r.u(1)
			r.u(1)
			r.u(3)
		case 2:
			r.u(12)
		case 3:
			mixdeflen := int(r.u(5))
			r.skip(8 * (mixdeflen + 2))
		}
		if b.acmod < 2 {
			if r.flag() { // paninfoe
				r.u(8)
				r.u(6)
			}
			if b.acmod == 0 {
				if r.flag() { // paninfo2e
					r.u(8)
					r.u(6)
				}
			}
		}
		if r.flag() { // frmmixcfginfoe
			if b.numblkscod == 0 {
				r.u(5)
			} else {
				for range b.numBlocks {
					if r.flag() {
						r.u(5)
					}
				}
			}
		}
	}
}

func parseEAC3Informational(r *bitReader, b *eac3Bsi) {
	r.u(3) // bsmod
	r.u(1) // copyrightb
	r.u(1) // origbs
	if b.acmod == 2 {
		r.u(4)
	}
	if b.acmod >= 6 {
		r.u(2)
	}
	if r.flag() { // audprodie
		r.u(5)
		r.u(2)
		r.u(1)
	}
	if b.acmod == 0 {
		if r.flag() { // audprodi2e
			r.u(5)
			r.u(2)
			r.u(1)
		}
	}
	if b.fscod < 3 {
		r.u(1) // sourcefscod
	}
	if b.strmtyp == 0 && b.numblkscod != 3 {
		r.u(1) // convsync
	}
	if b.strmtyp == 2 {
		if b.numBlocks == maxBlocksPerFrame || r.flag() {
			r.u(6)
		}
	}
}

func parseEAC3Audfrm(r *bitReader, bsi *eac3Bsi) (eac3Audfrm, error) {
	var a eac3Audfrm
	if bsi.numBlocks == maxBlocksPerFrame {
		a.expstre = r.flag()
		a.ahte = r.flag()
	} else {
		a.expstre = true
	}
	a.snroffststr = uint8(r.u(2))
	a.transproce = r.flag()
	a.blkswe = r.flag()
	a.dithflage = r.flag()
	a.bamode = r.flag()
	a.frmfgaincode = r.flag()
	a.dbaflde = r.flag()
	a.skipflde = r.flag()
	a.spxattene = r.flag()

	ncplblks := 0
	if bsi.acmod > 1 {
		first := r.flag()
		a.cplinu[0] = first
		a.cplstre[0] = true
		if first {
			ncplblks++
		}
		last := first
		for blk := 1; blk < bsi.numBlocks; blk++ {
			st := r.flag()
			a.cplstre[blk] = st
			if st {
				last = r.flag()
			}
			a.cplinu[blk] = last
			if last {
				ncplblks++
			}
		}
	}
	if a.expstre {
		for blk := range bsi.numBlocks {
			if a.cplinu[blk] {
				a.cplexpstr[blk] = uint8(r.u(2))
			}
			for ch := range bsi.nfchans {
				a.chexpstr[blk][ch] = uint8(r.u(2))
			}
		}
	} else {
		if bsi.acmod > 1 && ncplblks > 0 {
			row := eac3FrameExpStrat[r.u(5)]
			for blk := range bsi.numBlocks {
				a.cplexpstr[blk] = row[blk]
			}
		}
		for ch := range bsi.nfchans {
			row := eac3FrameExpStrat[r.u(5)]
			for blk := range bsi.numBlocks {
				a.chexpstr[blk][ch] = row[blk]
			}
		}
	}
	if bsi.lfeon {
		for blk := range bsi.numBlocks {
			a.lfeexpstr[blk] = uint8(r.u(1))
		}
	}
	if bsi.strmtyp == 0 {
		present := true
		if bsi.numBlocks != maxBlocksPerFrame {
			present = r.flag()
		}
		if present {
			for range bsi.nfchans {
				r.u(5)
			}
		}
	}
	if a.ahte {
		return a, r.err
	}
	if a.snroffststr == 0 {
		a.frmcsnroffst = uint8(r.u(6))
		a.frmfsnroffst = uint8(r.u(4))
	}
	if a.transproce {
		for range bsi.nfchans {
			if r.flag() {
				r.u(10)
				r.u(8)
			}
		}
	}
	if a.spxattene {
		for ch := range bsi.nfchans {
			a.spxAtten[ch] = r.flag()
			if a.spxAtten[ch] {
				a.spxAttenCode[ch] = uint8(r.u(5))
			}
		}
	}
	if bsi.numBlocks != 1 {
		if r.flag() { // blkstrtinfoe
			bitLen := 0
			for v := bsi.frameBytes - 2; v > 0; v >>= 1 {
				bitLen++
			}
			if bitLen > 0 {
				bitLen--
			}
			r.skip((bsi.numBlocks - 1) * (4 + bitLen))
		}
	}
	if r.err != nil {
		return a, r.err
	}
	return a, nil
}

func (d *Decoder) decodeEAC3Blocks(r *bitReader, bsi *eac3Bsi, aud *eac3Audfrm) (samples, nchans, rate int, err error) {
	s := &d.state
	nfchans, nch := bsi.nfchans, bsi.nchans
	for ch := range s.channels {
		if ch >= maxFBW {
			s.channels[ch].inCpl = false
		}
	}
	s.cplInUse = false
	s.spxInUse = false
	for ch := range nfchans {
		s.channels[ch].inCpl = false
		s.channels[ch].inSpx = false
		if aud.spxattene {
			s.channels[ch].spxAtten = aud.spxAtten[ch]
			s.channels[ch].spxAttenCode = aud.spxAttenCode[ch]
		} else {
			s.channels[ch].spxAtten = false
			s.channels[ch].spxAttenCode = 0
		}
	}
	s.clearDeltnseg()
	fscod := 0
	switch bsi.rate {
	case 44100:
		fscod = 1
	case 32000:
		fscod = 2
	}
	var firstcplcos [maxFBW]bool
	for i := range firstcplcos {
		firstcplcos[i] = true
	}
	firstcplleak := true
	firstCplStrategy := true
	var firstspxcos [maxFBW]bool
	for i := range firstspxcos {
		firstspxcos[i] = true
	}
	for blk := range bsi.numBlocks {
		s.blkidx = blk
		if aud.blkswe {
			for ch := range nfchans {
				s.channels[ch].blksw = r.flag()
			}
		} else {
			for ch := range nfchans {
				s.channels[ch].blksw = false
			}
		}
		if aud.dithflage {
			for ch := range nfchans {
				s.channels[ch].dithflag = r.flag()
			}
		} else {
			for ch := range nfchans {
				s.channels[ch].dithflag = true
			}
		}
		if r.flag() { // dynrnge
			g := dynrngToLinear(uint8(r.u(8)))
			for ch := range nfchans {
				s.channels[ch].dynrng = g
			}
		} else if blk == 0 {
			for ch := range nfchans {
				s.channels[ch].dynrng = 1
			}
		}
		if bsi.acmod == 0 {
			if r.flag() { // dynrng2e
				s.channels[1].dynrng = dynrngToLinear(uint8(r.u(8)))
			} else if blk == 0 {
				s.channels[1].dynrng = 1
			}
		}
		if blk == 0 || r.flag() { // spxstre
			if r.flag() { // spxinu
				s.spxInUse = true
				if bsi.acmod == 1 {
					s.channels[0].inSpx = true
				} else {
					for ch := range nfchans {
						s.channels[ch].inSpx = r.flag()
					}
				}
				s.spxStrtf = uint8(r.u(2))
				spxbegf := int(r.u(3))
				spxendf := int(r.u(3))
				if spxbegf < 6 {
					s.spxBegin = spxbegf + 2
				} else {
					s.spxBegin = spxbegf*2 - 3
				}
				if spxendf < 3 {
					s.spxEnd = spxendf + 5
				} else {
					s.spxEnd = spxendf*2 + 3
				}
				if s.spxEnd <= s.spxBegin || s.spxEnd > 17 {
					return 0, 0, 0, fmt.Errorf("eac3: block %d: SPX range %d..%d: %w", blk, s.spxBegin, s.spxEnd, ErrInvalidPacket)
				}
				if r.flag() { // spxbndstrce
					s.spxBndstrc = [18]bool{}
					for bnd := s.spxBegin + 1; bnd < s.spxEnd; bnd++ {
						s.spxBndstrc[bnd] = r.flag()
					}
				} else {
					allFirst := true
					for ch := range nfchans {
						if !firstspxcos[ch] {
							allFirst = false
						}
					}
					if allFirst {
						s.spxBndstrc = defaultSPXBndstrc
					}
				}
				nbnds := 1
				var sztab [18]int
				sztab[0] = 12
				for bnd := s.spxBegin + 1; bnd < s.spxEnd; bnd++ {
					if !s.spxBndstrc[bnd] {
						sztab[nbnds] = 12
						nbnds++
					} else {
						sztab[nbnds-1] += 12
					}
				}
				s.spxNbnds = nbnds
				s.spxBndsz = sztab
			} else {
				s.spxInUse = false
				for ch := range nfchans {
					s.channels[ch].inSpx = false
					firstspxcos[ch] = true
				}
			}
		}
		if s.spxInUse {
			for ch := range nfchans {
				c := &s.channels[ch]
				if !c.inSpx {
					firstspxcos[ch] = true
					continue
				}
				spxcoe := true
				if firstspxcos[ch] {
					firstspxcos[ch] = false
				} else {
					spxcoe = r.flag()
				}
				if !spxcoe {
					continue
				}
				spxblnd := float32(r.u(5))
				mstr := int(r.u(2))
				noffset := float32(spxblnd / 32)
				beginTC := float32(25 + 12*s.spxBegin)
				endTC := float32(25 + 12*s.spxEnd)
				spxmant := beginTC
				for bnd := range s.spxNbnds {
					bandsize := float32(s.spxBndsz[bnd])
					nratio := (spxmant+float32(0.5*bandsize))/endTC - noffset
					if nratio < 0 {
						nratio = 0
					} else if nratio > 1 {
						nratio = 1
					}
					c.spxNBl[bnd] = sqrt32(nratio)
					c.spxSBl[bnd] = sqrt32(1 - nratio)
					spxmant += bandsize
				}
				for bnd := range s.spxNbnds {
					exp := int(r.u(4))
					comant := float32(r.u(2))
					temp := (comant + 4) / 8
					if exp == 15 {
						temp = comant / 4
					}
					c.spxCoord[bnd] = temp * pow2(-(exp + 3*mstr))
				}
			}
		}

		cplinu := aud.cplinu[blk]
		if aud.cplstre[blk] {
			if cplinu {
				if r.flag() { // ecplinu
					return 0, 0, 0, fmt.Errorf("eac3: block %d: enhanced coupling: %w", blk, ErrUnsupported)
				}
				if bsi.acmod == 2 {
					s.channels[0].inCpl = true
					s.channels[1].inCpl = true
				} else {
					for ch := range nfchans {
						s.channels[ch].inCpl = r.flag()
					}
				}
				if bsi.acmod == 2 {
					s.phsflginu = r.flag()
				} else {
					s.phsflginu = false
				}
				s.cplBegf = uint8(r.u(4))
				if s.spxInUse {
					s.cplEndf = uint8(max(s.spxBegin-4, 0))
				} else {
					s.cplEndf = uint8(r.u(4))
				}
				nsub := 3 + int(s.cplEndf) - int(s.cplBegf)
				if nsub < 1 || nsub > 18 {
					return 0, 0, 0, fmt.Errorf("eac3: block %d: coupling sub-bands %d: %w", blk, nsub, ErrInvalidPacket)
				}
				s.cplNsubbnd = nsub
				if r.flag() { // cplbndstrce
					s.cplBndstrc[0] = false
					for bnd := 1; bnd < nsub; bnd++ {
						s.cplBndstrc[bnd] = r.flag()
					}
					for bnd := nsub; bnd < 18; bnd++ {
						s.cplBndstrc[bnd] = false
					}
				} else if firstCplStrategy {
					s.cplBndstrc[0] = false
					for bnd := 1; bnd < nsub; bnd++ {
						abs := int(s.cplBegf) + bnd
						s.cplBndstrc[bnd] = abs < len(defaultCPLBndstrc) && defaultCPLBndstrc[abs]
					}
					for bnd := nsub; bnd < 18; bnd++ {
						s.cplBndstrc[bnd] = false
					}
				}
				firstCplStrategy = false
				s.cplBegfM = 37 + 12*int(s.cplBegf)
				s.cplEndfM = 37 + 12*(int(s.cplEndf)+3)
				nbnd := nsub
				for bnd := 1; bnd < nsub; bnd++ {
					if s.cplBndstrc[bnd] {
						nbnd--
					}
				}
				s.cplNbnd = nbnd
				s.cplInUse = true
			} else {
				for ch := range nfchans {
					s.channels[ch].inCpl = false
					firstcplcos[ch] = true
				}
				firstcplleak = true
				s.phsflginu = false
				s.cplInUse = false
			}
		}
		if cplinu {
			any := false
			for ch := range nfchans {
				if !s.channels[ch].inCpl {
					firstcplcos[ch] = true
					continue
				}
				cplcoe := true
				if firstcplcos[ch] {
					firstcplcos[ch] = false
				} else {
					cplcoe = r.flag()
				}
				if !cplcoe {
					continue
				}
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
			if bsi.acmod == 2 && s.phsflginu && any {
				for bnd := range s.cplNbnd {
					if bnd >= 18 {
						break
					}
					s.cplPhsflg[bnd] = r.flag()
				}
			}
		}
		if bsi.acmod == 2 {
			rematstr := blk == 0 || r.flag()
			if rematstr {
				n := rematBandCountSPX(cplinu, int(s.cplBegf), s.spxInUse, s.spxBegin)
				for i := range n {
					s.rematflg[i] = r.flag()
				}
			}
		}
		cplexpstr := uint8(0)
		if cplinu {
			cplexpstr = aud.cplexpstr[blk]
		}
		chexpstr := aud.chexpstr[blk]
		lfeexpstr := uint8(0)
		if bsi.lfeon {
			lfeexpstr = aud.lfeexpstr[blk]
		}
		var chbwcod [maxFBW]uint8
		for ch := range nfchans {
			if chexpstr[ch] != 0 && !s.channels[ch].inCpl && !s.channels[ch].inSpx {
				chbwcod[ch] = uint8(r.u(6))
				if chbwcod[ch] > 60 {
					return 0, 0, 0, fmt.Errorf("eac3: block %d: chbwcod %d: %w", blk, chbwcod[ch], ErrInvalidPacket)
				}
			}
		}
		if cplinu && cplexpstr != 0 {
			cplabsexp := int(r.u(4))
			grpsize := expGroupSize(cplexpstr)
			ncplgrps := (s.cplEndfM - s.cplBegfM) / (grpsize * 3)
			var raw [nCoeffs]int
			if err := decodeExponents(r, cplabsexp<<1, ncplgrps, int(cplexpstr), raw[:ncplgrps*3]); err != nil {
				return 0, 0, 0, err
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
			c := &s.channels[ch]
			if chexpstr[ch] != 0 {
				end := 37 + 3*(int(chbwcod[ch])+12)
				if c.inCpl {
					end = s.cplBegfM
				} else if c.inSpx {
					end = 25 + 12*s.spxBegin
				}
				c.endMant = end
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
					return 0, 0, 0, err
				}
				c.exp[0] = uint8(clampInt(absexp, 0, 24))
				for i, e := range raw[:nchgrps*3] {
					base := i*grpsize + 1
					for j := range grpsize {
						if base+j < end && base+j < nCoeffs {
							c.exp[base+j] = uint8(clampInt(e, 0, 24))
						}
					}
				}
				r.u(2) // gainrng
			} else if blk == 0 {
				return 0, 0, 0, fmt.Errorf("eac3: block 0: channel %d has no exponents: %w", ch, ErrInvalidPacket)
			} else if c.inCpl {
				c.endMant = s.cplBegfM
			} else if c.inSpx {
				c.endMant = 25 + 12*s.spxBegin
			}
		}
		if bsi.lfeon {
			c := &s.channels[lfeSlot]
			c.endMant = 7
			if lfeexpstr != 0 {
				absexp := int(r.u(4))
				var raw [6]int
				if err := decodeExponents(r, absexp, 2, 1, raw[:]); err != nil {
					return 0, 0, 0, err
				}
				c.exp[0] = uint8(clampInt(absexp, 0, 24))
				for i := range 6 {
					if i+1 < 7 {
						c.exp[i+1] = uint8(clampInt(raw[i], 0, 24))
					}
				}
			} else if blk == 0 {
				return 0, 0, 0, fmt.Errorf("eac3: block 0: LFE has no exponents: %w", ErrInvalidPacket)
			}
		}
		if aud.bamode {
			if r.flag() { // baie
				s.sdcycod = uint8(r.u(2))
				s.fdcycod = uint8(r.u(2))
				s.sgaincod = uint8(r.u(2))
				s.dbpbcod = uint8(r.u(2))
				s.floorcod = uint8(r.u(3))
			} else if blk == 0 {
				s.sdcycod, s.fdcycod, s.sgaincod, s.dbpbcod, s.floorcod = 2, 1, 1, 2, 7
			}
		} else if blk == 0 {
			s.sdcycod, s.fdcycod, s.sgaincod, s.dbpbcod, s.floorcod = 2, 1, 1, 2, 7
		}
		if blk == 0 {
			for ch := range nfchans {
				s.fgaincod[ch] = 4
			}
			s.lfeFgaincod = 4
			s.cplFgaincod = 4
		}
		if aud.snroffststr == 0 {
			if blk == 0 {
				s.snroffstCoarse = aud.frmcsnroffst
				for ch := range nfchans {
					s.fsnroffst[ch] = aud.frmfsnroffst
				}
				s.lfeFsnroffst = aud.frmfsnroffst
				s.cplFsnroffst = aud.frmfsnroffst
			}
		} else {
			snroffste := blk == 0 || r.flag()
			if snroffste {
				s.snroffstCoarse = uint8(r.u(6))
				if aud.snroffststr == 1 {
					fsn := uint8(r.u(4))
					s.cplFsnroffst = fsn
					for ch := range nfchans {
						s.fsnroffst[ch] = fsn
					}
					s.lfeFsnroffst = fsn
				} else {
					if cplinu {
						s.cplFsnroffst = uint8(r.u(4))
					}
					for ch := range nfchans {
						s.fsnroffst[ch] = uint8(r.u(4))
					}
					if bsi.lfeon {
						s.lfeFsnroffst = uint8(r.u(4))
					}
				}
			}
		}
		if aud.frmfgaincode && r.flag() { // fgaincode
			if cplinu {
				s.cplFgaincod = uint8(r.u(3))
			}
			for ch := range nfchans {
				s.fgaincod[ch] = uint8(r.u(3))
			}
			if bsi.lfeon {
				s.lfeFgaincod = uint8(r.u(3))
			}
		}
		if bsi.strmtyp == 0 {
			if r.flag() { // convsnroffste
				r.u(10)
			}
		}
		if cplinu {
			cplleake := true
			if firstcplleak {
				firstcplleak = false
			} else {
				cplleake = r.flag()
			}
			if cplleake {
				s.cplFleak = uint8(r.u(3))
				s.cplSleak = uint8(r.u(3))
			}
		}
		if aud.dbaflde {
			if r.flag() { // dbaie
				var cplDeltbae uint32
				if cplinu {
					cplDeltbae = r.u(2)
				}
				var deltbae [maxFBW]uint32
				for ch := range nfchans {
					deltbae[ch] = r.u(2)
				}
				if cplinu {
					parseDelta(s, couplingSlot, cplDeltbae, r)
				}
				for ch := range nfchans {
					parseDelta(s, ch, deltbae[ch], r)
				}
			} else if blk == 0 {
				s.clearDeltnseg()
			}
		} else if blk == 0 {
			s.clearDeltnseg()
		}
		if aud.skipflde && r.flag() { // skiple
			r.skip(int(r.u(9)) * 8)
		}
		if r.err != nil {
			return 0, 0, 0, fmt.Errorf("eac3: block %d: %w", blk, r.err)
		}
		for ch := range nfchans {
			s.runBitAllocation(ch, 0, s.channels[ch].endMant, fscod, int(s.fsnroffst[ch]), int(s.fgaincod[ch]), false)
		}
		if cplinu {
			s.runBitAllocation(couplingSlot, s.cplBegfM, s.cplEndfM, fscod, int(s.cplFsnroffst), int(s.cplFgaincod), true)
		}
		if bsi.lfeon {
			s.runBitAllocation(lfeSlot, 0, 7, fscod, int(s.lfeFsnroffst), int(s.lfeFgaincod), false)
		}
		if err := s.unpackMantissas(r, nfchans, bsi.lfeon); err != nil {
			return 0, 0, 0, err
		}
		s.dspBlock(nfchans, bsi.acmod, bsi.lfeon)
		base := blk * samplesPerBlock * nch
		for n := range samplesPerBlock {
			for ch := range nfchans {
				d.pcm[base+n*nch+ch] = s.channels[ch].coeffs[n]
			}
			if bsi.lfeon {
				d.pcm[base+n*nch+nfchans] = s.channels[lfeSlot].coeffs[n]
			}
		}
	}
	return bsi.numBlocks * samplesPerBlock, nch, bsi.rate, nil
}

func sqrt32(v float32) float32 {
	if v <= 0 {
		return 0
	}
	return float32(math.Sqrt(float64(v)))
}
