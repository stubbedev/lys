package compositor

import (
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"slices"

	"github.com/stubbedev/lys/wm/internal/anim"
	"github.com/stubbedev/lys/wm/internal/handover"
	"github.com/stubbedev/lys/wm/internal/output"
	"github.com/stubbedev/lys/wm/internal/seat"
	"github.com/stubbedev/lys/wm/internal/server"
	"github.com/stubbedev/lys/wm/internal/wm"
	"github.com/stubbedev/lys/wm/third_party/xgb/xproto"
)

type windowPlan struct {
	Client   int
	Toplevel uint32
	X11      bool
	XWindow  xproto.Window
	ID       wm.WindowID
	Urgent   bool
	Floated  bool
}

type HandoverState struct {
	Display    *server.State
	Seat       seat.HandoverState
	WM         json.RawMessage
	Windows    []windowPlan
	NextWindow wm.WindowID
	Cursor     image.Point
	Off        []string
}

type planKey struct {
	client   int
	toplevel uint32
	x11      bool
	xwindow  xproto.Window
}

type adoption struct {
	plan       map[planKey]windowPlan
	wm         json.RawMessage
	windows    []windowPlan
	cursor     image.Point
	off        []string
	animations anim.Table
	shown      map[*output.Output]bool
}

func (c *Compositor) UpgradeBlockers() []string {
	var out []string
	if c.shell.Locked() {
		out = append(out, "the session is locked; unlock it first")
	}
	if c.interaction != nil || c.data.Dragging() {
		out = append(out, "a drag is in progress; let go of it first")
	}
	return out
}

func (c *Compositor) Settle() error {
	return errors.Join(c.dropOverview(), c.landInFlight())
}

func (c *Compositor) Park() {
	c.parked = true
}

func (c *Compositor) Resume() error {
	c.parked = false
	for _, sc := range c.scenes {
		sc.invalidate()
	}
	return c.scheduleAll()
}

func (c *Compositor) CommitWaiting() bool {
	return c.surfaces.Busy() != ""
}

func (c *Compositor) Busy() string {
	if why := c.surfaces.Busy(); why != "" {
		return why
	}
	return c.owedOnPlane()
}

func (c *Compositor) owedOnPlane() string {
	var owed []string
	for b, held := range c.scannedOut {
		if held.owed() {
			owed = append(owed, fmt.Sprintf("%s, last shown on %s, waits for a display plane to retire it, and its %s would not survive the handover", b, c.describeSurface(held.surface), held.owes()))
		}
	}
	if len(owed) == 0 {
		return ""
	}
	return slices.Min(owed)
}

func (c *Compositor) HandoverState(t *handover.FDs, skip func(*server.Client) bool) (*HandoverState, map[*server.Client]int, error) {
	if err := c.refuseVirtualHandover(); err != nil {
		return nil, nil, err
	}
	st, kept, err := c.display.Snapshot(t, skip)
	if err != nil {
		return nil, nil, err
	}
	out := &HandoverState{Display: st, Seat: c.seat.HandoverState(), NextWindow: c.nextWindow, Cursor: c.cursor.pixel()}
	for _, o := range c.outputs {
		if !c.Powered(o) {
			out.Off = append(out.Off, o.Backend().Name())
		}
	}
	for _, w := range c.windows {
		k, ok := w.top.handedOverAs()
		if !ok {
			return nil, nil, fmt.Errorf("compositor: window %d cannot be handed over", w.id)
		}
		i, ok := kept[k.client]
		if !ok {
			return nil, nil, fmt.Errorf("compositor: window %d belongs to a client that is not kept", w.id)
		}
		p := windowPlan{Client: i, Toplevel: k.toplevel, X11: k.x11, XWindow: k.xwindow, ID: w.id, Urgent: w.urgent, Floated: w.floated}
		out.Windows = append(out.Windows, p)
	}
	if out.WM, err = c.wm.Save(); err != nil {
		return nil, nil, fmt.Errorf("compositor: save the layout: %w", err)
	}
	return out, kept, nil
}

func (c *Compositor) AdoptHandover(st *HandoverState, t *handover.FDs) (func() error, error) {
	c.nextWindow = st.NextWindow
	c.adopting = &adoption{plan: make(map[planKey]windowPlan, len(st.Windows)), windows: st.Windows, wm: st.WM, cursor: st.Cursor, off: st.Off, animations: c.animations, shown: map[*output.Output]bool{}}
	for _, p := range st.Windows {
		c.adopting.plan[planKey{client: p.Client, toplevel: p.Toplevel, x11: p.X11, xwindow: p.XWindow}] = p
	}
	c.animations = anim.Table{}
	c.parked = false
	if err := c.seat.AdoptHandover(st.Seat); err != nil {
		return nil, err
	}
	return c.display.Restore(st.Display, t)
}

func (c *Compositor) plannedWindow(t toplevel) (windowPlan, bool) {
	if c.adopting == nil {
		return windowPlan{}, false
	}
	k, ok := t.handedOverAs()
	if !ok {
		return windowPlan{}, false
	}
	i := slices.Index(c.display.RestoredClients(), k.client)
	if i < 0 {
		return windowPlan{}, false
	}
	p, ok := c.adopting.plan[planKey{client: i, toplevel: k.toplevel, x11: k.x11, xwindow: k.xwindow}]
	return p, ok
}

func (c *Compositor) FinishAdoption() error {
	a := c.adopting
	if a == nil {
		return errors.New("compositor: nothing is being adopted")
	}
	mapped := make([]wm.WindowID, 0, len(c.windows))
	for _, w := range c.windows {
		mapped = append(mapped, w.id)
	}
	s, err := wm.LoadState(a.wm)
	if err != nil {
		return err
	}
	s = s.WithWorkspaceRules(c.resolvedWorkspaceRules())
	restored := c.display.RestoredClients()
	for _, p := range a.windows {
		if restored[p.Client].Gone() && slices.Contains(s.Windows(), p.ID) {
			if s, err = s.UnmapWindow(p.ID); err != nil {
				return fmt.Errorf("compositor: leave out the window of a client that left: %w", err)
			}
		}
	}
	saved := s.Windows()
	slices.Sort(mapped)
	slices.Sort(saved)
	if !slices.Equal(mapped, saved) {
		return fmt.Errorf("compositor: windows %v came back, the saved layout has %v", mapped, saved)
	}
	current := c.wm.Outputs()
	for _, o := range s.Outputs() {
		if !slices.ContainsFunc(current, func(h wm.Output) bool { return h.Name == o.Name }) {
			return fmt.Errorf("compositor: the saved layout has output %s, which is not here", o.Name)
		}
	}
	for _, o := range current {
		if !slices.ContainsFunc(s.Outputs(), func(h wm.Output) bool { return h.Name == o.Name }) {
			return fmt.Errorf("compositor: output %s is new since the layout was saved", o.Name)
		}
	}
	for _, w := range c.windows {
		if p, ok := c.plannedWindow(w.top); ok {
			w.urgent, w.floated = p.Urgent, p.Floated
		}
	}
	order := make(map[wm.WindowID]int, len(a.windows))
	for i, p := range a.windows {
		order[p.ID] = i
	}
	slices.SortFunc(c.windows, func(x, y *window) int { return order[x.id] - order[y.id] })
	c.cursor = point{X: float64(a.cursor.X), Y: float64(a.cursor.Y)}
	if err := c.update(s, nil); err != nil {
		return err
	}
	if err := c.syncAreas(); err != nil {
		return err
	}
	if err := c.refreshPointer(); err != nil {
		return err
	}
	for _, name := range a.off {
		if err := c.keepOff(name); err != nil {
			return err
		}
	}
	a.shown = map[*output.Output]bool{}
	for _, sc := range c.scenes {
		sc.invalidate()
	}
	return c.scheduleAll()
}

func (c *Compositor) AdoptionUnshown() []string {
	if c.adopting == nil {
		return []string{"the adoption"}
	}
	var unshown []string
	for _, o := range c.outputs {
		if !c.Powered(o) || c.adopting.shown[o] {
			continue
		}
		name := o.Backend().Name()
		if c.inherited[o] != nil {
			name += " (it keeps the frame it inherited until a client draws there)"
		}
		unshown = append(unshown, name)
	}
	return unshown
}

func (c *Compositor) CompleteAdoption() error {
	a := c.adopting
	c.adopting = nil
	c.animations = a.animations
	if c.colorManager == nil {
		return nil
	}
	return c.colorManager.Adopted()
}

func (c *Compositor) Display() *server.Display {
	return c.display
}
