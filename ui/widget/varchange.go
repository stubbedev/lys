package widget

import (
	"slices"
	"sync/atomic"

	"github.com/stubbedev/lys/ui/internal/style"
)

// varGen counts the stylesheet loads that changed custom-property or
// define values alone (an accent change): each tree then restyles only
// the nodes that read one of them (treeState.settleVars), not the
// whole tree as a style generation does.
var varGen = startedGeneration()

// varChanges holds the bloom of the variables each of the last
// varHistory variable changes moved, at its generation modulo
// varHistory; a tree further behind restyles every node that reads
// any variable.
var varChanges [varHistory]atomic.Uint64

const varHistory = 64

// revar publishes the cascade a variable-only load left and owes every
// tree the restyle of what reads changed or a variable reading it.
func revar(changed []string) {
	resensitize()
	cascadeMu.Lock()
	var layers []style.Layer
	for _, s := range slices.Concat(sheets, scopedSheets) {
		layers = append(layers, style.Layer{Sheet: s.sheet.Load(), Priority: s.priority})
	}
	cascadeMu.Unlock()
	oweVars(style.VariablesReading(layers, changed))
}

// oweVars records a change of the variables in bloom and owes every tree
// the restyle of what reads them.
func oweVars(bloom style.VarBloom) {
	gen := varGen.Add(1)
	varChanges[gen%varHistory].Store(uint64(bloom))
	markDamage()
	restyleOtherLoops()
}

// varsChangedSince is the bloom of the variables changed after
// generation seen.
func varsChangedSince(seen uint64) style.VarBloom {
	now := varGen.Load()
	if now-seen >= varHistory {
		return style.AllVars
	}
	var b style.VarBloom
	for g := seen + 1; g <= now; g++ {
		b |= style.VarBloom(varChanges[g%varHistory].Load())
	}
	return b
}

// settleVars restyles, once per variable change, the nodes whose last
// cascade read or declared a changed variable, and below one whose
// inherited values moved its children: their environments take the
// new values in place (style.Scratch.RefreshVars), so every other node
// keeps its style. Hidden subtrees restyle too, since nothing else
// restyles them for it.
func (t *treeState) settleVars() {
	gen := varGen.Load()
	if t.varsSeen == gen || t.root == nil || t.root.self == nil || t.styling > 0 {
		return
	}
	changed := varsChangedSince(t.varsSeen)
	t.varsSeen, t.refreshing, t.settling = gen, true, true
	withKidStack(func(s *kidStack) { revarBelow(s, t.root.self, changed, false) })
	t.refreshing, t.settling = false, false
}

// revarBelow restyles w when it read a changed variable, was marked,
// or inherits from a parent whose inherited values the walk just
// changed (inherited), and goes on below it.
func revarBelow(s *kidStack, w Widget, changed style.VarBloom, inherited bool) {
	moved := false
	if n := nodeOf(w); n != nil && n.cs != nil && (inherited || n.styleDirty || n.varReads.Reads(changed)) {
		was := inheritedKey(n.cs)
		n.styleDirty = true
		n.style(w)
		moved = inheritedKey(n.lastStyle()) != was
	}
	s.each(func(kids []Widget) []Widget { return appendStyleKids(w, kids) }, func(k Widget) { revarBelow(s, k, changed, moved) })
}
