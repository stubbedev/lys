package wm

import (
	"fmt"
	"math"
	"slices"

	"github.com/stubbedev/lys/lib/wmipc"
)

type WorkspaceLayout struct {
	Workspace WorkspaceID
	Output    string
	Tiled     *Group
	Floating  []Floating
}

func (l WorkspaceLayout) windows() []WindowID {
	var out []WindowID
	if l.Tiled != nil {
		out = appendWindows(out, l.Tiled)
	}
	for _, f := range l.Floating {
		out = append(out, f.ID)
	}
	return out
}

func (s State) WorkspaceLayouts() []WorkspaceLayout {
	out := make([]WorkspaceLayout, 0, len(s.workspaces))
	for _, w := range s.workspaces {
		if w.Tree.Empty() && len(w.Floating) == 0 {
			continue
		}
		l := WorkspaceLayout{Workspace: w.ID, Output: w.Output, Floating: slices.Clone(w.Floating)}
		if !w.Tree.Empty() {
			l.Tiled, _ = w.Tree.root.clone().(*Group)
		}
		out = append(out, l)
	}
	return out
}

type SetWorkspaceLayoutAction struct{ Layout WorkspaceLayout }

func (a SetWorkspaceLayoutAction) String() string {
	return fmt.Sprintf("%s %d", wmipc.KindSetWorkspaceLayout, a.Layout.Workspace)
}

func (a SetWorkspaceLayoutAction) apply(s State, _ Settings) (State, []Effect, error) {
	next, err := s.SetWorkspaceLayout(a.Layout)
	return next, nil, err
}

func (s State) SetWorkspaceLayout(l WorkspaceLayout) (State, error) {
	if err := s.checkLayout(l); err != nil {
		return State{}, fmt.Errorf("set the layout of workspace %d: %w", l.Workspace, err)
	}
	s = s.clone()
	to := s.workspace(l.Workspace)
	var focused WindowID
	if to != nil {
		focused, _ = to.Tree.Focused()
	}
	var tiled []WindowID
	if l.Tiled != nil {
		tiled = appendWindows(nil, l.Tiled)
	}
	sources := make([]WorkspaceID, 0, 4)
	for _, id := range l.windows() {
		from := s.workspaceHolding(id)
		if from.ID != l.Workspace || slices.Contains(tiled, id) {
			delete(s.pinned, id)
		}
		if from.ID != l.Workspace && !slices.Contains(sources, from.ID) {
			sources = append(sources, from.ID)
		}
		if err := from.remove(id); err != nil {
			return State{}, err
		}
	}
	to = s.workspace(l.Workspace)
	if to == nil {
		to = s.create(l.Workspace, l.Output)
	}
	if from := to.Output; from != l.Output {
		s.rehome(to, l.Output)
		s.replaceActive(from, to.ID)
	}
	if l.Tiled != nil {
		to.Tree = to.Tree.rebuilt(l.Tiled)
		if to.Tree.Contains(focused) {
			to.Tree, _ = to.Tree.Focus(focused)
		}
	}
	for _, f := range l.Floating {
		to.Floating = append(to.Floating, Floating{ID: f.ID, Rect: s.limits[f.ID].fitRect(f.Rect, 0)})
	}
	if to.floatFocus == 0 && to.Tree.Empty() {
		to.refocusTop()
	}
	to.record()
	for _, id := range sources {
		s.vacated(id)
	}
	return s, nil
}

func (t Tree) rebuilt(shape *Group) Tree {
	kept := t.Windows()
	out := Tree{scroll: t.scroll, minted: t.minted}
	root := out.adopt(shape)
	for _, id := range kept {
		root.insert(len(root.Children), Window{ID: id})
	}
	if root.Layout != Scrolled {
		normalize(root.Children)
	}
	out.root = root
	return out
}

func (t *Tree) adopt(shape *Group) *Group {
	g := t.newGroup(shape.Layout)
	g.Children = make([]Child, len(shape.Children))
	for i, c := range shape.Children {
		n := c.Node
		if sub, ok := n.(*Group); ok {
			n = t.adopt(sub)
		}
		g.Children[i] = Child{Node: n, Ratio: c.Ratio, Fixed: c.Fixed}
	}
	if g.Layout != Scrolled {
		normalize(g.Children)
	}
	return g
}

func normalize(children []Child) {
	scale := float64(len(children)) / ratioTotal(children)
	for i := range children {
		children[i].Ratio *= scale
	}
}

func impossible(format string, args ...any) error {
	return fmt.Errorf("%w: %s", wmipc.ErrLayoutImpossible, fmt.Sprintf(format, args...))
}

func (s State) checkLayout(l WorkspaceLayout) error {
	if l.Workspace < 1 {
		return fmt.Errorf("%w: workspace %d is not numbered from 1: %w", wmipc.ErrLayoutImpossible, l.Workspace, ErrInvalidWorkspace)
	}
	o := s.output(l.Output)
	if o == nil {
		return fmt.Errorf("%w: output %q: %w", wmipc.ErrLayoutStale, l.Output, ErrUnknownOutput)
	}
	if l.Tiled != nil {
		if err := checkShape(l.Tiled, s.scrolls(l.Workspace), true); err != nil {
			return err
		}
	}
	named := l.windows()
	if len(named) == 0 {
		return impossible("it names no window")
	}
	for i, id := range named {
		if err := s.checkLaidOut(id, slices.Contains(named[:i], id)); err != nil {
			return err
		}
	}
	for _, f := range l.Floating {
		if f.Rect.Empty() || !f.Rect.Overlaps(o.Full) {
			return impossible("floating window %d's rect %v is empty or off output %s at %v", f.ID, f.Rect, o.Name, o.Full)
		}
	}
	return nil
}

func (s State) checkLaidOut(id WindowID, again bool) error {
	switch _, swallowed := s.hiddenBy(id); {
	case id == 0:
		return fmt.Errorf("%w: %w", wmipc.ErrLayoutImpossible, ErrReservedWindow)
	case again:
		return impossible("window %d is named twice", id)
	case swallowed:
		return impossible("window %d is swallowed by another", id)
	case s.workspaceHolding(id) == nil:
		return fmt.Errorf("%w: window %d: %w", wmipc.ErrLayoutStale, id, ErrUnknownWindow)
	}
	return nil
}

func (s State) scrolls(id WorkspaceID) bool {
	if w := s.workspace(id); w != nil {
		return w.Tree.scroll
	}
	return s.kindFor(id) == ScrollLayout
}

func checkShape(g *Group, scroll, root bool) error {
	switch {
	case len(g.Children) == 0:
		return impossible("a %s group has no children", g.Layout)
	case root && scroll != (g.Layout == Scrolled):
		return impossible("the root is a %s group, and the workspace scrolls: %v", g.Layout, scroll)
	case !root && g.Layout == Scrolled, !g.Layout.split() && g.Layout != Tabbed && g.Layout != Scrolled:
		return impossible("a group is laid out as %s", g.Layout)
	}
	column := root && scroll
	for _, c := range g.Children {
		if !(c.Ratio > 0) || math.IsInf(c.Ratio, 0) {
			return impossible("a child of a %s group has the ratio %g", g.Layout, c.Ratio)
		}
		if c.Fixed < 0 || c.Fixed > 0 && !column {
			return impossible("a child of a %s group is %d pixels wide, which only a column of a scrolling workspace is", g.Layout, c.Fixed)
		}
		sub, isGroup := c.Node.(*Group)
		if _, isWindow := c.Node.(Window); isWindow {
			continue
		}
		if !isGroup || sub == nil {
			return impossible("a child of a %s group is neither a window nor a group", g.Layout)
		}
		if column && (sub.Layout != SplitV && sub.Layout != Tabbed || slices.ContainsFunc(sub.Children, isGroupChild)) {
			return impossible("a column of a scrolling workspace is a %s group or holds a group, not windows stacked or tabbed", sub.Layout)
		}
		if err := checkShape(sub, scroll, false); err != nil {
			return err
		}
	}
	return nil
}

func isGroupChild(c Child) bool {
	_, ok := c.Node.(*Group)
	return ok
}
