package onerender

import (
	"math"
	"sort"
	"strconv"
	"strings"
)

// Page-dependent generated content: target-counter(), target-counters(),
// target-text() and leader() (CSS Generated Content for Paged Media 3). What
// they produce depends on where the pagination puts things, so pagination
// runs again with the values of the last run until they stop changing.

// leaderKey names one leader of a pseudo-element's content.
type leaderKey struct {
	owner NodeID
	index int
}

// pagedState is what the generated content reads while a document is being
// paginated.
type pagedState struct {
	// pageOf holds the page counter value at the first fragment of each
	// element that something links to; total is the number of pages.
	pageOf map[NodeID]int
	total  int
	// leaderW is the width chosen for each leader.
	leaderW map[leaderKey]float64
	ids     map[string]NodeID
	wanted  map[NodeID]bool // targets some content asked about
	// counterAt holds the counters in scope at each wanted target, read from
	// the last run's generated-content pass; sig is their text, to tell
	// whether a run changed any.
	counterAt map[NodeID][]counterInst
	sig       string
	// mbCache holds measured margin boxes across the runs of one pagination.
	mbCache map[string]mbDoc
	// pageName gives the used page name of a box, once the pagination has
	// started; layout reads it to tell where a change of name forces a break.
	pageName func(*Box) string
	mbPages  map[string]*mbPage
	// hints are the rooms the pages leave multi-column containers that run
	// over them (see mcHint), found from the cuts of the pagination under
	// way; hintGen names them for the layout cache, and columns lists the
	// containers whose columns follow the pages.
	hints   map[*Box]mcHint
	hintGen uint64
	columns map[*Box]bool
}

func newPagedState() *pagedState {
	return &pagedState{pageOf: map[NodeID]int{}, leaderW: map[leaderKey]float64{}, wanted: map[NodeID]bool{}, counterAt: map[NodeID][]counterInst{}}
}

// targetNode resolves the link of a target-* function: an attr() or url()
// or string naming a fragment of this document ("#id").
func (p *Page) targetNode(owner NodeID, ref string) (NodeID, bool) {
	ref = trimSpace(ref)
	val := ""
	switch {
	case len(ref) > 5 && asciiLower(ref[:5]) == "attr(":
		name := trimSpace(ref[5 : len(ref)-1])
		for i := 0; i < len(name); i++ {
			if isCSSSpace(name[i]) {
				name = name[:i]
				break
			}
		}
		val, _ = p.tree.Attr(owner, name)
	case len(ref) > 4 && asciiLower(ref[:4]) == "url(":
		val = trimSpace(ref[4 : len(ref)-1])
		if len(val) > 0 && (val[0] == '"' || val[0] == '\'') {
			if s, _, ok := readCSSString(val); ok {
				val = s
			}
		}
	default:
		if s, _, ok := readCSSString(ref); ok {
			val = s
		}
	}
	if len(val) == 0 || val[0] != '#' {
		return NoNode, false
	}
	ps := p.paged
	if ps == nil {
		ps = newPagedState()
	}
	return ps.idNode(p, val[1:])
}

func (ps *pagedState) idNode(p *Page, id string) (NodeID, bool) {
	if ps.ids == nil {
		ps.ids = map[string]NodeID{}
		t := p.tree
		for i := range t.nodes {
			if t.nodes[i].kind != NodeElement || t.nodes[i].pseudo != PseudoNone {
				continue
			}
			if v, ok := t.Attr(NodeID(i), "id"); ok {
				if _, dup := ps.ids[v]; !dup {
					ps.ids[v] = NodeID(i)
				}
			}
		}
	}
	n, ok := ps.ids[id]
	return n, ok
}

// targetText produces what a target-counter(), target-counters() or
// target-text() item shows. Outside pagination counters read as zero.
func (p *Page) targetText(owner NodeID, it contentItem) string {
	target, ok := p.targetNode(owner, it.ref)
	if !ok {
		return ""
	}
	if it.kind == contentTargetText {
		dn := p.DOMNode(target)
		if !dn.Valid() {
			return ""
		}
		t := collapseSpace(dn.TextContent())
		if it.name == "first-letter" {
			for _, r := range t {
				return string(r)
			}
			return ""
		}
		return t
	}
	n := 0
	if ps := p.paged; ps != nil {
		ps.wanted[target] = true
		switch it.name {
		case "page":
			n = ps.pageOf[target]
		case "pages":
			n = ps.total
		default:
			var vals []int
			for _, c := range ps.counterAt[target] {
				if c.name == it.name {
					vals = append(vals, c.val)
				}
			}
			if it.kind == contentTargetCounters {
				out := ""
				for i, v := range vals {
					if i > 0 {
						out += it.sep
					}
					t, _ := p.cstyles.text(v, it.style)
					out += t
				}
				if len(vals) == 0 {
					out, _ = p.cstyles.text(0, it.style)
				}
				return out
			}
			if len(vals) > 0 {
				n = vals[len(vals)-1]
			}
		}
	}
	txt, _ := p.cstyles.text(n, it.style)
	return txt
}

// leaderStyle is the style of a leader's box: an inline block as wide as
// the pagination chose.
func (p *Page) leaderStyle(parent *Style, key leaderKey) *Style {
	st := NewStyle()
	st.InheritFrom(parent)
	st.Display = DisplayInlineBlock
	st.Collapse, st.NoWrap = WhiteSpaceCollapsePreserve, true
	w := 0.0
	if p.paged != nil {
		w = p.paged.leaderW[key]
	}
	st.Width = PxLength(w)
	return st
}

// fitLeaders widens each leader to the room left on its line and reports
// whether any width changed (CSS Generated Content for Paged Media 3 section
// 3: a leader takes the space between the content before and after it).
func (p *Page) fitLeaders(ps *pagedState) bool {
	t := p.tree
	// Most documents have no leader; the fragment index is built only for
	// one that does.
	any := false
	for i := range t.nodes {
		if n := &t.nodes[i]; n.kind == NodeElement && n.tag == "span" {
			if _, ok := t.Attr(NodeID(i), "data-leader"); ok {
				any = true
				break
			}
		}
	}
	if !any {
		return false
	}
	frags := p.fragIndex()
	groups := map[*Fragment][]NodeID{}
	var order []*Fragment
	for i := range t.nodes {
		n := &t.nodes[i]
		if n.kind != NodeElement || n.tag != "span" {
			continue
		}
		if _, ok := t.Attr(NodeID(i), "data-leader"); !ok {
			continue
		}
		if i >= len(frags) || len(frags[i]) == 0 {
			continue
		}
		f := frags[i][0].f
		line := f.parent
		for line != nil && line.Kind != FragLine {
			line = line.parent
		}
		if line == nil {
			continue
		}
		if _, ok := groups[line]; !ok {
			order = append(order, line)
		}
		groups[line] = append(groups[line], NodeID(i))
	}
	changed := false
	for _, line := range order {
		blk := line.parent
		if blk == nil {
			continue
		}
		right := 0.0
		for _, c := range line.Children {
			right = math.Max(right, c.X+c.W)
		}
		slack := blk.padL + blk.contW - (line.X + right)
		ids := groups[line]
		for _, id := range ids {
			ownerStr, _ := t.Attr(id, "data-leader")
			key := parseLeaderKey(ownerStr)
			cur := ps.leaderW[key]
			// A hair short of the line, so rounding in line breaking never pushes
			// the content after the leader to the next line.
			w := math.Max(0, cur+slack/float64(len(ids))-0.03)
			if math.Abs(w-cur) > 0.05 {
				ps.leaderW[key] = w
				changed = true
				// The line's content is measured when the block lays out
				// its inline content, so the block has to do that again.
				if b := p.boxOf[id]; b != nil {
					for x := b.Parent; x != nil; x = x.Parent {
						x.markDirty()
						if x.Kind == BoxBlock {
							break
						}
					}
				}
			}
		}
	}
	return changed
}

func parseLeaderKey(s string) leaderKey {
	for i := 0; i < len(s); i++ {
		if s[i] == '.' {
			b, _ := strconv.Atoi(s[i+1:])
			a, err := strconv.ParseInt(s[:i], 10, 32)
			if err != nil {
				return leaderKey{index: b}
			}
			return leaderKey{NodeID(a), b}
		}
	}
	return leaderKey{}
}

// counterSig is the text of the counters recorded at the wanted targets.
func (ps *pagedState) counterSig() string {
	ids := make([]int, 0, len(ps.counterAt))
	for id := range ps.counterAt {
		ids = append(ids, int(id))
	}
	sort.Ints(ids)
	var b strings.Builder
	for _, id := range ids {
		b.WriteString(strconv.Itoa(id) + ":")
		for _, c := range ps.counterAt[NodeID(id)] {
			b.WriteString(c.name + "=" + strconv.Itoa(c.val) + ",")
		}
		b.WriteByte(';')
	}
	return b.String()
}
