package ipc

import (
	"bufio"
	"errors"
	"fmt"
	"net"

	"github.com/stubbedev/lys/lib/wmipc"
	"github.com/stubbedev/lys/wm/internal/wm"
)

type workspaceLayoutsRequest struct{}

func (workspaceLayoutsRequest) serve(s *Server, conn *net.UnixConn, _ *bufio.Reader) {
	result, err := onLoop(s, func() ([]wmipc.WorkspaceLayout, error) {
		return WorkspaceLayoutsOf(s.handler.WorkspaceLayouts()), nil
	})
	s.reply(conn, result, err)
}

func WorkspaceLayoutsOf(layouts []wm.WorkspaceLayout) []wmipc.WorkspaceLayout {
	out := make([]wmipc.WorkspaceLayout, len(layouts))
	for i, l := range layouts {
		out[i] = wmipc.WorkspaceLayout{Workspace: int(l.Workspace), Output: l.Output, Tiled: treeGroupOf(l.Tiled)}
		for _, f := range l.Floating {
			out[i].Floating = append(out[i].Floating, wmipc.FloatingWindow{Window: f.ID, Rect: RectOf(f.Rect)})
		}
	}
	return out
}

func treeGroupOf(g *wm.Group) *wmipc.TreeGroup {
	if g == nil {
		return nil
	}
	out := &wmipc.TreeGroup{Layout: wmipc.GroupLayout(g.Layout.String()), Children: make([]wmipc.TreeChild, len(g.Children))}
	for i, c := range g.Children {
		child := wmipc.TreeChild{Ratio: c.Ratio, Fixed: c.Fixed}
		switch n := c.Node.(type) {
		case wm.Window:
			child.Window = n.ID
		case *wm.Group:
			child.Group = treeGroupOf(n)
		}
		out.Children[i] = child
	}
	return out
}

func badLayout(format string, args ...any) error {
	return fmt.Errorf("%w: %s", wmipc.ErrLayoutImpossible, fmt.Sprintf(format, args...))
}

func parseSetWorkspaceLayout(l wmipc.WorkspaceLayout) (request, error) {
	if l.Workspace == 0 {
		return nil, errors.New("needs a workspace")
	}
	out := wm.WorkspaceLayout{Workspace: wm.WorkspaceID(l.Workspace), Output: l.Output}
	if l.Tiled != nil {
		tiled, err := groupOf(*l.Tiled)
		if err != nil {
			return nil, err
		}
		out.Tiled = tiled
	}
	for _, f := range l.Floating {
		out.Floating = append(out.Floating, wm.Floating{ID: f.Window, Rect: RectangleOf(f.Rect)})
	}
	return dispatchRequest{actions: []wm.Action{wm.SetWorkspaceLayoutAction{Layout: out}}}, nil
}

func groupOf(g wmipc.TreeGroup) (*wm.Group, error) {
	layout, ok := wm.ParseGroupLayout(string(g.Layout))
	if !ok {
		return nil, badLayout("unknown group layout %q", g.Layout)
	}
	out := &wm.Group{Layout: layout, Children: make([]wm.Child, len(g.Children))}
	for i, c := range g.Children {
		out.Children[i] = wm.Child{Ratio: c.Ratio, Fixed: c.Fixed}
		switch {
		case (c.Window != 0) == (c.Group != nil):
			return nil, badLayout("child %d of a %s group is not exactly one of a window and a group", i, g.Layout)
		case c.Group != nil:
			sub, err := groupOf(*c.Group)
			if err != nil {
				return nil, err
			}
			out.Children[i].Node = sub
		default:
			out.Children[i].Node = wm.Window{ID: c.Window}
		}
	}
	return out, nil
}
