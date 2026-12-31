package bar

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/colors"
	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/shell/barview"
	"github.com/stubbedev/lys/desktop/shell/reveal"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/lib/logtest"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/third_party/wayland/wl"
	"github.com/stubbedev/lys/ui/anim"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/widget"
)

var _ = render.Color(0)

func TestDropdownBuildersCoverRegistryNames(t *testing.T) {
	cfg := config.Defaults()
	ctx := newTestContext(t, cfg)
	r := newDropdownRegistry(nil, ctx, ctx.Style)
	// Every name the click-action parser accepts as dropdown:<name> has
	// a builder that produces a tree.
	for _, name := range r.Names() {
		if build, ok := r.builders[name]; !ok || build == nil {
			t.Errorf("dropdown %q registered without a builder", name)
			continue
		}
		if got := r.builders[name](ctx); got == nil {
			t.Errorf("dropdown %q built nil content", name)
		}
	}
	// The names the shell's own defaults reference are present.
	for _, name := range []config.Dropdown{config.DropdownCalendar, config.DropdownBattery, config.DropdownAudio, config.DropdownWeather, config.DropdownNotification} {
		if _, ok := r.builders[name]; !ok {
			t.Errorf("default-referenced dropdown %q missing", name)
		}
	}
	// Power is a menu overlay, not a dropdown.
	if _, ok := r.builders["power"]; ok {
		t.Error("a power dropdown is registered")
	}
}

// A dropdown's card reserves room for every transition it plays, its
// exit included before the exit starts: under a lift exit its reach
// grows past its shadow by the lift's growth on every side, and with a
// fade exit, which never grows, or none, the default, it is the shadow
// alone.
func TestADropdownReservesRoomForItsExit(t *testing.T) {
	network := dropdownFixtures()[slices.IndexFunc(dropdownFixtures(), func(f dropdownFixture) bool { return f.name == "network" })]
	reach := func(exit config.AnimationType, moving bool) (render.Insets, int) {
		ctx := fixtureContext(t)
		if moving {
			ctx.Config.Animations.Dropdown = movingDropdowns().Animations.Dropdown
		}
		ctx.Config.Animations.Exit = &exit
		_, _, h, root := paintPreview(ctx, network.build(t, &ctx), network.dropdown)
		return widget.PaintReach(root), h
	}
	faded, h := reach(config.AnimationFade, true)
	if faded.Bottom == 0 || faded.Bottom <= faded.Top {
		t.Errorf("a fading dropdown reserves %+v, want its shadow, offset down", faded)
	}
	if still, _ := reach(config.AnimationLift, false); still != faded {
		t.Errorf("a dropdown without motion reserves %+v, want its shadow %+v", still, faded)
	}
	lifted, _ := reach(config.AnimationLift, true)
	growth := int((widget.LiftScale - 1) / 2 * float64(h))
	if lifted.Top < faded.Top+growth || lifted.Bottom < faded.Bottom+growth {
		t.Errorf("a lifting dropdown %dpx tall reserves %+v, want its shadow %+v grown by the %dpx its lift adds", h, lifted, faded, growth)
	}
}

func TestDropdownOpenWithoutHostErrors(t *testing.T) {
	cfg := config.Defaults()
	ctx := newTestContext(t, cfg)
	r := newDropdownRegistry(nil, ctx, ctx.Style)
	// No host attached and no app: the open is an error, not a panic,
	// and the click path logs it.
	anchor := widget.NewLabel(widget.TextFace{Font: ctx.Font, Px: 12}, "anchor", 0xFF000000)
	if err := r.open("DP-1", config.DropdownCalendar, anchor, openedByAnchor); err == nil {
		t.Fatal("hostless open: want an error")
	}
	// An unknown dropdown name errors too.
	r.attachHost("DP-1", fakeHost{}, widget.Size{W: 1600, H: 1000})
	if err := r.open("DP-1", "nope", anchor, openedByAnchor); err == nil {
		t.Fatal("unknown dropdown: want an error")
	}
}

func TestDropdownToggleSemantics(t *testing.T) {
	// The re-click dismiss path runs before any host lookup: with the
	// popover open, the second click dismisses instead of re-opening.
	cfg := config.Defaults()
	ctx := newTestContext(t, cfg)
	r := newDropdownRegistry(nil, ctx, ctx.Style)
	// Without an app the popover was never opened, so opened stays
	// empty; exercise the map bookkeeping directly.
	r.mu.Lock()
	r.opened["DP-1"] = openDropdown{}
	r.mu.Unlock()
	// nil popover: the toggle branch does not fire (nil != non-nil).
	anchor := widget.NewLabel(widget.TextFace{Font: ctx.Font, Px: 12}, "anchor", 0xFF000000)
	if err := r.open("DP-1", config.DropdownCalendar, anchor, openedByAnchor); err == nil {
		t.Fatal("hostless open: want an error")
	}
}

// fakeHost satisfies app.Host for the registry's host lookups.
type fakeHost struct{}

func (fakeHost) EnsureUsable() error      { return nil }
func (fakeHost) Closed() bool             { return false }
func (fakeHost) Size() (int, int)         { return 800, 32 }
func (fakeHost) HostSurface() *wl.Surface { return nil }

// Dropdown builders get the full style even when the bar's modules run
// with fg left to the stylesheet (zero): a popover has no stylesheet, so
// a zero fg would paint every default-colored dropdown label
// transparent.
func TestDropdownBuildersGetTheFullStyle(t *testing.T) {
	cfg := config.Defaults()
	ctx := newTestContext(t, cfg)
	full := computeStyle(cfg, colors.Default())
	r := newDropdownRegistry(nil, ctx, &full)
	if r.ctx.Style.fg == 0 || r.ctx.Style != &full {
		t.Fatalf("builders see fg %08x, want the full style's %08x", uint32(r.ctx.Style.fg), uint32(full.fg))
	}
	v := openView(t, r.ctx, calendarDropdown).(*calendarView)
	if v.hours == nil {
		t.Fatal("no hours label")
	}
	if ctx.Style.fg != 0 {
		t.Error("the module context's style was changed")
	}
}

func TestDropdownGravityOpensAwayFromTheEdge(t *testing.T) {
	for loc, want := range map[config.Location]app.Gravity{
		config.LocationTop: app.GravityBottom, config.LocationBottom: app.GravityTop,
		config.LocationLeft: app.GravityRight, config.LocationRight: app.GravityLeft,
	} {
		cfg := config.Defaults()
		cfg.Bar.Location = loc
		anchor := widget.NewBox(widget.Row, 0, 0)
		if got := dropdownPopover(cfg, anchor, anchor, widget.Size{}).Gravity; got != want {
			t.Errorf("a %s bar's dropdown opens toward %v, want %v", loc, got, want)
		}
	}
}

// fakePopover records what dropdown content asked of its popover.
type fakePopover struct {
	dismissed int
	focused   widget.Widget
	// refuse fails every SetFocus, as a popover already gone.
	refuse error
}

func (f *fakePopover) Dismiss() { f.dismissed++ }

func (f *fakePopover) SetFocus(w widget.Widget) error {
	if f.refuse != nil {
		return f.refuse
	}
	f.focused = w
	return nil
}

// A focus asked before the popover opens lands once it attaches; one
// the popover refuses is logged with its reason, not dropped silently.
func TestPopoverHookFocusesOnAttachAndLogsARefusal(t *testing.T) {
	entry := widget.NewBox(widget.Column, 0, 0)
	var hook popoverHook
	hook.focus(entry)
	pop := &fakePopover{}
	hook.attachPopover(pop)
	if pop.focused != entry {
		t.Errorf("the pending focus landed on %v, want the entry", pop.focused)
	}
	buf := logtest.Capture(t)
	hook.attachPopover(&fakePopover{refuse: widget.ErrNotInTree})
	hook.focus(entry)
	if got := buf.String(); !strings.Contains(got, "cannot focus") || !strings.Contains(got, widget.ErrNotInTree.Error()) {
		t.Errorf("a refused focus logged %q, want its reason", got)
	}
}

// A focus asked while the popover it went to is closed waits for the
// next one, so a form shown while the dropdown is shut still takes the
// keyboard as it reopens; nil drops a waiting focus.
func TestPopoverHookKeepsAFocusForTheNextPopover(t *testing.T) {
	entry := widget.NewBox(widget.Column, 0, 0)
	var hook popoverHook
	hook.attachPopover(&fakePopover{refuse: fmt.Errorf("gone: %w", app.ErrClosed)})
	buf := logtest.Capture(t)
	hook.focus(entry)
	if got := buf.String(); got != "" {
		t.Errorf("a focus kept for the next popover logged %q", got)
	}
	next := &fakePopover{}
	hook.attachPopover(next)
	if next.focused != entry {
		t.Errorf("the next popover opened focused on %v, want the kept focus", next.focused)
	}

	hook.attachPopover(&fakePopover{refuse: app.ErrClosed})
	hook.focus(entry)
	hook.focus(nil)
	last := &fakePopover{focused: entry}
	hook.attachPopover(last)
	if last.focused != entry {
		t.Errorf("a dropped focus still moved the next popover's focus to %v", last.focused)
	}
}

func TestDropdownScrollIsVerticalOnly(t *testing.T) {
	s := dropdownScroll(widget.NewBox(widget.Column, 0, 0), "picker-body")
	if !s.VerticalOnly || !s.HasClass("picker-body") {
		t.Error("a dropdown scroll must scroll vertically only, with its class")
	}
	if bare := dropdownScroll(widget.NewBox(widget.Column, 0, 0), ""); len(bare.Classes()) != 0 {
		t.Errorf("an empty class was added: %v", bare.Classes())
	}
}

// movingDropdowns is the defaults with dropdowns the user gave a duration
// each way.
func movingDropdowns() *config.Config {
	cfg := config.Defaults()
	enter, exit := cfg.Animations.Duration, cfg.Animations.Duration
	cfg.Animations.Dropdown.EnterDuration, cfg.Animations.Dropdown.ExitDuration = &enter, &exit
	return cfg
}

// TestDropdownDismissPlaysTheExit pins the exit: whatever closes it,
// the popover stays through the card's exit and goes
// when that lands; by default, and with animations off, it is at rest as
// it opens and gone as it closes.
func TestDropdownDismissPlaysTheExit(t *testing.T) {
	anims := movingDropdowns().Animations
	rev := widget.NewRevealer(widget.NewBox(widget.Row, 0, 0))
	reveal.Show(rev, anims, config.AnimDropdown)
	rev.Finish()
	done := 0
	dropdownExit(rev, anims)(func() { done++ })
	if done != 0 || rev.Revealed() {
		t.Fatalf("mid-exit: %d dones, revealed %v", done, rev.Revealed())
	}
	rev.Finish()
	if done != 1 {
		t.Errorf("after the exit: %d dones, want 1", done)
	}

	anims.Enabled = false
	for name, anims := range map[string]config.AnimationsConfig{"by default": config.DefaultsAnimations(), "animations off": anims} {
		rev = widget.NewRevealer(widget.NewBox(widget.Row, 0, 0))
		reveal.Show(rev, anims, config.AnimDropdown)
		if got := rev.Progress(); got != 1 {
			t.Errorf("%s: a dropdown opens at %v, want at rest", name, got)
		}
		done = 0
		dropdownExit(rev, anims)(func() { done++ })
		if done != 1 {
			t.Errorf("%s: %d dones, want 1 at once", name, done)
		}
	}
}

func TestDropdownGenieEdgeIsTheBars(t *testing.T) {
	for loc, want := range map[config.Location]widget.Edge{
		config.LocationTop: widget.EdgeTop, config.LocationBottom: widget.EdgeBottom,
		config.LocationLeft: widget.EdgeLeft, config.LocationRight: widget.EdgeRight,
	} {
		if got := dropdownGenieEdge(loc); got != want {
			t.Errorf("%s: %v, want %v", loc, got, want)
		}
	}
}

// What moves inside a dropdown runs for the configured
// interaction-duration-ms, and not at all with animations off.
func TestDropdownTransitionsFollowInteractionDuration(t *testing.T) {
	stack := func(set func(*widget.Stack, *config.Config)) func(*config.Config) (widget.Widget, func(), func() bool) {
		return func(cfg *config.Config) (widget.Widget, func(), func() bool) {
			s := widget.NewStack()
			set(s, cfg)
			s.Add("a", widget.NewBox(widget.Row, 0, 0))
			s.Add("b", widget.NewBox(widget.Row, 0, 0))
			return s, func() { s.Show("b") }, s.Switching
		}
	}
	for name, build := range map[string]func(*config.Config) (widget.Widget, func(), func() bool){
		"a page switch": stack(pageSlide),
		"a hover swap":  stack(crossfade),
		"a fold": func(cfg *config.Config) (widget.Widget, func(), func() bool) {
			fold := widget.NewRevealer(widget.NewSpacer(10, 10))
			slideOpen(fold, cfg)
			return fold, func() { fold.SetRevealed(true) }, func() bool { return fold.Progress() < 1 }
		},
	} {
		t.Run(name, func(t *testing.T) {
			for _, enabled := range []bool{true, false} {
				cfg := config.Defaults()
				cfg.Animations.Enabled, cfg.Animations.InteractionDuration = enabled, 80
				now := time.Unix(0, 0)
				clock := anim.NewClock(func() time.Time { return now })
				w, move, moving := build(cfg)
				t.Cleanup(widget.Host(w, clock))
				move()
				if moving() != enabled {
					t.Errorf("animations enabled %v: it moves: %v", enabled, moving())
				}
				now = now.Add(79 * time.Millisecond)
				clock.Tick(now)
				if moving() != enabled {
					t.Errorf("animations enabled %v: it moves short of interaction-duration-ms: %v", enabled, moving())
				}
				now = now.Add(time.Millisecond)
				clock.Tick(now)
				if moving() {
					t.Errorf("animations enabled %v: it moves past interaction-duration-ms", enabled)
				}
			}
		})
	}
}

// movingParts names the stacks and folds of a dropdown's content, hidden
// pages included, that take time to change.
func movingParts(content widget.Widget) (moving []string) {
	walkPages(content, func(w widget.Widget) {
		switch part := w.(type) {
		case *widget.Stack:
			for _, page := range part.Order() {
				if page == part.Visible() {
					continue
				}
				if part.Show(page); part.Switching() {
					moving = append(moving, fmt.Sprintf("stack %v", part.Order()))
				}
				return
			}
		case *widget.Revealer:
			if part.Animates() {
				moving = append(moving, "fold")
			}
		}
	})
	return moving
}

// With animations off nothing inside any dropdown moves; with them on the
// pages, rows and folds of those that have them do.
func TestNoDropdownMovesInsideWithAnimationsOff(t *testing.T) {
	moves := map[string]string{
		"network": "stack [idle actions]", "network-vpn-edit": "stack [" + netPageBrowse + " " + netPageEdit + "]",
		"bluetooth": "stack [" + btSlotStatus + " " + btSlotActions + "]", "weather": "stack [loading error loaded]",
		"treeman": "fold", "treeman-detail": "stack [state actions]", "mail": "fold",
	}
	for _, f := range dropdownFixtures() {
		t.Run(f.name, func(t *testing.T) {
			for _, enabled := range []bool{true, false} {
				ctx := fixtureContext(t)
				ctx.Config.Animations.Enabled = enabled
				content := f.build(t, &ctx)
				moving := onLoopOf(ctx, func() []string { return movingParts(content) })
				if want, ok := moves[f.name]; enabled && ok && !slices.Contains(moving, want) {
					t.Errorf("%q moves with animations on, want %s among them", moving, want)
				}
				if !enabled && len(moving) > 0 {
					t.Errorf("%q still moves with animations off", moving)
				}
			}
		})
	}
}

// countingContent is dropdown content that counts its builds and its
// releases.
type countingContent struct {
	*widget.Box
	closed, opened int
}

func (c *countingContent) dropdownClosed() { c.closed++ }
func (c *countingContent) dropdownOpened() { c.opened++ }

// Instances are built once and reused (the DropdownInstance cache):
// state survives a close; a config change releases them, stopping what
// they follow, and the next open builds afresh.
func TestDropdownInstancesAreCachedUntilReleased(t *testing.T) {
	cfg := config.Defaults()
	ctx := newTestContext(t, cfg)
	r := newDropdownRegistry(nil, ctx, ctx.Style)
	var built []*countingContent
	build := func(ModuleContext) widget.Widget {
		c := &countingContent{Box: widget.NewBox(widget.Column, 0, 0)}
		built = append(built, c)
		return c
	}
	first := builtDropdown(t, r, "custom", build)
	if again := builtDropdown(t, r, "custom", build); again != first || len(built) != 1 {
		t.Fatalf("second open built %d instances, want the first reused", len(built))
	}
	if built[0].closed != 0 {
		t.Error("a cached instance was released while cached")
	}
	moved := config.Defaults()
	moved.Bar.Location = config.LocationBottom
	reloadBars(r, moved)
	if built[0].closed != 1 {
		t.Errorf("released %d times on a config change, want once", built[0].closed)
	}
	if fresh := builtDropdown(t, r, "custom", build); fresh == first || len(built) != 2 {
		t.Error("after the release the old instance came back")
	}
	// A sized dropdown caches its panel, which forwards both hooks.
	panel := builtDropdown(t, r, config.DropdownCalendar, calendarDropdown)
	if panel.panel == nil || panel.content != widget.Widget(panel.panel) {
		t.Fatalf("calendar instance = %+v, want the sized panel", panel)
	}
	if builtDropdown(t, r, config.DropdownCalendar, calendarDropdown) != panel {
		t.Error("the calendar panel was rebuilt")
	}
	inner := &countingContent{Box: widget.NewBox(widget.Column, 0, 0)}
	p := newPanelBox(inner, 0, 0)
	p.dropdownOpened()
	p.dropdownClosed()
	if inner.opened != 1 || inner.closed != 1 {
		t.Errorf("panel forwarded opened %d closed %d, want 1 each", inner.opened, inner.closed)
	}
}

// Stacks sized to their visible page tween the card through a switch;
// homogeneous ones have nothing to tween.
func TestDropdownInstanceStacksInterpolate(t *testing.T) {
	cfg := config.Defaults()
	ctx := newTestContext(t, cfg)
	r := newDropdownRegistry(nil, ctx, ctx.Style)
	t.Cleanup(r.release)
	sized, fixed := widget.NewStack(), widget.NewStack()
	sized.SetHomogeneous(false)
	builtDropdown(t, r, "custom", func(ModuleContext) widget.Widget {
		return widget.NewBox(widget.Column, 0, 0).Append(sized, false).Append(fixed, false)
	})
	if !sized.InterpolateSize() {
		t.Error("a page-sized stack does not tween the card")
	}
	if fixed.InterpolateSize() {
		t.Error("a homogeneous stack was set to interpolate")
	}
	// The network editor's stack is one of them.
	v := builtDropdown(t, r, config.DropdownNetwork, func(c ModuleContext) widget.Widget { return newNetworkView(c, netDeps{}) })
	if v.panel == nil || !v.panel.child.(*networkView).body.InterpolateSize() {
		t.Error("the network pages do not tween")
	}
}

// dropdown-autohide off opens a popover a click elsewhere leaves open.
func TestDropdownPopoverFollowsAutohide(t *testing.T) {
	cfg := config.Defaults()
	anchor := widget.NewBox(widget.Row, 0, 0)
	if pc := dropdownPopover(cfg, anchor, anchor, widget.Size{H: 1000}); pc.Dismissal != app.PopoverClickAway || pc.MaxHeight != 900 {
		t.Errorf("autohide on: %+v, want a click-away popover capped at 900", pc)
	}
	cfg.Bar.DropdownAutohide = false
	if pc := dropdownPopover(cfg, anchor, anchor, widget.Size{}); pc.Dismissal != app.PopoverSticky || pc.MaxHeight != 0 {
		t.Errorf("autohide off: %+v, want a sticky popover", pc)
	}
}

// A sized dropdown's popover caps at its configured width, so lys-ui's
// fill-width rows take the dropdown's width instead of the output's; an
// unsized one keeps the default ceiling.
func TestDropdownPopoverCapsAtItsWidth(t *testing.T) {
	cfg := config.Defaults()
	anchor := widget.NewBox(widget.Row, 0, 0)
	w, _, _ := dropdownDims(config.DropdownMail, cfg)
	if pc := dropdownPopover(cfg, anchor, anchor, widget.Size{W: w, H: 1000}); pc.MaxWidth != w || w <= 0 {
		t.Errorf("mail popover max width = %d, want its %d width", pc.MaxWidth, w)
	}
	if pc := dropdownPopover(cfg, anchor, anchor, widget.Size{H: 1000}); pc.MaxWidth != 0 {
		t.Errorf("an unsized popover caps at %d, want the default ceiling", pc.MaxWidth)
	}
}

// The popover tree takes the theme from the bar it is anchored to: a
// panel's labels resolve their ink through the bar theme's variables,
// the title in the palette's text color; with the sheet lower in the
// tree they resolved nothing and painted transparent.
func TestDropdownTreeStylesThePanelText(t *testing.T) {
	cfg := config.Defaults()
	cfg.Bar.DropdownOpacity = 100
	ctx := styledContext(t, cfg)
	full := computeStyle(cfg, ctx.Style.palette)
	ctx.Style = &full
	bar := widget.NewBox(widget.Row, 0, 0)
	ctx.Theme.Attach(bar)
	anchor := widget.NewBox(widget.Row, 0, 0)
	bar.Append(anchor, false)
	widget.SizeWithin(bar, widget.Size{W: 600, H: 40})
	bar.Arrange(render.Rect{W: 600, H: 40})
	content := openView(t, ctx, calendarDropdown)
	root := onLoopOf(ctx, func() *widget.Revealer {
		root := dropdownTree(content, cfg)
		widget.SetStyleAnchor(root, anchor)
		widget.SizeWithin(root, widget.Size{W: 600, H: 900})
		root.Arrange(render.Rect{W: 600, H: 900})
		return root
	})
	labels := treetest.All[*widget.Label](root)
	if len(labels) == 0 {
		t.Fatal("no labels in the panel")
	}
	for _, l := range labels {
		c := widget.CascadeColor(l)
		if c.A() == 0 {
			t.Errorf("label %q has no ink from the bar's theme", l.Text())
		}
		if want := ctx.Theme.RenderPalette().Fg; l.Text() == "Calendar" && c != want {
			t.Errorf("the title has ink %#x, want the bar theme's %#x", uint32(c), uint32(want))
		}
	}
	// The popover card paints the dropdown surface: popover.dropdown
	// takes the palette's dropdown color over lys-ui's popover fill.
	var card widget.Widget
	treetest.Walk(root, func(w widget.Widget) {
		if card == nil && widget.HasClass(w, "dropdown") && widget.HasClass(w, "shadow") {
			card = w
		}
	})
	if card == nil {
		t.Fatal("no popover card in the tree")
	}
	if got, want := widget.StyleBackground(card), ctx.Theme.RenderPalette().Surface; got != want {
		t.Errorf("the popover card paints %#x, want the dropdown surface %#x", uint32(got), uint32(want))
	}
}

// A dropdown's scroll packs short content at its top, as the GTK
// viewport does; the bluetooth sections sat mid-panel before.
func TestDropdownScrollPacksShortContentAtTheTop(t *testing.T) {
	col := widget.NewBox(widget.Column, 0, 0)
	first := widget.NewSpacer(10, 20)
	col.Append(first, false)
	s := dropdownScroll(col, "")
	widget.SizeWithin(s, widget.Size{W: 300, H: 400})
	s.Arrange(render.Rect{W: 300, H: 400})
	if y := first.Bounds().Y; y > 2 {
		t.Errorf("the first child sits at y=%d, want the top", y)
	}
}

// hidingContent counts the closes of its popover.
type hidingContent struct {
	*widget.Box
	hidden int
}

func (h *hidingContent) dropdownHidden() { h.hidden++ }

// A dropdown holds its bar button open until its popover closes, and
// the close reaches content that acts on each close, through a sized
// panel too. An anchor that is no bar button holds nothing, and with
// neither there is nothing to run.
func TestHoldDropdown(t *testing.T) {
	ctx := newTestContext(t, config.Defaults())
	btn := newBarButton(ctx, nil, "12:30")
	content := &hidingContent{Box: widget.NewBox(widget.Column, 0, 0)}
	closed := holdDropdown(btn, barview.LabelFrozen, content)
	if !btn.HasState(widget.StateChecked) || !btn.Frozen() {
		t.Error("an open dropdown leaves its button unchecked or its label live")
	}
	closed()
	if btn.HasState(widget.StateChecked) || btn.Frozen() || content.hidden != 1 {
		t.Errorf("closed: checked %v, frozen %v, content hidden %d", btn.HasState(widget.StateChecked), btn.Frozen(), content.hidden)
	}
	plain := widget.NewBox(widget.Column, 0, 0)
	holdDropdown(plain, barview.LabelFrozen, newPanelBox(content, 0, 0))()
	if content.hidden != 2 || plain.HasState(widget.StateChecked) {
		t.Errorf("through a panel: hidden %d, plain anchor checked %v", content.hidden, plain.HasState(widget.StateChecked))
	}
	if holdDropdown(plain, barview.LabelFrozen, plain) != nil {
		t.Error("nothing to run is not nil")
	}
}

// A tray menu and a bar dropdown open at lys-ui's popover gap from
// their button.
func TestPopoverGaps(t *testing.T) {
	anchor := widget.NewBox(widget.Row, 0, 0)
	closed := 0
	tray := trayMenuConfig(anchor, testFont(t), 14, nil, func() { closed++ })
	if tray.Gap != widget.PopoverGap() || tray.Anchor != widget.Boundser(anchor) {
		t.Errorf("tray menu gap %d, want %d from its button", tray.Gap, widget.PopoverGap())
	}
	tray.OnClosed()
	if closed != 1 {
		t.Error("the tray menu's OnClosed is not the one given")
	}
	if pc := dropdownPopover(config.Defaults(), anchor, anchor, widget.Size{H: 1000}); pc.Gap != widget.PopoverGap() {
		t.Errorf("dropdown gap %d, want %d from its button", pc.Gap, widget.PopoverGap())
	}
}

// A translucent panel asks for the compositor's blur; a panel at full
// opacity has nothing to show through and pays nothing.
func TestDropdownPopoverAsksForBlurWhenTranslucent(t *testing.T) {
	anchor := widget.NewBox(widget.Column, 0, 0)
	cfg := config.Defaults()
	if !dropdownPopover(cfg, anchor, anchor, widget.Size{H: 1000}).BackgroundBlur {
		t.Error("the default translucent panel does not ask for blur")
	}
	cfg.Bar.DropdownOpacity = 100
	if dropdownPopover(cfg, anchor, anchor, widget.Size{H: 1000}).BackgroundBlur {
		t.Error("an opaque panel asks for blur")
	}
}

// A dropdown fading in shows from the shared start opacity, readable
// from its first frame; a slide still enters from hidden, and the exit
// still fades all the way out.
func TestDropdownFadesInFromAReadableOpacity(t *testing.T) {
	cfg := movingDropdowns()
	rev := dropdownTree(widget.NewBox(widget.Row, 0, 0), cfg)
	reveal.Show(rev, cfg.Animations, config.AnimDropdown)
	if got := rev.Progress(); got != reveal.FadeFrom {
		t.Errorf("the dropdown fade starts at %v, want %v", got, reveal.FadeFrom)
	}
	rev.Finish()
	dropdownExit(rev, cfg.Animations)(nil)
	rev.Finish()
	if got := rev.Progress(); got != 0 {
		t.Errorf("the exit lands at %v, want hidden", got)
	}

	enter := config.AnimationSlideDown
	cfg.Animations.Dropdown.Enter = &enter
	rev = dropdownTree(widget.NewBox(widget.Row, 0, 0), cfg)
	reveal.Show(rev, cfg.Animations, config.AnimDropdown)
	if got := rev.Progress(); got != 0 {
		t.Errorf("a sliding dropdown starts at %v, want hidden", got)
	}
}

type focusingContent struct {
	*widget.Box
	choice widget.Widget
}

func (c focusingContent) dropdownFocus() widget.Widget { return c.choice }

// A dropdown opened with the pointer focuses only an input its content
// asks for, so a click leaves the keys with the focused window; opened
// from the keyboard it focuses the content's choice or its first control.
func TestADropdownOpensFocusedOnlyOnAnInputUnlessOpenedFromTheKeyboard(t *testing.T) {
	entry := widget.NewEntry(widget.TextFace{Font: testFont(t), Px: 12}, 0)
	button := widget.NewButton(widget.NewSpacer(60, 30), 0, 0)
	withButton := widget.NewBox(widget.Column, 0, 0)
	withButton.Append(button, false)

	if got := dropdownFocus(focusingContent{Box: widget.NewBox(widget.Column, 0, 0), choice: entry}, false); got != entry {
		t.Errorf("a pointer-opened dropdown asking for its entry focuses %v, want the entry", got)
	}
	if got := dropdownFocus(focusingContent{Box: withButton, choice: button}, false); got != nil {
		t.Errorf("a pointer-opened dropdown asking for a button focuses %v, want nothing", got)
	}
	if got := dropdownFocus(withButton, false); got != nil {
		t.Errorf("a pointer-opened dropdown with no choice focuses %v, want nothing", got)
	}
	if got := dropdownFocus(focusingContent{Box: withButton, choice: button}, true); got != button {
		t.Errorf("a keyboard-opened dropdown asking for a button focuses %v, want the button", got)
	}
	if got := dropdownFocus(withButton, true); got != button {
		t.Errorf("a keyboard-opened dropdown with no choice focuses %v, want its first control", got)
	}
}

// builtDropdown is name's dropdown in r, built with build on first use.
func builtDropdown(t *testing.T, r *dropdownRegistry, name config.Dropdown, build func(ModuleContext) widget.Widget) dropdownInstance {
	t.Helper()
	inst, ok := r.instance(name, build)
	if !ok {
		t.Fatalf("the %s dropdown built nothing", name)
	}
	return inst
}

func TestADropdownWhoseBuilderBuildsNothingIsNotKept(t *testing.T) {
	cfg := config.Defaults()
	ctx := newTestContext(t, cfg)
	r := newDropdownRegistry(nil, ctx, ctx.Style)
	if inst, ok := r.instance("custom", func(ModuleContext) widget.Widget { return nil }); ok || inst != (dropdownInstance{}) {
		t.Errorf("a builder of nothing gave %+v, %v; want no dropdown", inst, ok)
	}
	if _, kept := r.instances["custom"]; kept {
		t.Error("a dropdown built of nothing was kept")
	}
	if inst := builtDropdown(t, r, "custom", func(ModuleContext) widget.Widget { return widget.NewBox(widget.Column, 0, 0) }); inst.panel != nil {
		t.Error("an unsized dropdown sits in a panel")
	}
}
