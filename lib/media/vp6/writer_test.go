package vp6

import (
	"math/rand/v2"
	"slices"

	"github.com/stubbedev/lys/lib/media/vp6/vp6head"
)

// boolWriter writes what a boolReader reads.
type boolWriter struct {
	out  []byte
	low  uint64
	span uint32
	// free is the bits that low shifts before its next byte is whole.
	free int
}

func newBoolWriter() *boolWriter { return &boolWriter{span: 0xff, free: 24} }

func (w *boolWriter) bit(one bool, p uint8) {
	split := 1 + (w.span-1)*uint32(p)>>8
	if one {
		w.low += uint64(split)
		w.span -= split
	} else {
		w.span = split
	}
	for w.span < 0x80 {
		w.span <<= 1
		w.shift()
	}
}

func (w *boolWriter) shift() {
	w.low <<= 1
	if w.free--; w.free > 0 {
		return
	}
	w.free = 8
	if w.low>>32 != 0 {
		for i := len(w.out) - 1; ; i-- {
			if w.out[i]++; w.out[i] != 0 {
				break
			}
		}
	}
	w.out = append(w.out, byte(w.low>>24))
	w.low &= 1<<24 - 1
}

func (w *boolWriter) flag(one bool) { w.bit(one, evenOdds) }

func (w *boolWriter) number(v int32, n int) {
	for n--; n >= 0; n-- {
		w.flag(v>>n&1 != 0)
	}
}

// bytes ends the writing, with two bytes more for ffmpeg, which reads
// ahead and reports a partition that ends where its bits do.
func (w *boolWriter) bytes() []byte {
	for range 32 {
		w.shift()
	}
	return append(w.out, 0, 0)
}

// bitWriter writes what an msb.Reader reads.
type bitWriter struct {
	out  []byte
	left int
}

func (w *bitWriter) number(v, n int) {
	for n--; n >= 0; n-- {
		if w.left == 0 {
			w.out, w.left = append(w.out, 0), 8
		}
		w.left--
		w.out[len(w.out)-1] |= byte(v>>n&1) << w.left
	}
}

func (w *bitWriter) symbol(t *huffmanTree, symbol int) {
	var find func(at int8, path []int) []int
	find = func(at int8, path []int) []int {
		if at < 0 {
			if int(^at) == symbol {
				return path
			}
			return nil
		}
		for side, child := range t.nodes[at] {
			if found := find(child, append(slices.Clip(path), side)); found != nil {
				return found
			}
		}
		return nil
	}
	for _, bit := range find(t.root, []int{}) {
		w.number(bit, 1)
	}
}

// levels are a block's coefficients before their quantizer, in the order
// they are coded.
type levels struct {
	// dc is that of the picture, not its difference to the prediction.
	dc int32
	ac [64]int32
	// runOut codes the zeros after the last coefficient as a run.
	runOut bool
}

// macroblockPlan is what a macroblock is to be coded as.
type macroblockPlan struct {
	mode mode
	// four are the modes of the blocks of an interFour.
	four [4]mode
	// vectors are where the new vectors among them point.
	vectors [4]vector
	blocks  [6]levels
}

// framePlan is what a frame is to be coded as.
type framePlan struct {
	head     vp6head.Head
	separate bool
	huffman  bool
	refresh  bool
	// filter is read by readFilter: in a VP6.2 inter frame only where
	// refilter is set.
	refilter                bool
	interpolation           interpolation
	variance, longest, taps int32
	deblock                 bool
	// updates is how many in 256 of a frame's probabilities change.
	updates int
	// plan is what the macroblock at x, y is coded as.
	plan func(x, y int) macroblockPlan
}

// encoder codes plans as the decoder reads them. It keeps the models the
// decoder keeps, by its types.
type encoder struct {
	random *rand.Rand
	state  state
}

func (e *encoder) chance(n int) bool { return e.random.IntN(256) < n }

// update writes one place a probability may change.
func (e *encoder) update(w *boolWriter, p *uint8, odds uint8, density int) bool {
	change := e.chance(density)
	w.bit(change, odds)
	if change {
		half := e.random.Int32N(128)
		w.number(half, 7)
		*p = uint8(max(1, half<<1))
	}
	return change
}

// frame codes a plan and returns the packet.
func (e *encoder) frame(p *framePlan) []byte {
	w := newBoolWriter()
	key := p.head.Key
	advanced := key.Profile == vp6head.Advanced
	filters := advanced
	if p.head.Keyframe {
		w.number(0, 2)
	} else {
		w.flag(p.refresh)
		if advanced {
			w.flag(p.deblock)
			if p.deblock {
				w.flag(false)
			}
			if filters = key.Version == vp6head.VP62; filters {
				w.flag(p.refilter)
				filters = p.refilter
			}
		}
	}
	if filters {
		w.flag(p.interpolation == chosen)
		if p.interpolation == chosen {
			w.number(p.variance, 5)
			w.number(p.longest, 3)
		} else {
			w.flag(p.interpolation == bicubicOnly)
		}
		if key.Version == vp6head.VP62 {
			w.number(p.taps, 4)
		}
	}
	w.flag(p.huffman)

	if p.head.Keyframe {
		e.state.modes, e.state.vectors = baselineModes, defaultVectors
	} else {
		e.modeUpdates(w, p.updates)
		e.vectorUpdates(w, p.updates)
	}
	e.coefficientUpdates(w, p)

	coefficients := w
	if p.separate {
		coefficients = newBoolWriter()
	}
	second := e.macroblocks(p, w, coefficients)
	first := w.bytes()
	if p.separate && !p.huffman {
		second = coefficients.bytes()
	}

	flag := func(set bool, v byte) byte {
		if set {
			return v
		}
		return 0
	}
	packet := []byte{flag(!p.head.Keyframe, 0x80) | p.head.Quantizer<<1 | flag(p.separate, 1)}
	if p.head.Keyframe {
		packet = append(packet, byte(key.Version)<<3|byte(key.Profile)<<1)
	}
	size := []byte{byte(key.Height / 16), byte(key.Width / 16), byte(key.Height / 16), byte(key.Width / 16)}
	if !p.head.Keyframe {
		size = nil
	}
	if p.separate {
		offset := len(packet) + 2 + len(size) + len(first)
		packet = append(packet, byte(offset>>8), byte(offset))
	}
	packet = append(packet, size...)
	packet = append(packet, first...)
	return append(packet, second...)
}

func (e *encoder) modeUpdates(w *boolWriter, density int) {
	for a := range e.state.modes {
		weights := &e.state.modes[a]
		vector := e.chance(density)
		w.bit(vector, 174)
		if vector {
			n := e.random.Int32N(16)
			w.number(n, 4)
			*weights = modeVectors[a][n]
		}
		updates := e.chance(density)
		w.bit(updates, 254)
		if !updates {
			continue
		}
		for m := range weights {
			for k := range weights[m] {
				change := e.chance(128)
				w.bit(change, 205)
				if !change {
					continue
				}
				negative := e.chance(128)
				w.flag(negative)
				size := e.weightSize(w)
				if negative {
					size = -size
				}
				weights[m][k] += size
			}
		}
	}
}

func (e *encoder) weightSize(w *boolWriter) uint8 {
	path := func(bits ...uint8) {
		for i, p := range bits {
			w.bit(i == len(bits)-1, p)
		}
	}
	switch n := e.random.IntN(7); n {
	case 0, 1:
		w.bit(false, 171)
		w.bit(n == 1, 83)
		return 8 - 4*uint8(n)
	case 2:
		w.bit(true, 171)
		w.bit(true, 199)
		v := e.random.Int32N(128)
		w.number(v, 7)
		return uint8(4 * v)
	case 3:
		w.bit(true, 171)
		w.bit(false, 199)
		path(140)
		return 12
	case 4:
		w.bit(true, 171)
		w.bit(false, 199)
		path(140, 125)
		return 16
	case 5:
		w.bit(true, 171)
		w.bit(false, 199)
		path(140, 125, 104)
		return 20
	}
	w.bit(true, 171)
	for _, p := range []uint8{199, 140, 125, 104} {
		w.bit(false, p)
	}
	return 24
}

func (e *encoder) vectorUpdates(w *boolWriter, density int) {
	v := &e.state.vectors
	for c := range v {
		e.update(w, &v[c].short, vectorUpdates[c].short, density)
		e.update(w, &v[c].sign, vectorUpdates[c].sign, density)
	}
	for c := range v {
		for n := range v[c].tree {
			e.update(w, &v[c].tree[n], vectorUpdates[c].tree[n], density)
		}
	}
	for c := range v {
		for n := range v[c].bits {
			e.update(w, &v[c].bits[n], vectorUpdates[c].bits[n], density)
		}
	}
}

func (e *encoder) coefficientUpdates(w *boolWriter, p *framePlan) {
	m := &e.state.coefficients
	var last tokenProbs
	for n := range last {
		last[n] = evenOdds
	}
	update := func(probs, odds *tokenProbs) {
		for n := range probs {
			if e.update(w, &probs[n], odds[n], p.updates) {
				last[n] = probs[n]
			} else if p.head.Keyframe {
				probs[n] = last[n]
			}
		}
	}
	for k := range m.dc {
		update(&m.dc[k], &dcUpdates[k])
	}
	if p.head.Keyframe {
		m.runs, m.bands = defaultRuns, defaultBands
	}
	rescan := e.chance(2 * p.updates)
	w.flag(rescan)
	if rescan {
		for n := 1; n < len(m.bands); n++ {
			move := e.chance(p.updates)
			w.bit(move, scanUpdates[n])
			if move {
				band := e.random.Int32N(16)
				w.number(band, 4)
				m.bands[n] = uint8(band)
			}
		}
	}
	for b := range m.runs {
		for n := range m.runs[b] {
			e.update(w, &m.runs[b][n], runUpdates[b][n], p.updates)
		}
	}
	for before := range m.ac {
		for k := range m.ac[before] {
			for b := range m.ac[before][k] {
				update(&m.ac[before][k][b], &acUpdates[before][k][b])
			}
		}
	}
}

// codedBlock is a block's levels and what they are coded by.
type codedBlock struct {
	kind    planeKind
	context int
	// dc is the difference to the prediction.
	dc     int32
	levels *levels
}

// macroblocks codes the macroblocks of p, and returns the coefficients
// where they are Huffman codes.
func (e *encoder) macroblocks(p *framePlan, w, coefficients *boolWriter) []byte {
	columns, rows := p.head.Key.Width/macroblockSize, p.head.Key.Height/macroblockSize
	motions, dcs := newMotionField(columns, rows), newDCField(columns)
	dcs.reset()
	m := &e.state.coefficients
	contexts := m.dcContexts()
	last := interZero
	var blocks []codedBlock
	for y := range rows {
		dcs.left = [planes][2]dc{}
		for x := range columns {
			plan := p.plan(x, y)
			from := itself
			if !p.head.Keyframe {
				from = modeReference[plan.mode]
				e.macroblockMode(w, &motions, motions.at(x, y), last, &plan)
				last = plan.mode
			}
			for n, place := range blockPlaces {
				b := codedBlock{levels: &plan.blocks[n]}
				across := 2
				if place.plane != 0 {
					b.kind, across = chroma, 1
				}
				above, left := &dcs.above[place.plane][x*across+place.x], &dcs.left[place.plane][place.y]
				b.context = context(above, left)
				b.dc = b.levels.dc - dcs.predict(place.plane, above, left, from)
				here := dc{from: from, value: b.levels.dc, coded: b.dc != 0}
				*above, *left = here, here
				dcs.last[place.plane][from] = here.value
				if p.huffman {
					blocks = append(blocks, b)
				} else {
					coefficients.block(&b, m, &contexts[b.kind][b.context])
				}
			}
		}
	}
	if !p.huffman {
		return nil
	}
	return huffmanBlocks(blocks, m)
}

func (e *encoder) macroblockMode(w *boolWriter, motions *motionField, at int, last mode, plan *macroblockPlan) {
	near := motions.search(at, previous)
	var tree modeTree
	tree.set(&e.state.modes[near.availability], last)
	w.mode(&tree, last, plan.mode)
	from := modeReference[plan.mode]
	if from == golden {
		near = motions.search(at, golden)
	}
	vectorOf := func(m mode, target vector) vector {
		switch m {
		case interNew, goldenNew:
			dx, dy := target.x-near.base.x, target.y-near.base.y
			dx, dy = min(max(dx, -255), 255), min(max(dy, -255), 255)
			w.component(dx, &e.state.vectors[0])
			w.component(dy, &e.state.vectors[1])
			return near.base.plus(vector{dx, dy})
		case interNearest, goldenNearest:
			return near.nearest
		case interNear, goldenNear:
			return near.near
		}
		return vector{}
	}
	var v vector
	if plan.mode == interFour {
		for _, m := range plan.four {
			code := map[mode]int32{interZero: 0, interNew: 1, interNearest: 2, interNear: 3}[m]
			w.number(code, 2)
		}
		for n, m := range plan.four {
			v = vectorOf(m, plan.vectors[n])
		}
	} else {
		v = vectorOf(plan.mode, plan.vectors[0])
	}
	motions.motions[at] = motion{from, v}
}

// modePaths are the decisions of a modeTree that lead to each mode: the
// node, or its complement for the right child.
var modePaths = [modes][]int{
	interZero: {0, 1, 3}, interNew: {0, 1, ^3}, interNearest: {0, ^1, 4}, interNear: {0, ^1, ^4},
	intra: {^0, 2, 5}, interFour: {^0, 2, ^5},
	goldenZero: {^0, ^2, 6, 7}, goldenNew: {^0, ^2, 6, ^7}, goldenNearest: {^0, ^2, ^6, 8}, goldenNear: {^0, ^2, ^6, ^8},
}

func (w *boolWriter) mode(t *modeTree, last, m mode) {
	w.bit(m == last, t.same)
	if m == last {
		return
	}
	for _, node := range modePaths[m] {
		if node < 0 {
			w.bit(true, t.nodes[^node])
		} else {
			w.bit(false, t.nodes[node])
		}
	}
}

func (w *boolWriter) component(v int32, p *vectorProbs) {
	size := max(v, -v)
	w.bit(size > 7, p.short)
	if size > 7 {
		for _, n := range longBits {
			w.bit(size>>n&1 != 0, p.bits[n])
		}
		if size > 15 {
			w.bit(size>>impliedBit&1 != 0, p.bits[impliedBit])
		}
	} else {
		w.bit(size > 3, p.tree[0])
		if size > 3 {
			w.bit(size > 5, p.tree[4])
			w.bit(size&1 != 0, p.tree[5+size>>1&1])
		} else {
			w.bit(size > 1, p.tree[1])
			w.bit(size&1 != 0, p.tree[2+size>>1])
		}
	}
	if size != 0 {
		w.bit(v < 0, p.sign)
	}
}

// tokenPaths are the decisions after nodeZero that lead to each token,
// as modePaths'.
var tokenPaths = [tokens][]int{
	1: {nodeOne}, 2: {^nodeOne, nodeLow, nodeTwo},
	3: {^nodeOne, nodeLow, ^nodeTwo, nodeThree}, 4: {^nodeOne, nodeLow, ^nodeTwo, ^nodeThree},
	5: {^nodeOne, ^nodeLow, nodeHighLow, nodeCategory1}, 6: {^nodeOne, ^nodeLow, nodeHighLow, ^nodeCategory1},
	7: {^nodeOne, ^nodeLow, ^nodeHighLow, nodeCategory34, nodeCategory3}, 8: {^nodeOne, ^nodeLow, ^nodeHighLow, nodeCategory34, ^nodeCategory3},
	9: {^nodeOne, ^nodeLow, ^nodeHighLow, ^nodeCategory34, nodeCategory5}, 10: {^nodeOne, ^nodeLow, ^nodeHighLow, ^nodeCategory34, ^nodeCategory5},
}

// tokenOf is the token of a level and what is added to it, in how many
// bits.
func tokenOf(size int32) (token int, extra int32, c *category) {
	for n := len(categories) - 1; n >= 0; n-- {
		if c := &categories[n]; size >= c.least {
			return tokenCategory1 + n, size - c.least, c
		}
	}
	return int(size), 0, nil
}

// value codes a level that is not zero, past nodeZero.
func (w *boolWriter) value(v int32, p *tokenProbs) {
	token, extra, c := tokenOf(max(v, -v))
	for _, node := range tokenPaths[token] {
		if node < 0 {
			w.bit(true, p[^node])
		} else {
			w.bit(false, p[node])
		}
	}
	if c != nil {
		for i, q := range c.bits {
			w.bit(extra>>(len(c.bits)-1-i)&1 != 0, q)
		}
	}
	w.flag(v < 0)
}

func (w *boolWriter) run(n int, p *runProbs) {
	w.bit(n > 4, p[runOver4])
	switch {
	case n <= 2:
		w.bit(false, p[runOver2])
		w.bit(n > 1, p[runOver1])
	case n <= 4:
		w.bit(true, p[runOver2])
		w.bit(n > 3, p[runOver3])
	case n <= 6:
		w.bit(false, p[runOver8])
		w.bit(false, p[runOver6])
		w.bit(n > 5, p[runOver5])
	case n <= 8:
		w.bit(false, p[runOver8])
		w.bit(true, p[runOver6])
		w.bit(n > 7, p[runOver7])
	default:
		w.bit(true, p[runOver8])
		for i, q := range p[runBits:] {
			w.bit((n-longRun)>>i&1 != 0, q)
		}
	}
}

// each calls run and value for the AC of l in order, and end after the
// last where the block does not run out.
func (l *levels) each(run func(at, n int), value func(at int, v int32), end func(at int)) {
	last := 0
	for at := 1; at < 64; at++ {
		if l.ac[at] == 0 {
			continue
		}
		if last+1 < at {
			run(last+1, at-last-1)
		}
		value(at, l.ac[at])
		last = at
	}
	switch {
	case last == 63:
	case l.runOut:
		run(last+1, 63-last)
	default:
		end(last + 1)
	}
}

func (w *boolWriter) block(b *codedBlock, m *coefficientModel, dc *tokenProbs) {
	w.bit(b.dc != 0, dc[nodeZero])
	if b.dc != 0 {
		w.value(b.dc, dc)
	}
	before, afterRun := class(b.dc), false
	probs := func(at int) *tokenProbs { return &m.ac[before][b.kind][acBand[at]] }
	b.levels.each(func(at, n int) {
		w.bit(false, probs(at)[nodeZero])
		w.bit(true, probs(at)[nodeEnd])
		w.run(n, &m.runs[runBand(at)])
		before, afterRun = 0, true
	}, func(at int, v int32) {
		p := probs(at)
		if !afterRun {
			w.bit(true, p[nodeZero])
		}
		w.value(v, p)
		before, afterRun = class(v), false
	}, func(at int) {
		w.bit(false, probs(at)[nodeZero])
		w.bit(false, probs(at)[nodeEnd])
	})
}

func (w *bitWriter) value(v int32, t *huffmanTree) {
	token, extra, c := tokenOf(max(v, -v))
	w.symbol(t, token)
	if c != nil {
		w.number(int(extra), len(c.bits))
	}
	if v < 0 {
		w.number(1, 1)
	} else {
		w.number(0, 1)
	}
}

const longestBlocks = 11 + 63

// blocks codes for how many blocks n a DC or AC is missing.
func (w *bitWriter) blocks(n int) {
	switch {
	case n < 3:
		w.number(n-1, 2)
	case n < 7:
		w.number(2, 2)
		w.number(n-3, 2)
	case n < 11:
		w.number(3, 2)
		w.number(0, 1)
		w.number(n-7, 2)
	default:
		w.number(3, 2)
		w.number(1, 1)
		w.number(n-11, 6)
	}
}

func huffmanBlocks(blocks []codedBlock, m *coefficientModel) []byte {
	var trees huffmanCoefficients
	trees.reset(nil, m)
	w := &bitWriter{}
	missing := func(n int, of func(*codedBlock) bool) int {
		count := 0
		for i := n; i < len(blocks) && count < longestBlocks; i++ {
			if blocks[i].kind != blocks[n].kind {
				continue
			}
			if !of(&blocks[i]) {
				break
			}
			count++
		}
		return count
	}
	noDC := func(b *codedBlock) bool { return b.dc == 0 }
	noAC := func(b *codedBlock) bool { return b.levels.ac == [64]int32{} && !b.levels.runOut }
	var dcLeft, acLeft [planeKinds]int
	for n := range blocks {
		b := &blocks[n]
		switch {
		case dcLeft[b.kind] > 0:
			dcLeft[b.kind]--
		case b.dc == 0:
			w.symbol(&trees.dc[b.kind], tokenZero)
			count := missing(n, noDC)
			w.blocks(count)
			dcLeft[b.kind] = count - 1
		default:
			w.value(b.dc, &trees.dc[b.kind])
		}
		if acLeft[b.kind] > 0 {
			acLeft[b.kind]--
			continue
		}
		before := class(b.dc)
		tree := func(at int) *huffmanTree {
			return &trees.ac[before][b.kind][min(acBand[at], huffmanBands-1)]
		}
		b.levels.each(func(at, n int) {
			w.symbol(tree(at), tokenZero)
			run := &trees.runs[runBand(at)]
			if n < longRun {
				w.symbol(run, n-1)
			} else {
				w.symbol(run, longRun-1)
				w.number(n-longRun, 6)
			}
			before = 0
		}, func(at int, v int32) {
			w.value(v, tree(at))
			before = class(v)
		}, func(at int) {
			w.symbol(tree(at), tokenEnd)
			if at == 1 {
				count := missing(n, noAC)
				w.blocks(count)
				acLeft[b.kind] = count - 1
			}
		})
	}
	w.number(0, 8)
	return w.out
}
