// Package layouts saves the windows of lys-wm's workspaces, with their
// apps, outputs, tiled trees and floating rects, as a versioned document,
// and restores it: running windows move into place, apps not running are
// launched and each window they open is placed as it appears, waiting a
// bounded time per app. lys-wm, the launch of an app, the clock and the
// file are effects passed in; matching, validation and planning are pure.
package layouts

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"slices"

	"github.com/stubbedev/lys/lib/wmipc"
)

// DocumentVersion is the format of the document this package writes and
// reads; a document of any other version is refused.
const DocumentVersion = 1

// ErrUnsupportedVersion is a document of another version than
// DocumentVersion.
var ErrUnsupportedVersion = errors.New("the saved layout is of a version this shell does not read")

// ErrInvalidDocument is a document that does not describe a layout.
var ErrInvalidDocument = errors.New("the saved layout is not valid")

// RecordedOutput is an output a recorded workspace was on, and its rect
// in the layout then.
type RecordedOutput struct {
	Name string     `json:"name"`
	Rect wmipc.Rect `json:"rect"`
}

// RecordedWindow is a window of the recorded workspaces: the id the
// layouts name it by, lys-wm's when it was saved, and its app.
type RecordedWindow struct {
	Window wmipc.WindowID `json:"window"`
	AppID  string         `json:"app_id"`
}

type document struct {
	Version    int                     `json:"version"`
	Outputs    []RecordedOutput        `json:"outputs"`
	Windows    []RecordedWindow        `json:"windows"`
	Workspaces []wmipc.WorkspaceLayout `json:"workspaces"`
}

// Layout is a validated saved layout: every window its workspaces name
// is recorded with an app once and named once, every workspace is on a
// recorded output and names a window, every group has children and
// every ratio and rect is positive. Only Snapshot and Parse make one.
type Layout struct{ doc document }

// Workspaces are the recorded workspaces' numbers, in order.
func (l Layout) Workspaces() []int {
	out := make([]int, len(l.doc.Workspaces))
	for i, w := range l.doc.Workspaces {
		out[i] = w.Workspace
	}
	return out
}

// Windows is how many windows the layout records.
func (l Layout) Windows() int { return len(l.doc.Windows) }

// Encode is the document of l.
func (l Layout) Encode() ([]byte, error) {
	data, err := json.MarshalIndent(l.doc, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("encode the layout: %w", err)
	}
	return append(data, '\n'), nil
}

// Parse reads and validates a document.
func Parse(data []byte) (Layout, error) {
	var head struct {
		Version int `json:"version"`
	}
	if err := json.Unmarshal(data, &head); err != nil {
		return Layout{}, fmt.Errorf("%w: %w", ErrInvalidDocument, err)
	}
	if head.Version != DocumentVersion {
		return Layout{}, fmt.Errorf("%w: version %d, this shell reads %d", ErrUnsupportedVersion, head.Version, DocumentVersion)
	}
	var doc document
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&doc); err != nil {
		return Layout{}, fmt.Errorf("%w: %w", ErrInvalidDocument, err)
	}
	if err := doc.validate(); err != nil {
		return Layout{}, fmt.Errorf("%w: %w", ErrInvalidDocument, err)
	}
	return Layout{doc: doc}, nil
}

func positive(r wmipc.Rect) bool { return r.Width > 0 && r.Height > 0 }

func (d document) validate() error {
	outputs := make([]string, 0, len(d.Outputs))
	for _, o := range d.Outputs {
		if o.Name == "" || slices.Contains(outputs, o.Name) || !positive(o.Rect) {
			return fmt.Errorf("output %q is unnamed, recorded twice or has no area", o.Name)
		}
		outputs = append(outputs, o.Name)
	}
	apps := make(map[wmipc.WindowID]string, len(d.Windows))
	for _, w := range d.Windows {
		if _, twice := apps[w.Window]; w.Window == 0 || twice || w.AppID == "" {
			return fmt.Errorf("window %d is recorded twice, as 0 or without an app", w.Window)
		}
		apps[w.Window] = w.AppID
	}
	named := make(map[wmipc.WindowID]bool, len(d.Windows))
	numbers := make([]int, 0, len(d.Workspaces))
	for _, w := range d.Workspaces {
		if err := validateWorkspace(w, outputs, numbers); err != nil {
			return fmt.Errorf("workspace %d: %w", w.Workspace, err)
		}
		numbers = append(numbers, w.Workspace)
		for _, id := range w.Windows() {
			if _, recorded := apps[id]; !recorded || named[id] {
				return fmt.Errorf("workspace %d names window %d, which is not recorded or named twice", w.Workspace, id)
			}
			named[id] = true
		}
	}
	if len(named) != len(apps) {
		return fmt.Errorf("%d windows are recorded and %d named", len(apps), len(named))
	}
	return nil
}

func validateWorkspace(w wmipc.WorkspaceLayout, outputs []string, numbers []int) error {
	switch {
	case w.Workspace < 1 || slices.Contains(numbers, w.Workspace):
		return errors.New("is not numbered from 1 or is recorded twice")
	case !slices.Contains(outputs, w.Output):
		return fmt.Errorf("is on output %q, which is not recorded", w.Output)
	case len(w.Windows()) == 0:
		return errors.New("names no window")
	}
	if w.Tiled != nil {
		if err := validateGroup(*w.Tiled); err != nil {
			return err
		}
	}
	for _, f := range w.Floating {
		if !positive(f.Rect) {
			return fmt.Errorf("floating window %d has no area", f.Window)
		}
	}
	return nil
}

func validateGroup(g wmipc.TreeGroup) error {
	if g.Layout == "" || len(g.Children) == 0 {
		return fmt.Errorf("a group %q has no layout or no children", g.Layout)
	}
	for _, c := range g.Children {
		switch {
		case !(c.Ratio > 0) || math.IsInf(c.Ratio, 0) || c.Fixed < 0:
			return fmt.Errorf("a child of a %s group has the ratio %g and width %d", g.Layout, c.Ratio, c.Fixed)
		case (c.Window != 0) == (c.Group != nil):
			return fmt.Errorf("a child of a %s group is not exactly one of a window and a group", g.Layout)
		case c.Group != nil:
			if err := validateGroup(*c.Group); err != nil {
				return err
			}
		}
	}
	return nil
}

// mapTree is g with each window renamed by rename, those it drops left
// out with the groups they empty; nil when none is left.
func mapTree(g *wmipc.TreeGroup, rename func(wmipc.WindowID) (wmipc.WindowID, bool)) *wmipc.TreeGroup {
	if g == nil {
		return nil
	}
	out := &wmipc.TreeGroup{Layout: g.Layout, Children: make([]wmipc.TreeChild, 0, len(g.Children))}
	for _, c := range g.Children {
		if c.Group != nil {
			if sub := mapTree(c.Group, rename); sub != nil {
				out.Children = append(out.Children, wmipc.TreeChild{Ratio: c.Ratio, Fixed: c.Fixed, Group: sub})
			}
			continue
		}
		if id, ok := rename(c.Window); ok {
			out.Children = append(out.Children, wmipc.TreeChild{Ratio: c.Ratio, Fixed: c.Fixed, Window: id})
		}
	}
	if len(out.Children) == 0 {
		return nil
	}
	return out
}

// mapLayout is l with its windows renamed by rename, as mapTree does;
// false when none is left.
func mapLayout(l wmipc.WorkspaceLayout, rename func(wmipc.WindowID) (wmipc.WindowID, bool)) (wmipc.WorkspaceLayout, bool) {
	out := wmipc.WorkspaceLayout{Workspace: l.Workspace, Output: l.Output, Tiled: mapTree(l.Tiled, rename)}
	for _, f := range l.Floating {
		if id, ok := rename(f.Window); ok {
			out.Floating = append(out.Floating, wmipc.FloatingWindow{Window: id, Rect: f.Rect})
		}
	}
	return out, out.Tiled != nil || len(out.Floating) > 0
}
