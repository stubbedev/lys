package layouts

import (
	"cmp"
	"errors"
	"slices"

	"github.com/stubbedev/lys/lib/wmipc"
)

// ErrNoOutput is a restore while lys-wm has no output showing its own
// workspaces.
var ErrNoOutput = errors.New("lys-wm has no output to restore the layout on")

// OutputMove is a recorded output that is gone: the workspaces it held
// are restored on To instead.
type OutputMove struct {
	From, To   string
	Workspaces []int
}

// restoration is a restore under way: the recorded layouts with their
// outputs and floating rects resolved to the outputs now, which recorded
// window each running or opened window took, and the recorded windows
// still waiting for one, by app in document order.
type restoration struct {
	layouts []wmipc.WorkspaceLayout
	home    map[wmipc.WindowID]int
	placed  map[wmipc.WindowID]wmipc.WindowID
	taken   map[wmipc.WindowID]bool
	pending map[string][]wmipc.WindowID
	order   []string
	moves   []OutputMove
}

func newRestoration(l Layout, outputs []wmipc.Output, running []wmipc.Window) (*restoration, error) {
	targets, moves, err := resolveOutputs(l.doc, outputs)
	if err != nil {
		return nil, err
	}
	r := &restoration{
		home: map[wmipc.WindowID]int{}, placed: map[wmipc.WindowID]wmipc.WindowID{}, taken: map[wmipc.WindowID]bool{},
		pending: map[string][]wmipc.WindowID{}, moves: moves,
	}
	for i, w := range l.doc.Workspaces {
		target := targets[w.Output]
		w.Output = target.to.Name
		w.Floating = slices.Clone(w.Floating)
		for j := range w.Floating {
			w.Floating[j].Rect = translate(w.Floating[j].Rect, target.from, target.to.Rect)
		}
		r.layouts = append(r.layouts, w)
		for _, id := range w.Windows() {
			r.home[id] = i
		}
	}
	r.match(l.doc.Windows, running)
	return r, nil
}

type outputTarget struct {
	from wmipc.Rect
	to   wmipc.Output
}

func resolveOutputs(doc document, outputs []wmipc.Output) (map[string]outputTarget, []OutputMove, error) {
	own := slices.DeleteFunc(slices.Clone(outputs), func(o wmipc.Output) bool { return o.MirrorOf != "" })
	if len(own) == 0 {
		return nil, nil, ErrNoOutput
	}
	fallback := own[0]
	if i := slices.IndexFunc(own, func(o wmipc.Output) bool { return o.Primary }); i >= 0 {
		fallback = own[i]
	}
	targets := make(map[string]outputTarget, len(doc.Outputs))
	var moves []OutputMove
	for _, o := range doc.Outputs {
		if i := slices.IndexFunc(own, func(now wmipc.Output) bool { return now.Name == o.Name }); i >= 0 {
			targets[o.Name] = outputTarget{from: o.Rect, to: own[i]}
			continue
		}
		targets[o.Name] = outputTarget{from: o.Rect, to: fallback}
		move := OutputMove{From: o.Name, To: fallback.Name}
		for _, w := range doc.Workspaces {
			if w.Output == o.Name {
				move.Workspaces = append(move.Workspaces, w.Workspace)
			}
		}
		moves = append(moves, move)
	}
	return targets, moves, nil
}

func translate(r, from, to wmipc.Rect) wmipc.Rect {
	axis := func(at, size, fromAt, toAt, toSize int) (int, int) {
		size = min(size, toSize)
		at = at - fromAt + toAt
		return min(max(at, toAt), toAt+toSize-size), size
	}
	r.X, r.Width = axis(r.X, r.Width, from.X, to.X, to.Width)
	r.Y, r.Height = axis(r.Y, r.Height, from.Y, to.Y, to.Height)
	return r
}

func (r *restoration) match(recorded []RecordedWindow, running []wmipc.Window) {
	byID := slices.SortedFunc(slices.Values(running), func(a, b wmipc.Window) int { return cmp.Compare(a.ID, b.ID) })
	slots := make([]RecordedWindow, 0, len(recorded))
	for _, w := range r.layouts {
		for _, id := range w.Windows() {
			slots = append(slots, recorded[slices.IndexFunc(recorded, func(rw RecordedWindow) bool { return rw.Window == id })])
		}
	}
	take := func(slot RecordedWindow, fits func(wmipc.Window) bool) {
		if _, done := r.placed[slot.Window]; done {
			return
		}
		i := slices.IndexFunc(byID, func(w wmipc.Window) bool { return !r.taken[w.ID] && w.AppID == slot.AppID && fits(w) })
		if i >= 0 {
			r.placed[slot.Window], r.taken[byID[i].ID] = byID[i].ID, true
		}
	}
	for _, slot := range slots {
		workspace := r.layouts[r.home[slot.Window]].Workspace
		take(slot, func(w wmipc.Window) bool { return w.Workspace == workspace })
	}
	for _, slot := range slots {
		take(slot, func(wmipc.Window) bool { return true })
	}
	for _, slot := range slots {
		if _, done := r.placed[slot.Window]; done {
			continue
		}
		if _, known := r.pending[slot.AppID]; !known {
			r.order = append(r.order, slot.AppID)
		}
		r.pending[slot.AppID] = append(r.pending[slot.AppID], slot.Window)
	}
}

func (r *restoration) rename(id wmipc.WindowID) (wmipc.WindowID, bool) {
	now, ok := r.placed[id]
	return now, ok
}

// layout is the i-th workspace's layout over the windows placed so far;
// false while none is.
func (r *restoration) layout(i int) (wmipc.WorkspaceLayout, bool) {
	return mapLayout(r.layouts[i], r.rename)
}

// missing are the apps with recorded windows no running window took,
// in document order, and how many windows each misses.
func (r *restoration) missing() []appCount {
	out := make([]appCount, 0, len(r.order))
	for _, app := range r.order {
		if n := len(r.pending[app]); n > 0 {
			out = append(out, appCount{app: app, n: n})
		}
	}
	return out
}

type appCount struct {
	app string
	n   int
}

// opened gives w the first recorded window of its app still waiting,
// returning the workspace that window is on; false when it is a window
// placed already or of an app nothing waits for.
func (r *restoration) opened(w wmipc.Window) (int, bool) {
	slots := r.pending[w.AppID]
	if r.taken[w.ID] || len(slots) == 0 {
		return 0, false
	}
	r.placed[slots[0]], r.taken[w.ID] = w.ID, true
	r.pending[w.AppID] = slots[1:]
	if len(slots) == 1 {
		delete(r.pending, w.AppID)
	}
	return r.home[slots[0]], true
}

// abandon stops waiting for app's windows, returning how many it
// leaves out.
func (r *restoration) abandon(app string) int {
	n := len(r.pending[app])
	delete(r.pending, app)
	return n
}

func (r *restoration) waiting() bool { return len(r.pending) > 0 }
