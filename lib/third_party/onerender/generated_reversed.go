package onerender

import "strconv"

// reversedStart works out the initial value of a reversed counter that was
// instantiated without one (CSS Lists 3 section 4.4.2). It walks the elements
// in the counter's scope in tree order, adding the negated increment of each
// until one sets the counter, and finally the last non-zero negated
// increment, so that the first increment lands on the number of items.
//
// The scope is the instantiating element, its later siblings (unless an
// enclosing counter of the name covers them) and everything
// below them, minus the parts a nested counter of the same name takes over.
// The walk shares a per-pass visit budget so nested lists cannot make it
// quadratic.
func (p *Page) reversedStart(id NodeID, name string, shadowed bool) int {
	t := p.tree
	stopAt := t.nodes[id].parent
	siblings := true
	if shadowed {
		// An enclosing counter of the same name covers this element's later
		// siblings (section 4.4.1), so only its own subtree is in scope.
		stopAt, siblings = id, false
	}
	num, lastNZ := 0, 0
	cur := id
	// ascend finds the next node after n's whole subtree that is still in
	// scope: n's next sibling, or an ancestor's below the instantiating
	// element's parent.
	ascend := func(n NodeID) NodeID {
		for x := n; x != stopAt && x != NoNode; x = t.nodes[x].parent {
			if nx := t.nodes[x].next; nx != NoNode {
				return nx
			}
		}
		return NoNode
	}
	for cur != NoNode {
		if p.genScanBudget--; p.genScanBudget < 0 {
			break
		}
		n := &t.nodes[cur]
		st := n.style
		if n.kind != NodeElement || st == nil || st.Display == DisplayNone {
			// An element that makes no box cannot change a counter, and
			// neither can anything below it (section 4.5).
			cur = ascend(cur)
			continue
		}
		if st.Display != DisplayContents {
			if cur != id {
				nested := false
				for _, r := range parseCounterOps(st.CounterReset) {
					if r.name == name {
						nested = true
					}
				}
				if nested {
					if siblings && n.parent == stopAt {
						// A later sibling's counter replaces this one.
						break
					}
					// Its descendants see the nested counter instead. The
					// counter ends with its parent, so its later siblings
					// still belong to this list.
					cur = ascend(cur)
					continue
				}
			}
			inc, mentioned := 0, false
			for _, o := range parseCounterOps(st.CounterIncrement) {
				if o.name == name {
					by := 1
					if o.hasVal {
						by = o.val
					} else if name == "list-item" {
						by = -1
					}
					inc += by
					mentioned = true
				}
			}
			isItem := st.isListItem()
			if name == "list-item" && isItem && !mentioned {
				inc = -1
			}
			if inc != 0 {
				lastNZ = -inc
			}
			set, hasSet := 0, false
			sets := parseCounterOps(st.CounterSet)
			for _, o := range sets {
				if o.name == name {
					set, hasSet = o.val, true
				}
			}
			if !hasSet && name == "list-item" && isItem && n.pseudo == PseudoNone && n.tag == "li" && len(sets) == 0 {
				if v, ok := t.Attr(cur, "value"); ok {
					if iv, err := strconv.Atoi(trimSpace(v)); err == nil {
						set, hasSet = clampInt(iv), true
					}
				}
			}
			if hasSet {
				num = clampInt(num + set)
				break
			}
			num = clampInt(num - inc)
		}
		// Counters made inside a style containment subtree belong to it
		// (CSS Containment 2 section 4), so its content adds nothing here.
		if n.first != NoNode && st.Contain&ContainStyle == 0 {
			cur = n.first
		} else {
			cur = ascend(cur)
		}
	}
	return clampInt(num + lastNZ)
}
