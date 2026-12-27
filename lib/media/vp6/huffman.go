package vp6

import "github.com/stubbedev/lys/lib/media/internal/msb"

// huffmanBands is the AC trees by position: the first acBands, the last
// of them for every position from its own on (table 36).
const huffmanBands = 4

// huffmanTree is a tree of up to twelve symbols: each node's children,
// a symbol as its complement.
type huffmanTree struct {
	nodes [tokens][2]int8
	root  int8
}

// set builds the tree of the symbols with weights, each at least one
// (section 7.2.1). Of equal weights, the last listed is the least.
func (t *huffmanTree) set(weights []int32) {
	type node struct {
		weight int32
		child  int8
	}
	var list [tokens]node
	n := 0
	insert := func(x node) {
		at := n
		for ; at > 0 && list[at-1].weight >= x.weight; at-- {
			list[at] = list[at-1]
		}
		list[at] = x
		n++
	}
	for i, w := range weights {
		insert(node{max(w, 1), ^int8(i)})
	}
	for k := int8(0); n > 1; k++ {
		a, b := list[0], list[1]
		t.nodes[k] = [2]int8{a.child, b.child}
		t.root = k
		n -= 2
		copy(list[:], list[2:])
		insert(node{a.weight + b.weight, k})
	}
}

func (t *huffmanTree) symbol(r *msb.Reader) int {
	at := t.root
	for at >= 0 {
		at = t.nodes[at][r.Read(1)]
	}
	return int(^at)
}

// share is the part of weight that p of 256 is, and the rest.
func share(weight int32, p uint8) (left, right int32) {
	return weight * int32(p) >> 8, weight * int32(255-p) >> 8
}

// setTokens builds the tree of tokens of probabilities p (section 13.1).
func (t *huffmanTree) setTokens(p *tokenProbs) {
	var w [tokens]int32
	zero, more := int32(p[nodeZero]), int32(255-p[nodeZero])
	w[tokenEnd], w[tokenZero] = share(zero, p[nodeEnd])
	w[1], more = share(more, p[nodeOne])
	low, high := share(more, p[nodeLow])
	w[2], low = share(low, p[nodeTwo])
	w[3], w[tokenFour] = share(low, p[nodeThree])
	low, high = share(high, p[nodeHighLow])
	w[tokenCategory1], w[tokenCategory1+1] = share(low, p[nodeCategory1])
	low, high = share(high, p[nodeCategory34])
	w[tokenCategory1+2], w[tokenCategory1+3] = share(low, p[nodeCategory3])
	w[tokenCategory1+4], w[tokenCategory1+5] = share(high, p[nodeCategory5])
	t.set(w[:])
}

// setRuns builds the tree of zero runs, of 1 to 8 and longer (section
// 13.3.3.2).
func (t *huffmanTree) setRuns(p *runProbs) {
	var w [longRun]int32
	short, long := int32(p[runOver4]), int32(255-p[runOver4])
	low, high := share(short, p[runOver2])
	w[0], w[1] = share(low, p[runOver1])
	w[2], w[3] = share(high, p[runOver3])
	low, w[8] = share(long, p[runOver8])
	low, high = share(low, p[runOver6])
	w[4], w[5] = share(low, p[runOver5])
	w[6], w[7] = share(high, p[runOver7])
	t.set(w[:])
}

// huffmanCoefficients reads coefficients by Huffman codes (sections
// 13.2.2 and 13.3.2).
type huffmanCoefficients struct {
	r    msb.Reader
	dc   [planeKinds]huffmanTree
	ac   [3][planeKinds][huffmanBands]huffmanTree
	runs [2]huffmanTree
	// noDC and noAC are the blocks of each kind to come that have no DC,
	// or no AC.
	noDC, noAC [planeKinds]int
}

func (c *huffmanCoefficients) reset(b []byte, m *coefficientModel) {
	c.r.Reset(b)
	c.noDC, c.noAC = [planeKinds]int{}, [planeKinds]int{}
	for k := range c.dc {
		c.dc[k].setTokens(&m.dc[k])
	}
	for before := range c.ac {
		for k := range c.ac[before] {
			for b := range c.ac[before][k] {
				c.ac[before][k][b].setTokens(&m.ac[before][k][b])
			}
		}
	}
	for b := range c.runs {
		c.runs[b].setRuns(&m.runs[b])
	}
}

// value reads what follows a token that is neither zero nor the end.
func (c *huffmanCoefficients) value(token int) int32 {
	v := int32(token) //nolint:gosec // at most eleven
	if token > tokenFour {
		t := &categories[token-tokenCategory1]
		v = t.least + int32(c.r.Read(uint(len(t.bits)))) //nolint:gosec // at most 11 bits
	}
	if c.r.Flag() {
		return -v
	}
	return v
}

// blocks reads how many blocks a missing DC or AC lasts for (section
// 13.4).
func (c *huffmanCoefficients) blocks() int {
	n := 1 + c.r.Int(2)
	switch {
	case n == 3:
		return n + c.r.Int(2)
	case n < 3:
		return n
	case c.r.Flag():
		return 11 + c.r.Int(6)
	}
	return 7 + c.r.Int(2)
}

// read is boolCoefficients' read; ok is false for a token the format has
// not in its place.
func (c *huffmanCoefficients) read(b *block) (dc int32, end int, ok bool) {
	if c.noDC[b.kind] > 0 {
		c.noDC[b.kind]--
	} else {
		switch token := c.dc[b.kind].symbol(&c.r); token {
		case tokenZero:
			c.noDC[b.kind] = c.blocks() - 1
		case tokenEnd:
			return 0, 0, false
		default:
			dc = c.value(token)
		}
	}
	if c.noAC[b.kind] > 0 {
		c.noAC[b.kind]--
		return dc, 1, true
	}
	before := class(dc)
	for at := 1; at < len(b.into); {
		tree := &c.ac[before][b.kind][min(acBand[at], huffmanBands-1)]
		switch token := tree.symbol(&c.r); token {
		case tokenEnd:
			if at == 1 {
				c.noAC[b.kind] = c.blocks() - 1
			}
			return dc, at, true
		case tokenZero:
			run := 1 + c.runs[runBand(at)].symbol(&c.r)
			if run == longRun {
				run += c.r.Int(6)
			}
			at += run
			before = 0
		default:
			v := c.value(token)
			b.put(at, v)
			before = class(v)
			at++
		}
	}
	return dc, len(b.into), true
}
