// Package ppmd is the PPMd variant H model that 7z and RAR 2.9 decode
// with: contexts of up to the model's order over a heap of 12-byte
// units, binary contexts predicted from their own counts and masked
// ones from secondary escape estimation, the sub-allocator gluing its
// free blocks as unrar's does. Each format brings its own range
// decoder. The heap is a byte slice and every pointer an offset into
// it, 0 for none; the text the model keeps grows from its start, the
// units from the top down.
package ppmd

import "encoding/binary"

// MaxOrder is the highest order Start takes.
const MaxOrder = 64

// The model's constants: 12-byte units in 38 sizes, frequencies up to
// 124, and the scales of its probabilities.
const (
	ppmdUnit       = 12
	ppmdIndexes    = 38
	ppmdMaxFreq    = 124
	ppmdIntBits    = 7
	ppmdPeriodBits = 7
	ppmdBinScale   = 1 << (ppmdIntBits + ppmdPeriodBits)
	ppmdFreeStamp  = 0xffff
)

var (
	ppmdInitBinEsc = [8]uint16{0x3cdd, 0x1f3f, 0x59bf, 0x48f3, 0x64a1, 0x5abc, 0x6632, 0x6051}
	ppmdExpEscape  = [16]byte{25, 14, 9, 7, 5, 5, 4, 4, 4, 3, 3, 3, 2, 2, 2, 2}
)

// ppmdTables are the unit and statistics index tables a model reads,
// the same for every model: filled when a model starts.
type ppmdTables struct {
	indx2Units [ppmdIndexes]uint32
	units2Indx [128]int
	ns2Indx    [256]byte
	ns2BSIndx  [256]byte
	hb2Flag    [256]byte
}

func (t *ppmdTables) fill() {
	k := 0
	for i := range ppmdIndexes {
		step := 4
		if i < 12 {
			step = i/4 + 1
		}
		for range step {
			t.units2Indx[k] = i
			k++
		}
		t.indx2Units[i] = uint32(k)
	}
	t.ns2BSIndx[0], t.ns2BSIndx[1] = 0, 2
	for n := 2; n < 11; n++ {
		t.ns2BSIndx[n] = 4
	}
	for n := 11; n < 256; n++ {
		t.ns2BSIndx[n] = 6
	}
	for n := range 3 {
		t.ns2Indx[n] = byte(n)
	}
	m, step, left := 3, 1, 1
	for n := 3; n < 256; n++ {
		t.ns2Indx[n] = byte(m)
		if left--; left == 0 {
			step++
			left = step
			m++
		}
	}
	for n := 0x40; n < 256; n++ {
		t.hb2Flag[n] = 8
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

// Model is a PPMd variant H model, decoding with rc.
type Model struct {
	rc         RangeDecoder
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
	t       ppmdTables
}

// The heap's fields.
func (p *Model) u16(at uint32) uint32 { return uint32(binary.LittleEndian.Uint16(p.heap[at:])) }

func (p *Model) setU16(at, v uint32) {
	binary.LittleEndian.PutUint16(p.heap[at:], uint16(v)) //nolint:gosec // a 16-bit field
}
func (p *Model) u32(at uint32) uint32      { return binary.LittleEndian.Uint32(p.heap[at:]) }
func (p *Model) setU32(at, v uint32)       { binary.LittleEndian.PutUint32(p.heap[at:], v) }
func (p *Model) numStats(c uint32) uint32  { return p.u16(c) }
func (p *Model) summFreq(c uint32) uint32  { return p.u16(c + 2) }
func (p *Model) stats(c uint32) uint32     { return p.u32(c + 4) }
func (p *Model) suffix(c uint32) uint32    { return p.u32(c + 8) }
func (p *Model) oneState(c uint32) uint32  { return c + 2 }
func (p *Model) sym(s uint32) uint32       { return uint32(p.heap[s]) }
func (p *Model) freq(s uint32) uint32      { return uint32(p.heap[s+1]) }
func (p *Model) setFreq(s, v uint32)       { p.heap[s+1] = byte(v) } //nolint:gosec // a byte field
func (p *Model) successor(s uint32) uint32 { return p.u32(s + 2) }
func (p *Model) setSuccessor(s, v uint32)  { p.setU32(s+2, v) }
func (p *Model) copyState(dst, src uint32) { copy(p.heap[dst:dst+6], p.heap[src:src+6]) }
func (p *Model) swapStates(a, b uint32) {
	var t [6]byte
	copy(t[:], p.heap[a:a+6])
	copy(p.heap[a:a+6], p.heap[b:b+6])
	copy(p.heap[b:b+6], t[:])
}

// The allocator: free lists of blocks of each size, single-linked
// through a block's first four bytes.
func (p *Model) insertNode(node uint32, indx int) {
	p.setU32(node, p.freeList[indx])
	p.freeList[indx] = node
}

func (p *Model) removeNode(indx int) uint32 {
	node := p.freeList[indx]
	p.freeList[indx] = p.u32(node)
	return node
}

func (p *Model) splitBlock(ptr uint32, oldIndx, newIndx int) {
	diff := p.t.indx2Units[oldIndx] - p.t.indx2Units[newIndx]
	ptr += p.t.indx2Units[newIndx] * ppmdUnit
	if i := p.t.units2Indx[diff-1]; p.t.indx2Units[i] != diff {
		i--
		p.insertNode(ptr, i)
		ptr += p.t.indx2Units[i] * ppmdUnit
		diff -= p.t.indx2Units[i]
	}
	p.insertNode(ptr, p.t.units2Indx[diff-1])
}

// The glue list: blocks as Stamp, NU, next and prev, doubly linked
// through the sentinel unit past the heap.
func (p *Model) next(b uint32) uint32 { return p.u32(b + 4) }
func (p *Model) prev(b uint32) uint32 { return p.u32(b + 8) }
func (p *Model) insertAt(b, at uint32) {
	n := p.next(at)
	p.setU32(b+8, at)
	p.setU32(b+4, n)
	p.setU32(at+4, b)
	p.setU32(n+8, b)
}

func (p *Model) remove(b uint32) {
	pr, n := p.prev(b), p.next(b)
	p.setU32(pr+4, n)
	p.setU32(n+8, pr)
}

func (p *Model) glueFreeBlocks() {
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
			p.setU16(b+2, p.t.indx2Units[i])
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
		i := p.t.units2Indx[sz-1]
		if p.t.indx2Units[i] != sz {
			i--
			k := sz - p.t.indx2Units[i]
			p.insertNode(b+(sz-k)*ppmdUnit, int(k)-1)
		}
		p.insertNode(b, i)
	}
}

func (p *Model) allocUnitsRare(indx int) uint32 {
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
			n := p.t.indx2Units[indx] * ppmdUnit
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

func (p *Model) allocUnits(nu uint32) uint32 {
	indx := p.t.units2Indx[nu-1]
	if p.freeList[indx] != 0 {
		return p.removeNode(indx)
	}
	n := p.t.indx2Units[indx] * ppmdUnit
	if p.hiUnit-p.loUnit >= n {
		b := p.loUnit
		p.loUnit += n
		return b
	}
	return p.allocUnitsRare(indx)
}

func (p *Model) allocContext() uint32 {
	if p.hiUnit != p.loUnit {
		p.hiUnit -= ppmdUnit
		return p.hiUnit
	}
	if p.freeList[0] != 0 {
		return p.removeNode(0)
	}
	return p.allocUnitsRare(0)
}

func (p *Model) expandUnits(old, oldNU uint32) uint32 {
	i0, i1 := p.t.units2Indx[oldNU-1], p.t.units2Indx[oldNU]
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

func (p *Model) shrinkUnits(old, oldNU, newNU uint32) uint32 {
	i0, i1 := p.t.units2Indx[oldNU-1], p.t.units2Indx[newNU-1]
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

// Start allocates a heap of size bytes, unless the last was as large,
// and starts a model of maxOrder.
func (p *Model) Start(size uint32, maxOrder int) {
	if p.size != size {
		p.heap = make([]byte, 1+size+2*ppmdUnit)
		p.size = size
	}
	p.t.fill()
	p.sentinel = 1 + size + ppmdUnit
	p.maxOrder = maxOrder
	p.escCount = 1
	p.restart()
	p.dummy.shift = ppmdPeriodBits
}

func (p *Model) restart() {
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
func (p *Model) createSuccessors(skip bool) (uint32, bool) {
	c := p.minContext
	upBranch := p.successor(p.foundState)
	var ps [MaxOrder]uint32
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

func (p *Model) updateModel() {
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

func (p *Model) rescale() {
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
			p.insertNode(stats, p.t.units2Indx[((oldNS+1)>>1)-1])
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

// DecodeSymbol decodes a symbol with rc, -1 for an escape past the
// order-0 context, which ends a 7z stream, or a model a corrupt stream
// broke.
func (p *Model) DecodeSymbol(rc RangeDecoder) int {
	p.rc = rc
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
func (p *Model) valid(c uint32) bool { return c > p.text && c+ppmdUnit <= 1+p.size }

func (p *Model) decodeSymbol1() bool {
	c := p.minContext
	s := p.stats(c)
	scale := p.summFreq(c)
	count := p.rc.Threshold(scale)
	if count >= scale {
		return false
	}
	hi := p.freq(s)
	if count < hi {
		p.rc.Decode(0, hi)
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
			p.rc.Decode(hi-p.freq(s), p.freq(s))
			p.update1(s)
			return true
		}
	}
	p.hiBitsFlag = uint32(p.t.hb2Flag[p.sym(p.foundState)])
	p.rc.Decode(hi, scale-hi)
	p.numMasked = p.numStats(c)
	p.foundState = 0
	p.charMask[p.sym(s)] = p.escCount
	for i := p.numStats(c) - 1; i > 0; i-- {
		s -= 6
		p.charMask[p.sym(s)] = p.escCount
	}
	return true
}

func (p *Model) update1(s uint32) {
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

func (p *Model) decodeBinSymbol() {
	c := p.minContext
	rs := p.oneState(c)
	p.hiBitsFlag = uint32(p.t.hb2Flag[p.sym(p.foundState)])
	idx := p.prevSuccess + uint32(p.t.ns2BSIndx[p.numStats(p.suffix(c))-1]) + p.hiBitsFlag + 2*uint32(p.t.hb2Flag[p.sym(rs)]) + uint32((p.runLength>>26)&0x20)
	bs := &p.binSumm[p.freq(rs)-1][idx]
	if p.rc.DecodeBit(uint32(*bs), ppmdBinScale) == 0 {
		p.foundState = rs
		if p.freq(rs) < 128 {
			p.setFreq(rs, p.freq(rs)+1)
		}
		*bs = *bs + 1<<ppmdIntBits - ppmdMean(*bs)
		p.prevSuccess = 1
		p.runLength++
		return
	}
	*bs -= ppmdMean(*bs)
	p.initEsc = uint32(ppmdExpEscape[*bs>>10])
	p.numMasked = 1
	p.charMask[p.sym(rs)] = p.escCount
	p.prevSuccess = 0
	p.foundState = 0
}

func ppmdMean(v uint16) uint16 { return (v + 1<<(ppmdPeriodBits-2)) >> ppmdPeriodBits }

func (p *Model) decodeSymbol2() bool {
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
		see = &p.see[p.t.ns2Indx[diff-1]][i+int(p.hiBitsFlag)]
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
	count := p.rc.Threshold(scale)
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
		p.rc.Decode(hi-p.freq(s), p.freq(s))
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
	p.rc.Decode(hi, scale-hi)
	for _, s := range ps[:n] {
		p.charMask[p.sym(s)] = p.escCount
	}
	see.summ += uint16(scale)
	p.numMasked = p.numStats(c)
	return true
}

// RangeDecoder is the range decoder a format codes the model's
// symbols with.
type RangeDecoder interface {
	// Threshold divides the range by total and is where the code lies
	// in it.
	Threshold(total uint32) uint32
	// Decode takes the symbol from start, size long, of the total
	// Threshold divided by.
	Decode(start, size uint32)
	// DecodeBit decodes a binary symbol, 0 with probability size0 of
	// total.
	DecodeBit(size0, total uint32) uint32
}
