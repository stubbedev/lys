package bar

import (
	"errors"
	"fmt"
	"log"
	"slices"
	"sync"

	"github.com/stubbedev/lys/desktop/colors"
	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/shell/barview"
	"github.com/stubbedev/lys/desktop/shell/reveal"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/widget"
)

// dropdownRegistry maps the `dropdown:<name>` actions to content
// builders and owns the open popover per output host. RunWith creates
// one; the builders live next to their modules (calendar, audio, ...).
type dropdownRegistry struct {
	app      *app.Application
	cfg      *config.Config
	font     render.Font
	style    *barStyle
	ctx      ModuleContext
	hosts    map[string]app.Host
	builders map[config.Dropdown]func(ctx ModuleContext) widget.Widget

	mu sync.Mutex
	// opened is the dropdown last opened on each connector.
	opened map[string]openDropdown
	// mon is each connector's monitor size in logical pixels, the
	// popover ceiling's input (GTK keeps a popover on its output).
	mon map[string]widget.Size
	// instances is each dropdown's built content: built on the first open and reused by
	// every later one on any output, so its state (the visible page,
	// the scroll, a half-filled form) and its service subscriptions
	// persist across open and close. A change to what they are built
	// from releases them (reconfigure).
	instances map[config.Dropdown]dropdownInstance
	// anchors are the bars' module buttons, by module and connector:
	// what a dropdown opened by a shortcut or a request anchors to.
	anchors map[config.BarModule]map[string]widget.Widget
	// revealHolds keep each connector's auto-hiding bar revealed while one
	// of its dropdowns is open.
	revealHolds map[string]func() (release func())
	// invoke runs fn on the loop's next turn; nil builds nothing ahead
	// of an open (buildAhead sets it). presented is a bar having shown
	// its first frame, which the build ahead waits for; prebuilt is the
	// build of the bars' dropdowns having been asked for, and built runs
	// once, when a build ahead has finished.
	invoke    func(fn func())
	presented bool
	prebuilt  bool
	built     func()
	// released counts the releases, which end a prebuild under way.
	released uint64
	look     dropdownLook
}

// openDropdown is an open popover, the dropdown it shows, so a second
// module's click re-anchors instead of toggling off, and the button it
// is anchored to.
type openDropdown struct {
	pop    *app.Popover
	name   config.Dropdown
	anchor widget.Widget
}

// up reports whether the popover still shows: the user can close one
// without the registry.
func (o openDropdown) up() bool { return o.pop != nil && !o.pop.Closed() }

type dropdownLook struct {
	style   barStyle
	palette colors.Palette
}

func lookOf(style *barStyle) dropdownLook {
	look := dropdownLook{style: *style}
	if style.palette != nil {
		look.palette = *style.palette
	}
	return look
}

// dropdownOpener is content that acts each time its popover opens
// (the network list scanning when empty), not only when it is built.
type dropdownOpener interface{ dropdownOpened() }

// dropdownFocuser is content with an input that takes the keyboard as
// its popover opens (GTK focusing a popover's first entry); nil when
// none.
type dropdownFocuser interface{ dropdownFocus() widget.Widget }

// dropdownHider is content that acts each time its popover closes,
// while its instance stays cached: the vault forgets what was typed
// into its secret boxes.
type dropdownHider interface{ dropdownHidden() }

// dropdownAnchor is an anchor that shows its dropdown is open; the
// returned func ends the hold as the dropdown closes.
type dropdownAnchor interface {
	HoldOpen(hold barview.LabelHold) (release func())
}

// dropdownCloser is live dropdown content (a service subscription) that
// releases what it holds when its popover goes away.
type dropdownCloser interface{ dropdownClosed() }

// popoverHandle is what open dropdown content may do to its popover:
// close it and move its keyboard focus.
// *app.Popover implements it.
type popoverHandle interface {
	Dismiss()
	SetFocus(w widget.Widget) error
}

// dropdownAttacher is content that acts on its own popover; the
// registry hands it the handle once the popover is up.
type dropdownAttacher interface{ attachPopover(h popoverHandle) }

// popoverHook is the dropdownAttacher half content embeds. popdown is a
// no-op until a popover is open; a focus asked for while no popover is
// open (a form shown before the popover exists, or after it closed) is
// kept and applied once the next one attaches.
type popoverHook struct {
	h       popoverHandle
	pending widget.Widget
}

func (p *popoverHook) attachPopover(h popoverHandle) {
	p.h = h
	if p.pending != nil {
		p.focus(p.pending)
		p.pending = nil
	}
}

// popdown closes the hosting popover.
func (p *popoverHook) popdown() {
	if p.h != nil {
		p.h.Dismiss()
	}
}

// focus moves keyboard focus to w inside the hosting popover, or once
// one opens: an input takes the keyboard with it, nil gives it back
// (app.Popover.SetFocus); any other refusal is logged.
func (p *popoverHook) focus(w widget.Widget) {
	if p.h == nil {
		p.pending = w
		return
	}
	err := p.h.SetFocus(w)
	switch {
	case errors.Is(err, app.ErrClosed):
		p.pending = w
	case err != nil:
		log.Printf("bar: dropdown: cannot focus %T: %v", w, err)
	}
}

// openContent tells dropdown content held inside another's that its
// popover opened, as the registry tells the content it shows.
func openContent(content widget.Widget) {
	if o, ok := content.(dropdownOpener); ok {
		o.dropdownOpened()
	}
}

// hideContent tells held content that its popover closed.
func hideContent(content widget.Widget) {
	if h, ok := content.(dropdownHider); ok {
		h.dropdownHidden()
	}
}

// closeContent tells held content that its instance is released.
func closeContent(content widget.Widget) {
	if c, ok := content.(dropdownCloser); ok {
		c.dropdownClosed()
	}
}

// attachContent hands held content its popover.
func attachContent(content widget.Widget, h popoverHandle) {
	if d, ok := content.(dropdownAttacher); ok {
		d.attachPopover(h)
	}
}

// contentFocus is the held content's own initial focus, nil for none.
func contentFocus(content widget.Widget) widget.Widget {
	if f, ok := content.(dropdownFocuser); ok {
		return f.dropdownFocus()
	}
	return nil
}

// newDropdownRegistry opens base's dropdowns on application, drawn in
// style.
func newDropdownRegistry(application *app.Application, base ModuleContext, style *barStyle) *dropdownRegistry {
	// Dropdown content paints its own colors (no stylesheet reaches a
	// popover), so builders get the full style: the module style the
	// bar hands its modules leaves fg to the stylesheet (zero), which
	// would paint every default-colored dropdown label transparent.
	r := &dropdownRegistry{
		app:         application,
		cfg:         base.Config,
		font:        base.Font,
		style:       style,
		look:        lookOf(style),
		hosts:       make(map[string]app.Host),
		revealHolds: make(map[string]func() func()),
		builders:    dropdownBuilders(),
		opened:      make(map[string]openDropdown),
		mon:         make(map[string]widget.Size),

		instances: make(map[config.Dropdown]dropdownInstance),
		anchors:   make(map[config.BarModule]map[string]widget.Widget),
	}
	base.Style, base.Dropdowns, base.gen = style, r, base.gen.next()
	r.ctx = base
	return r
}

// buildAhead has the bars' dropdowns built, one per loop turn, once a
// bar has shown its first frame, so a dropdown's first open builds
// nothing.
func (r *dropdownRegistry) buildAhead() {
	if r.app == nil {
		return
	}
	r.mu.Lock()
	r.invoke = r.app.Invoke
	r.mu.Unlock()
	r.prebuild()
}

func (r *dropdownRegistry) whenBuilt(built func()) {
	r.mu.Lock()
	r.built = built
	r.mu.Unlock()
}

func (r *dropdownRegistry) barPresented() {
	r.mu.Lock()
	r.presented = true
	r.mu.Unlock()
	r.prebuild()
}

// setAnchor records module's button in the bar on connector.
func (r *dropdownRegistry) setAnchor(module config.BarModule, connector string, anchor widget.Widget) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.anchors[module] == nil {
		r.anchors[module] = make(map[string]widget.Widget)
	}
	r.anchors[module][connector] = anchor
}

// dropAnchor forgets module's button in the bar on connector, which is
// leaving it, and closes the dropdown open on it.
func (r *dropdownRegistry) dropAnchor(module config.BarModule, connector string) {
	r.mu.Lock()
	anchor, held := r.anchors[module][connector]
	delete(r.anchors[module], connector)
	r.mu.Unlock()
	if held {
		r.closeWhere(func(o openDropdown) bool { return o.anchor == anchor })
	}
}

// forgetAnchors drops the module buttons of connector's bar, which is
// closing or refilling.
func (r *dropdownRegistry) forgetAnchors(connector string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.forgetAnchorsLocked(connector)
}

// forgetAnchorsLocked is forgetAnchors with r.mu held.
func (r *dropdownRegistry) forgetAnchorsLocked(connector string) {
	for _, byConnector := range r.anchors {
		delete(byConnector, connector)
	}
}

// anchor is module's button in the bar on connector, or with connector
// "" in the bar on preferred, else on the first connector by name;
// false when no bar there shows the module.
func (r *dropdownRegistry) anchor(module config.BarModule, connector, preferred string) (string, widget.Widget, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	byConnector := r.anchors[module]
	target := connector
	if target == "" {
		target = preferred
		if _, ok := byConnector[target]; !ok {
			target = ""
			for name := range byConnector {
				if target == "" || name < target {
					target = name
				}
			}
		}
	}
	anchor, ok := byConnector[target]
	return target, anchor, ok
}

func (r *dropdownRegistry) toggleDashboard(connector, preferred string) error {
	target, anchor, ok := r.anchor(config.ModuleDashboard, connector, preferred)
	if !ok {
		if connector != "" {
			return dbusx.ErrUnavailable.Errorf("no dashboard module in the bar on %s", connector)
		}
		return dbusx.ErrUnavailable.Errorf("no dashboard module in any bar")
	}
	return r.open(target, config.DropdownDashboard, anchor, openedByKeys)
}

// dropdownInstance is a dropdown readied for its popover: what the
// popover shows, and the panel it sits in when the dropdown is sized
// (nil when it is not). What it follows runs in gen.
type dropdownInstance struct {
	content widget.Widget
	panel   *panelBox
	gen     *mountGen
}

func (i dropdownInstance) end() {
	closeContent(i.content)
	i.gen.retire()
}

// instance is name's dropdown, built on first use with the registry's
// context; false when the builder built nothing.
func (r *dropdownRegistry) instance(name config.Dropdown, build func(ModuleContext) widget.Widget) (dropdownInstance, bool) {
	r.mu.Lock()
	inst, ok := r.instances[name]
	ctx := r.ctx
	r.mu.Unlock()
	if ok {
		return inst, true
	}
	ctx.gen = ctx.gen.next()
	content := build(ctx)
	if content == nil {
		ctx.gen.retire()
		return dropdownInstance{}, false
	}
	inst = dropdownPanel(name, r.cfg, content)
	inst.gen = ctx.gen
	r.mu.Lock()
	defer r.mu.Unlock()
	if prev, raced := r.instances[name]; raced {
		return prev, true
	}
	r.instances[name] = inst
	return inst, true
}

// dropdownPanel readies name's built content for its popover: the card
// tweens its height when a page of another size shows, so every stack sized to its visible
// page interpolates, and a sized dropdown sits in its panel.
func dropdownPanel(name config.Dropdown, cfg *config.Config, content widget.Widget) dropdownInstance {
	walkPages(content, func(w widget.Widget) {
		if st, ok := w.(*widget.Stack); ok && !st.Homogeneous() {
			st.SetInterpolateSize(true)
		}
	})
	if w, h, ok := dropdownDims(name, cfg); ok {
		panel := newPanelBox(content, w, h)
		return dropdownInstance{content: panel, panel: panel}
	}
	return dropdownInstance{content: content}
}

// renew takes ctx, whose clients are not those the dropdowns names were
// built around: those build again, the others stay.
func (r *dropdownRegistry) renew(ctx ModuleContext, names []config.Dropdown) {
	r.reconfigure(ctx)
	r.closeWhere(func(o openDropdown) bool { return slices.Contains(names, o.name) })
	r.mu.Lock()
	r.endPrebuild()
	var stale []dropdownInstance
	for _, name := range names {
		if inst, ok := r.instances[name]; ok {
			stale = append(stale, inst)
			delete(r.instances, name)
		}
	}
	r.mu.Unlock()
	for _, inst := range stale {
		inst.end()
	}
	r.prebuild()
}

// endPrebuild stops a prebuild under way and lets another start; r.mu is
// held.
func (r *dropdownRegistry) endPrebuild() {
	r.released++
	r.prebuilt = false
}

// release closes every open dropdown and drops the cached instances,
// stopping what each follows and ending the generation they ran in; the
// next open, or the next prebuild, builds afresh.
func (r *dropdownRegistry) release() {
	r.closeAll()
	r.mu.Lock()
	r.endPrebuild()
	instances := r.instances
	r.instances = make(map[config.Dropdown]dropdownInstance)
	retired := r.ctx.gen
	r.ctx.gen = retired.next()
	r.mu.Unlock()
	for _, inst := range instances {
		inst.end()
	}
	retired.retire()
}

func (r *dropdownRegistry) remount(ctx ModuleContext) {
	r.closeAll()
	r.mu.Lock()
	clear(r.hosts)
	clear(r.mon)
	clear(r.anchors)
	r.mu.Unlock()
	r.reconfigure(ctx)
}

func (r *dropdownRegistry) reconfigure(ctx ModuleContext) {
	look := lookOf(r.style)
	r.mu.Lock()
	stale := look != r.look
	r.cfg, r.font, r.look = ctx.Config, ctx.Font, look
	ctx.Style, ctx.Dropdowns, ctx.gen = r.style, r, r.ctx.gen
	r.ctx = ctx
	hosted := len(r.hosts) > 0
	panels := make(map[config.Dropdown]*panelBox, len(r.instances))
	for name, inst := range r.instances {
		if inst.panel != nil {
			panels[name] = inst.panel
		}
	}
	open := make(map[*app.Popover]widget.Size, len(r.opened))
	for connector, o := range r.opened {
		open[o.pop] = dropdownCeiling(dropdownRoom(o.name, ctx.Config, r.mon[connector]))
	}
	r.mu.Unlock()
	if !stale {
		for name, panel := range panels {
			w, h, _ := dropdownDims(name, ctx.Config)
			panel.setSize(w, h)
		}
		for pop, ceiling := range open {
			pop.SetMaxSize(ceiling)
		}
		return
	}
	r.release()
	if hosted {
		r.prebuild()
	}
}

// holdReveal keeps connector's bar revealed until the returned release;
// a bar that does not auto-hide has nothing to hold.
func (r *dropdownRegistry) holdReveal(connector string) (release func()) {
	r.mu.Lock()
	hold := r.revealHolds[connector]
	r.mu.Unlock()
	if hold == nil {
		return func() {}
	}
	return hold()
}

// setRevealHold is what keeps connector's bar revealed while a dropdown
// is open on it; nil drops it.
func (r *dropdownRegistry) setRevealHold(connector string, hold func() (release func())) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if hold == nil {
		delete(r.revealHolds, connector)
		return
	}
	r.revealHolds[connector] = hold
}

// attachHost registers the layer window a connector's dropdowns open
// on, with the monitor's logical size for the popover ceiling.
func (r *dropdownRegistry) attachHost(connector string, host app.Host, mon widget.Size) {
	r.mu.Lock()
	r.hosts[connector] = host
	r.mon[connector] = mon
	r.mu.Unlock()
	r.prebuild()
}

// prebuild builds the content of every dropdown the bars' modules open,
// one per loop turn once a bar is up, so a first open builds nothing.
// It runs once per config.
func (r *dropdownRegistry) prebuild() {
	r.mu.Lock()
	if r.prebuilt || r.invoke == nil || !r.presented {
		r.mu.Unlock()
		return
	}
	r.prebuilt = true
	cfg, released := r.cfg, r.released
	r.mu.Unlock()
	names := barDropdowns(cfg, r.builders)
	var step func()
	step = func() {
		r.mu.Lock()
		stale := r.released != released
		r.mu.Unlock()
		if stale {
			return
		}
		if len(names) == 0 {
			r.finishBuild()
			return
		}
		name := names[0]
		names = names[1:]
		r.instance(name, r.builders[name])
		r.invoke(step)
	}
	r.invoke(step)
}

func (r *dropdownRegistry) finishBuild() {
	r.mu.Lock()
	built := r.built
	r.built = nil
	r.mu.Unlock()
	if built != nil {
		built()
	}
}

// barDropdowns are the registered dropdowns a click on one of cfg's bar
// modules opens, each once, in the bars' order.
func barDropdowns(cfg *config.Config, builders map[config.Dropdown]func(ModuleContext) widget.Widget) []config.Dropdown {
	var names []config.Dropdown
	add := func(item config.BarItem) {
		c := moduleBinding(item.Module, cfg)
		for _, a := range [...]config.ClickAction{c.LeftClick, c.RightClick, c.MiddleClick, c.ScrollUp, c.ScrollDown} {
			if _, ok := builders[a.Dropdown]; ok && a.Kind == config.ClickDropdown && !slices.Contains(names, a.Dropdown) {
				names = append(names, a.Dropdown)
			}
		}
	}
	for _, l := range cfg.Bar.Layout {
		layout, ok := barview.LayoutFor(cfg, l.Monitor)
		if !ok {
			continue
		}
		for _, section := range [...][]config.BarItem{layout.Left, layout.Center, layout.Right} {
			for _, item := range section {
				if item.IsGroup() {
					for _, member := range item.Group.Modules {
						add(member)
					}
					continue
				}
				add(item)
			}
		}
	}
	return names
}

// detachHost forgets an unplugged connector's layer and its open
// popover.
func (r *dropdownRegistry) detachHost(connector string) {
	r.mu.Lock()
	delete(r.hosts, connector)
	delete(r.opened, connector)
	delete(r.mon, connector)
	r.forgetAnchorsLocked(connector)
	r.mu.Unlock()
}

// Names lists the registered dropdowns (tests).
func (r *dropdownRegistry) Names() []config.Dropdown {
	names := make([]config.Dropdown, 0, len(r.builders))
	for name := range r.builders {
		names = append(names, name)
	}
	return names
}

// openedBy is what opened a dropdown, which decides whether it opens
// focused and so takes the keyboard (dropdownFocus).
type openedBy uint8

const (
	// openedByAnchor is the anchor's own activation, a click or a key on
	// it: the keyboard when the anchor shows keyboard focus.
	openedByAnchor openedBy = iota
	// openedByKeys is a shortcut or a command: the keyboard.
	openedByKeys
	// openedByRequest is a service asking the user through the content
	// (NetworkManager's secret prompt): only the content's own input
	// takes the keyboard.
	openedByRequest
)

// fromKeyboard reports whether the user drives the dropdown from the
// keyboard.
func (by openedBy) fromKeyboard(anchor widget.Widget) bool {
	switch by {
	case openedByKeys:
		return true
	case openedByRequest:
		return false
	}
	return widget.FocusVisible(anchor)
}

// open shows one dropdown anchored to the module's root widget on the
// connector's host. Re-clicking the same module dismisses; opening
// another while one is up dismisses it and opens the new, so the bar
// never shows two.
func (r *dropdownRegistry) open(connector string, name config.Dropdown, anchor widget.Widget, by openedBy) error {
	_, err := r.popup(connector, name, anchor, by)
	return err
}

// popup is open, returning the popover it opened: nil when it toggled
// the dropdown shut.
func (r *dropdownRegistry) popup(connector string, name config.Dropdown, anchor widget.Widget, by openedBy) (*app.Popover, error) {
	r.mu.Lock()
	host := r.hosts[connector]
	mon := r.mon[connector]
	// A popover that already went away (click-away, Esc) no longer
	// counts as open: the next click opens instead of toggling off.
	if prev := r.opened[connector]; prev.up() {
		delete(r.opened, connector)
		r.mu.Unlock()
		prev.pop.Dismiss()
		if prev.name == name {
			return nil, nil
		}
		r.mu.Lock()
	}
	build, ok := r.builders[name]
	r.mu.Unlock()
	if !ok {
		return nil, fmt.Errorf("dropdown %q is not registered", name)
	}
	if host == nil || r.app == nil {
		return nil, fmt.Errorf("dropdown %q has no host yet", name)
	}
	bound, ok := anchor.(widget.Boundser)
	if !ok {
		return nil, fmt.Errorf("dropdown %q anchor cannot be measured", name)
	}
	// The instance is shown in one popover at a time: open on another
	// output, it moves here.
	r.mu.Lock()
	for other, o := range r.opened {
		if o.name == name && other != connector {
			if o.up() {
				defer o.pop.Close()
			}
			delete(r.opened, other)
		}
	}
	r.mu.Unlock()
	inst, built := r.instance(name, build)
	if !built {
		return nil, fmt.Errorf("dropdown %q has no content", name)
	}
	content, panel := inst.content, inst.panel
	// The panel is clamped to the monitor at every popup.
	if panel != nil && mon.H > 0 {
		panel.clamp(mon.H)
	}
	cfg := dropdownPopover(r.cfg, bound, content, dropdownRoom(name, r.cfg, mon))
	hold := barview.LabelFollows
	if r.cfg.Bar.DropdownFreezeLabel {
		hold = barview.LabelFrozen
	}
	cfg.OnClosed = holdDropdown(anchor, hold, content)
	release, closed := r.holdReveal(connector), cfg.OnClosed
	cfg.OnClosed = func() {
		release()
		if closed != nil {
			closed()
		}
	}
	cfg.Focus = dropdownFocus(content, by.fromKeyboard(anchor))
	rev := dropdownTree(content, r.cfg)
	cfg.Content = rev
	if panel != nil {
		cfg.Resize = panel.resize(name, rev, mon, r.ctx)
	}
	cfg.Exit = dropdownExit(rev, r.cfg.Animations)
	reveal.Show(rev, r.cfg.Animations, config.AnimDropdown)
	pop, err := r.app.OpenPopover(host, cfg)
	if err != nil {
		if cfg.OnClosed != nil {
			cfg.OnClosed()
		}
		return nil, err
	}
	attachContent(content, pop)
	openContent(content)
	r.mu.Lock()
	r.opened[connector] = openDropdown{pop: pop, name: name, anchor: anchor}
	r.mu.Unlock()
	return pop, nil
}

// shown reports whether dropdown name is open on any output.
func (r *dropdownRegistry) shown(name config.Dropdown) bool { //nolint:unparam // named as open and anchor name a dropdown
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, o := range r.opened {
		if o.name == name && o.up() {
			return true
		}
	}
	return false
}

// holds reports whether pop is still the popover open on its output:
// not closed, nor replaced by opening a dropdown again.
func (r *dropdownRegistry) holds(pop *app.Popover) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	_, open := r.connectorOf(pop)
	return open && !pop.Closed()
}

// dismiss closes pop while the registry holds it: one the user closed,
// or replaced by opening a dropdown again, stays as the user left it.
func (r *dropdownRegistry) dismiss(pop *app.Popover) {
	r.mu.Lock()
	connector, open := r.connectorOf(pop)
	if open {
		delete(r.opened, connector)
	}
	r.mu.Unlock()
	if open && !pop.Closed() {
		pop.Dismiss()
	}
}

// connectorOf is the output the registry holds pop open on, false for
// none; r.mu is held.
func (r *dropdownRegistry) connectorOf(pop *app.Popover) (string, bool) {
	for connector, o := range r.opened {
		if o.pop == pop {
			return connector, true
		}
	}
	return "", false
}

// holdDropdown marks anchor while content's dropdown is open, its
// label held as hold says (dropdown-freeze-label), and
// returns what runs as the popover closes: the anchor's hold ends and
// content that acts on each close does; nil when neither.
func holdDropdown(anchor widget.Widget, hold barview.LabelHold, content widget.Widget) func() {
	var release func()
	if a, ok := anchor.(dropdownAnchor); ok {
		release = a.HoldOpen(hold)
	}
	h, hides := content.(dropdownHider)
	if !hides {
		return release
	}
	return func() {
		if release != nil {
			release()
		}
		h.dropdownHidden()
	}
}

// closeAll dismisses every open dropdown, each playing its exit.
func (r *dropdownRegistry) closeAll() {
	r.closeWhere(func(openDropdown) bool { return true })
}

// closeWhere is closeAll for the open dropdowns which holds for.
func (r *dropdownRegistry) closeWhere(which func(openDropdown) bool) {
	r.mu.Lock()
	var closing []*app.Popover
	for connector, o := range r.opened {
		if !which(o) {
			continue
		}
		if o.up() {
			closing = append(closing, o.pop)
		}
		delete(r.opened, connector)
	}
	r.mu.Unlock()
	for _, pop := range closing {
		pop.Dismiss()
	}
}

// dropdownFocus is the widget a dropdown opens focused, which takes the
// keyboard from the focused window: from the keyboard, the content's own
// choice or its first control; from the pointer, only the content's
// choice and only when it is an input, so a click leaves the keys where
// they were and draws no focus ring on a button.
func dropdownFocus(content widget.Widget, fromKeyboard bool) widget.Widget {
	if w := contentFocus(content); w != nil && (fromKeyboard || widget.Editable(w)) {
		return w
	}
	if fromKeyboard {
		return widget.FirstFocusable(content)
	}
	return nil
}

// dropdownPopover declares a dropdown's popover, its card playing its own motion (animations.dropdown)
// rather than the menus': opening away from the bar's edge, clamped to the
// monitor less its margin (room.H, the monitor's height), as wide as its
// configured width at most (room.W, when set),
// closing on a click elsewhere without taking the keyboard from the
// focused window, or with dropdown-autohide off staying open. The width
// caps as well as floors: lys-ui's
// rows fill whatever width they are offered, and a popover offers the
// widest output. A translucent panel (dropdown-opacity) asks the
// compositor to blur the desktop behind it, which its own backdrop-filter
// could not see; where there is no blur the card carries lys-ui's
// blur-unavailable class and rests opaque.
func dropdownPopover(cfg *config.Config, anchor widget.Boundser, content widget.Widget, room widget.Size) app.PopoverConfig {
	pc := app.PopoverConfig{
		Anchor:         anchor,
		Gravity:        app.GravityOf(barview.Edge(cfg.Bar.Location).PopoverSide()),
		Content:        content,
		Gap:            widget.PopoverGap(),
		Dismissal:      app.PopoverSticky,
		BackgroundBlur: cfg.Styling.SurfaceOpacity(cfg.Bar.DropdownOpacity) < 100,
		OwnMotion:      true,
	}
	if cfg.Bar.DropdownAutohide {
		pc.Dismissal = app.PopoverClickAway
	}
	ceiling := dropdownCeiling(room)
	pc.MaxWidth, pc.MaxHeight = ceiling.W, ceiling.H
	return pc
}

// dropdownRoom is the room name's dropdown has on a monitor mon large:
// its configured width, when it has one, and the monitor's height.
func dropdownRoom(name config.Dropdown, cfg *config.Config, mon widget.Size) widget.Size {
	w, _, _ := dropdownDims(name, cfg)
	return widget.Size{W: w, H: mon.H}
}

// dropdownCeiling is the largest a dropdown's popover grows in room, zero
// where nothing caps it: the monitor's height keeps a margin.
func dropdownCeiling(room widget.Size) widget.Size {
	return widget.Size{W: room.W, H: max(0, room.H-panelMonitorMargin)}
}

// dropdownExit runs whatever closes the popover: the card plays its
// exit, then the popover goes.
func dropdownExit(rev *widget.Revealer, anims config.AnimationsConfig) func(done func()) {
	return func(done func()) { reveal.Hide(rev, anims, config.AnimDropdown, done) }
}

// dropdownGenieEdge is the edge a genie collapses toward: the bar's.
func dropdownGenieEdge(location config.Location) widget.Edge {
	switch location {
	case config.LocationBottom:
		return widget.EdgeBottom
	case config.LocationLeft:
		return widget.EdgeLeft
	case config.LocationRight:
		return widget.EdgeRight
	}
	return widget.EdgeTop
}

// setConfig hands dropdowns opened from now on a new snapshot, for a
// reload that leaves the bars standing.
func (r *dropdownRegistry) setConfig(cfg *config.Config) {
	r.mu.Lock()
	ctx := r.ctx
	r.mu.Unlock()
	ctx.Config = cfg
	r.reconfigure(ctx)
}

// dropdownTree is the popover's tree around content: lys-ui's popover
// card in the dropdown's color, inside the revealer it enters and
// leaves through, so the card's fill, border and shadow move with its
// content. The theme reaches the card through the bar button it opens
// from: lys-ui styles a popover as a child of its anchor, as GTK's
// popover CSS node is, so it inherits the bar window's fonts and :root
// variables. The card is its content's size (a sized dropdown's
// panelBox); the popover's gap and shadow gutter keep it off the bar
// and the surface edges.
func dropdownTree(content widget.Widget, cfg *config.Config) *widget.Revealer {
	rev := widget.NewRevealer(popoverCard(content, cfg.Bar.DropdownShadow))
	rev.SetFadeFrom(reveal.FadeFrom)
	rev.SetGenieEdge(dropdownGenieEdge(cfg.Bar.Location))
	reveal.Reserve(rev, cfg.Animations, config.AnimDropdown)
	return rev
}
