package archive

import (
	"encoding/binary"
	"fmt"
)

// PPMd variant H, as RAR 2.9 codes with it: contexts of up to MaxOrder
// symbols over a heap of 12-byte units, binary contexts predicted from
// BinSumm and masked ones from secondary escape estimation, decoded
// with RAR's carry-less range coder. The heap is a byte slice and every
// pointer an offset into it, 0 for none; the text the model keeps
// grows from its start, the units from the top down.
const (
	ppmdUnit       = 12
	ppmdIndexes    = 38
	ppmdMaxOrder   = 64
	ppmdMaxFreq    = 124
	ppmdIntBits    = 7
	ppmdPeriodBits = 7
	ppmdBinScale   = 1 << (ppmdIntBits + ppmdPeriodBits)
	ppmdTop        = 1 << 24
	ppmdBot        = 1 << 15
	ppmdFreeStamp  = 0xffff
)

var (
	ppmdInitBinEsc = [8]uint16{0x3cdd, 0x1f3f, 0x59bf, 0x48f3, 0x64a1, 0x5abc, 0x6632, 0x6051}
	ppmdExpEscape  = [16]byte{25, 14, 9, 7, 5, 5, 4, 4, 4, 3, 3, 3, 2, 2, 2, 2}
	ppmdIndx2Units [ppmdIndexes]uint32
	ppmdUnits2Indx [128]int
	ppmdNS2Indx    [256]byte
	ppmdNS2BSIndx  [256]byte
	ppmdHB2Flag    [256]byte
)

func init() {
	k := 0
	for i := range ppmdIndexes {
		step := 4
		if i < 12 {
			step = i/4 + 1
		}
		for range step {
			ppmdUnits2Indx[k] = i
			k++
		}
		ppmdIndx2Units[i] = uint32(k)
	}
	ppmdNS2BSIndx[0], ppmdNS2BSIndx[1] = 0, 2
	for n := 2; n < 11; n++ {
		ppmdNS2BSIndx[n] = 4
	}
	for n := 11; n < 256; n++ {
		ppmdNS2BSIndx[n] = 6
	}
	for n := range 3 {
		ppmdNS2Indx[n] = byte(n)
	}
	m, step, left := 3, 1, 1
	for n := 3; n < 256; n++ {
		ppmdNS2Indx[n] = byte(m)
		if left--; left == 0 {
			step++
			left = step
			m++
		}
	}
	for n := 0x40; n < 256; n++ {
		ppmdHB2Flag[n] = 8
	}
}

// ppmdSee is a secondary escape estimation context.
type ppmdSee struct {
	summ  uint16
	shift byte
	count byte
}

func (s *ppmdSee) mean() uint32 {
	r := uint32(s.summ >> s.shift)
	s.summ -= uint16(r) //nolint:gosec // r is at most summ
	if r == 0 {
		return 1
	}
	return r
}

func (s *ppmdSee) update() {
	if s.shift < ppmdPeriodBits {
		if s.count--; s.count == 0 {
			s.summ <<= 1
			s.count = byte(3 << s.shift)
			s.shift++
		}
	}
}

// ppmdRange is RAR's carry-less range decoder over the LZ stream's
// bits, read a byte at a time.
type ppmdRange struct {
	bits           *rarBits
	low, code, rng uint32
}

func (r *ppmdRange) init() {
	r.low, r.code, r.rng = 0, 0, 0xffffffff
	for range 4 {
		r.code = r.code<<8 | r.bits.take(8)
	}
}

func (r *ppmdRange) threshold(total uint32) uint32 {
	r.rng /= total
	return (r.code - r.low) / r.rng
}

func (r *ppmdRange) decode(start, size uint32) {
	r.low += start * r.rng
	r.rng *= size
	for {
		if r.low^(r.low+r.rng) >= ppmdTop {
			if r.rng >= ppmdBot {
				return
			}
			r.rng = -r.low & (ppmdBot - 1)
		}
		r.code = r.code<<8 | r.bits.take(8)
		r.rng <<= 8
		r.low <<= 8
	}
}

// ppmdH is the model.
type ppmdH struct {
	rc         ppmdRange
	heap       []byte
	size       uint32
	text       uint32
	unitsStart uint32
	loUnit     uint32
	hiUnit     uint32
	sentinel   uint32
	freeList   [ppmdIndexes]uint32
	glueCount  int

	minContext, maxContext uint32
	foundState             uint32
	orderFall              int
	initEsc                uint32
	prevSuccess            uint32
	maxOrder               int
	hiBitsFlag             uint32
	runLength, initRL      int32
	escCount               byte
	charMask               [256]byte
	numMasked              uint32

	binSumm [128][64]uint16
	see     [25][16]ppmdSee
	dummy   ppmdSee
}

// The heap's fields.
func (p *ppmdH) u16(at uint32) uint32 { return uint32(binary.LittleEndian.Uint16(p.heap[at:])) }

func (p *ppmdH) setU16(at, v uint32) {
	binary.LittleEndian.PutUint16(p.heap[at:], uint16(v)) //nolint:gosec // a 16-bit field
}
func (p *ppmdH) u32(at uint32) uint32      { return binary.LittleEndian.Uint32(p.heap[at:]) }
func (p *ppmdH) setU32(at, v uint32)       { binary.LittleEndian.PutUint32(p.heap[at:], v) }
func (p *ppmdH) numStats(c uint32) uint32  { return p.u16(c) }
func (p *ppmdH) summFreq(c uint32) uint32  { return p.u16(c + 2) }
func (p *ppmdH) stats(c uint32) uint32     { return p.u32(c + 4) }
func (p *ppmdH) suffix(c uint32) uint32    { return p.u32(c + 8) }
func (p *ppmdH) oneState(c uint32) uint32  { return c + 2 }
func (p *ppmdH) sym(s uint32) uint32       { return uint32(p.heap[s]) }
func (p *ppmdH) freq(s uint32) uint32      { return uint32(p.heap[s+1]) }
func (p *ppmdH) setFreq(s, v uint32)       { p.heap[s+1] = byte(v) } //nolint:gosec // a byte field
func (p *ppmdH) successor(s uint32) uint32 { return p.u32(s + 2) }
func (p *ppmdH) setSuccessor(s, v uint32)  { p.setU32(s+2, v) }
func (p *ppmdH) copyState(dst, src uint32) { copy(p.heap[dst:dst+6], p.heap[src:src+6]) }
func (p *ppmdH) swapStates(a, b uint32) {
	var t [6]byte
	copy(t[:], p.heap[a:a+6])
	copy(p.heap[a:a+6], p.heap[b:b+6])
	copy(p.heap[b:b+6], t[:])
}

// The allocator: free lists of blocks of each size, single-linked
// through a block's first four bytes.
func (p *ppmdH) insertNode(node uint32, indx int) {
	p.setU32(node, p.freeList[indx])
	p.freeList[indx] = node
}

func (p *ppmdH) removeNode(indx int) uint32 {
	node := p.freeList[indx]
	p.freeList[indx] = p.u32(node)
	return node
}

func (p *ppmdH) splitBlock(ptr uint32, oldIndx, newIndx int) {
	diff := ppmdIndx2Units[oldIndx] - ppmdIndx2Units[newIndx]
	ptr += ppmdIndx2Units[newIndx] * ppmdUnit
	if i := ppmdUnits2Indx[diff-1]; ppmdIndx2Units[i] != diff {
		i--
		p.insertNode(ptr, i)
		ptr += ppmdIndx2Units[i] * ppmdUnit
		diff -= ppmdIndx2Units[i]
	}
	p.insertNode(ptr, ppmdUnits2Indx[diff-1])
}

// The glue list: blocks as Stamp, NU, next and prev, doubly linked
// through the sentinel unit past the heap.
func (p *ppmdH) next(b uint32) uint32 { return p.u32(b + 4) }
func (p *ppmdH) prev(b uint32) uint32 { return p.u32(b + 8) }
func (p *ppmdH) insertAt(b, at uint32) {
	n := p.next(at)
	p.setU32(b+8, at)
	p.setU32(b+4, n)
	p.setU32(at+4, b)
	p.setU32(n+8, b)
}

func (p *ppmdH) remove(b uint32) {
	pr, n := p.prev(b), p.next(b)
	p.setU32(pr+4, n)
	p.setU32(n+8, pr)
}

func (p *ppmdH) glueFreeBlocks() {
	s0 := p.sentinel
	p.setU32(s0+4, s0)
	p.setU32(s0+8, s0)
	if p.loUnit != p.hiUnit {
		p.heap[p.loUnit] = 0
	}
	for i := range ppmdIndexes {
		for p.freeList[i] != 0 {
			b := p.removeNode(i)
			p.insertAt(b, s0)
			p.setU16(b, ppmdFreeStamp)
			p.setU16(b+2, ppmdIndx2Units[i])
		}
	}
	for b := p.next(s0); b != s0; b = p.next(b) {
		for {
			b1 := b + p.u16(b+2)*ppmdUnit
			if p.u16(b1) != ppmdFreeStamp || p.u16(b+2)+p.u16(b1+2) >= 0x10000 {
				break
			}
			p.remove(b1)
			p.setU16(b+2, p.u16(b+2)+p.u16(b1+2))
		}
	}
	for b := p.next(s0); b != s0; b = p.next(s0) {
		p.remove(b)
		sz := p.u16(b + 2)
		for ; sz > 128; sz, b = sz-128, b+128*ppmdUnit {
			p.insertNode(b, ppmdIndexes-1)
		}
		i := ppmdUnits2Indx[sz-1]
		if ppmdIndx2Units[i] != sz {
			i--
			k := sz - ppmdIndx2Units[i]
			p.insertNode(b+(sz-k)*ppmdUnit, int(k)-1)
		}
		p.insertNode(b, i)
	}
}

func (p *ppmdH) allocUnitsRare(indx int) uint32 {
	if p.glueCount == 0 {
		p.glueCount = 255
		p.glueFreeBlocks()
		if p.freeList[indx] != 0 {
			return p.removeNode(indx)
		}
	}
	i := indx
	for {
		if i++; i == ppmdIndexes {
			p.glueCount--
			n := ppmdIndx2Units[indx] * ppmdUnit
			if p.unitsStart-p.text > n {
				p.unitsStart -= n
				return p.unitsStart
			}
			return 0
		}
		if p.freeList[i] != 0 {
			break
		}
	}
	b := p.removeNode(i)
	p.splitBlock(b, i, indx)
	return b
}

func (p *ppmdH) allocUnits(nu uint32) uint32 {
	indx := ppmdUnits2Indx[nu-1]
	if p.freeList[indx] != 0 {
		return p.removeNode(indx)
	}
	n := ppmdIndx2Units[indx] * ppmdUnit
	if p.hiUnit-p.loUnit >= n {
		b := p.loUnit
		p.loUnit += n
		return b
	}
	return p.allocUnitsRare(indx)
}

func (p *ppmdH) allocContext() uint32 {
	if p.hiUnit != p.loUnit {
		p.hiUnit -= ppmdUnit
		return p.hiUnit
	}
	if p.freeList[0] != 0 {
		return p.removeNode(0)
	}
	return p.allocUnitsRare(0)
}

func (p *ppmdH) expandUnits(old, oldNU uint32) uint32 {
	i0, i1 := ppmdUnits2Indx[oldNU-1], ppmdUnits2Indx[oldNU]
	if i0 == i1 {
		return old
	}
	b := p.allocUnits(oldNU + 1)
	if b != 0 {
		copy(p.heap[b:b+oldNU*ppmdUnit], p.heap[old:old+oldNU*ppmdUnit])
		p.insertNode(old, i0)
	}
	return b
}

func (p *ppmdH) shrinkUnits(old, oldNU, newNU uint32) uint32 {
	i0, i1 := ppmdUnits2Indx[oldNU-1], ppmdUnits2Indx[newNU-1]
	if i0 == i1 {
		return old
	}
	if p.freeList[i1] != 0 {
		b := p.removeNode(i1)
		copy(p.heap[b:b+newNU*ppmdUnit], p.heap[old:old+newNU*ppmdUnit])
		p.insertNode(old, i0)
		return b
	}
	p.splitBlock(old, i0, i1)
	return old
}

// start allocates a heap of size bytes and starts a model of maxOrder.
func (p *ppmdH) start(size uint32, maxOrder int) {
	if p.size != size {
		p.heap = make([]byte, 1+size+2*ppmdUnit)
		p.size = size
	}
	p.sentinel = 1 + size + ppmdUnit
	p.maxOrder = maxOrder
	p.escCount = 1
	p.restart()
	p.dummy.shift = ppmdPeriodBits
}

func (p *ppmdH) restart() {
	p.charMask = [256]byte{}
	p.freeList = [ppmdIndexes]uint32{}
	p.text = 1
	size2 := ppmdUnit * (p.size / 8 / ppmdUnit * 7)
	size1 := p.size - size2
	p.unitsStart = p.text + size1
	p.loUnit = p.unitsStart
	p.hiUnit = p.loUnit + size2
	p.glueCount = 0
	p.initRL = -int32(min(p.maxOrder, 12)) - 1 //nolint:gosec // at most twelve
	p.minContext = p.allocContext()
	p.maxContext = p.minContext
	p.setU32(p.minContext+8, 0)
	p.orderFall = p.maxOrder
	p.setU16(p.minContext, 256)
	p.setU16(p.minContext+2, 257)
	p.foundState = p.allocUnits(128)
	p.setU32(p.minContext+4, p.foundState)
	p.runLength, p.prevSuccess = p.initRL, 0
	for i := range uint32(256) {
		s := p.foundState + 6*i
		p.heap[s], p.heap[s+1] = byte(i), 1
		p.setSuccessor(s, 0)
	}
	for i := range 128 {
		for k := range 8 {
			v := uint16(ppmdBinScale - uint32(ppmdInitBinEsc[k])/uint32(i+2))
			for m := 0; m < 64; m += 8 {
				p.binSumm[i][k+m] = v
			}
		}
	}
	for i := range 25 {
		for k := range 16 {
			p.see[i][k] = ppmdSee{summ: uint16((5*i + 10) << (ppmdPeriodBits - 4)), shift: ppmdPeriodBits - 4, count: 4}
		}
	}
}

// createSuccessors makes the contexts the found state leads to from
// the minimal context up, false when the heap is full.
func (p *ppmdH) createSuccessors(skip bool) (uint32, bool) {
	c := p.minContext
	upBranch := p.successor(p.foundState)
	var ps [ppmdMaxOrder]uint32
	n := 0
	if !skip {
		ps[n] = p.foundState
		n++
	}
	fsym := p.sym(p.foundState)
	for p.suffix(c) != 0 {
		c = p.suffix(c)
		var s uint32
		if p.numStats(c) != 1 {
			for s = p.stats(c); p.sym(s) != fsym; s += 6 {
			}
		} else {
			s = p.oneState(c)
		}
		if succ := p.successor(s); succ != upBranch {
			c = succ
			break
		}
		if n >= len(ps) {
			return 0, false
		}
		ps[n] = s
		n++
	}
	if n == 0 {
		return c, true
	}
	if upBranch == 0 || int(upBranch) >= len(p.heap) {
		return 0, false
	}
	upSym := uint32(p.heap[upBranch])
	var upFreq uint32
	if p.numStats(c) != 1 {
		if c <= p.text {
			return 0, false
		}
		s := p.stats(c)
		for ; p.sym(s) != upSym; s += 6 {
		}
		cf := p.freq(s) - 1
		s0 := p.summFreq(c) - p.numStats(c) - cf
		if 2*cf <= s0 {
			upFreq = 1
			if 5*cf > s0 {
				upFreq++
			}
		} else {
			upFreq = 1 + (2*cf+3*s0-1)/(2*s0)
		}
	} else {
		upFreq = p.freq(p.oneState(c))
	}
	for n > 0 {
		c1 := p.allocContext()
		if c1 == 0 {
			return 0, false
		}
		p.setU16(c1, 1)
		one := p.oneState(c1)
		p.heap[one], p.heap[one+1] = byte(upSym), byte(upFreq) //nolint:gosec // a symbol and a frequency
		p.setSuccessor(one, upBranch+1)
		p.setU32(c1+8, c)
		n--
		p.setSuccessor(ps[n], c1)
		c = c1
	}
	return c, true
}

func (p *ppmdH) updateModel() {
	fs := p.foundState
	fsym, ffreq := p.sym(fs), p.freq(fs)
	fSuccessor := p.successor(fs)
	if ffreq < ppmdMaxFreq/4 && p.suffix(p.minContext) != 0 {
		c := p.suffix(p.minContext)
		if p.numStats(c) == 1 {
			s := p.oneState(c)
			if p.freq(s) < 32 {
				p.setFreq(s, p.freq(s)+1)
			}
		} else {
			s := p.stats(c)
			if p.sym(s) != fsym {
				for s += 6; p.sym(s) != fsym; s += 6 {
				}
				if p.freq(s) >= p.freq(s-6) {
					p.swapStates(s, s-6)
					s -= 6
				}
			}
			if p.freq(s) < ppmdMaxFreq-9 {
				p.setFreq(s, p.freq(s)+2)
				p.setU16(c+2, p.summFreq(c)+2)
			}
		}
	}
	if p.orderFall == 0 {
		c, ok := p.createSuccessors(true)
		if !ok {
			p.restart()
			return
		}
		p.minContext, p.maxContext = c, c
		p.setSuccessor(p.foundState, c)
		return
	}
	p.heap[p.text] = byte(fsym) //nolint:gosec // a symbol
	p.text++
	successor := p.text
	if p.text >= p.unitsStart {
		p.restart()
		return
	}
	if fSuccessor != 0 {
		if fSuccessor <= p.text {
			c, ok := p.createSuccessors(false)
			if !ok {
				p.restart()
				return
			}
			fSuccessor = c
		}
		if p.orderFall--; p.orderFall == 0 {
			successor = fSuccessor
			if p.maxContext != p.minContext {
				p.text--
			}
		}
	} else {
		p.setSuccessor(p.foundState, successor)
		fSuccessor = p.minContext
	}
	ns := p.numStats(p.minContext)
	s0 := p.summFreq(p.minContext) - ns - (ffreq - 1)
	for c := p.maxContext; c != p.minContext; c = p.suffix(c) {
		ns1 := p.numStats(c)
		if ns1 != 1 {
			if ns1&1 == 0 {
				st := p.expandUnits(p.stats(c), ns1>>1)
				if st == 0 {
					p.restart()
					return
				}
				p.setU32(c+4, st)
			}
			sf := p.summFreq(c)
			if 2*ns1 < ns {
				sf++
			}
			if 4*ns1 <= ns && p.summFreq(c) <= 8*ns1 {
				sf += 2
			}
			p.setU16(c+2, sf)
		} else {
			st := p.allocUnits(1)
			if st == 0 {
				p.restart()
				return
			}
			p.copyState(st, p.oneState(c))
			p.setU32(c+4, st)
			if f := p.freq(st); f < ppmdMaxFreq/4-1 {
				p.setFreq(st, 2*f)
			} else {
				p.setFreq(st, ppmdMaxFreq-4)
			}
			sf := p.freq(st) + p.initEsc
			if ns > 3 {
				sf++
			}
			p.setU16(c+2, sf)
		}
		cf := 2 * ffreq * (p.summFreq(c) + 6)
		sf := s0 + p.summFreq(c)
		if cf < 6*sf {
			cf = 1
			if 2*ffreq*(p.summFreq(c)+6) > sf {
				cf++
			}
			if 2*ffreq*(p.summFreq(c)+6) >= 4*sf {
				cf++
			}
			p.setU16(c+2, p.summFreq(c)+3)
		} else {
			full := cf
			cf = 4
			for _, k := range []uint32{9, 12, 15} {
				if full >= k*sf {
					cf++
				}
			}
			p.setU16(c+2, p.summFreq(c)+cf)
		}
		s := p.stats(c) + ns1*6
		p.setSuccessor(s, successor)
		p.heap[s], p.heap[s+1] = byte(fsym), byte(cf) //nolint:gosec // a symbol and a frequency
		p.setU16(c, ns1+1)
	}
	p.minContext, p.maxContext = fSuccessor, fSuccessor
}

func (p *ppmdH) rescale() {
	c := p.minContext
	stats := p.stats(c)
	oldNS := p.numStats(c)
	s := p.foundState
	for ; s != stats; s -= 6 {
		p.swapStates(s, s-6)
	}
	p.setFreq(s, p.freq(s)+4)
	p.setU16(c+2, p.summFreq(c)+4)
	escFreq := p.summFreq(c) - p.freq(s)
	adder := uint32(0)
	if p.orderFall != 0 {
		adder = 1
	}
	p.setFreq(s, (p.freq(s)+adder)>>1)
	sum := p.freq(s)
	i := oldNS - 1
	for ; i > 0; i-- {
		s += 6
		escFreq -= p.freq(s)
		p.setFreq(s, (p.freq(s)+adder)>>1)
		sum += p.freq(s)
		if p.freq(s) > p.freq(s-6) {
			var tmp [6]byte
			copy(tmp[:], p.heap[s:s+6])
			s1 := s
			for {
				copy(p.heap[s1:s1+6], p.heap[s1-6:s1])
				s1 -= 6
				if s1 == stats || uint32(tmp[1]) <= p.freq(s1-6) {
					break
				}
			}
			copy(p.heap[s1:s1+6], tmp[:])
		}
	}
	if p.freq(s) == 0 {
		for {
			i++
			s -= 6
			if p.freq(s) != 0 {
				break
			}
		}
		escFreq += i
		p.setU16(c, oldNS-i)
		if oldNS-i == 1 {
			var tmp [6]byte
			copy(tmp[:], p.heap[stats:stats+6])
			for {
				tmp[1] -= tmp[1] >> 1
				escFreq >>= 1
				if escFreq <= 1 {
					break
				}
			}
			p.insertNode(stats, ppmdUnits2Indx[((oldNS+1)>>1)-1])
			p.foundState = p.oneState(c)
			copy(p.heap[p.foundState:p.foundState+6], tmp[:])
			return
		}
	}
	escFreq -= escFreq >> 1
	p.setU16(c+2, sum+escFreq)
	n0, n1 := (oldNS+1)>>1, (p.numStats(c)+1)>>1
	if n0 != n1 {
		p.setU32(c+4, p.shrinkUnits(stats, n0, n1))
	}
	p.foundState = p.stats(c)
}

// decodeChar decodes a symbol, -1 for a stream that does not decode.
func (p *ppmdH) decodeChar() int {
	if !p.valid(p.minContext) {
		return -1
	}
	if p.numStats(p.minContext) != 1 {
		if !p.valid(p.stats(p.minContext)) || !p.decodeSymbol1() {
			return -1
		}
	} else {
		p.decodeBinSymbol()
	}
	for p.foundState == 0 {
		for {
			p.orderFall++
			p.minContext = p.suffix(p.minContext)
			if !p.valid(p.minContext) {
				return -1
			}
			if p.numStats(p.minContext) != p.numMasked {
				break
			}
		}
		if !p.decodeSymbol2() {
			return -1
		}
	}
	sym := int(p.sym(p.foundState))
	if succ := p.successor(p.foundState); p.orderFall == 0 && succ > p.text {
		p.minContext, p.maxContext = succ, succ
	} else {
		p.updateModel()
		if p.escCount == 0 {
			p.escCount = 1
			p.charMask = [256]byte{}
		}
	}
	return sym
}

// valid reports whether c lies in the units, past the text.
func (p *ppmdH) valid(c uint32) bool { return c > p.text && c+ppmdUnit <= 1+p.size }

func (p *ppmdH) decodeSymbol1() bool {
	c := p.minContext
	s := p.stats(c)
	scale := p.summFreq(c)
	count := p.rc.threshold(scale)
	if count >= scale {
		return false
	}
	hi := p.freq(s)
	if count < hi {
		p.rc.decode(0, hi)
		if 2*hi > scale {
			p.prevSuccess = 1
		} else {
			p.prevSuccess = 0
		}
		p.runLength += int32(p.prevSuccess) //nolint:gosec // zero or one
		p.foundState = s
		p.setFreq(s, hi+4)
		p.setU16(c+2, scale+4)
		if hi+4 > ppmdMaxFreq {
			p.rescale()
		}
		return true
	}
	p.prevSuccess = 0
	for i := p.numStats(c) - 1; i > 0; i-- {
		s += 6
		hi += p.freq(s)
		if hi > count {
			p.rc.decode(hi-p.freq(s), p.freq(s))
			p.update1(s)
			return true
		}
	}
	p.hiBitsFlag = uint32(ppmdHB2Flag[p.sym(p.foundState)])
	p.rc.decode(hi, scale-hi)
	p.numMasked = p.numStats(c)
	p.foundState = 0
	p.charMask[p.sym(s)] = p.escCount
	for i := p.numStats(c) - 1; i > 0; i-- {
		s -= 6
		p.charMask[p.sym(s)] = p.escCount
	}
	return true
}

func (p *ppmdH) update1(s uint32) {
	c := p.minContext
	p.foundState = s
	p.setFreq(s, p.freq(s)+4)
	p.setU16(c+2, p.summFreq(c)+4)
	if p.freq(s) > p.freq(s-6) {
		p.swapStates(s, s-6)
		s -= 6
		p.foundState = s
		if p.freq(s) > ppmdMaxFreq {
			p.rescale()
		}
	}
}

func (p *ppmdH) decodeBinSymbol() {
	c := p.minContext
	rs := p.oneState(c)
	p.hiBitsFlag = uint32(ppmdHB2Flag[p.sym(p.foundState)])
	idx := p.prevSuccess + uint32(ppmdNS2BSIndx[p.numStats(p.suffix(c))-1]) + p.hiBitsFlag + 2*uint32(ppmdHB2Flag[p.sym(rs)]) + uint32((p.runLength>>26)&0x20)
	bs := &p.binSumm[p.freq(rs)-1][idx]
	if p.rc.threshold(ppmdBinScale) < uint32(*bs) {
		p.rc.decode(0, uint32(*bs))
		p.foundState = rs
		if p.freq(rs) < 128 {
			p.setFreq(rs, p.freq(rs)+1)
		}
		*bs = *bs + 1<<ppmdIntBits - ppmdMean(*bs)
		p.prevSuccess = 1
		p.runLength++
		return
	}
	p.rc.decode(uint32(*bs), ppmdBinScale-uint32(*bs))
	*bs -= ppmdMean(*bs)
	p.initEsc = uint32(ppmdExpEscape[*bs>>10])
	p.numMasked = 1
	p.charMask[p.sym(rs)] = p.escCount
	p.prevSuccess = 0
	p.foundState = 0
}

func ppmdMean(v uint16) uint16 { return (v + 1<<(ppmdPeriodBits-2)) >> ppmdPeriodBits }

func (p *ppmdH) decodeSymbol2() bool {
	c := p.minContext
	diff := p.numStats(c) - p.numMasked
	var see *ppmdSee
	var scale uint32
	if p.numStats(c) != 256 {
		i := 0
		if diff < p.numStats(p.suffix(c))-p.numStats(c) {
			i++
		}
		if p.summFreq(c) < 11*p.numStats(c) {
			i += 2
		}
		if p.numMasked > diff {
			i += 4
		}
		see = &p.see[ppmdNS2Indx[diff-1]][i+int(p.hiBitsFlag)]
		scale = see.mean()
	} else {
		see, scale = &p.dummy, 1
	}
	var ps [256]uint32
	n := 0
	hi := uint32(0)
	s := p.stats(c) - 6
	for range diff {
		for {
			s += 6
			if p.charMask[p.sym(s)] != p.escCount {
				break
			}
		}
		hi += p.freq(s)
		ps[n] = s
		n++
	}
	scale += hi
	count := p.rc.threshold(scale)
	if count >= scale {
		return false
	}
	if count < hi {
		hi = 0
		k := 0
		for {
			hi += p.freq(ps[k])
			if hi > count {
				break
			}
			k++
		}
		s = ps[k]
		p.rc.decode(hi-p.freq(s), p.freq(s))
		see.update()
		p.foundState = s
		p.setFreq(s, p.freq(s)+4)
		p.setU16(c+2, p.summFreq(c)+4)
		if p.freq(s) > ppmdMaxFreq {
			p.rescale()
		}
		p.escCount++
		p.runLength = p.initRL
		return true
	}
	p.rc.decode(hi, scale-hi)
	for _, s := range ps[:n] {
		p.charMask[p.sym(s)] = p.escCount
	}
	see.summ += uint16(scale)
	p.numMasked = p.numStats(c)
	return true
}

// startPPM starts a PPMd block: a byte of flags and the order, the
// heap's size in MiB and the escape symbol when they say, then the
// range coder.
func (d *rar29Decoder) startPPM() error {
	flags := byte(d.bits.take(8)) //nolint:gosec // eight bits
	reset := flags&0x20 != 0
	var mb uint32
	if reset {
		mb = d.bits.take(8)
	} else if d.ppmd == nil {
		return fmt.Errorf("%w: a PPMd block without a model", ErrCorrupt)
	}
	if flags&0x40 != 0 {
		d.escape = byte(d.bits.take(8)) //nolint:gosec // eight bits
	}
	if d.ppmd == nil {
		d.ppmd = &ppmdH{}
	}
	d.ppmd.rc.bits = &d.bits
	d.ppmd.rc.init()
	if reset {
		order := int(flags&0x1f) + 1
		if order > 16 {
			order = 16 + (order-16)*3
		}
		if order == 1 {
			return fmt.Errorf("%w: a PPMd model of order 1", ErrCorrupt)
		}
		size := (mb + 1) << 20
		if uint64(size) > Window {
			return fmt.Errorf("%w: a PPMd model of %d bytes", ErrUnsupported, size)
		}
		d.ppmd.start(size, order)
	}
	if d.bits.overrun() {
		return fmt.Errorf("%w: RAR data cut short", ErrCorrupt)
	}
	d.ppm, d.tables = true, true
	return nil
}

// ppmChar decodes a symbol of the PPMd stream, which must decode.
func (d *rar29Decoder) ppmChar() (byte, error) {
	c := d.ppmd.decodeChar()
	if c < 0 || d.bits.overrun() {
		return 0, fmt.Errorf("%w: RAR PPMd data", ErrCorrupt)
	}
	return byte(c), nil //nolint:gosec // a symbol, below 256
}

// ppmSymbol decodes a symbol of the PPMd stream: a byte, or after the
// escape byte a command: new tables, the file's end, a filter, a copy
// or a run.
func (d *rar29Decoder) ppmSymbol() error {
	c, err := d.ppmChar()
	if err != nil {
		return err
	}
	if c != d.escape {
		d.put(c)
		return nil
	}
	cmd, err := d.ppmChar()
	if err != nil {
		return err
	}
	switch cmd {
	case 0:
		return d.readTables()
	case 2:
		d.finished = true
		return nil
	case 3:
		code, err := d.ppmVMCode()
		if err != nil {
			return err
		}
		return d.addVMCode(code)
	case 4:
		var b [4]byte
		for i := range b {
			if b[i], err = d.ppmChar(); err != nil {
				return err
			}
		}
		dist := uint64(b[0])<<16 | uint64(b[1])<<8 | uint64(b[2])
		return d.copy(uint32(b[3])+32, dist+2)
	case 5:
		n, err := d.ppmChar()
		if err != nil {
			return err
		}
		return d.copy(uint32(n)+4, 1)
	}
	d.put(c)
	return nil
}

// ppmVMCode reads a filter's code from the PPMd stream.
func (d *rar29Decoder) ppmVMCode() ([]byte, error) {
	first, err := d.ppmChar()
	if err != nil {
		return nil, err
	}
	n := uint32(first&7) + 1
	switch n {
	case 7:
		b, err := d.ppmChar()
		if err != nil {
			return nil, err
		}
		n = uint32(b) + 7
	case 8:
		hi, err := d.ppmChar()
		if err != nil {
			return nil, err
		}
		lo, err := d.ppmChar()
		if err != nil {
			return nil, err
		}
		n = uint32(hi)<<8 | uint32(lo)
	}
	code := make([]byte, 1+n)
	code[0] = first
	for i := range n {
		if code[1+i], err = d.ppmChar(); err != nil {
			return nil, err
		}
	}
	return code, nil
}
