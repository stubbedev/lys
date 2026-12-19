package onerender

import "math"

// Column sizing (CSS 2.2 section 17.5.2, CSS Tables 3 sections on computing
// cell and column measures and distributing width). Where the draft leaves
// the order of distribution open the code follows what browsers do; those
// places say so.

type colCons struct {
	min, max float64
	pct      float64 // -1 when none
	fixed    float64 // -1 when none
	zero     bool    // a collapsed column: no width
}

// tableCellMeasure fills the width constraints of every cell.
func (c *layoutCtx) tableCellMeasure(m *tblModel, pctBasis float64) {
	for i := range m.cells {
		cl := &m.cells[i]
		mn, mx := c.intrinsicBox(cl.box)
		if cl.measured && cl.rawMn == mn && cl.rawMx == mx && cl.basis == pctBasis && cl.styleVer == cl.box.ver {
			continue // same content widths under the same style: the constraints stand
		}
		cl.fixedW, cl.pct, cl.pctBP = -1, -1, 0
		st := cl.box.Style
		e := resolveEdges(st, pctBasis)
		if cl.box.bordOv != nil {
			e.bt, e.br, e.bb, e.bl = cl.box.bordOv[0], cl.box.bordOv[1], cl.box.bordOv[2], cl.box.bordOv[3]
		}
		bp := e.bpH()
		cl.rawMn, cl.rawMx, cl.basis, cl.styleVer, cl.measured = mn, mx, pctBasis, cl.box.ver, true
		mn += bp
		mx += bp
		switch w := st.Width; {
		case w.Kind == LengthPx || w.Kind == LengthCalc && !w.HasPercent():
			v := w.Resolve(0)
			if st.BoxSizing != BoxSizingBorder {
				v += bp
			}
			cl.fixedW = math.Max(v, bp)
		case w.Kind == LengthPercent:
			cl.pct = math.Max(w.Pct, 0)
			if st.BoxSizing != BoxSizingBorder {
				cl.pctBP = bp
			}
		}
		cl.minW, cl.maxW = 0, math.Inf(1)
		if l := st.MinWidth; l.Kind == LengthPx || l.Kind == LengthCalc && !l.HasPercent() {
			v := l.Resolve(0)
			if st.BoxSizing != BoxSizingBorder {
				v += bp
			}
			cl.minW = v
		}
		if l := st.MaxWidth; l.Kind == LengthPx || l.Kind == LengthCalc && !l.HasPercent() {
			v := l.Resolve(0)
			if st.BoxSizing != BoxSizingBorder {
				v += bp
			}
			cl.maxW = math.Max(v, bp)
		}
		if mx < mn {
			mx = mn
		}
		if cl.fixedW >= 0 {
			mx = math.Max(mn, cl.fixedW)
		}
		// max-width caps the minimum too: the content overflows the cell
		// (observed in browsers).
		mn = math.Min(mn, cl.maxW)
		mx = math.Min(mx, cl.maxW)
		if mn < cl.minW {
			mn = cl.minW
		}
		if mx < mn {
			mx = mn
		}
		if cl.fixedW >= 0 && cl.fixedW < mn {
			// a width below the minimum content stays a request, not a floor
		}
		cl.mn, cl.mx = mn, mx
	}
}

// tableColumns computes per-column constraints for auto layout.
func (c *layoutCtx) tableColumns(m *tblModel, spacing float64) []colCons {
	n := m.ncols
	cons := make([]colCons, n)
	for j := range cons {
		cons[j] = colCons{pct: -1, fixed: -1, zero: m.cols[j].collapsed}
		if cc := m.cols[j]; !cc.collapsed {
			if cc.fixed >= 0 {
				cons[j].fixed = cc.fixed
				cons[j].max = cc.fixed
			}
			if cc.pct >= 0 {
				cons[j].pct = cc.pct
			}
		}
	}
	for i := range m.cells {
		cl := &m.cells[i]
		if cl.cs != 1 {
			continue
		}
		k := &cons[cl.col]
		if k.zero {
			continue
		}
		k.min = math.Max(k.min, cl.mn)
		mx := cl.mx
		if cc := m.cols[cl.col]; cc.fixed >= 0 && cl.fixedW < 0 {
			// A column with a width of its own sets the preferred width of
			// the cells that give none (CSS 2.2 section 17.5.2.2), whatever
			// their content would take on one line.
			mx = math.Max(cl.mn, cc.fixed)
		}
		k.max = math.Max(k.max, mx)
		if cl.fixedW >= 0 {
			k.fixed = math.Max(k.fixed, cl.fixedW)
		}
		if cl.pct >= 0 {
			k.pct = math.Max(k.pct, cl.pct)
		}
	}
	for _, i := range m.sortedSpanning() {
		cl := &m.cells[i]
		var idx []int
		for j := cl.col; j < cl.col+cl.cs && j < n; j++ {
			if !cons[j].zero {
				idx = append(idx, j)
			}
		}
		if len(idx) == 0 {
			continue
		}
		inner := float64(spacing * float64(len(idx)-1))
		var sMin, sMax float64
		for _, j := range idx {
			sMin += cons[j].min
			sMax += cons[j].max
		}
		if ex := cl.mn - inner - sMin; ex > 0 {
			spreadColExcess(cons, idx, ex, false)
		}
		sMax = 0
		for _, j := range idx {
			sMax += cons[j].max
		}
		if ex := cl.mx - inner - sMax; ex > 0 {
			spreadColExcess(cons, idx, ex, true)
		}
		if cl.pct >= 0 {
			var have float64
			var free []int
			for _, j := range idx {
				if cons[j].pct >= 0 {
					have += cons[j].pct
				} else {
					free = append(free, j)
				}
			}
			if ex := cl.pct - have; ex > 0 && len(free) > 0 {
				for _, j := range free {
					cons[j].pct = ex / float64(len(free))
				}
			}
		}
	}
	for j := range cons {
		if cons[j].max < cons[j].min {
			cons[j].max = cons[j].min
		}
	}
	return cons
}

// spreadColExcess adds ex to the min or max of the columns idx. Browsers
// widen columns without a specified width first, in proportion to their
// max-content width; columns with a specified width take it only when all
// are specified, and percentage columns last.
func spreadColExcess(cons []colCons, idx []int, ex float64, isMax bool) {
	pick := func(pred func(k *colCons) bool) []int {
		var out []int
		for _, j := range idx {
			if pred(&cons[j]) {
				out = append(out, j)
			}
		}
		return out
	}
	set := pick(func(k *colCons) bool { return k.pct < 0 && k.fixed < 0 })
	if len(set) == 0 {
		set = pick(func(k *colCons) bool { return k.pct < 0 })
	}
	if len(set) == 0 {
		set = idx
	}
	var tot float64
	for _, j := range set {
		tot += cons[j].max
	}
	for _, j := range set {
		var share float64
		if tot > 0 {
			share = ex * cons[j].max / tot
		} else {
			share = ex / float64(len(set))
		}
		if isMax {
			cons[j].max += share
		} else {
			cons[j].min += share
			if cons[j].max < cons[j].min {
				cons[j].max = cons[j].min
			}
		}
	}
}

// tableAutoBounds returns the min and max of the assignable width (the sum
// of the columns without spacing or borders).
func tableAutoBounds(cons []colCons) (min, max float64) {
	var sMax, pctSum, nonPct, pctNeed float64
	for _, k := range cons {
		min += k.min
		sMax += k.max
		if k.pct >= 0 && k.pct > 0 {
			pctSum += k.pct
			pctNeed = math.Max(pctNeed, k.max*100/k.pct)
		} else if k.pct < 0 {
			nonPct += k.max
		}
	}
	max = sMax
	if pctSum > 0 {
		max = math.Max(max, pctNeed)
		if pctSum < 100 {
			max = math.Max(max, nonPct*100/(100-pctSum))
		}
	}
	if max < min {
		max = min
	}
	return
}

// distributeAutoWidth splits the assignable width over the columns
// (CSS Tables 3 "distributing width to columns": interpolate between the
// min-content, percentage, specified and max-content guesses; beyond the
// last, widen the columns that have no specified width).
func distributeAutoWidth(cons []colCons, avail float64) []float64 {
	n := len(cons)
	w := make([]float64, n)
	if n == 0 {
		return w
	}
	minG := make([]float64, n)
	pctG := make([]float64, n)
	specG := make([]float64, n)
	maxG := make([]float64, n)
	var sMin, sPct, sSpec, sMax float64
	// Percentages add up to at most 100: later columns get what is left
	// (observed in browsers).
	pctOf := make([]float64, n)
	rem := 100.0
	for i, k := range cons {
		if k.pct > 0 {
			pctOf[i] = math.Min(k.pct, rem)
			rem -= pctOf[i]
		} else if k.pct == 0 {
			pctOf[i] = 0
		}
	}
	for i, k := range cons {
		minG[i] = k.min
		pctG[i] = k.min
		specG[i] = k.min
		maxG[i] = k.max
		switch {
		case k.pct >= 0:
			t := math.Max(k.min, float64(pctOf[i]*avail)/100)
			pctG[i], specG[i], maxG[i] = t, t, t
		case k.fixed >= 0:
			specG[i] = math.Max(k.min, k.fixed)
			if maxG[i] < specG[i] {
				maxG[i] = specG[i]
			}
		}
		if k.zero {
			minG[i], pctG[i], specG[i], maxG[i] = 0, 0, 0, 0
		}
		sMin += minG[i]
		sPct += pctG[i]
		sSpec += specG[i]
		sMax += maxG[i]
	}
	lerp := func(lo, hi []float64, sLo, sHi float64) {
		t := 0.0
		if sHi > sLo {
			t = (avail - sLo) / (sHi - sLo)
		}
		for i := range w {
			w[i] = lo[i] + float64(float64(hi[i]-lo[i])*t)
		}
	}
	switch {
	case avail <= sMin:
		copy(w, minG)
	case avail <= sPct:
		lerp(minG, pctG, sMin, sPct)
	case avail <= sSpec:
		lerp(pctG, specG, sPct, sSpec)
	case avail <= sMax:
		lerp(specG, maxG, sSpec, sMax)
	default:
		copy(w, maxG)
		ex := avail - sMax
		sel := func(pred func(k *colCons) bool) []int {
			var out []int
			for i := range cons {
				if !cons[i].zero && pred(&cons[i]) {
					out = append(out, i)
				}
			}
			return out
		}
		set := sel(func(k *colCons) bool { return k.pct < 0 && k.fixed < 0 })
		if len(set) == 0 {
			set = sel(func(k *colCons) bool { return k.pct < 0 })
		}
		weight := func(i int) float64 { return maxG[i] }
		if len(set) == 0 {
			set = sel(func(k *colCons) bool { return true })
			weight = func(i int) float64 { return cons[i].pct }
		}
		var tot float64
		for _, i := range set {
			tot += weight(i)
		}
		for _, i := range set {
			if tot > 0 {
				w[i] += ex * weight(i) / tot
			} else {
				w[i] += ex / float64(len(set))
			}
		}
	}
	return w
}

// fixedLayoutColumns sizes columns for table-layout: fixed (CSS 2.2 section
// 17.5.2.1) from column elements and the cells of the first row. The result
// is the column widths for an assignable width of avail and the width the
// specified columns need at least.
func (c *layoutCtx) fixedLayoutColumns(m *tblModel, avail float64) (w []float64, need float64) {
	n := m.ncols
	w = make([]float64, n)
	spec := make([]float64, n) // -1 unspecified
	pct := make([]float64, n)
	pctBP := make([]float64, n)
	for j := range spec {
		spec[j], pct[j] = -1, -1
		if cc := m.cols[j]; !cc.collapsed {
			if cc.fixed >= 0 {
				spec[j] = cc.fixed
			}
			if cc.pct >= 0 {
				pct[j] = cc.pct
			}
		}
	}
	// Cells of the first row; a spanning cell's width is shared by its
	// columns that have no width yet.
	firstRow := -1
	if len(m.rows) > 0 {
		firstRow = 0
	}
	for i := range m.cells {
		cl := &m.cells[i]
		if cl.row != firstRow || cl.fixedW < 0 && cl.pct < 0 {
			continue
		}
		var open []int
		for j := cl.col; j < cl.col+cl.cs && j < n; j++ {
			if spec[j] < 0 && pct[j] < 0 && !m.cols[j].collapsed {
				open = append(open, j)
			}
		}
		for _, j := range open {
			if cl.fixedW >= 0 {
				spec[j] = cl.fixedW / float64(cl.cs)
			} else {
				pct[j] = cl.pct / float64(cl.cs)
				pctBP[j] = cl.pctBP / float64(cl.cs)
			}
		}
	}
	var sumSpec, sumPct float64
	free := 0
	for j := 0; j < n; j++ {
		switch {
		case m.cols[j].collapsed:
		case pct[j] >= 0:
			sumPct += pct[j]
		case spec[j] >= 0:
			sumSpec += spec[j]
		default:
			free++
		}
	}
	for j := 0; j < n; j++ {
		if pct[j] >= 0 && !m.cols[j].collapsed {
			// A content-box percentage width adds the cell's padding and
			// borders to the share of the table (CSS 2.2 section 17.5.2.1
			// leaves the unit open; observed in browsers).
			w[j] = float64(pct[j]*avail)/100 + pctBP[j]
		}
	}
	var pctPx float64
	for j := range w {
		if pct[j] >= 0 {
			pctPx += w[j]
		}
	}
	need = sumSpec
	for j := 0; j < n; j++ {
		if !m.cols[j].collapsed && pct[j] < 0 && spec[j] >= 0 {
			w[j] = spec[j]
		}
	}
	rest := avail - sumSpec - pctPx
	switch {
	case free > 0:
		each := math.Max(rest, 0) / float64(free)
		for j := 0; j < n; j++ {
			if !m.cols[j].collapsed && pct[j] < 0 && spec[j] < 0 {
				w[j] = each
			}
		}
	case rest > 0:
		// Every column has a width and the table is wider: share the rest
		// in proportion to the widths.
		var tot float64
		for _, x := range w {
			tot += x
		}
		live := 0
		for j := range w {
			if !m.cols[j].collapsed {
				live++
			}
		}
		for j := range w {
			if m.cols[j].collapsed {
				continue
			}
			if tot > 0 {
				w[j] += rest * w[j] / tot
			} else if live > 0 {
				w[j] += rest / float64(live)
			}
		}
	}
	return w, need
}
