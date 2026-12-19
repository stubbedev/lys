package onerender

// Change tells a host loop how much of the picture a call may have changed,
// so it can skip work: nothing to redo, a patch of the display list, a
// repaint, or a layout and a repaint. Each value includes the ones before it:
// a host that handles Repaint also handles Patch and None.
//
// A Change is conservative: it never says less than what happened, and it may
// say more (a layout that gives the same geometry still reports ChangeRelayout).
// The zero value is [ChangeNone].
type Change uint8

const (
	// ChangeNone means nothing that shows changed: the display list the last
	// paint made is still right.
	ChangeNone Change = iota
	// ChangePatch means only animated transforms and opacities moved. Call
	// [Page.PatchAnimations] on the list the last paint made; it says when a
	// paint is needed after all.
	ChangePatch
	// ChangeRepaint means the layout stands but something painted changed (a
	// scroll offset, a pressed control, an open drop-down): paint again.
	ChangeRepaint
	// ChangeRelayout means the styled tree changed and a layout is pending or
	// was done: lay out and paint again. Geometry queries may now answer
	// differently.
	ChangeRelayout
)

// String returns the name of the change: "none", "patch", "repaint" or
// "relayout".
func (c Change) String() string {
	switch c {
	case ChangeNone:
		return "none"
	case ChangePatch:
		return "patch"
	case ChangeRepaint:
		return "repaint"
	case ChangeRelayout:
		return "relayout"
	}
	return "unknown"
}

// frameMark is what [Page.changeSince] compares against: the state a paint
// reads that is not in the fragment tree.
type frameMark struct {
	layouts   int
	scrollGen uint64
	repaints  uint64
	open      NodeID
	hi        int
	active    NodeID
	now       float64
}

func (p *Page) markFrame() frameMark {
	p.childChange = ChangeNone
	return p.snapFrame()
}

// snapFrame reads the marks without forgetting what nested documents changed.
func (p *Page) snapFrame() frameMark {
	m := frameMark{layouts: p.layouts, scrollGen: p.scrollGen, repaints: p.repaints}
	if p.forms != nil && p.forms.in != nil {
		in := p.forms.in
		m.open, m.hi, m.active, m.now = in.open, in.hi, in.active, in.now
	}
	return m
}

// layoutPending reports whether the styled tree or a box changed since the
// last layout.
func (p *Page) layoutPending() bool {
	if p.tree == nil {
		return false
	}
	if p.tree.dirty || len(p.rebuilds) > 0 {
		return true
	}
	return p.rootBox != nil && (p.rootBox.dirty || p.rootBox.sub)
}

// changeSince reports what a call did since m was taken. It does no layout.
func (p *Page) changeSince(m frameMark) Change {
	c := p.changeSelf(m)
	if p.childChange > c {
		// A nested document changed what shows inside the frame: the display
		// list of this page holds it, so it needs a paint.
		c = p.childChange
	}
	return c
}

func (p *Page) changeSelf(m frameMark) Change {
	if p.layouts != m.layouts || p.layoutPending() {
		return ChangeRelayout
	}
	n := p.snapFrame()
	n.now = m.now
	if n != m {
		return ChangeRepaint
	}
	if e := p.anim; e != nil && p.Time() != m.now {
		patch := false
		for _, an := range e.list {
			if !an.listStale {
				continue
			}
			patch = true
			// What the compositor cannot patch (a colour, say) needs a paint.
			// Whether a patchable animation still needs one (it has no scope
			// in the list yet) is what PatchAnimations answers.
			if p.tree.valid(an.id) && !an.hidden {
				if an.comp == nil {
					e.compile(an)
				}
				if !an.comp.ok {
					return ChangeRepaint
				}
			}
		}
		if patch {
			return ChangePatch
		}
	}
	return ChangeNone
}
