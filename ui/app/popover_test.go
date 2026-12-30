package app

import (
	"errors"
	"math"
	"strings"
	"testing"
	"time"

	"golang.org/x/image/font/gofont/goregular"

	"github.com/stubbedev/lys/lib/evdev"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/third_party/wayland/wl"
	"github.com/stubbedev/lys/lib/third_party/wayland/xdg"
	"github.com/stubbedev/lys/lib/wlr"
	"github.com/stubbedev/lys/ui/anim"
	"github.com/stubbedev/lys/ui/internal/layersurface"
	"github.com/stubbedev/lys/ui/internal/surfx"
	"github.com/stubbedev/lys/ui/internal/window"
	"github.com/stubbedev/lys/ui/internal/wlsession"
	"github.com/stubbedev/lys/ui/widget"
)

// fakePopoverHost is a wire-free Host for registry tests.
type fakePopoverHost struct {
	id   int
	surf wl.Surface
}

func (f *fakePopoverHost) EnsureUsable() error      { return nil }
func (f *fakePopoverHost) Closed() bool             { return false }
func (f *fakePopoverHost) Size() (int, int)         { return 400, 300 }
func (f *fakePopoverHost) HostSurface() *wl.Surface { return &f.surf }

// A popover reserves room for every frame of the motion around its
// card - the transitions a Revealer around the card plays, its exit
// reserved before it starts, and the popover's own enter and exit - so
// an exit that grows past the resting card never meets the surface's
// edge; a card that only fades reserves its shadow alone.
func TestAPopoverReservesRoomForItsMotion(t *testing.T) {
	size := widget.Size{W: 300, H: 600}
	lift := int(math.Ceil((widget.LiftScale - 1) / 2 * float64(size.H)))
	var motion surfx.Profile
	owned := func(reserved ...widget.RevealTransition) PopoverConfig {
		rev := widget.NewRevealer(widget.NewSpacer(size.W, size.H))
		rev.ReserveTransitions(reserved...)
		return PopoverConfig{Content: rev, OwnMotion: true}
	}
	if got := popoverGutter(&motion, owned(widget.RevealFade), size); got >= lift {
		t.Errorf("a fading card reserves %d, want less than the %d a lift needs", got, lift)
	}
	if got := popoverGutter(&motion, owned(widget.RevealFade, widget.RevealLift), size); got < lift {
		t.Errorf("a card reserving a lift exit reserves %d, want at least %d", got, lift)
	}
	menu := PopoverConfig{Content: widget.NewSpacer(size.W, size.H)}
	if got := popoverGutter(&motion, menu, size); got >= lift {
		t.Errorf("a growing popover reserves %d, want less than the %d a lift needs", got, lift)
	}
	motion.SetStyle(surfx.KindMenu, surfx.Style{Exit: surfx.Spec{Duration: time.Second, Visual: anim.VisualLift}})
	if got := popoverGutter(&motion, menu, size); got < lift {
		t.Errorf("a popover lifting away reserves %d, want at least %d", got, lift)
	}
}

// A joined card meets its anchor's edge on whichever side it opens, at
// most seamOverlap over it: exactly on it at a whole scale, and at any
// other without a device pixel between the two surfaces, each rounded to
// the output by itself.
func TestAJoinedCardLeavesNoPixelToItsAnchor(t *testing.T) {
	for _, frac := range []uint32{90, 108, 120, 132, 150, 160, 180, 204, 210, 240, 300, 360} {
		overlap := seamOverlap(frac)
		if whole := frac%render.FractionalDenom == 0; (overlap == 0) != whole {
			t.Errorf("scale %d/120: cards overlap by %d, want an overlap: %v", frac, overlap, !whole)
		}
		device := func(v int) int { return int(math.Floor(float64(v)*float64(frac)/render.FractionalDenom + 0.5)) }
		const gutter = 23
		for at := range 40 {
			for w := 80; w < 100; w++ {
				parent := render.Rect{X: 31, W: w, H: 20}
				size, card := widget.Size{W: 70, H: 50}, render.Rect{X: 11, W: 56, H: 50}
				anchor := joinedAnchor(parent, size, card, overlap)

				sub := at + anchor.X + anchor.W + card.X
				if got := at + parent.X + parent.W - sub; got != overlap {
					t.Fatalf("scale %d/120: opened right the card reaches %d over its anchor, want %d", frac, got, overlap)
				}
				if got := at + anchor.X - size.W + card.X + card.W - (at + parent.X); got != overlap {
					t.Fatalf("scale %d/120: opened left the card reaches %d over its anchor, want %d", frac, got, overlap)
				}
				edge := device(at) + device(parent.X+parent.W)
				start := device(sub-gutter) + device(gutter)
				if gap := start - edge; gap > 0 || gap < -3*overlap*int(frac)/render.FractionalDenom {
					t.Fatalf("scale %d/120: a parent at %d, %d wide, ends at pixel %d and its submenu starts at %d", frac, at, w, edge, start)
				}
			}
		}
	}
}

// TestPopoverRegistry pins the re-anchor rule: opening a second
// popover on the same host closes the first; a different host is
// unaffected.
func TestPopoverRegistry(t *testing.T) {
	var reg popoverRegistry
	h1 := &fakePopoverHost{id: 1}

	h2 := &fakePopoverHost{id: 2}

	p1 := &Popover{}
	if prev := reg.openOrReplace(h1, p1); prev != nil {
		t.Error("first open replaced something")
	}

	p2 := &Popover{}
	if prev := reg.openOrReplace(h1, p2); prev != p1 {
		t.Errorf("re-anchor returned %v, want the first popover", prev)
	}

	p3 := &Popover{}
	if prev := reg.openOrReplace(h2, p3); prev != nil {
		t.Error("a different host should not replace")
	}

	if got := reg.take(h2); got != p3 {
		t.Error("take returned the wrong popover")
	}
	if got := reg.take(h2); got != nil {
		t.Error("take on an empty host returned a popover")
	}
}

// TestPopoverKeyRoot pins Esc dismissal and forwarding of other keys
// to the content.
func TestPopoverKeyRoot(t *testing.T) {
	dismissed := 0
	actions := []widget.KeyAction{}
	content := &keySpy{onAction: func(a widget.KeyAction, m widget.Mods) {
		actions = append(actions, a)
	}}
	root := &popoverKeyRoot{onDismiss: func() { dismissed++ }, content: content}

	root.KeyAction(widget.KeyDismiss, 0)
	if dismissed != 1 {
		t.Errorf("dismissals = %d, want 1", dismissed)
	}
	root.KeyAction(widget.KeyDown, 0)
	if len(actions) != 1 || actions[0] != widget.KeyDown {
		t.Errorf("forwarded actions = %v, want [KeyDown]", actions)
	}
}

// keySpy records forwarded KeyActions.
type keySpy struct {
	widget.Nodeless
	onAction func(widget.KeyAction, widget.Mods)
}

func (k *keySpy) Measure(widget.Axis, int) widget.Sizes { return widget.Sizes{} }
func (k *keySpy) Arrange(render.Rect)                   {}
func (k *keySpy) Paint(*render.Canvas)                  {}
func (k *keySpy) HitTest(widget.Point) widget.Widget    { return nil }
func (k *keySpy) KeyAction(a widget.KeyAction, m widget.Mods) {
	k.onAction(a, m)
}

// A toplevel Window carries popups from its xdg surface, a layer from
// its layer surface; anything else cannot.
func TestPopupParentOf(t *testing.T) {
	surface := &xdg.Surface{}
	if p, ok := popupParentOf(&Window{win: &window.Window{XdgSurface: surface}}); !ok || p != (popupParent{xdg: surface}) {
		t.Errorf("a Window: parent %+v ok %v, want its xdg surface and no margin", p, ok)
	}
	if _, ok := popupParentOf(&Window{}); ok {
		t.Error("a Window without a surface carried a popup")
	}
	if _, ok := popupParentOf(nil); ok {
		t.Error("no host carried a popup")
	}
	inside := &marginedSurfaceHost{margin: 16, surface: surface}
	if p, ok := popupParentOf(inside); !ok || p != (popupParent{xdg: surface, margin: 16}) {
		t.Errorf("a window inside a margin: parent %+v ok %v, want its xdg surface and the 16 margin", p, ok)
	}
}

type marginedSurfaceHost struct {
	marginHost
	surface *xdg.Surface
}

func (m *marginedSurfaceHost) TooltipSurface() *xdg.Surface { return m.surface }

func TestAPopupOnAWindowInsideAMarginIsAnchoredFromTheWindow(t *testing.T) {
	from, ok := hostTooltipParent(&marginedSurfaceHost{w: 300, h: 200, margin: 16, surface: &xdg.Surface{}})
	if !ok || from.margin != 16 || from.w != 300 || from.h != 200 {
		t.Errorf("tooltip parent %+v ok %v, want the 300x200 surface and its 16 margin", from, ok)
	}
}

// A grabbing popover holds the bar's keyboard exclusively; a sticky
// one only on demand, leaving other
// windows their keys.
func TestPopoverKeyboardFollowsDismissal(t *testing.T) {
	if got := popoverKeyboard(PopoverConfig{}); got != KeyboardExclusive {
		t.Errorf("autohide popover holds %v, want exclusive", got)
	}
	if got := popoverKeyboard(PopoverConfig{Dismissal: PopoverSticky}); got != KeyboardOnDemand {
		t.Errorf("no-autohide popover holds %v, want on demand", got)
	}
	if got := popoverKeyboard(PopoverConfig{Dismissal: PopoverSticky, Focus: widget.NewBox(widget.Row, 0, 0)}); got != KeyboardExclusive {
		t.Errorf("no-autohide popover with a Focus widget holds %v, want exclusive: lys-wm focuses an on-demand layer only at a click", got)
	}
}

// Focus a program moves inside a popover settles its keyboard: an input
// takes the keys, no focus gives them back to what the popover holds at
// rest, and any other widget leaves them, so a keyboard walk keeps them.
func TestFocusKeysFollowTheFocusedWidget(t *testing.T) {
	face, err := render.LoadFont(goregular.TTF)
	if err != nil {
		t.Fatal(err)
	}
	entry := widget.NewEntry(widget.TextFace{Font: face, Px: 14}, render.RGB(0, 0, 0))
	for _, rest := range []KeyboardMode{KeyboardNone, KeyboardOnDemand} {
		if mode, ok := focusKeys(entry, rest); !ok || mode != KeyboardExclusive {
			t.Errorf("focus on an entry (rest %v) holds %v, %v, want exclusive", rest, mode, ok)
		}
		if mode, ok := focusKeys(nil, rest); !ok || mode != rest {
			t.Errorf("no focus (rest %v) holds %v, %v, want the rest mode", rest, mode, ok)
		}
		button := widget.NewButton(widget.NewLabel(widget.TextFace{Font: face, Px: 14}, "ok", render.RGB(0, 0, 0)), 4, 4)
		if mode, ok := focusKeys(button, rest); ok {
			t.Errorf("focus on a button (rest %v) changes the keyboard to %v, want it left alone", rest, mode)
		}
	}
}

// SetFocus settles the chain's keyboard after the focus moved, and only
// then; a passive popover refuses an input, which would take the keys.
func TestSetFocusSettlesTheKeyboard(t *testing.T) {
	face, err := render.LoadFont(goregular.TTF)
	if err != nil {
		t.Fatal(err)
	}
	entry := widget.NewEntry(widget.TextFace{Font: face, Px: 14}, render.RGB(0, 0, 0))
	refused := errors.New("refused")
	var focused, settled []widget.Widget
	var refuse error
	p := &Popover{
		focus: func(w widget.Widget) error {
			if refuse != nil {
				return refuse
			}
			focused = append(focused, w)
			return nil
		},
		settleKeys: func(w widget.Widget) { settled = append(settled, w) },
	}
	if err := p.SetFocus(entry); err != nil {
		t.Fatal(err)
	}
	if err := p.SetFocus(nil); err != nil {
		t.Fatal(err)
	}
	if len(settled) != 2 || settled[0] != entry || settled[1] != nil {
		t.Fatalf("settled the keyboard for %v, want the entry, then no focus", settled)
	}
	refuse = refused
	if err := p.SetFocus(entry); !errors.Is(err, refused) {
		t.Errorf("a refused focus returned %v", err)
	}
	if len(settled) != 2 {
		t.Error("a refused focus settled the keyboard")
	}

	refuse = nil
	passive := &Popover{passive: true, focus: p.focus, settleKeys: p.settleKeys}
	focused, settled = nil, nil
	if err := passive.SetFocus(entry); err == nil {
		t.Error("a passive popover took an input's focus")
	}
	if len(focused) != 0 || len(settled) != 0 {
		t.Errorf("a passive popover refusing an input still focused %v and settled %v", focused, settled)
	}
	box := widget.NewBox(widget.Row, 0, 0)
	if err := passive.SetFocus(box); err != nil || len(focused) != 1 {
		t.Errorf("a passive popover refused a non-input: %v", err)
	}
}

func TestPressOnTheHostDismissesAnAutohidePopover(t *testing.T) {
	a := &Application{anim: anim.NewClock(time.Now)}
	host := &fakeHost{w: 100, h: 100}
	dismissed := 0
	pop := &Popover{host: host, autohide: true}
	pop.closeFn = func() {
		dismissed++
		pop.markClosed()
	}
	a.popovers.openOrReplace(host, pop)

	clicked := 0
	clickable := &clickCountingBox{onClick: func() { clicked++ }}
	clickable.Arrange(render.Rect{W: 100, H: 100})
	in := &surfaceInput{
		router:         &widget.Router{Root: clickable},
		request:        func() {},
		dismissPopover: func() bool { return a.dismissAutohide(host) },
	}
	in.HandlePointerEnter(50, 50)
	in.HandlePointerButton(evdev.BTNLeft, 1, 0, 0)
	in.HandlePointerButton(evdev.BTNLeft, 0, 0, 0)
	if dismissed != 1 || clicked != 0 {
		t.Fatalf("dismissed=%d clicked=%d, want the press to close the popover and go nowhere else", dismissed, clicked)
	}
	in.HandlePointerButton(evdev.BTNLeft, 1, 0, 0)
	in.HandlePointerButton(evdev.BTNLeft, 0, 0, 0)
	if dismissed != 1 || clicked != 1 {
		t.Errorf("with the popover closed: dismissed=%d clicked=%d, want the press delivered", dismissed, clicked)
	}

	sticky := &Popover{host: host}
	sticky.closeFn = func() { t.Error("a sticky popover closed on a press") }
	a.popovers.openOrReplace(host, sticky)
	in.HandlePointerButton(evdev.BTNLeft, 1, 0, 0)
	in.HandlePointerButton(evdev.BTNLeft, 0, 0, 0)
	if clicked != 2 {
		t.Errorf("a press beside a sticky popover was swallowed")
	}
}

// A click-away popover leaves the keys with the focused window unless a
// Focus widget must have them as it opens.
func TestPopoverClickAwayKeyboard(t *testing.T) {
	if got := popoverKeyboard(PopoverConfig{Dismissal: PopoverClickAway}); got != KeyboardNone {
		t.Errorf("click-away popover holds %v as it opens, want none", got)
	}
	focus := widget.NewBox(widget.Row, 0, 0)
	if got := popoverKeyboard(PopoverConfig{Dismissal: PopoverClickAway, Focus: focus}); got != KeyboardExclusive {
		t.Errorf("click-away popover with a Focus widget holds %v, want exclusive", got)
	}
}

// A press into a click-away popover takes the keys only onto an input,
// and a press onto anything else gives them back.
func TestAClickAwayPopoverHoldsTheKeysOnlyForAnInput(t *testing.T) {
	face, err := render.LoadFont(goregular.TTF)
	if err != nil {
		t.Fatal(err)
	}
	if got := clickAwayKeys(widget.NewEntry(widget.TextFace{Font: face, Px: 14}, render.RGB(0, 0, 0))); got != KeyboardExclusive {
		t.Errorf("a press onto an entry holds %v, want exclusive", got)
	}
	for name, w := range map[string]widget.Widget{
		"a button":  widget.NewButton(widget.NewLabel(widget.TextFace{Font: face, Px: 14}, "ok", render.RGB(0, 0, 0)), 4, 4),
		"a box":     widget.NewBox(widget.Row, 0, 0),
		"no widget": nil,
	} {
		if got := clickAwayKeys(w); got != KeyboardNone {
			t.Errorf("a press onto %s holds %v, want none", name, got)
		}
	}
}

// A popover without the grab holds focus only on its own chain.
func TestHoldsFocusIsTheChainsSurfaces(t *testing.T) {
	var other wl.Surface
	host := &fakeHost{}
	hostSurf := host.HostSurface()
	root := &Popover{host: host}
	child := &Popover{host: host, parent: root}
	if root.holdsFocus(nil) {
		t.Error("no focus counted as held")
	}
	if !root.holdsFocus(hostSurf) || !child.holdsFocus(hostSurf) {
		t.Error("the host's focus did not count")
	}
	if root.holdsFocus(&other) || child.holdsFocus(&other) {
		t.Error("another surface's focus counted")
	}
}

// The window a popover hangs from keeps its keys while a widget's popover
// without the grab is open: what is typed beside a completion list is the
// editor's.
func TestTheHostKeepsItsKeysBesideAWidgetsPopover(t *testing.T) {
	host := &fakeHost{}
	for _, tt := range []struct {
		name string
		opts widget.PopoverOptions
		keys bool
	}{
		{"grabbing", widget.PopoverOptions{}, true},
		{"no grab", widget.PopoverOptions{NoGrab: true}, false},
	} {
		d := dismissalOf(tt.opts)
		p := &Popover{host: host, noGrab: d != PopoverGrabs, passive: d == PopoverPassive}
		if got := p.hasKeys(host.HostSurface()); got != tt.keys {
			t.Errorf("%s: takes the keys of its focused window = %v, want %v", tt.name, got, tt.keys)
		}
	}
	if sticky := (&Popover{host: host, noGrab: true}); !sticky.hasKeys(host.HostSurface()) {
		t.Error("a sticky popover left the keys with its focused layer")
	}
}

// What opens from a word or a point has the sheets of the window it is over,
// as what opens from a widget has.
func TestAPopoverStylesUnderItsAnchorOrElseItsWindow(t *testing.T) {
	button, root := widget.NewBox(widget.Row, 0, 0), widget.NewBox(widget.Column, 0, 0)
	root.Append(button, false)
	host := &fakeHost{}
	a := &Application{windows: []*hostWindow{{host: host, styleRoot: root}}}
	for _, tt := range []struct {
		name   string
		anchor widget.Boundser
		host   Host
		want   widget.Widget
	}{
		{"a widget", button, host, button},
		{"a rectangle", AnchorAt(3, 4), host, root},
		{"a rectangle over no window", AnchorAt(3, 4), &fakeHost{}, nil},
	} {
		if got := a.styleAnchorOf(tt.host, tt.anchor); got != tt.want {
			t.Errorf("%s: styles under %p, want %p", tt.name, got, tt.want)
		}
	}
}

// keyPopover hands keys to a grabbing popover whatever the focus, and to
// one without the grab only while it holds focus.
func TestKeyPopoverSkipsAnUnfocusedNoGrabPopover(t *testing.T) {
	a := &Application{anim: anim.NewClock(time.Now)}
	noGrab := &openPopover{pop: &fakePopSurface{}, popover: &Popover{host: &fakeHost{}, noGrab: true}}
	a.openPopovers = []*openPopover{noGrab}
	if got := a.keyPopover(); got != nil {
		t.Errorf("an unfocused no-grab popover took keys: %v", got)
	}
	grab := &openPopover{pop: &fakePopSurface{}, popover: &Popover{}}
	a.openPopovers = append(a.openPopovers, grab)
	if got := a.keyPopover(); got != grab {
		t.Errorf("keyPopover = %v, want the grabbing popover", got)
	}
	grab.popover.exiting = true
	if got := a.keyPopover(); got != nil {
		t.Errorf("a popover on its way out took keys: %v", got)
	}
}

// fakeCatcher counts its destruction.
type fakeCatcher struct{ destroyed int }

func (f *fakeCatcher) destroy() { f.destroyed++ }

func fakeCatcherWire(made map[*wlsession.Output]*fakeCatcher, presses map[*wlsession.Output]func(), releases map[*wlsession.Output]func()) catcherWire {
	return func(out *wlsession.Output, press, release func()) (catcher, error) {
		c := &fakeCatcher{}
		made[out], presses[out], releases[out] = c, press, release
		return c, nil
	}
}

// noEscape is a compositor without lys_escape_v1.
func noEscape(func()) (func(), error) { return nil, nil }

// noWatch is a compositor without the lys_escape_v1 press watch.
func noWatch(func()) (pressWatch, error) { return nil, nil }

// fakeWatch records what it ignores and how often it closed.
type fakeWatch struct {
	pressed func()
	ignored []*wl.Surface
	closed  int
}

func (f *fakeWatch) ignore(s *wl.Surface) error {
	f.ignored = append(f.ignored, s)
	return nil
}

func (f *fakeWatch) close() { f.closed++ }

func noCatchers(t *testing.T) catcherWire {
	return func(*wlsession.Output, func(), func()) (catcher, error) {
		t.Error("a catcher was armed beside a press watch")
		return &fakeCatcher{}, nil
	}
}

// With a press watch there is no catcher to swallow the press: the
// watch hears it, the popover closes once, and the watch ends with the
// Escape arm; presses on the ignored surfaces never reach it.
func TestClickAwayWithAPressWatchArmsNoCatchers(t *testing.T) {
	w := &fakeWatch{}
	disarmed, fired := 0, 0
	popup, bar := &wl.Surface{}, &wl.Surface{}
	var c *clickAway
	c, err := newClickAway(clickAwayWires{
		watch: func(pressed func()) (pressWatch, error) {
			w.pressed = pressed
			return w, nil
		},
		catcher: noCatchers(t),
		escape:  func(func()) (func(), error) { return func() { disarmed++ }, nil },
	}, []*wlsession.Output{{}, {}}, func() {
		fired++
		c.close()
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := c.ignore(popup, bar); err != nil {
		t.Fatal(err)
	}
	if err := c.sync([]*wlsession.Output{{}}); err != nil {
		t.Fatal(err)
	}
	if len(w.ignored) != 2 || w.ignored[0] != popup || w.ignored[1] != bar {
		t.Errorf("the watch ignores %v, want the popup and the bar", w.ignored)
	}
	w.pressed()
	if fired != 1 || w.closed != 1 || disarmed != 1 {
		t.Fatalf("after a press elsewhere: fired %d, watch closed %d, disarmed %d, want 1, 1, 1", fired, w.closed, disarmed)
	}
	w.pressed()
	c.close()
	if fired != 1 || w.closed != 1 {
		t.Errorf("after the close: fired %d, watch closed %d, want 1 and 1", fired, w.closed)
	}
	if err := c.ignore(&wl.Surface{}); err != nil || len(w.ignored) != 2 {
		t.Errorf("a closed click-away ignored a surface: %v, %v", err, w.ignored)
	}
}

// Without one the catchers stand in, and ignoring surfaces is theirs to
// do by stacking.
func TestClickAwayWithoutAPressWatchArmsCatchers(t *testing.T) {
	made, presses, releases := map[*wlsession.Output]*fakeCatcher{}, map[*wlsession.Output]func(){}, map[*wlsession.Output]func(){}
	out := &wlsession.Output{}
	c, err := newClickAway(clickAwayWires{watch: noWatch, catcher: fakeCatcherWire(made, presses, releases), escape: noEscape}, []*wlsession.Output{out}, func() {})
	if err != nil {
		t.Fatal(err)
	}
	if made[out] == nil {
		t.Fatal("no catcher armed without a press watch")
	}
	if err := c.ignore(&wl.Surface{}); err != nil {
		t.Errorf("ignore beside catchers: %v", err)
	}
}

// A failed watch fails the open, with no catcher armed in its place.
func TestClickAwayWatchFailureFailsTheOpen(t *testing.T) {
	boom := errors.New("boom")
	_, err := newClickAway(clickAwayWires{
		watch:   func(func()) (pressWatch, error) { return nil, boom },
		catcher: noCatchers(t),
		escape:  noEscape,
	}, []*wlsession.Output{{}}, func() {})
	if !errors.Is(err, boom) {
		t.Errorf("newClickAway = %v, want the watch's failure", err)
	}
}

// The Escape arm closes the popover like a press on a catcher, and goes
// the moment the close starts: a press beside an open popover fires
// once, and the wire is disarmed before any later one.
func TestClickAwayEscapeClosesAndDisarmsOnce(t *testing.T) {
	var pressed func()
	disarmed, fired := 0, 0
	escape := func(p func()) (func(), error) {
		pressed = p
		return func() { disarmed++ }, nil
	}
	made, presses, releases := map[*wlsession.Output]*fakeCatcher{}, map[*wlsession.Output]func(){}, map[*wlsession.Output]func(){}
	out := &wlsession.Output{}
	var c *clickAway
	c, err := newClickAway(clickAwayWires{watch: noWatch, catcher: fakeCatcherWire(made, presses, releases), escape: escape}, []*wlsession.Output{out}, func() {
		fired++
		c.close()
	})
	if err != nil {
		t.Fatal(err)
	}
	if disarmed != 0 {
		t.Fatalf("disarmed %d times while open", disarmed)
	}
	pressed()
	if fired != 1 || disarmed != 1 {
		t.Fatalf("after Escape: fired %d, disarmed %d, want 1 and 1", fired, disarmed)
	}
	if made[out].destroyed != 1 {
		t.Errorf("after Escape: catcher destroyed %d, want 1", made[out].destroyed)
	}
	c.close()
	if disarmed != 1 {
		t.Errorf("a second close disarmed again: %d", disarmed)
	}
}

// A press on a catcher closes it through the same path, so the arm goes
// with it.
func TestClickAwayPressDisarmsEscape(t *testing.T) {
	disarmed := 0
	escape := func(func()) (func(), error) { return func() { disarmed++ }, nil }
	made, presses, releases := map[*wlsession.Output]*fakeCatcher{}, map[*wlsession.Output]func(){}, map[*wlsession.Output]func(){}
	out := &wlsession.Output{}
	var c *clickAway
	c, err := newClickAway(clickAwayWires{watch: noWatch, catcher: fakeCatcherWire(made, presses, releases), escape: escape}, []*wlsession.Output{out}, func() { c.close() })
	if err != nil {
		t.Fatal(err)
	}
	presses[out]()
	if disarmed != 1 {
		t.Errorf("disarmed %d times, want 1", disarmed)
	}
}

// A failed arm fails the open and leaves no catcher behind.
func TestClickAwayEscapeFailureDropsTheCatchers(t *testing.T) {
	boom := errors.New("boom")
	made, presses, releases := map[*wlsession.Output]*fakeCatcher{}, map[*wlsession.Output]func(){}, map[*wlsession.Output]func(){}
	out := &wlsession.Output{}
	_, err := newClickAway(clickAwayWires{watch: noWatch, catcher: fakeCatcherWire(made, presses, releases), escape: func(func()) (func(), error) { return nil, boom }}, []*wlsession.Output{out}, func() {})
	if !errors.Is(err, boom) {
		t.Fatalf("newClickAway = %v, want the arm's failure", err)
	}
	if made[out].destroyed != 1 {
		t.Errorf("catcher destroyed %d, want 1", made[out].destroyed)
	}
}

// A press on any output's catcher closes the popover once; the catcher
// that heard it stays up until the button is released, so the window
// beneath never sees a lone release; the others go at once.
func TestClickAwayHoldsTheCatcherUntilRelease(t *testing.T) {
	a, b := &wlsession.Output{}, &wlsession.Output{}
	made, presses, releases := map[*wlsession.Output]*fakeCatcher{}, map[*wlsession.Output]func(){}, map[*wlsession.Output]func(){}
	fired := 0
	var c *clickAway
	c, err := newClickAway(clickAwayWires{watch: noWatch, catcher: fakeCatcherWire(made, presses, releases), escape: noEscape}, []*wlsession.Output{a, b}, func() {
		fired++
		c.close()
	})
	if err != nil {
		t.Fatal(err)
	}
	presses[a]()
	if fired != 1 {
		t.Fatalf("fired %d, want 1", fired)
	}
	if made[a].destroyed != 0 || made[b].destroyed != 1 {
		t.Fatalf("mid-press: held destroyed %d, other %d", made[a].destroyed, made[b].destroyed)
	}
	presses[a]()
	if fired != 1 {
		t.Errorf("a second press fired again: %d", fired)
	}
	releases[a]()
	releases[a]()
	if made[a].destroyed != 1 {
		t.Errorf("after release: held destroyed %d, want 1", made[a].destroyed)
	}
}

// Closing with no press held drops every catcher, and outputs coming
// and going while open gain and lose theirs.
func TestClickAwayFollowsOutputs(t *testing.T) {
	a, b := &wlsession.Output{}, &wlsession.Output{}
	made, presses, releases := map[*wlsession.Output]*fakeCatcher{}, map[*wlsession.Output]func(){}, map[*wlsession.Output]func(){}
	c, err := newClickAway(clickAwayWires{watch: noWatch, catcher: fakeCatcherWire(made, presses, releases), escape: noEscape}, []*wlsession.Output{a}, func() {})
	if err != nil {
		t.Fatal(err)
	}
	if err := c.sync([]*wlsession.Output{a, b}); err != nil {
		t.Fatal(err)
	}
	if made[b] == nil {
		t.Fatal("the new output got no catcher")
	}
	if err := c.sync([]*wlsession.Output{b}); err != nil {
		t.Fatal(err)
	}
	if made[a].destroyed != 1 {
		t.Errorf("the gone output's catcher: destroyed %d, want 1", made[a].destroyed)
	}
	c.close()
	c.close()
	if made[b].destroyed != 1 {
		t.Errorf("after close: destroyed %d, want 1", made[b].destroyed)
	}
	if err := c.sync([]*wlsession.Output{a}); err != nil || len(made) != 2 {
		t.Errorf("sync after close armed a catcher: err=%v made=%d", err, len(made))
	}
}

func TestPassivePopoverNeverTakesTheKeyboardNorAPress(t *testing.T) {
	if got := popoverKeyboard(PopoverConfig{Dismissal: PopoverPassive}); got != KeyboardNone {
		t.Errorf("passive popover holds %v, want none", got)
	}
	if PopoverPassive.autohides() {
		t.Error("a press elsewhere closes a passive popover")
	}
	a := &Application{anim: anim.NewClock(time.Now)}
	_, err := a.OpenPopover(&fakeHost{w: 10, h: 10}, PopoverConfig{
		Anchor: AnchorAt(0, 0), Content: widget.NewBox(widget.Row, 0, 0),
		Dismissal: PopoverPassive, Focus: widget.NewBox(widget.Row, 0, 0),
	})
	if err == nil {
		t.Error("a passive popover opened with a Focus widget")
	}
}

// A popover playing its own motion does so through a Revealer around its
// card: the card inside it is the popover's card, and content of any
// other kind is refused, since its look would paint outside the motion.
// A popover without its own motion is its own card.
func TestAPopoverWithItsOwnMotionRevealsItsWholeCard(t *testing.T) {
	card := widget.NewBox(widget.Row, 0, 0)
	if got := popoverCard(widget.NewRevealer(card)); got != widget.Widget(card) {
		t.Errorf("the card of a revealer around a box is %T, want the box", got)
	}
	if got := popoverCard(card); got != widget.Widget(card) {
		t.Errorf("the card of a plain box is %T, want the box itself", got)
	}
	a := &Application{anim: anim.NewClock(time.Now)}
	_, err := a.OpenPopover(&fakeHost{w: 10, h: 10}, PopoverConfig{
		Anchor: AnchorAt(0, 0), Content: card, Dismissal: PopoverSticky, OwnMotion: true,
	})
	if err == nil || !strings.Contains(err.Error(), "*widget.Box") {
		t.Errorf("a box with its own motion opened with %v, want it refused naming the box", err)
	}
}

// A layer window's tooltips hang from its layer surface, the parent its
// popovers take too: the window's host is a layer host, which carries
// popups through the layer surface it adapts.
func TestATooltipOnALayerWindowHangsFromItsLayerSurface(t *testing.T) {
	surface := &wlr.ZwlrLayerSurfaceV1{}
	from, ok := hostTooltipParent(&layerHost{ls: &layersurface.Surface{Layer: surface}})
	if !ok || from.layer != surface || from.xdg != nil {
		t.Errorf("tooltip parent %+v ok %v, want the layer surface", from, ok)
	}
}
