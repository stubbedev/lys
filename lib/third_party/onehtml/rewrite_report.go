package onehtml

import (
	"sort"
)

// sheetOf returns the stylesheet a stylesheet edit targets.
func sheetOf(e *Edit) *Stylesheet {
	if e.op == opAppendRule {
		return e.sheet
	}
	return e.rule.s
}

// sheetReports describes each edited stylesheet from the splices its edits
// planned and the sheet the output parses to. Rules are matched by position:
// an old rule maps to the new rule that starts where its start moved to, and
// a new rule that no old rule maps to, inside text an edit wrote, is added.
func (rw *rewriter) sheetReports(res *RewriteResult, news map[*Stylesheet]*Stylesheet) {
	var order []*Stylesheet
	idx := map[*Stylesheet][]int{}
	for i := range rw.edits {
		e := &rw.edits[i]
		if !isSheetOp(e.op) {
			continue
		}
		s := sheetOf(e)
		if s == nil {
			continue
		}
		if _, ok := idx[s]; !ok {
			order = append(order, s)
		}
		idx[s] = append(idx[s], i)
	}
	for _, s := range order {
		ns := news[s]
		if ns == nil {
			continue
		}
		rep := SheetReport{Sheet: s}
		if s.owner == nil {
			rep.Bytes = res.Sheets[s]
		}
		var sp []splice
		for _, i := range idx[s] {
			for _, x := range rw.sheetSp[i] {
				x.start -= s.base
				x.end -= s.base
				x.edit = i
				sp = append(sp, x)
			}
		}
		m, err := mergeSplices(sp)
		if err != nil {
			continue
		}
		// shift maps an offset of the old text to the new text, for an offset
		// no splice covers.
		shift := func(off int) int {
			d := 0
			for _, x := range m {
				if x.end <= off {
					d += len(x.text) - (x.end - x.start)
				}
			}
			return off + d
		}
		type rng struct{ a, b int }
		var written []rng
		d := 0
		for _, x := range m {
			a := x.start + d
			written = append(written, rng{a, a + len(x.text)})
			rep.Ranges = append(rep.Ranges, EditedRange{Old: Span{x.start, x.end}, New: []byte(x.text), Edits: []int{x.edit}})
			d += len(x.text) - (x.end - x.start)
		}
		starts := map[int]int{} // start offset in the new text -> new rule index
		for j := range ns.rules {
			starts[int(ns.sheet.Nodes[ns.rules[j].node].Start)] = j
		}
		removed := map[int]bool{}
		changed := map[int]bool{}
		mapped := map[int]bool{} // new rules an old rule became
		oldStart := func(r int) int { return int(s.sheet.Nodes[s.rules[r].node].Start) }
		for _, i := range idx[s] {
			e := &rw.edits[i]
			switch e.op {
			case opRemoveRule, opReplaceRule:
				removed[e.rule.i] = true
			}
		}
		// A removed rule takes the rules nested in it along.
		for j := range s.rules {
			for p := int(s.rules[j].parent); p >= 0; p = int(s.rules[p].parent) {
				if removed[p] {
					removed[j] = true
					break
				}
			}
		}
		for j := range s.rules {
			if removed[j] {
				continue
			}
			if k, ok := starts[shift(oldStart(j))]; ok {
				mapped[k] = true
			}
		}
		for _, i := range idx[s] {
			e := &rw.edits[i]
			if (e.op == opSetDeclaration || e.op == opRemoveDeclaration) && !removed[e.rule.i] {
				if k, ok := starts[shift(oldStart(e.rule.i))]; ok {
					changed[k] = true
				}
			}
		}
		for j := range ns.rules {
			if mapped[j] {
				continue
			}
			a := int(ns.sheet.Nodes[ns.rules[j].node].Start)
			for _, w := range written {
				if a >= w.a && a < w.b {
					rep.Added = append(rep.Added, j)
					break
				}
			}
		}
		for j := range removed {
			rep.Removed = append(rep.Removed, j)
		}
		for j := range changed {
			rep.Changed = append(rep.Changed, j)
		}
		sort.Ints(rep.Removed)
		sort.Ints(rep.Changed)
		res.SheetReports = append(res.SheetReports, rep)
	}
}
