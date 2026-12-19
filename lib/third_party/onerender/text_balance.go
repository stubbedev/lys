package onerender

// balanceLines is the most lines text-wrap-style: balance evens out; longer
// paragraphs keep their greedy breaks, as browsers do to bound the work
// (CSS Text 4 section 5.2 leaves the limit to the implementation).
const balanceLines = 6

// balanceShrink returns how much narrower than the block the lines of a
// text-wrap-style: balance paragraph are broken, so that they keep the line
// count greedy breaking gives but come out as even as that allows. It is 0
// when the paragraph is a single line, longer than balanceLines, or shares its
// lines with floats or tab stops (CSS Text 4 section 5.2). A positive prefix
// balances only the first prefix lines of greedy breaking, which is what a
// line-clamp container keeps of the paragraph; the narrower width still
// applies to all of it.
func (c *layoutCtx) balanceShrink(pa *para, st *Style, in inlineIn, prefix int) float64 {
	for k := range pa.atoms {
		if a := &pa.atoms[k]; a.kind == aFloat || a.tabs {
			return 0
		}
	}
	if in.bfc != nil {
		if l, r := in.bfc.lineEdges(in.x, in.x+in.w, in.y, in.y+float64(lineHeightOf(st, c.metricsFor(st))*balanceLines)); l != in.x || r != in.x+in.w {
			return 0
		}
	}
	indent := st.TextIndent.Resolve(in.w)
	if st.TextIndentHanging || st.TextIndentEachLine {
		return 0
	}
	full := in.w
	// stop ends the atoms balanced when only a prefix of the lines is; with
	// none it follows the paragraph, which breaking inside a word grows.
	stop := -1
	limit := func() int {
		if stop >= 0 {
			return stop
		}
		return len(pa.atoms)
	}
	count := func(w float64) int {
		n, i := 0, 0
		for i < limit() && n <= balanceLines {
			for i < limit() && (pa.atoms[i].kind == aAbs) {
				i++
			}
			if i >= limit() {
				break
			}
			avail := w
			if n == 0 {
				avail -= indent
			}
			pa.tabOrigin = 0
			end, _, _ := c.fillLine(pa, i, avail, nil)
			if end <= i {
				end = i + 1
			}
			i = end
			n++
		}
		return n
	}
	if prefix > 0 {
		for k, i := 0, 0; k < prefix && i < len(pa.atoms); k++ {
			avail := full
			if k == 0 {
				avail -= indent
			}
			pa.tabOrigin = 0
			e, _, _ := c.fillLine(pa, i, avail, nil)
			if e <= i {
				e = i + 1
			}
			i = e
			if k == prefix-1 {
				stop = i
			}
		}
	}
	n := count(full)
	if n < 2 || n > balanceLines {
		return 0
	}
	lo, hi := 0.0, full // count(hi) == n; find the least width that still gives n
	for k := 0; k < 24 && hi-lo > 1.0/64; k++ {
		mid := (lo + hi) / 2
		if count(mid) == n {
			hi = mid
		} else {
			lo = mid
		}
	}
	return full - hi
}

// balanceMemo is the balancing result of one paragraph at one width.
type balanceMemo struct{ w, shrink float64 }
