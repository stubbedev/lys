package wmipc

// GroupLayout is how a group lays out its children, as lys-wm names it:
// h and v split, tab stacks them as tabs, scroll is the strip of columns
// of a scrolling workspace's root.
type GroupLayout string

// TreeGroup is a group of a workspace's tiled tree and its children in
// order.
type TreeGroup struct {
	Layout   GroupLayout `json:"layout"`
	Children []TreeChild `json:"children"`
}

// TreeChild is one child of a group, exactly one of Window and Group:
// Ratio is its share of the group, relative to its siblings' in a split
// and of the output's width as a scrolling root's column; Fixed is a
// column's width in pixels, 0 for one sized by its share.
type TreeChild struct {
	Ratio  float64    `json:"ratio"`
	Fixed  int        `json:"fixed,omitempty"`
	Window WindowID   `json:"window,omitempty"`
	Group  *TreeGroup `json:"group,omitempty"`
}

// FloatingWindow is a floating window and its rect in layout
// coordinates.
type FloatingWindow struct {
	Window WindowID `json:"window"`
	Rect   Rect     `json:"rect"`
}

// WorkspaceLayout is a workspace's windows and where they are: the
// output it is on, its tiled tree (nil for none) and its floating
// windows, bottom to top. Minimized windows are left out.
type WorkspaceLayout struct {
	Workspace int              `json:"workspace"`
	Output    string           `json:"output"`
	Tiled     *TreeGroup       `json:"tiled,omitempty"`
	Floating  []FloatingWindow `json:"floating,omitempty"`
}

// Windows are the windows l names: the tiled tree's, depth first, then
// the floating ones.
func (l WorkspaceLayout) Windows() []WindowID {
	out := l.Tiled.appendWindows(nil)
	for _, f := range l.Floating {
		out = append(out, f.Window)
	}
	return out
}

func (g *TreeGroup) appendWindows(out []WindowID) []WindowID {
	if g == nil {
		return out
	}
	for _, c := range g.Children {
		if c.Group != nil {
			out = c.Group.appendWindows(out)
			continue
		}
		out = append(out, c.Window)
	}
	return out
}
