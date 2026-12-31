package compositor

import (
	"errors"
	"fmt"
	"image"
	"slices"
	"time"

	"github.com/stubbedev/lys/lib/wmipc"
	"github.com/stubbedev/lys/wm/internal/anim"
	"github.com/stubbedev/lys/wm/internal/output"
	"github.com/stubbedev/lys/wm/internal/render"
	"github.com/stubbedev/lys/wm/internal/server"
	"github.com/stubbedev/lys/wm/internal/shell"
	"github.com/stubbedev/lys/wm/internal/surface"
	"github.com/stubbedev/lys/wm/internal/wm"
)

type window struct {
	id            wm.WindowID
	top           toplevel
	goal          image.Rectangle
	clip          image.Rectangle
	stalled       bool
	stalls        int
	member        *member
	tile          image.Rectangle
	rect          image.Rectangle
	visible       bool
	offscreen     bool
	laid          bool
	workspace     wm.WorkspaceID
	layer         wm.PlacementLayer
	output        *output.Output
	urgent        bool
	hung          bool
	scale         output.Scale
	floated       bool
	popupWindow   bool
	motion        anim.RectMotion
	fade          anim.Tween[float64]
	appeared      bool
	firstShown    bool
	framesUnshown int
	look          focusLook
	scratch       bool
	pinned        bool
	wsLook        wm.WorkspaceLook
	looked        bool
	border        render.Border
	borderAngle   anim.Tween[float64]
	kept          keptShot
	decided       decided
	wobble        *anim.Wobble
	bud           image.Rectangle
	jelly         jelly
	minimized     bool
	icon          iconHint
	iconTold      *wmipc.Icon
	genie         *genie
	initialAppID  string
	initialTitle  string
	stated        wm.Decision
	framed        frameInsets
	choseSize     bool
	wanted        want
	rest          rest
}

type decided struct {
	decider  wm.Decider
	override *wm.Decision
	lookGen  uint64
	looked   bool
	look     wm.Look
	mica     bool
}

func (c *Compositor) subject(w *window) wm.Subject {
	s := subjectOf(w.top, w.layer == wm.LayerFloating)
	s.InitialAppID, s.InitialTitle = w.initialAppID, w.initialTitle
	s.State.Focused, s.State.Fullscreen, s.State.Urgent, s.State.Captured = w == c.active, w.layer == wm.LayerFullscreen, w.urgent, c.shared(w)
	return s
}

func subjectOf(t toplevel, floating bool) wm.Subject {
	return wm.Subject{AppID: t.AppID(), Title: t.Title(), Tag: t.Tag(), InitialAppID: t.AppID(), InitialTitle: t.Title(), XWayland: t.xwayland(), State: wm.WindowState{Floating: floating}}
}

func (c *Compositor) decision(w *window) *wm.Decision {
	k := &w.decided
	d, changed := k.decider.Decide(c.rules, c.rulesGen, c.subject(w), k.override)
	if changed || !k.looked || k.lookGen != c.rulesGen {
		k.look, k.mica, k.lookGen, k.looked = d.Look.Over(c.decor.Blur.Look), micaOf(d, c.decor.Blur.Mica.Enabled), c.rulesGen, true
	}
	return d
}

func (c *Compositor) windowOrigin(w *window) origin {
	return w.top.origin(w.rect, c.spare(w).Div(2))
}

func (c *Compositor) contentMin(w *window) image.Point {
	return w.rect.Min.Add(c.spare(w).Div(2))
}

func (c *Compositor) spare(w *window) image.Point {
	if w.layer != wm.LayerFullscreen {
		return image.Point{}
	}
	return w.top.spare(w.rect.Size())
}

func (c *Compositor) firstOutput() *output.Output {
	if len(c.outputs) == 0 {
		return nil
	}
	return c.outputs[0]
}

func (c *Compositor) findWindow(match func(w *window) bool) *window {
	if i := slices.IndexFunc(c.windows, match); i >= 0 {
		return c.windows[i]
	}
	return nil
}

func (c *Compositor) windowOf(t toplevel) *window {
	return c.findWindow(func(w *window) bool { return w.top == t })
}

func (c *Compositor) windowByID(id wm.WindowID) *window {
	return c.findWindow(func(w *window) bool { return w.id == id })
}

func (c *Compositor) windowWithSurface(s *surface.Surface) *window {
	return c.findWindow(func(w *window) bool { return w.top.Surface() == s })
}

func (c *Compositor) windowDrawing(s *surface.Surface) *window {
	root := s.Root()
	return c.findWindow(func(w *window) bool { return w.top.Surface() == root || opens(w.top.Popups(), root) })
}

func opens(popups []*shell.Popup, s *surface.Surface) bool {
	return slices.ContainsFunc(popups, func(p *shell.Popup) bool { return p.Surface() == s || opens(p.Popups(), s) })
}

func (c *Compositor) live(w *window) bool {
	return slices.Contains(c.windows, w)
}

func (c *Compositor) Toplevels() []*shell.Toplevel {
	return c.shell.Toplevels()
}

func (c *Compositor) outputAtRect(r image.Rectangle) *output.Output {
	for _, o := range c.outputs {
		if r.Min.In(o.Logical()) {
			return o
		}
	}
	return nil
}

func (c *Compositor) wanted(rect image.Rectangle, p wm.Placement, activated bool) want {
	w := want{rect: rect, layer: p.Layer, told: p.Told(), activated: activated}
	on := clipped(rect, p)
	if o := c.outputAtRect(on); o != nil {
		w.placed, w.scale, w.bounds = true, c.scaleOver(on), c.usable[o].Size()
	}
	return w
}

func maxScale(outputs []*output.Output) output.Scale {
	var s output.Scale
	for _, o := range outputs {
		s = max(s, o.Scale())
	}
	return s
}

func (c *Compositor) scaleOver(r image.Rectangle) output.Scale {
	var s output.Scale
	for _, o := range c.outputs {
		if o.Logical().Overlaps(r) || r.Min.In(o.Logical()) {
			s = max(s, o.Scale())
		}
	}
	return s
}

func (c *Compositor) update(s wm.State, err error) error {
	if err != nil {
		return err
	}
	for _, w := range c.windows {
		if c.floatingInsets(s, w) == w.framed {
			continue
		}
		if s, err = c.reframed(s, w); err != nil {
			return err
		}
	}
	c.wm = s.FollowFocus(c.spacing(), c.settings.Scroll.Center)
	c.stateUpdates++
	c.stateChanged()
	return c.reconcile()
}

func (c *Compositor) syncAreas() error {
	s := c.wm
	for _, o := range c.outputs {
		full, area := o.Logical(), c.usable[o].Add(o.Position())
		for _, have := range s.Outputs() {
			if have.Name == o.Backend().Name() && (have.Area != area || have.Full != full) {
				var err error
				if s, err = s.SetGeometry(have.Name, full, area); err != nil {
					return err
				}
			}
		}
	}
	return c.update(s, nil)
}

func (c *Compositor) modalChild(w *window) *window {
	for _, x := range slices.Backward(c.windows) {
		if x != w && x.top.modal() && x.top.parent() == w.top {
			if deeper := c.modalChild(x); deeper != nil {
				return deeper
			}
			return x
		}
	}
	return nil
}

func (c *Compositor) reconcile() error {
	if c.interaction != nil {
		c.interaction.drop.stale = true
	}
	focused, hasFocus := c.wm.Focused()
	if hasFocus {
		if m := c.modalChild(c.windowByID(focused)); m != nil {
			return c.update(c.wm.FocusWindow(m.id, wm.Raise))
		}
	}
	c.layoutDirty, c.lagging = false, false
	_, err := c.fitFloating()
	now := c.clock()
	x := c.freeArranger()
	c.wm.ArrangeInto(x, c.spacing())
	if c.txn != nil && !sameArrangement(x.Arrangement, c.txn.goal) {
		landed := c.land(false)
		fitted, fitErr := c.fitFloating()
		if fitted {
			c.wm.ArrangeInto(x, c.spacing())
		}
		err = errors.Join(err, landed, fitErr)
	}
	a := x.Arrangement
	held := c.txn != nil
	awaited, sent := c.sendGoal(a)
	err = errors.Join(err, sent)
	awaited = c.heldFor(a, awaited)
	placed := false
	changed := c.takeReached()
	switch {
	case held:
	case len(awaited) > 0 && c.holdable():
		err = errors.Join(err, c.begin(x, awaited))
	default:
		placed = true
		var installErr error
		changed, installErr = c.install(x, now, changed)
		err = errors.Join(err, installErr)
	}
	var target *window
	if hasFocus {
		target = c.windowByID(focused)
	}
	focusMoved := target != c.active
	if focusMoved {
		for _, w := range [...]*window{c.active, target} {
			if w != nil {
				changed = c.windowTrees(w, now, changed)
			}
		}
		if target != nil {
			c.setPeek(target.output, false, now)
		}
		c.active = target
		c.focusMoved()
		if target != nil {
			if target.urgent {
				c.stateChanged()
			}
			c.layerFocus, target.urgent = nil, false
			err = errors.Join(err, target.top.ping())
		}
	}
	changed = c.refreshLooks(now, changed)
	c.publishWorkArea()
	if !placed && !focusMoved {
		return errors.Join(err, c.scheduleChanged(changed))
	}
	return errors.Join(err, c.publish(changed))
}

func (c *Compositor) publish(changed []reshapedTree) error {
	scheduled := c.scheduleChanged(c.overviewReached(changed))
	return errors.Join(scheduled, c.syncOverview(c.clock()), c.refocus(), c.refreshPointer(), c.syncForeign(), c.syncWorkspaces(), c.syncCaptureSessions(), c.updateInhibition(), c.runOnCreatedEmpty(), c.noteSeen())
}

func errUnknownWindow(id wm.WindowID) error {
	return fmt.Errorf("compositor: the window manager placed unknown window %d", id)
}

func (c *Compositor) install(x *wm.Arranger, now time.Duration, changed []reshapedTree) ([]reshapedTree, error) {
	var was wm.Arrangement
	if c.shownArranger != nil {
		was = c.shownArranger.Arrangement
	}
	c.shownArranger = x
	a := x.Arrangement
	var err error
	c.tabBars, c.rings = a.TabBars, a.Rings
	c.stack = c.stack[:0]
	for _, p := range a.Windows {
		w := c.windowByID(p.ID)
		if w == nil {
			continue
		}
		c.stack = append(c.stack, w)
		rect := c.insets(w.top, c.decision(w), p.Look, p.Layer).content(p.Rect)
		moved := rect != w.rect
		switch {
		case c.overview != nil:
		case p.Minimized && !w.minimized:
			err = errors.Join(err, c.startMinimize(w, now))
		case !p.Minimized && w.minimized:
			err = errors.Join(err, c.startRestore(w, p.Rect, now))
		}
		c.move(w, p, now)
		w.tile, w.rect, w.visible, w.offscreen, w.laid, w.workspace, w.layer, w.minimized, w.scratch, w.pinned, w.wsLook, w.clip = p.Rect, rect, p.Visible, p.Offscreen, p.Laid, p.Workspace, p.Layer, p.Minimized, p.Scratch, p.Pinned, p.Look, p.Clip
		if o := c.outputAtRect(clipped(p.Rect, p)); o != nil {
			w.output = o
		}
		if moved {
			changed = c.windowTrees(w, now, changed)
		}
		if moved && w.visible {
			err = errors.Join(err, c.reconstrain(w))
		}
	}
	changed = c.relaid(was, a, now, changed)
	changed = c.trackSwitches(now, changed)
	changed = c.trackScratchpads(now, changed)
	c.stateChanged()
	return changed, err
}

func (c *Compositor) move(w *window, p wm.Placement, now time.Duration) {
	switch {
	case !w.appeared:
		w.appeared = true
		w.motion.Jump(p.Rect)
		if p.Visible {
			c.appear(w, p.Rect, now)
		}
	case c.interaction != nil && c.interaction.w == w && c.animations.Style(anim.WindowsMove).Kind == anim.Elastic:
		c.wobbleWith(w, p.Rect, now)
		w.motion.Jump(p.Rect)
	case c.interaction != nil && c.interaction.w == w && c.springMoves():
		w.motion.Set(p.Rect, now, c.animations.Curve(anim.WindowsMove))
	case !w.slides(p, now) || (c.interaction != nil && c.interaction.w == w) || c.gesture.view.tracking:
		w.motion.Jump(p.Rect)
	case p.Rect != w.motion.Target():
		w.motion.Set(p.Rect, now, c.animations.Curve(anim.WindowsMove))
	}
}

func (w *window) shown(now time.Duration) bool {
	return w.visible || w.offscreen && !w.motion.Done(now)
}

func (w *window) slides(p wm.Placement, now time.Duration) bool {
	if p.Visible {
		return w.visible || w.offscreen
	}
	return p.Offscreen && w.shown(now)
}

func (c *Compositor) springMoves() bool {
	_, ok := c.animations.Curve(anim.WindowsMove).(anim.Spring)
	return ok
}

func (c *Compositor) Animating(o *output.Output) bool {
	return c.animating(o, c.clock())
}

func (c *Compositor) animating(o *output.Output, now time.Duration) bool {
	return slices.ContainsFunc(c.windows, func(w *window) bool {
		return w.shown(now) && (!w.motion.Done(now) || !w.fade.Done(now) || w.looking(now) || c.borderMoving(w, now) || w.wobble != nil || w.genie != nil) && w.motion.Source().Union(w.motion.Target()).Overlaps(o.Logical())
	}) || c.overviewAnimating(o, now) || c.switcherWaiting(o) || c.switcherDirty(o) || slices.ContainsFunc(c.closing, func(cl *closing) bool { return cl.output == o }) || c.switchAnimates(o) || c.scratchSlideOf[o] != nil || c.peekAnimates(o, now) || c.shaderAnimates(o) || c.zoomMoves(o, now) || c.cursorGrows(o, now) || c.previewMoves(o, now) || c.lockFading(now) || c.inheritFading(o, now) || c.powerFading(o, now) || slices.ContainsFunc(c.layers, func(e *layer) bool {
		return e.output == o && e.appeared && (!e.motion.Done(now) || !e.fade.Done(now))
	})
}

func sameState(a, b shell.State) bool {
	return a.Size == b.Size && a.Bounds == b.Bounds && slices.Equal(a.States, b.States)
}

func (c *Compositor) settle(w *window, goal want) error {
	if w.top.settled(goal) && w.scale == goal.scale {
		return nil
	}
	w.scale = goal.scale
	return w.top.apply(goal)
}

func (c *Compositor) ruled(t toplevel) (wm.Decision, bool) {
	wants := t.parent() != nil || t.prefersFloating() || fixedSize(t.sizeLimits()) || c.popupWindow(t)
	s := subjectOf(t, wants)
	if w := c.windowOf(t); w != nil {
		s.InitialAppID, s.InitialTitle = w.initialAppID, w.initialTitle
	}
	d := wm.Decide(c.rules, s)
	return d, d.Mode == wm.RuleFloat || (wants && d.Mode != wm.RuleTile) || c.draggedToplevel(t)
}

func fixedSize(minimum, maximum image.Point) bool {
	return minimum != (image.Point{}) && minimum == maximum
}

func (c *Compositor) ToplevelInitialCommit(st *shell.Toplevel) error {
	t := xdgToplevel{st}
	goal, err := c.initialWant(t)
	if err != nil {
		return err
	}
	return t.apply(goal)
}

func (c *Compositor) initialWant(t toplevel) (want, error) {
	s, err := c.open(t, c.nextWindow, c.planOpening(t))
	if err != nil {
		return want{}, err
	}
	for _, p := range s.Arrange(c.spacing()).Windows {
		if p.ID == c.nextWindow {
			d, _ := c.ruled(t)
			return c.wanted(c.insets(t, &d, p.Look, p.Layer).content(p.Rect), p, true), nil
		}
	}
	return want{}, fmt.Errorf("compositor: the window manager did not place new window %d", c.nextWindow)
}

func (c *Compositor) reconfigureUnmapped(t toplevel) error {
	if !t.awaitingMap() {
		return nil
	}
	goal, err := c.initialWant(t)
	if err != nil || t.settled(goal) {
		return err
	}
	return t.apply(goal)
}

type opening struct {
	wm.Opening
	decision wm.Decision
	float    bool
}

func (c *Compositor) planOpening(t toplevel) opening {
	d, float := c.ruled(t)
	o := wm.Opening{
		Float:    float,
		Cover:    c.settings.NewOverCover,
		Autotile: c.settings.Autotile,
		Mode:     openingMode(t.wantsMode(), d),
		Group:    d.Group,
		Pin:      d.Pin != nil && *d.Pin,
		NoFocus:  d.Focus != nil && !*d.Focus,
	}
	if i := c.launchToken(t); i >= 0 {
		tok := c.tokens[i]
		o.Workspace, o.Scratchpad, o.Silent = tok.workspace, tok.scratchpad, true
		o.Scratch = c.settings.Scratchpads[tok.scratchpad]
	}
	if d.Output != nil {
		if out := c.outputMatching(*d.Output); out != nil {
			o.Output, o.Workspace, o.Scratchpad = out.Backend().Name(), 0, ""
		}
	}
	if d.Workspace != nil {
		o.Workspace, o.Scratchpad, o.Silent = d.Workspace.ID, "", d.Workspace.Silent
	}
	return opening{Opening: o, decision: d, float: float}
}

func (c *Compositor) offerSwallow(t toplevel, op *opening) {
	if o := &op.Opening; o.Workspace == 0 && o.Output == "" && o.Scratchpad == "" && o.Group == nil && o.Mode == wm.ModeNormal {
		o.Swallow = c.swallowTarget(t, op.float)
	}
}

func (c *Compositor) open(t toplevel, id wm.WindowID, op opening) (wm.State, error) {
	o, d, float := op.Opening, op.decision, op.float
	if name, rect, ok := c.recalled(t, d); float && ok {
		o.Output, o.Workspace, o.Scratchpad, o.Swallow, o.Rect = name, 0, "", 0, rect
		if t.AppID() != wmipc.QuickLookAppID {
			return c.wm.Open(id, o)
		}
		opened, err := c.wm.Open(id, o)
		if err != nil {
			return wm.State{}, err
		}
		size := c.insets(t, &d, opened.LookOf(id), wm.LayerFloating).frameSize(floatSize(t, d.Size.In(c.openingArea(t, o).Size())))
		at := rect.Min.Add(rect.Size().Sub(size).Div(2))
		o.Rect = clampInto(image.Rectangle{Min: at, Max: at.Add(size)}, c.usableArea(name))
		return c.wm.Open(id, o)
	}
	if float && o.Workspace == 0 && o.Output == "" && o.Scratchpad == "" && o.Swallow == 0 {
		if err := c.openBesideParent(t, &o); err != nil {
			return wm.State{}, fmt.Errorf("compositor: open window %d: %w", id, err)
		}
	}
	if float {
		opened, err := c.wm.Open(id, o)
		if err != nil {
			return wm.State{}, err
		}
		o.Rect = c.floatRect(t, d, c.insets(t, &d, opened.LookOf(id), wm.LayerFloating), c.openingArea(t, o))
	}
	return c.wm.Open(id, o)
}

func openingMode(wants wm.WindowMode, d wm.Decision) wm.WindowMode {
	switch {
	case d.Fullscreen != nil && *d.Fullscreen:
		return wm.ModeFullscreen
	case d.Maximized != nil && *d.Maximized:
		return wm.ModeMaximized
	case wants == wm.ModeFullscreen && (d.Fullscreen != nil || d.Suppress.Has(wm.SuppressFullscreen)):
		return wm.ModeNormal
	case wants == wm.ModeMaximized && (d.Maximized != nil || d.Suppress.Has(wm.SuppressMaximize)):
		return wm.ModeNormal
	}
	return wants
}

func (c *Compositor) outputMatching(m wm.OutputMatch) *output.Output {
	for _, o := range c.outputs {
		if m.Matches(o.Backend().Name(), o.Backend().Description()) {
			return o
		}
	}
	return nil
}

func (c *Compositor) openBesideParent(t toplevel, o *wm.Opening) error {
	p := c.anchorOf(t)
	if p == nil {
		if out := c.outputAt(c.cursor); out != nil {
			o.Output = out.Backend().Name()
		}
		return nil
	}
	id, ok := c.wm.WorkspaceOf(p.id)
	if !ok {
		return fmt.Errorf("parent window %d is on no workspace", p.id)
	}
	ws, _ := c.wm.Workspace(id)
	o.Workspace, o.Silent = id, !c.wm.Shown(ws)
	return nil
}

func (c *Compositor) openingArea(t toplevel, o wm.Opening) image.Rectangle {
	if p := c.anchorOf(t); p != nil {
		if id, ok := c.wm.WorkspaceOf(p.id); ok && id == o.Workspace {
			return p.tile
		}
	}
	name := o.Output
	if o.Workspace != 0 {
		if ws, ok := c.wm.Workspace(o.Workspace); ok {
			name = ws.Output
		}
	}
	if out := c.outputByName(name); out != nil {
		return c.usable[out].Add(out.Position())
	}
	return c.floatArea(t)
}

func (c *Compositor) floatRect(t toplevel, d wm.Decision, insets frameInsets, area image.Rectangle) image.Rectangle {
	size := insets.frameSize(floatSize(t, d.Size.In(area.Size())))
	switch d.Position.Kind {
	case wm.PositionCursor:
		at := c.cursor.pixel().Sub(size.Div(2))
		return clampInto(image.Rectangle{Min: at, Max: at.Add(size)}, area)
	case wm.PositionAt:
		at := area.Min.Add(image.Pt(d.Position.X.Of(area.Dx()), d.Position.Y.Of(area.Dy())))
		return image.Rectangle{Min: at, Max: at.Add(size)}
	}
	return c.centredOn(area, size)
}

func (c *Compositor) usableArea(name string) image.Rectangle {
	if o := c.outputByName(name); o != nil {
		return c.usable[o].Add(o.Position())
	}
	return image.Rectangle{}
}

func (c *Compositor) outputByName(name string) *output.Output {
	if i := slices.IndexFunc(c.outputs, func(o *output.Output) bool { return o.Backend().Name() == name }); i >= 0 {
		return c.outputs[i]
	}
	return nil
}

func (c *Compositor) centredOn(area image.Rectangle, size image.Point) image.Rectangle {
	r := wm.Centered(area, size)
	if o := c.outputAtRect(area); o != nil {
		return clampInto(r, c.usable[o].Add(o.Position()))
	}
	return r
}

func (c *Compositor) floatArea(t toplevel) image.Rectangle {
	if p := c.anchorOf(t); p != nil {
		return p.tile
	}
	if o := c.outputAt(c.cursor); o != nil {
		return c.usable[o].Add(o.Position())
	}
	return image.Rectangle{}
}

func floatSize(t toplevel, ruled image.Point) image.Point {
	minimum, maximum := t.sizeLimits()
	limits := wm.Limits{Min: minimum, Max: maximum}
	return limits.FitRequest(wm.Requested(ruled).Or(wm.Requested(t.Geometry().Size())).Or(limits.Fixed()))
}

func (c *Compositor) floatingInsets(s wm.State, w *window) frameInsets {
	return c.insets(w.top, c.decision(w), s.LookOf(w.id), wm.LayerFloating)
}

func (c *Compositor) frameLimits(w *window, insets frameInsets) wm.Limits {
	minimum, maximum := w.top.sizeLimits()
	minimum, maximum = ruledLimits(c.decision(w), minimum, maximum)
	framed := func(p image.Point) image.Point {
		f := insets.frameSize(p)
		if p.X <= 0 {
			f.X = p.X
		}
		if p.Y <= 0 {
			f.Y = p.Y
		}
		return f
	}
	return wm.Limits{Min: framed(minimum), Max: framed(maximum)}
}

func (c *Compositor) refreshFrame(t toplevel) error {
	w := c.windowOf(t)
	if w == nil {
		return nil
	}
	return c.update(c.reframed(c.wm, w))
}

func (c *Compositor) reframed(s wm.State, w *window) (wm.State, error) {
	insets := c.floatingInsets(s, w)
	was, floating := s.FloatingRect(w.id)
	s, err := s.SetLimits(w.id, c.frameLimits(w, insets))
	if err != nil {
		return wm.State{}, err
	}
	if floating && w.framed != insets {
		if s, err = s.SetFloatingRect(w.id, insets.frame(w.framed.content(was))); err != nil {
			return wm.State{}, err
		}
	}
	w.framed = insets
	if !floating {
		return s, nil
	}
	return c.recentred(s, w, was)
}

func (c *Compositor) recentred(s wm.State, w *window, was image.Rectangle) (wm.State, error) {
	now, _ := s.FloatingRect(w.id)
	if over := c.floatArea(w.top); now != was && was == c.centredOn(over, was.Size()) {
		return s.SetFloatingRect(w.id, c.centredOn(over, now.Size()))
	}
	return s, nil
}

func (c *Compositor) drewSize(t toplevel, change shell.Change) error {
	w := c.windowOf(t)
	if w == nil {
		return nil
	}
	w.choseSize = change == shell.ChangedGeometry
	return c.refit()
}

func (c *Compositor) refit() error {
	if c.releasing {
		return nil
	}
	fitted, err := c.fitFloating()
	if !fitted {
		return err
	}
	return errors.Join(err, c.reconcile())
}

func (c *Compositor) fitFloating() (bool, error) {
	if c.txn != nil {
		return false, nil
	}
	fitted := false
	var errs error
	for _, w := range c.windows {
		f, floats := c.wm.FloatingWindow(w.id)
		if !floats {
			continue
		}
		s, err := c.fitDrawn(c.wm, w, f)
		if err != nil {
			errs = errors.Join(errs, err)
			continue
		}
		if now, _ := s.FloatingWindow(w.id); now != f {
			c.wm, fitted = s, true
		}
	}
	if fitted {
		c.stateChanged()
	}
	return fitted, errs
}

func (c *Compositor) fitDrawn(s wm.State, w *window, f wm.Floating) (wm.State, error) {
	drawn, answered := w.top.drawnFor(w.framed.content(f.Rect).Size().Add(f.Short))
	resizing := c.interaction != nil && c.interaction.w == w
	current := answered || w.choseSize || w.stalled && resizing
	if !current || drawn.X <= 0 || drawn.Y <= 0 {
		return s, nil
	}
	look := w.top.AppID() == wmipc.QuickLookAppID
	chose := w.choseSize && answered || look
	w.choseSize = false
	size := w.framed.frameSize(drawn)
	if size == f.Rect.Size() && (f.Short == (image.Point{}) || !chose) {
		return s, nil
	}
	s, err := s.DrawnFloating(w.id, size)
	if err == nil && chose {
		s, err = s.AcceptDrawn(w.id)
	}
	switch {
	case err != nil:
		return wm.State{}, err
	case look && w.output != nil:
		at := f.Rect.Min.Add(f.Rect.Size().Sub(size).Div(2))
		return s.SetFloatingRect(w.id, clampInto(image.Rectangle{Min: at, Max: at.Add(size)}, c.usable[w.output].Add(w.output.Position())))
	case resizing || f.Moving != 0:
		return s, nil
	}
	return c.recentred(s, w, f.Rect)
}

func (c *Compositor) redecide(t toplevel) error {
	w := c.windowOf(t)
	if w == nil {
		return c.reconfigureUnmapped(t)
	}
	if err := c.restate(w); err != nil || c.wm.Minimized(w.id) || c.wm.Floats(w.id) != w.floated {
		return err
	}
	d, float := c.ruled(t)
	if float == w.floated {
		return nil
	}
	w.floated = float
	if float {
		return c.update(c.wm.Float(w.id, c.floatRect(t, d, w.framed, c.floatArea(t))))
	}
	return c.update(c.wm.Tile(w.id, c.settings.Autotile))
}

func (c *Compositor) keyboardTarget() *surface.Surface {
	if c.shell.Locked() {
		return c.lockTarget()
	}
	if c.overviewHolds() {
		return c.overviewKeyboardTarget()
	}
	exclusive := c.exclusiveLayer()
	if top := c.grabTop(); top != nil && (exclusive == nil || top.Client() == exclusive.Surface().Client()) {
		return top
	}
	switch {
	case exclusive != nil:
		return exclusive.Surface()
	case c.layerFocus != nil && c.layerFocus.Mapped():
		return c.layerFocus.Surface()
	case c.active != nil && !c.peekHidesInput(c.active):
		return c.active.top.Surface()
	}
	return nil
}

func (c *Compositor) refocus() error {
	return c.seat.SetKeyboardFocus(c.keyboardTarget())
}

func (c *Compositor) ToplevelMapped(t *shell.Toplevel) error {
	return c.mapToplevel(xdgToplevel{t})
}

func (c *Compositor) mapToplevel(t toplevel) error {
	w := &window{id: c.nextWindow, top: t, motion: anim.NewRectMotion(image.Rectangle{}), fade: anim.NewTween(1.0, anim.Lerp), look: newFocusLook(), initialAppID: t.AppID(), initialTitle: t.Title()}
	if p, ok := c.plannedWindow(t); ok {
		w.id = p.ID
	} else {
		c.nextWindow++
	}
	w.popupWindow = c.popupWindow(t)
	_, w.floated = c.ruled(t)
	w.stated = *c.decision(w)
	op := c.planOpening(t)
	c.offerSwallow(t, &op)
	s, err := c.open(t, w.id, op)
	if err != nil {
		return err
	}
	w.framed = c.floatingInsets(s, w)
	if s, err = c.reframed(s, w); err != nil {
		return err
	}
	for _, p := range s.Arrange(c.spacing()).Windows {
		if p.ID == w.id && t.scaled() {
			w.scale = c.scaleOver(p.Rect)
		}
	}
	c.windows = append(c.windows, w)
	c.consumeLaunch(t)
	if err := c.update(s, nil); err != nil {
		return err
	}
	if err := c.followDrag(); err != nil {
		return err
	}
	return c.endPeek(w.output)
}

func (c *Compositor) ToplevelUnmapped(t *shell.Toplevel) error {
	return c.unmapToplevel(xdgToplevel{t})
}

func (c *Compositor) unmapToplevel(t toplevel) error {
	w := c.windowOf(t)
	if w == nil {
		return nil
	}
	c.remember(w)
	closeErr := c.startClosing(w, c.clock())
	closeErr = errors.Join(closeErr, c.dropJelly(&w.jelly))
	c.windows = slices.DeleteFunc(c.windows, func(x *window) bool { return x == w })
	c.stack = slices.DeleteFunc(c.stack, func(x *window) bool { return x == w })
	closeErr = errors.Join(closeErr, c.castGone(w, nil))
	c.dropToplevelDrag(t)
	focused := c.active == w
	if focused {
		c.active = nil
	}
	c.forgetFocus(w)
	if err := c.switcherForget(w); err != nil {
		closeErr = errors.Join(closeErr, err)
	}
	if c.hovered == w {
		c.hovered = nil
	}
	if c.interaction != nil && c.interaction.w == w {
		c.interaction = nil
		closeErr = errors.Join(closeErr, c.hidePreview(c.clock()))
	}
	if err := c.update(c.wm.UnmapWindow(w.id)); err != nil || !focused {
		return errors.Join(closeErr, err)
	}
	return errors.Join(closeErr, c.focusUnderPointer())
}

func (c *Compositor) ToplevelChanged(t *shell.Toplevel, change shell.Change) error {
	if change == shell.ChangedAnswer || change == shell.ChangedGeometry {
		return c.drewSize(xdgToplevel{t}, change)
	}
	c.stateChanged()
	switch change {
	case shell.ChangedSizeLimits, shell.ChangedDecoration:
		return errors.Join(c.refreshFrame(xdgToplevel{t}), c.redecide(xdgToplevel{t}))
	case shell.ChangedTitle:
		return errors.Join(c.redecide(xdgToplevel{t}), c.syncForeign(), c.scheduleAll())
	case shell.ChangedAppID, shell.ChangedTag, shell.ChangedParent:
		return errors.Join(c.redecide(xdgToplevel{t}), c.syncForeign())
	case shell.ChangedModal:
		return errors.Join(c.reconcile(), c.syncForeign())
	case shell.ChangedIcon:
		return c.scheduleAll()
	}
	if c.overview != nil {
		return errors.Join(c.scheduleAll(), c.syncForeign())
	}
	return c.syncForeign()
}

func (c *Compositor) markUrgent(w *window) error {
	if w == c.active || w.urgent {
		return nil
	}
	w.urgent = true
	c.stateChanged()
	return errors.Join(c.scheduleAll(), c.syncWorkspaces())
}

func (c *Compositor) ToplevelRequest(t *shell.Toplevel, r shell.Request) error {
	if a, ok := r.(shell.Activate); ok {
		return c.presentToken(t, a.Token)
	}
	w := c.windowOf(xdgToplevel{t})
	if w == nil {
		return nil
	}
	switch r := r.(type) {
	case shell.SetFullscreen:
		return c.clientFullscreen(w, r.On)
	case shell.SetMaximized:
		return c.clientMaximize(w, r.On)
	case shell.SetMinimized:
		return c.minimize(w)
	case shell.Move:
		return c.xdgDrag(w, t, r.Serial, wm.DragMove, 0)
	case shell.Resize:
		return c.xdgDrag(w, t, r.Serial, wm.DragResize, xdgEdges(r.Edges))
	case shell.ShowWindowMenu:
		return c.showWindowMenu(w, t, r)
	}
	return nil
}

func (c *Compositor) WM() wm.State {
	return c.wm
}

func (c *Compositor) Urgent(t *shell.Toplevel) bool {
	w := c.windowOf(xdgToplevel{t})
	return w != nil && w.urgent
}

func (c *Compositor) ClientResponsive(cl *server.Client, responsive bool) error {
	for _, w := range c.windows {
		if s := w.top.Surface(); s != nil && s.Client() == cl {
			w.hung = !responsive
			c.stateChanged()
		}
	}
	return nil
}

func (c *Compositor) clientFullscreen(w *window, on bool) error {
	if c.decision(w).Suppress.Has(wm.SuppressFullscreen) {
		return nil
	}
	return c.update(c.wm.ClientRequestsFullscreen(w.id, on))
}

func (c *Compositor) clientMaximize(w *window, on bool) error {
	if c.decision(w).Suppress.Has(wm.SuppressMaximize) {
		return nil
	}
	return c.update(c.wm.SetMaximized(w.id, on))
}

func (c *Compositor) shared(w *window) bool {
	return slices.ContainsFunc(c.captureSessions, func(s *captureSession) bool {
		o := s.source.capturedOutput()
		return s.source.capturedWindow() == w || o != nil && o == w.output
	})
}

func (c *Compositor) RuleEvaluations() int {
	n := 0
	for _, w := range c.windows {
		n += w.decided.decider.Evaluations
	}
	return n
}
