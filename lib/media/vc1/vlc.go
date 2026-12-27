package vc1

import (
	"sync"

	"github.com/stubbedev/lys/lib/media/internal/msb"
)

// code is one variable-length code: its bits, and how many there are.
type code struct {
	bits uint32
	size uint8
}

const (
	// vlcPeek is the longest code: that of the DC escape.
	vlcPeek = 26
	// vlcFirst is the most bits a table's first lookup takes.
	vlcFirst = 10
	// vlcSizeBits is where an entry's value starts above its size.
	vlcSizeBits = 8
	vlcSizeMask = 1<<vlcSizeBits - 1
)

// vlc decodes a set of codes in one or two lookups. An entry is a value
// above the size of its code; one whose size exceeds first holds instead
// where its second table starts and the bits first and second take
// together. A zero entry is a code the set does not have.
type vlc struct {
	first uint
	tab   []uint32
}

// newVLC builds the table of codes, value giving what each stands for.
func newVLC(codes []code, value func(symbol int) uint32) vlc {
	longest := uint8(0)
	for _, c := range codes {
		longest = max(longest, c.size)
	}
	first := min(uint(longest), vlcFirst)
	sizes := make([]uint8, 1<<first)
	for _, c := range codes {
		if uint(c.size) > first {
			p := c.bits >> (uint(c.size) - first)
			sizes[p] = max(sizes[p], c.size)
		}
	}
	tab := make([]uint32, 1<<first)
	for p, size := range sizes {
		if size == 0 {
			continue
		}
		tab[p] = uint32(len(tab))<<vlcSizeBits | uint32(size) //nolint:gosec // a table is under 24 bits
		tab = append(tab, make([]uint32, 1<<(uint(size)-first))...)
	}
	for s, c := range codes {
		size := uint(c.size)
		at, wide := uint32(0), first
		low := c.bits
		if size > first {
			e := tab[c.bits>>(size-first)]
			at, wide = e>>vlcSizeBits, uint(e&vlcSizeMask)-first
			size -= first
			low &= 1<<size - 1
		}
		at += low << (wide - size)
		for i := range uint32(1) << (wide - size) {
			tab[at+i] = value(s)<<vlcSizeBits | uint32(c.size)
		}
	}
	return vlc{first: first, tab: tab}
}

func symbolOf(symbol int) uint32 { return uint32(symbol) } //nolint:gosec // an index of a code table

// read consumes a code and returns its value. Bits that are no code of
// the set consume nothing and read as the value 0 of size 0, which lookup
// tells apart.
func (t *vlc) read(r *msb.Reader) uint32 {
	v, _ := t.lookup(r)
	return v
}

// lookup is read, and reports whether the bits were a code of the set.
func (t *vlc) lookup(r *msb.Reader) (uint32, bool) {
	w := uint32(r.Peek(vlcPeek)) //nolint:gosec // vlcPeek bits
	e := t.tab[w>>(vlcPeek-t.first)]
	if size := uint(e & vlcSizeMask); size > t.first {
		e = t.tab[e>>vlcSizeBits+w<<(32-vlcPeek+t.first)>>(32+t.first-size)]
	}
	r.Skip(uint(e & vlcSizeMask))
	return e >> vlcSizeBits, e != 0
}

// An AC entry's value: the run, the level, whether it is the block's last
// coefficient, and whether it is the escape instead.
const (
	acLevelShift  = 6
	acRunMask     = 1<<acLevelShift - 1
	acLevelMask   = 1<<acLevelShift - 1
	acLastShift   = 12
	acEscapeShift = 13
)

// The coding sets in acSpecs, an inter one behind each intra one.
const (
	highMotionIntra = iota
	highMotionInter
	lowMotionIntra
	lowMotionInter
	midRateIntra
	midRateInter
	highRateIntra
	highRateInter
)

// acSet is a coding set made ready: its codes, and for the escape modes
// what mode 1 adds to a level by run and what mode 2 adds to a run by
// level, each for the coefficients before the last and for the last.
type acSet struct {
	vlc        vlc
	deltaLevel [2][64]uint8
	deltaRun   [2][64]uint8
}

func newACSet(s *acSpec) acSet {
	var set acSet
	values := make([]uint32, 0, len(s.codes))
	for last, levels := range [...][]uint8{s.levels, s.lastLevels} {
		for run, top := range levels {
			set.deltaLevel[last][run] = top
			for level := range int(top) {
				set.deltaRun[last][level+1] = uint8(run)
				values = append(values, uint32(run|(level+1)<<acLevelShift|last<<acLastShift)) //nolint:gosec // 13 bits
			}
		}
	}
	values = append(values, 1<<acEscapeShift)
	set.vlc = newVLC(s.codes, func(symbol int) uint32 { return values[symbol] })
	return set
}

// vlcs are the decoding tables of the standard's codes.
type vlcs struct {
	cbpcyI vlc
	cbpcyP [len(cbpcyP)]vlc
	mv     [len(mvDiff)]vlc
	dc     [len(dcDiff)]vlc
	ac     [len(acSpecs)]acSet
	ttmb   [len(ttmbCodes)]vlc
	ttblk  [len(ttblkCodes)]vlc
	subblk [len(subblkCodes)]vlc
	tile6  vlc

	cbpcyInterlaced [len(cbpcyInterlaced)]vlc
	twoPattern      [len(twoPattern)]vlc
	fourPattern     [len(fourPattern)]vlc
	mvOne           [len(mvDiffOne)]vlc
	mvTwo           [len(mvDiffTwo)]vlc
	fieldModeOne    [len(fieldModeOne)]vlc
	fieldModeMixed  [len(fieldModeMixed)]vlc
	frameModeTwo    [len(frameModeTwo)]vlc
	frameModeFour   [len(frameModeFour)]vlc
}

var shared struct {
	once sync.Once
	vlcs *vlcs
}

// sharedVLCs builds the tables on the first decoder's behalf, so a
// program that links the package and decodes no VC-1 pays nothing.
func sharedVLCs() *vlcs {
	shared.once.Do(func() { shared.vlcs = newVLCs() })
	return shared.vlcs
}

func newVLCs() *vlcs {
	t := &vlcs{cbpcyI: newVLC(cbpcyI, symbolOf)}
	fill(t.cbpcyP[:], cbpcyP[:])
	fill(t.mv[:], mvDiff[:])
	fill(t.dc[:], dcDiff[:])
	fill(t.cbpcyInterlaced[:], cbpcyInterlaced[:])
	fill(t.twoPattern[:], twoPattern[:])
	fill(t.fourPattern[:], fourPattern[:])
	fill(t.mvOne[:], mvDiffOne[:])
	fill(t.mvTwo[:], mvDiffTwo[:])
	fill(t.fieldModeOne[:], fieldModeOne[:])
	fill(t.fieldModeMixed[:], fieldModeMixed[:])
	fill(t.frameModeTwo[:], frameModeTwo[:])
	fill(t.frameModeFour[:], frameModeFour[:])
	for i := range acSpecs {
		t.ac[i] = newACSet(&acSpecs[i])
	}
	for i := range ttmbCodes {
		t.ttmb[i] = newVLC(ttmbCodes[i], func(s int) uint32 { return uint32(ttmbTypes[s]) })
		t.ttblk[i] = newVLC(ttblkCodes[i], func(s int) uint32 { return uint32(ttmbTypes[s]) })
		t.subblk[i] = newVLC(subblkCodes[i], func(s int) uint32 { return uint32(subblkTransform(s)) })
	}
	t.tile6 = newVLC(tile6Codes(), symbolOf)
	return t
}

func fill(dst []vlc, sets [][]code) {
	for i, codes := range sets {
		dst[i] = newVLC(codes, symbolOf)
	}
}
