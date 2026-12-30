package settings

import (
	"fmt"
	"runtime/debug"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/gcpolicy"
	"github.com/stubbedev/lys/desktop/shell/apptheme"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/lib/evdev"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/testbuild"
	"github.com/stubbedev/lys/ui/widget"
)

// frames draws the settings window's frames on the shared frame driver,
// charging each frame with what the loop handled before it: the input it
// answers (a pick in the sidebar), the window's timers that came due (a
// page built ahead) and what work off the loop handed back to it, whose
// time and allocations it delays. The work a page begins off the loop (a
// scan, a query) runs after the frame, as the window's other threads run
// it beside the loop, charged to no frame.
type frames struct {
	*treetest.Frames
	timers  []windowTimer
	jobs    []func()
	mu      sync.Mutex
	posted  []func()
	owed    frameStat
	pointer *widget.Router
	theme   *apptheme.Theme
}

type windowTimer struct {
	at time.Time
	fn func()
}

// frameStat is a frame's cost on the shared driver plus Input, the
// handling of the input and timers before it.
type frameStat struct {
	treetest.FrameStat
	Input time.Duration
}

func (f frameStat) total() time.Duration { return f.Input + f.Total() }

func (f frameStat) cpu() time.Duration { return f.Input + f.CPU() }

// after is the window's timer: fn runs before the frame d from now.
func (d *frames) after(dur time.Duration, fn func()) {
	d.timers = append(d.timers, windowTimer{at: d.Now().Add(dur), fn: fn})
}

// input runs fn as the loop handles an event, its cost owed by the next
// frame.
func (d *frames) input(fn func()) {
	a := testbuild.Allocated(func() {
		start := time.Now()
		fn()
		d.owed.Input += time.Since(start)
	})
	d.owed.Allocs += a.Mallocs
	d.owed.Bytes += a.Bytes
}

// background begins work off the loop, the kit's background.
func (d *frames) background(fn func()) { d.jobs = append(d.jobs, fn) }

// post hands fn to the loop for the next frame, the kit's invoke, which
// work off the loop and the window's clocks call from their goroutines.
func (d *frames) post(fn func()) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.posted = append(d.posted, fn)
}

// work runs the work begun off the loop, and what it begins in turn.
func (d *frames) work() {
	for len(d.jobs) > 0 {
		jobs := d.jobs
		d.jobs = nil
		for _, fn := range jobs {
			fn()
		}
	}
}

// owing reports whether work off the loop is left to run, or has handed
// the loop what it has not run yet.
func (d *frames) owing() bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	return len(d.jobs) > 0 || len(d.posted) > 0
}

// fire runs what work off the loop handed back to it, and the window's
// timers that came due.
func (d *frames) fire() {
	d.mu.Lock()
	posted := d.posted
	d.posted = nil
	d.mu.Unlock()
	for _, fn := range posted {
		fn()
	}
	due := d.timers
	d.timers = nil
	for _, tm := range due {
		if tm.at.After(d.Now()) {
			d.timers = append(d.timers, tm)
			continue
		}
		tm.fn()
	}
}

func (d *frames) frame(t *testing.T) frameStat {
	t.Helper()
	d.input(d.fire)
	st := d.owed
	d.owed = frameStat{}
	f := d.Frame(t)
	d.work()
	f.Allocs += st.Allocs
	f.Bytes += st.Bytes
	return frameStat{FrameStat: f, Input: st.Input}
}

// frameWindow is the settings window over a test kit, drawn in mode at
// size, the pointer over its page, settled on page.
func frameWindow(t *testing.T, mode treetest.DrawMode, size treetest.ReportSize, page string) (*frames, *window) {
	t.Helper()
	return frameWindowOf(t, testKit(t, ""), mode, size, page)
}

// frameWindowOf is frameWindow over the kit k.
func frameWindowOf(t *testing.T, k *kit, mode treetest.DrawMode, size treetest.ReportSize, page string) (*frames, *window) {
	t.Helper()
	cfg := k.store.svc.Config()
	d := &frames{Frames: treetest.NewFrames(mode)}
	k.background, k.invoke = d.background, d.post
	win := newWindow(k, cfg, d.after)
	d.theme = apptheme.New(cfg)
	d.theme.Attach(win.root)
	d.Start(t, win.root, size.W, size.H, size.Num, d.theme.RenderPalette().Surface)
	d.pointer = &widget.Router{Root: win.root}
	pointAway(d.pointer, win)
	win.navigate(page)
	settle(t, d)
	return d, win
}

// settle draws frames until the window's timers ran and it owes
// nothing: its animations (a switch, a scrollbar fading) ended.
func settle(t *testing.T, d *frames) {
	t.Helper()
	for range 10 * 120 {
		if d.settled(d.frame(t)) {
			return
		}
	}
	t.Fatal("the window still paints after ten seconds of frames")
}

// settled reports whether the window, after drawing f, owes nothing:
// f painted nothing, its timers ran, its work off the loop landed and its
// animations ended.
func (d *frames) settled(f frameStat) bool {
	return f.Painted == 0 && len(d.timers) == 0 && !d.owing() && !d.Busy()
}

// scenario is one interaction's frames.
type scenario struct {
	name   string
	frames []frameStat
}

func median[T int | uint64 | time.Duration](fs []frameStat, f func(frameStat) T) T {
	v := make([]T, len(fs))
	for i, fr := range fs {
		v[i] = f(fr)
	}
	slices.Sort(v)
	return v[len(v)/2]
}

func (s scenario) String() string {
	if len(s.frames) == 0 {
		return fmt.Sprintf("%-48s n=  0", s.name)
	}
	us := func(d time.Duration) float64 { return float64(d) / float64(time.Microsecond) }
	worst := slices.MaxFunc(s.frames, func(a, b frameStat) int { return int(a.total() - b.total()) })
	copied, moves := 0, 0
	for _, f := range s.frames {
		copied, moves = copied+f.Copied, moves+f.Moves
	}
	busiest := slices.MaxFunc(s.frames, func(a, b frameStat) int { return int(a.cpu() - b.cpu()) })
	return fmt.Sprintf("%-48s n=%3d  input %7.0f us  layout %7.0f us  record %7.0f us  submit %6.0f us  paint %8.0f us  cpu %8.0f us (max %8.0f)  total %8.0f us (max %8.0f)  painted %8d px  ops %6d  allocs %6d  bytes %9d  copied %d/%d",
		s.name, len(s.frames),
		us(median(s.frames, func(f frameStat) time.Duration { return f.Input })),
		us(median(s.frames, func(f frameStat) time.Duration { return f.Layout })),
		us(median(s.frames, func(f frameStat) time.Duration { return f.Record })),
		us(median(s.frames, func(f frameStat) time.Duration { return f.Submit })),
		us(median(s.frames, func(f frameStat) time.Duration { return f.Paint })),
		us(median(s.frames, frameStat.cpu)), us(busiest.cpu()),
		us(median(s.frames, frameStat.total)), us(worst.total()),
		median(s.frames, func(f frameStat) int { return f.Painted }),
		median(s.frames, func(f frameStat) int { return f.Ops }),
		median(s.frames, func(f frameStat) uint64 { return f.Allocs }),
		median(s.frames, func(f frameStat) uint64 { return f.Bytes }),
		copied, moves)
}

// scrollSteps scrolls the open page n times by step and draws each.
func scrollSteps(t *testing.T, d *frames, win *window, name string, n int, step func(*widget.Scroll)) scenario {
	t.Helper()
	win.page.SetOffset(0, 0)
	settle(t, d)
	s := scenario{name: name}
	for range n {
		step(win.page.Scroll)
		s.frames = append(s.frames, d.frame(t))
	}
	return s
}

// switchPages opens from, settles, and switches to to.
func switchPages(t *testing.T, d *frames, win *window, from, to, kind string) (first, fade scenario) {
	t.Helper()
	win.navigate(from)
	settle(t, d)
	return switchTo(t, d, win, to, from+" -> "+to+", "+kind)
}

// switchTo opens to and draws the switch: its first frame, which
// answers the pick, and the frames of the cross-fade after it, up to the
// one it ends on, which paints the page at rest.
func switchTo(t *testing.T, d *frames, win *window, to, name string) (first, fade scenario) {
	t.Helper()
	return switchBy(t, d, win, func() { win.navigate(to) }, name)
}

// switchBy draws the switch pick makes, as switchTo does.
func switchBy(t *testing.T, d *frames, win *window, pick func(), name string) (first, fade scenario) {
	t.Helper()
	d.input(pick)
	first = scenario{name: "switch " + name + ", first frame", frames: []frameStat{d.frame(t)}}
	fade = scenario{name: "switch " + name + ", cross-fade"}
	for range 10 * 120 {
		f := d.frame(t)
		if !win.stack.Switching() {
			return first, fade
		}
		fade.frames = append(fade.frames, f)
	}
	t.Fatalf("the switch %s still runs after ten seconds of frames", name)
	return first, fade
}

// restOn rests the pointer on the sidebar row of the page id and draws
// the frames that build the page ahead and lay it out, through the idle
// frames its lazy columns lay the rest out in, up to the window owing
// nothing.
func restOn(t *testing.T, d *frames, win *window, id string) scenario {
	t.Helper()
	settle(t, d)
	pointAtOn(t, d, win, id)
	s := scenario{name: "rest on the row of " + id}
	for range 10 * 120 {
		f := d.frame(t)
		s.frames = append(s.frames, f)
		if win.ahead[aheadPointed] == id && d.settled(f) {
			return s
		}
	}
	t.Fatalf("resting on the row of %q for ten seconds of frames left %q built ahead and the window still owing work", id, win.ahead[aheadPointed])
	return s
}

// typeQuery types query's first rune into the search and settles on its
// results, then types the rest a rune a frame.
func typeQuery(t *testing.T, d *frames, win *window, query string) scenario {
	t.Helper()
	win.search.SetText("")
	settle(t, d)
	d.input(func() { win.search.SetText(query[:1]) })
	settle(t, d)
	s := scenario{name: "type " + query + " into the search"}
	for i := 2; i <= len(query); i++ {
		d.input(func() { win.search.SetText(query[:i]) })
		s.frames = append(s.frames, d.frame(t))
	}
	return s
}

func wheelStep(s *widget.Scroll)    { s.ScrollBy(0, 1) }
func touchpadStep(s *widget.Scroll) { s.ScrollPixels(0, 7.3) }

// gateSize is the window the gate draws: the owner's laptop, whose
// fractional scale a scroll copy must keep to the device grid on, or
// under the race detector, which needs the code paths and not the
// pixels, a 1920x1080 output.
func gateSize() treetest.ReportSize {
	if testbuild.Race {
		return treetest.ReportSizes[1]
	}
	return treetest.ReportSizes[0]
}

// TestScrollAndSwitchFramesDoBoundedWork is the regression gate of
// #471 and #473, on the settings window's longest page at gateSize, with
// the GPU path's recording, in the fewest frames that show each: a
// scroll step copies its view and paints only what it exposed and what
// floats over it; a page cross-fade, once its first frame painted the
// page coming in, records no page again; the first frame of a switch,
// after the pointer crossed into the sidebar and a page was built ahead
// beside the one shown, paints no page but the one coming in, the
// leaving page coming from the layer the stack kept of it; and the first
// frame of a switch to a page kept from before, or built ahead while the
// pointer rested on its row, neither builds nor lays out a page. It
// counts work, never time, and allocations only in a build whose
// instrumentation does not allocate.
func TestScrollAndSwitchFramesDoBoundedWork(t *testing.T) {
	d, win := frameWindow(t, treetest.DrawRecorded, gateSize(), "launcher")
	view := d.DeviceRect(win.page.Bounds())
	for _, s := range []scenario{
		scrollSteps(t, d, win, "wheel", 3, wheelStep),
		scrollSteps(t, d, win, "touchpad", 5, touchpadStep),
	} {
		for i, f := range s.frames {
			if f.Copied != 1 {
				t.Errorf("%s step %d copied %d of %d moves, want its view copied", s.name, i, f.Copied, f.Moves)
			}
		}
		if got, limit := median(s.frames, func(f frameStat) int { return f.Painted }), view.W*view.H/6; got > limit {
			t.Errorf("%s steps paint %d device px at the median, want the exposed strip and the close button, at most %d", s.name, got, limit)
		}
		if got, limit := median(s.frames, func(f frameStat) uint64 { return f.Allocs }), uint64(64); testbuild.AllocBudgetsHold && got > limit {
			t.Errorf("%s steps allocate %d times at the median, budget %d", s.name, got, limit)
		}
	}
	stack := d.DeviceRect(win.stack.Bounds())
	first, fade := switchPages(t, d, win, "wm-binds", "launcher", "kept")
	if got, limit := first.frames[0].Painted, stack.W*stack.H; got > limit {
		t.Errorf("the first frame of a switch to a kept page paints %d device px, want only the pages' stack, %d", got, limit)
	}
	if got, limit := first.frames[0].Allocs, uint64(1024); testbuild.AllocBudgetsHold && got > limit {
		t.Errorf("the first frame of a switch to a kept page allocates %d times, want no page built or laid out again, budget %d", got, limit)
	}
	if len(fade.frames) == 0 {
		t.Fatal("the switch to a kept page drew no cross-fade frame")
	}
	if got, limit := median(fade.frames, func(f frameStat) int { return f.Ops }), 16; got > limit {
		t.Errorf("a cross-fade frame records %d ops at the median, want only the composite of the pages it kept, at most %d", got, limit)
	}
	if got, limit := median(fade.frames, func(f frameStat) uint64 { return f.Allocs }), uint64(16); testbuild.AllocBudgetsHold && got > limit {
		t.Errorf("a cross-fade frame allocates %d times at the median, budget %d", got, limit)
	}
	restOn(t, d, win, "osd")
	ahead, _ := switchTo(t, d, win, "osd", "launcher -> osd, built ahead")
	if got, limit := ahead.frames[0].Allocs, uint64(2048); testbuild.AllocBudgetsHold && got > limit {
		t.Errorf("the first frame of a switch to a page built ahead allocates %d times, want it neither built nor laid out then, budget %d", got, limit)
	}
	if got, limit := ahead.frames[0].Ops, shownOps(t, "osd")+switchOps; got > limit {
		t.Errorf("%s records %d ops, want the coming page's first paint and the composite, the leaving page taken from its layer, at most %d", ahead.name, got, limit)
	}
	win.navigate("launcher")
	if got, limit := first.frames[0].Ops, pageOps(t, d, win)+switchOps; got > limit {
		t.Errorf("%s records %d ops, want the coming page and the composite, the leaving page taken from its layer, at most %d", first.name, got, limit)
	}
	built, rebound := win.results.built, win.results.rebound
	typed := typeQuery(t, d, win, "display")
	if got, limit := median(typed.frames, func(f frameStat) uint64 { return f.Allocs }), uint64(1024); testbuild.AllocBudgetsHold && got > limit {
		t.Errorf("%s allocates %d times a key at the median, want only the rows in view rebound, budget %d", typed.name, got, limit)
	}
	if got, limit := win.results.built-built, win.results.bound; got > limit {
		t.Errorf("%s built %d result rows, want at most the %d in view", typed.name, got, limit)
	}
	if got, limit := win.results.rebound-rebound, len(typed.frames)*win.results.bound; got > limit {
		t.Errorf("%s rebound %d result rows, want at most the %d in view a key", typed.name, got, limit)
	}
}

// A page built ahead is built out by the frames of the rest on its
// sidebar row before it shows (#471): the frames after the rest build
// nothing more of it, and the frame that switches to it builds nothing,
// so what the gate above counts of a switch to a page built ahead is
// the page's, not the machine's to decide by how far the rest got. A
// build still landing after the rest would leave that count to the
// timing, which is how that gate came to fail under load.
func TestAPageBuiltAheadIsBuiltOutBeforeItShows(t *testing.T) {
	d, win := frameWindow(t, treetest.DrawRecorded, gateSize(), "launcher")
	restOn(t, d, win, "osd")
	page := win.pages["osd"]
	if page == nil {
		t.Fatal("resting on the row of osd built no page ahead")
	}
	widgets, places := widget.CountWidgets(page.widget()), waitingPlaces(page.widget())
	for i := range 3 {
		f := d.frame(t)
		if f.Painted != 0 {
			t.Errorf("frame %d after the rest painted %d device px, want the page built ahead at rest", i+1, f.Painted)
		}
		if got := widget.CountWidgets(page.widget()); got != widgets {
			t.Errorf("frame %d after the rest built the page ahead to %d widgets, want the %d the rest settled it at", i+1, got, widgets)
		}
		if got := waitingPlaces(page.widget()); got != places {
			t.Errorf("frame %d after the rest left %d places waiting, want the %d the rest settled with", i+1, got, places)
		}
	}
	switchBy(t, d, win, func() { win.navigate("osd") }, "launcher -> osd, built ahead")
	if got := widget.CountWidgets(page.widget()); got != widgets {
		t.Errorf("the first frame of the switch built the page ahead to %d widgets, want the %d built by the rest", got, widgets)
	}
	if got := waitingPlaces(page.widget()); got != places {
		t.Errorf("the first frame of the switch left %d places waiting, want the %d the rest settled with", got, places)
	}
}

// firstViewShare is the most of a page's widgets the first frame of a
// switch to it builds, in hundredths.
const firstViewShare = 90

// tallSectionShare is the most of a page one tall section dominates the
// first frame of a switch to it builds, in hundredths.
const tallSectionShare = 40

// tallListShare is the most of the tall list's own rows the first frame
// of a switch to its page builds, in hundredths.
const tallListShare = 30

// The first frame of a switch to a page built for it styles and
// arranges what its view shows, not the whole page (#523), and builds
// the sections that view meets, the rest landing over the frames after
// it (#577): the page's lazy columns hold back what lies past the view,
// which those frames lay out, leaving no shown row without its place and
// nothing left to build once the window settles. A section's own list
// lands a row at a time the same way, so a page one tall section
// dominates builds that much less. The bounds are the counts measured at
// the owner's laptop size, on 2026-12-19 for wm-binds (327 styled and 327
// arranged) and on 2026-12-16 for bar (410 and 407), and a first frame
// may build at most nine tenths of the page's widgets.
func TestTheFirstFrameOfANewPageLaysOutItsView(t *testing.T) {
	d, win := frameWindow(t, treetest.DrawRecorded, gateSize(), "launcher")
	for _, page := range []struct {
		id                 string
		restyles, arranges int
	}{{"wm-binds", 327, 327}, {"bar", 410, 407}} {
		settle(t, d)
		win.drop(page.id)
		d.input(func() { win.navigate(page.id) })
		d.frame(t)
		first := widget.CountWidgets(win.page)
		if got := widget.RestyleCount(win.page); got > page.restyles {
			t.Errorf("the first frame of %s styled %d widgets, want what its view shows, at most %d", page.id, got, page.restyles)
		}
		if got := widget.ArrangeCount(win.page); got > page.arranges {
			t.Errorf("the first frame of %s arranged %d widgets, want what its view shows, at most %d", page.id, got, page.arranges)
		}
		settle(t, d)
		whole := widget.CountWidgets(win.page)
		if got, limit := first, whole*firstViewShare/100; got > limit {
			t.Errorf("the first frame of %s built %d widgets, want at most %d of the page's %d, the rest landing after it", page.id, got, limit, whole)
		}
		if first >= whole {
			t.Errorf("the first frame of %s held nothing back: it built %d of the page's %d widgets", page.id, first, whole)
		}
		for _, r := range win.page.rows {
			if widget.IsVisible(r.widget()) && r.root.Bounds().Empty() {
				t.Errorf("%s's row %s has no place once the window settled", page.id, r.path)
			}
		}
		win.navigate("launcher")
		settle(t, d)
	}
}

// A switch to a page the window may not keep costs its first frame the
// page's view, not the page (#577): the widgets it builds, the ones it
// styles, arranges and measures past their caches are those the view
// meets, each styled once and measured once along each axis it is asked
// along, and the rest land over the frames after it. A widget styled
// again is one a measure reached before its container linked it (a size
// group's peer, a part measured as it was built), styled under no
// ancestors and again once linked; the bar preview's numeric labels take
// their width floor on their first measure under their button, and the
// launcher preview's rich labels shape without a cascade until their
// container links them, and the bar preview's fitWidth draws its scale
// itself instead of setting an inline style after its first style. The
// launcher preview links each list row under the list before it is
// arranged, and a page's own places stay unmeasured until the layout
// reaches them, so all style once under their ancestors. A bind card
// builds its clash row on its first clash, not with the card, and a
// group of cards holds back the cards past the view like the list
// around it, which reaches from the scroll's top through every column
// above it. The bounds are the counts measured at the owner's laptop
// size on 2026-12-16, wm-binds', wm-windows' and the launcher's on
// 2026-12-19, and the measures again on 2026-12-24, once a widget that
// changed asked itself what its parent had asked it: the launcher
// preview's rows link as they are laid out, and the box around them
// answers its three questions again. The widgets built were counted again
// on 2026-12-30, once a state built the button of its action for the first
// action it offers, and the whole of bar once the todos and the agents were among
// its modules and its dropdowns, as launcher-sources once the agents were a
// source. A change that lowers one tightens
// its bound in the same change.
func TestAFreshSwitchBuildsItsView(t *testing.T) {
	d, win := frameWindow(t, treetest.DrawRecorded, gateSize(), "launcher")
	for _, page := range []struct {
		id                                              string
		built, styled, again, arranged, measured, whole int
	}{
		{"bar", 453, 410, 0, 407, 885, 1400},
		{"thresholds", 319, 191, 0, 189, 387, 579},
		{"motion", 175, 147, 0, 147, 267, 485},
		{"wm-pointer", 438, 285, 0, 292, 632, 1110},
		{"wm-keyboard", 249, 196, 0, 196, 464, 290},
		{"wm-windows", 339, 225, 0, 190, 419, 892},
		{"launcher-modes", 416, 335, 0, 335, 676, 842},
		{"launcher-sources", 626, 566, 0, 565, 1137, 640},
		{"wm-binds", 552, 327, 0, 327, 682, 1563},
		{"launcher", 417, 226, 0, 220, 464, 1894},
	} {
		settle(t, d)
		if page.id == "launcher" {
			win.navigate("bar")
			settle(t, d)
		}
		win.drop(page.id)
		d.input(func() { win.navigate(page.id) })
		d.frame(t)
		built := widget.CountWidgets(win.page)
		styled, again := widget.RestyleCount(win.page), widget.RestyledAgainCount(win.page)
		arranged, measured := widget.ArrangeCount(win.page), widget.MeasureCount(win.page)
		for _, got := range []struct {
			name string
			got  int
			want int
		}{{"built", built, page.built}, {"styled", styled, page.styled}, {"styled again", again, page.again}, {"arranged", arranged, page.arranged}, {"measured past their caches", measured, page.measured}} {
			if got.got > got.want {
				t.Errorf("the first frame of %s %s %d widgets, want what its view meets, at most %d", page.id, got.name, got.got, got.want)
			}
		}
		if built == 0 || styled == 0 {
			t.Errorf("the first frame of %s built %d widgets and styled %d, want the view it meets built and styled", page.id, built, styled)
		}
		settle(t, d)
		if whole := widget.CountWidgets(win.page); whole > page.whole {
			t.Errorf("%s stands at %d widgets once the window settled, budget %d", page.id, whole, page.whole)
		}
		if page.id != "launcher" {
			win.navigate("launcher")
			settle(t, d)
		}
	}
}

// freshSwitchAllocs is what the first frame of a switch to page
// allocates, the page dropped after a visit and between run since. The
// collector waits meanwhile: the visit fills the process's sync.Pools,
// two collections before the frame ends would empty them, and the frame
// would count what fills them again.
func freshSwitchAllocs(t *testing.T, d *frames, win *window, page string, between func()) uint64 {
	t.Helper()
	defer debug.SetGCPercent(debug.SetGCPercent(-1))
	away := "launcher"
	if page == away {
		away = barPageID
	}
	win.navigate(page)
	settle(t, d)
	win.navigate(away)
	settle(t, d)
	win.drop(page)
	between()
	d.input(func() { win.navigate(page) })
	return d.frame(t).Allocs
}

// A fresh switch's first frame allocates for the view it builds,
// styles and lays out, not for work that view does not need (#577): a
// wrapped label shapes its line once, not each of its break
// opportunities; a widget sharing its match class's style takes the
// interned one, rare state stays unallocated for the zero values the
// ink and expansion setters write, a card's clash row and the names of
// the binds it might clash with wait for a clash, and a bind's action
// is compared as written when it is already collapsed, and the cards
// and rows past the view are neither built nor styled. The page was
// shown once before, so the process's shaping and style caches hold
// what a session's would. The bounds are the counts measured at the
// owner's laptop size on 2026-12-19, plus a tenth; a change that lowers
// one tightens its bound in the same change.
func TestAFreshSwitchsFirstFrameAllocatesForItsView(t *testing.T) {
	if !testbuild.AllocBudgetsHold {
		t.Skip("allocations count only in a build whose instrumentation does not allocate")
	}
	d, win := frameWindow(t, treetest.DrawRecorded, gateSize(), "launcher")
	for _, page := range []struct {
		id     string
		allocs uint64
	}{
		{"bar", 5231},
		{"thresholds", 4487},
		{"motion", 1943},
		{"wm-pointer", 4000},
		{"wm-keyboard", 2490},
		{"wm-windows", 3471},
		{"launcher-modes", 4858},
		{"launcher-sources", 6014},
		{"wm-binds", 6623},
		{"launcher", 3827},
	} {
		got := freshSwitchAllocs(t, d, win, page.id, func() {})
		if got > page.allocs {
			t.Errorf("the first frame of a fresh switch to %s allocated %d times, budget %d", page.id, got, page.allocs)
		}
		if got == 0 {
			t.Errorf("the first frame of a fresh switch to %s allocated nothing, want the view it builds", page.id)
		}
		settle(t, d)
	}
}

// The collector running between a page's visit and the frame counted had
// the launcher's allocate 3850 times against 3827 (#1231). Garbage that
// makes a collector let loose run many times leaves the count within a
// fiftieth, and what the switch itself allocates is still counted whole.
func TestACollectionLeavesAFreshSwitchsCount(t *testing.T) {
	testbuild.SkipAllocBudget(t)
	defer debug.SetGCPercent(debug.SetGCPercent(1))
	const page = "launcher"
	d, win := frameWindow(t, treetest.DrawRecorded, gateSize(), page)
	quiet := freshSwitchAllocs(t, d, win, page, func() {})
	spread := quiet / 50
	if got := freshSwitchAllocs(t, d, win, page, func() {
		for range 64 {
			garbage = make([]byte, 1<<20)
		}
	}); got > quiet+spread {
		t.Errorf("the first frame of a fresh switch to %s allocated %d times after garbage was made, %d without it, want at most %d more", page, got, quiet, spread)
	}
	if got := freshSwitchAllocs(t, d, win, page, func() {
		d.input(func() {
			for range quiet {
				garbage = make([]byte, 1<<10)
			}
		})
	}); got < 2*quiet-spread {
		t.Errorf("a switch that allocates %d times more counts %d, %d without them", quiet, got, quiet)
	}
}

// garbage keeps what a test allocates on the heap until the next is made.
var garbage []byte

// presentedWindow is frameWindow as lys-settings presents it: lys-wm's
// config opened, then the window presented on page, settled once it
// warmed the pages it had not built.
func presentedWindow(t *testing.T, mode treetest.DrawMode, size treetest.ReportSize, page string) (*frames, *window) {
	t.Helper()
	d, win := frameWindow(t, mode, size, page)
	win.k.openWM()
	settle(t, d)
	win.presentedFirst()
	settle(t, d)
	return d, win
}

// The first switch to a page in a new window, once the window settled,
// cascades no style anew and allocates as a fresh switch in a window
// that showed the page before (#577): the window warmed every listed
// page it had not built, so their widgets' match classes kept their
// styles and their text is shaped. Each page is built for its switch,
// the copy built ahead beside the page before dropped. The bounds are the counts measured
// at the owner's laptop size on 2026-12-19, plus a tenth; a change that
// lowers one tightens its bound in the same change.
func TestTheFirstSwitchInANewWindowCascadesNothingAnew(t *testing.T) {
	defer debug.SetGCPercent(debug.SetGCPercent(-1))
	d, win := presentedWindow(t, treetest.DrawRecorded, gateSize(), "osd")
	for _, page := range []struct {
		id     string
		allocs uint64
	}{
		{"bar", 6110},
		{"thresholds", 4673},
		{"launcher", 4078},
		{"motion", 2268},
		{"wm-pointer", 4117},
		{"wm-keyboard", 2572},
		{"wm-windows", 3547},
		{"launcher-modes", 4911},
		{"wm-binds", 6711},
	} {
		win.drop(page.id)
		d.input(func() { win.navigate(page.id) })
		f := d.frame(t)
		if got := widget.CascadeCount(win.page); got != 0 {
			t.Errorf("the first switch to %s in a new window ran the cascade %d times, want every style shared from the window's warming", page.id, got)
		}
		if testbuild.AllocBudgetsHold && f.Allocs > page.allocs {
			t.Errorf("the first switch to %s in a new window allocated %d times, budget %d", page.id, f.Allocs, page.allocs)
		}
		settle(t, d)
	}
}

// A switch in a new window before its warming reached the page
// cascades the page's styles anew: the warming, not the switch, is what
// leaves them shared.
func TestASwitchBeforeTheWindowWarmedCascadesAnew(t *testing.T) {
	d, win := frameWindow(t, treetest.DrawRecorded, gateSize(), "osd")
	win.k.openWM()
	settle(t, d)
	win.presentedFirst()
	d.input(func() { win.navigate(barPageID) })
	d.frame(t)
	if got := widget.CascadeCount(win.page); got == 0 {
		t.Errorf("the first switch to %s before the window warmed ran no cascade, want its classes cold", barPageID)
	}
}

// A settled window warms every listed page it has not built, one at a
// time: no frame holds more than one page past those the window keeps,
// and once warming ends it holds only those.
func TestAWindowWarmsEachPageOnceAndKeepsNone(t *testing.T) {
	d, win := frameWindow(t, treetest.DrawRecorded, gateSize(), "osd")
	win.k.openWM()
	settle(t, d)
	warmed := map[string]bool{}
	for id := range win.pages {
		warmed[id] = true
	}
	win.presentedFirst()
	for range 10 * 120 {
		f := d.frame(t)
		var past []string
		for id := range win.pages {
			warmed[id] = true
			if id != win.pageID && !slices.Contains(win.ahead[:], id) && !slices.Contains(win.shown, id) {
				past = append(past, id)
			}
		}
		if len(past) > 1 {
			t.Fatalf("a frame of the warming held %v past the pages the window keeps, want one at most", past)
		}
		if d.settled(f) {
			if len(past) > 0 {
				t.Errorf("the settled window holds %v past the pages it keeps", past)
			}
			for _, id := range listedPages(win.sections, "") {
				if !warmed[id] {
					t.Errorf("the window settled without warming %s", id)
				}
			}
			return
		}
	}
	t.Fatal("the window still warms after ten seconds of frames")
}

// A window warms no page while a switch runs: the frames of a switch
// are the switch's own.
func TestAWindowWarmsNoPageWhileASwitchRuns(t *testing.T) {
	d, win := frameWindow(t, treetest.DrawRecorded, gateSize(), "osd")
	win.k.openWM()
	settle(t, d)
	win.presentedFirst()
	listed := len(listedPages(win.sections, ""))
	for i := 0; len(win.cold) == listed; i++ {
		if i == 10*120 {
			t.Fatal("the window began no warming in ten seconds of frames")
		}
		d.frame(t)
	}
	d.input(func() { win.navigate(motionPageID) })
	for i := 0; win.stack.Switching(); i++ {
		if i == 10*120 {
			t.Fatal("the switch still runs after ten seconds of frames")
		}
		cold := len(win.cold)
		d.frame(t)
		if win.stack.Switching() && len(win.cold) != cold {
			t.Fatalf("frame %d of the switch warmed %d pages, want none while it runs", i, cold-len(win.cold))
		}
	}
}

// A fresh switch's first frame after the pointer rested on a sidebar
// row and left it styles and allocates as one with no rest before it
// (#577): the rest leaves the window's root and sidebar :hover, which
// no theme rule reads on them, so the page's widgets share the styles
// their match classes kept under the unhovered ancestors.
func TestAFreshSwitchAfterARestOnARowStylesAsOneWithout(t *testing.T) {
	d, win := frameWindow(t, treetest.DrawRecorded, gateSize(), "launcher")
	type work struct {
		cascades int
		allocs   uint64
	}
	fresh := func(rest bool) work {
		defer debug.SetGCPercent(debug.SetGCPercent(-1))
		win.navigate(barPageID)
		settle(t, d)
		win.navigate("launcher")
		settle(t, d)
		if rest {
			restOn(t, d, win, "osd")
			d.input(func() { pointAway(d.pointer, win) })
			settle(t, d)
		}
		win.drop(barPageID)
		d.input(func() { win.navigate(barPageID) })
		f := d.frame(t)
		return work{widget.CascadeCount(win.page), f.Allocs}
	}
	plain := fresh(false)
	rested := fresh(true)
	if rested.cascades > plain.cascades {
		t.Errorf("the first frame of a fresh switch to %s ran the cascade %d times after a rest on a sidebar row, %d without one", barPageID, rested.cascades, plain.cascades)
	}
	if !testbuild.AllocBudgetsHold {
		return
	}
	if limit := plain.allocs + plain.allocs/20; rested.allocs > limit {
		t.Errorf("the first frame of a fresh switch to %s allocated %d times after a rest on a sidebar row, %d without one, limit %d", barPageID, rested.allocs, plain.allocs, limit)
	}
}

// The first switch to a lys-wm page in a window allocates for its view
// as a later one does: the window normalised lys-wm's defaults as its
// config opened, off the loop, not in the first frame whose rows compare
// a key with its default (#577). The bound is the count measured at the
// owner's laptop size on 2026-12-19 in a process that drew none of the
// page's glyphs before, plus a tenth.
func TestTheFirstSwitchToAWMPageAllocatesForItsView(t *testing.T) {
	if !testbuild.AllocBudgetsHold {
		t.Skip("allocations count only in a build whose instrumentation does not allocate")
	}
	const budget = 12322
	defer debug.SetGCPercent(debug.SetGCPercent(-1))
	d, win := frameWindow(t, treetest.DrawRecorded, gateSize(), "osd")
	win.k.openWM()
	settle(t, d)
	if win.k.wm == nil {
		t.Fatal("the window has not opened lys-wm's config before the switch")
	}
	d.input(func() { win.navigate("wm-binds") })
	got := d.frame(t).Allocs
	if got > budget {
		t.Errorf("the first switch to wm-binds in the window allocated %d times, budget %d", got, budget)
	}
	if got == 0 {
		t.Error("the first switch to wm-binds in the window allocated nothing, want the view it builds")
	}
}

// ownRestyles is how often w's own node computed its style, past its
// children's sums.
func ownRestyles(w widget.Widget) int {
	n := widget.RestyleCount(w)
	var kids []widget.Widget
	switch c := w.(type) {
	case interface {
		AppendChildren([]widget.Widget) []widget.Widget
	}:
		kids = c.AppendChildren(nil)
	case interface{ Children() []widget.Widget }:
		kids = c.Children()
	}
	for _, k := range kids {
		n -= widget.RestyleCount(k)
	}
	return n
}

// A page's places style their own boxes once, when the layout reaches
// them: they are unmeasured until then, so the column holds them back
// without a cascade, and once it lays one out the place is linked under
// the page before it fills, so neither the box nor what it builds is
// styled alone and again under its ancestors (#577). A class added to a
// built place still restyles it, so the count is the work, not a blanket
// zero.
func TestAPagesPlacesAreStyledOnce(t *testing.T) {
	d, win := frameWindow(t, treetest.DrawRecorded, gateSize(), "launcher")
	win.drop(barPageID)
	d.input(func() { win.navigate(barPageID) })
	d.frame(t)
	settle(t, d)
	placed := 0
	for _, place := range win.page.places {
		if place.waiting() {
			t.Fatal("a place of the settled page still waits to build")
		}
		placed++
		if got := ownRestyles(place); got != 1 {
			t.Errorf("place %d styled its own box %d times, want once", placed, got)
		}
	}
	if placed == 0 {
		t.Fatal("the settled bar page holds no places")
	}
	next := win.page.places[0]
	before := ownRestyles(next)
	next.AddClass("settings-place-changed")
	settle(t, d)
	if got := ownRestyles(next); got <= before {
		t.Errorf("a class added to a place styled its box %d times, want it restyled past %d", got, before)
	}
}

// specRows are the paths of a page's rows, in the order the page numbers
// them: its own index and its targets hold one place for each.
func specRows(t *testing.T, win *window, id string) []string {
	t.Helper()
	spec, ok := pageByID(win.sections, id)
	if !ok {
		t.Fatalf("no %s page", id)
	}
	var out []string
	for _, s := range spec.sections {
		for _, r := range s.flatRows() {
			out = append(out, r.path)
		}
	}
	return out
}

// foldedAt is the folded section of the page the target at i stands in,
// nil for a row of a section the page shows whole.
func foldedAt(p *settingsPage, i int) *foldedSection {
	for _, d := range p.advanced {
		if i >= d.first && i < d.first+d.n {
			return d
		}
	}
	return nil
}

// builtPlaces counts the places among the page's targets from and to that
// a layout has filled.
func builtPlaces(p *settingsPage, from, to int) int {
	n := 0
	for _, r := range p.targets[from:to] {
		if r != nil {
			n++
		}
	}
	return n
}

// closedFolded settles the window on the motion page, whose folded
// sections a fresh switch leaves closed with their places reserved.
func closedFolded(t *testing.T, d *frames, win *window) *settingsPage {
	t.Helper()
	win.drop(motionPageID)
	d.input(func() { win.navigate(motionPageID) })
	d.frame(t)
	settle(t, d)
	if len(win.page.advanced) < 2 {
		t.Fatalf("the motion page holds %d folded sections, want the ones it shows closed", len(win.page.advanced))
	}
	return win.page
}

// A folded section's rows are places the page reserves and builds on the
// frame its disclosure opens, not before: a page that shows it pays for
// its header alone (#643).
func TestOpeningAFoldedSectionBuildsItsRowsOnThatFrame(t *testing.T) {
	d, win := frameWindow(t, treetest.DrawRecorded, gateSize(), "launcher")
	p := closedFolded(t, d, win)
	closed, opened := p.advanced[0], p.advanced[1]
	for _, s := range []*foldedSection{closed, opened} {
		if s.isOpen() || s.group.Visible() {
			t.Fatalf("the section at %d shows before its header was opened", s.first)
		}
		if got := builtPlaces(p, s.first, s.first+s.n); got != 0 {
			t.Fatalf("the closed section at %d built %d of its %d rows", s.first, got, s.n)
		}
	}
	d.input(func() { opened.button.OnClick() })
	d.frame(t)
	if !opened.isOpen() || !opened.group.Visible() {
		t.Error("the section whose header was opened stays folded")
	}
	if got := builtPlaces(p, opened.first, opened.first+opened.n); got != opened.n {
		t.Errorf("the frame that opened the section built %d of its %d rows, want every one on that frame", got, opened.n)
	}
	for i := opened.first; i < opened.first+opened.n; i++ {
		if p.targets[i].root.Bounds().Empty() {
			t.Errorf("the row %s has no place on the frame that opened its section", p.targets[i].path)
		}
	}
	if got := builtPlaces(p, closed.first, closed.first+closed.n); got != 0 {
		t.Errorf("opening one section built %d rows of the other, still closed", got)
	}
}

// A jump to a setting in a folded section opens the section, builds its
// rows and lands on the row the index names (#643).
func TestAJumpIntoAFoldedSectionsRowOpensItAndLands(t *testing.T) {
	d, win := frameWindow(t, treetest.DrawRecorded, gateSize(), "launcher")
	p := closedFolded(t, d, win)
	const path = "animations.interaction-duration"
	hit, ok := findSetting(win.index, path)
	if !ok || hit.page != motionPageID {
		t.Fatalf("%s is not a setting of the motion page", path)
	}
	folded := foldedAt(p, hit.row)
	if folded == nil || folded.isOpen() {
		t.Fatalf("%s stands outside a folded section, or in an open one", path)
	}
	if p.targets[hit.row] != nil {
		t.Fatalf("the row %s stands before its section opened", path)
	}
	d.input(func() { win.jump(hit) })
	d.frame(t)
	settle(t, d)
	if row := p.targets[hit.row]; row == nil || row.path != path {
		t.Fatalf("the jump landed on %v, want the row %s at place %d", row, path, hit.row)
	}
	if !folded.isOpen() || !widget.IsVisible(p.targets[hit.row].widget()) {
		t.Error("the row's folded section stayed closed, or kept the row out of sight")
	}
	if b, view := p.targets[hit.row].root.Bounds(), p.Bounds(); b.Empty() || b.Y < view.Y || b.Y+b.H > view.Y+view.H {
		t.Errorf("the row revealed at %+v is not shown in the page's view %+v", b, view)
	}
	if got := builtPlaces(p, folded.first, folded.first+folded.n); got != folded.n {
		t.Errorf("the section built %d of its %d rows, want every one the jump needs", got, folded.n)
	}
	for _, other := range p.advanced {
		if other != folded && builtPlaces(p, other.first, other.first+other.n) != 0 {
			t.Errorf("the jump built rows of the section at %d, which is closed", other.first)
		}
	}
}

// A reveal of a row in a folded section opens it and lands on the row,
// every row of the page keeping its place among its targets (#643).
func TestARevealIntoAFoldedSectionOpensItAndLands(t *testing.T) {
	d, win := frameWindow(t, treetest.DrawRecorded, gateSize(), "launcher")
	p := closedFolded(t, d, win)
	rows := specRows(t, win, motionPageID)
	if len(rows) != len(p.targets) {
		t.Fatalf("the page reserves %d places for its %d rows", len(p.targets), len(rows))
	}
	const path = "animations.exit-duration"
	at := slices.Index(rows, path)
	folded := foldedAt(p, at)
	if folded == nil || folded.isOpen() {
		t.Fatalf("%s stands outside a folded section, or in an open one", path)
	}
	if got := builtPlaces(p, folded.first, folded.first+folded.n); got != 0 {
		t.Fatalf("the section at %d built %d of its %d rows before the reveal, want them held back", folded.first, got, folded.n)
	}
	if row := p.reveal(at, nil); row == nil || row.path != path {
		t.Fatalf("the reveal landed on %v, want the row %s", row, path)
	}
	if !folded.isOpen() {
		t.Error("the revealed row's folded section stayed closed")
	}
	for i, want := range rows {
		if row := p.targets[i]; row != nil && row.path != want {
			t.Errorf("target %d holds the row %s, want %s: the reserved places shifted the rows after them", i, row.path, want)
		}
	}
	if row := p.targets[at]; row == nil || row.path != path {
		t.Errorf("the row at place %d is %v once revealed, want %s", at, row, path)
	}
}

// The page holds every row it did before once its folded sections are
// open: the places the page reserved fill in the order the page numbers
// its rows, and it stands as whole as it ever did (#643).
func TestTheSettledPageHoldsEveryRowItDid(t *testing.T) {
	d, win := frameWindow(t, treetest.DrawRecorded, gateSize(), "launcher")
	p := closedFolded(t, d, win)
	rows := specRows(t, win, motionPageID)
	if len(p.rows) >= len(rows) {
		t.Fatalf("the page holds all %d of its rows with its folded sections closed", len(rows))
	}
	for _, s := range slices.Clone(p.advanced) {
		d.input(func() { s.button.OnClick() })
		d.frame(t)
		settle(t, d)
	}
	if len(p.rows) != len(rows) {
		t.Fatalf("the page holds %d rows once every section is open, want its %d", len(p.rows), len(rows))
	}
	for i, want := range rows {
		if p.targets[i] == nil || p.targets[i].path != want {
			t.Errorf("target %d holds %v, want the row %s", i, p.targets[i], want)
		}
	}
	for _, r := range p.rows {
		if !widget.IsVisible(r.widget()) || r.root.Bounds().Empty() {
			t.Errorf("the row %s has no place once the page's sections are open", r.path)
		}
	}
	if whole := widget.CountWidgets(p); whole > 1970 {
		t.Errorf("the motion page stands at %d widgets once every section is open, budget 1970", whole)
	}
}

// A page one tall section dominates builds that section's rows as its
// reach advances too (#577): the first frame builds the binds its view
// meets and leaves the rest of the list waiting, and once it settles
// every bind has its place and nothing is left to build.
func TestTheFirstFrameOfATallSectionBuildsOnlyItsView(t *testing.T) {
	d, win := frameWindow(t, treetest.DrawRecorded, gateSize(), "launcher")
	win.drop("wm-binds")
	d.input(func() { win.navigate("wm-binds") })
	d.frame(t)
	binds := firstPart[*shortcutTable](t, win.page).main
	first := widget.CountWidgets(win.page)
	built, rows := builtCards(binds), len(binds.cards)
	waiting := waitingPlaces(binds.widget())
	if waiting == 0 || built == 0 {
		t.Fatalf("the first frame built %d of the %d binds, %d places waiting; want its view built and the rest held back", built, rows, waiting)
	}
	if limit := rows * tallListShare / 100; built > limit {
		t.Errorf("the first frame built %d of the %d binds, want at most %d, the ones its view meets", built, rows, limit)
	}
	view := win.page.Bounds()
	for i, cd := range binds.cards {
		if cd.root == nil {
			continue
		}
		if b := cd.root.Bounds(); b.Y >= view.Y+view.H+2*b.H {
			t.Errorf("the first frame built bind %d at %+v, past the view %+v and the card below it", i, b, view)
		}
	}
	settle(t, d)
	whole := widget.CountWidgets(win.page)
	if limit := whole * tallSectionShare / 100; first > limit {
		t.Errorf("the first frame of wm-binds built %d of its widgets, want at most %d of the page's %d, the rest landing after it", first, limit, whole)
	}
	if got := builtCards(binds); got != rows {
		t.Errorf("%d of the %d binds stand once the window settled, want every one", got, rows)
	}
	if got := waitingPlaces(win.page); got != 0 {
		t.Errorf("%d places wait once the window settled, want nothing left to build", got)
	}
	for _, r := range win.page.rows {
		if widget.IsVisible(r.widget()) && r.root.Bounds().Empty() {
			t.Errorf("wm-binds' row %s has no place once the window settled", r.path)
		}
	}
	for i, cd := range binds.cards {
		if cd.root == nil || cd.root.Bounds().Empty() {
			t.Errorf("bind %d has no place once the window settled", i)
		}
	}
}

// builtCards counts the cards of a list a layout has built.
func builtCards(c *cardList) int {
	n := 0
	for _, cd := range c.cards {
		if cd.root != nil {
			n++
		}
	}
	return n
}

// waitingPlaces counts the places in w's tree a layout has yet to reach.
func waitingPlaces(w widget.Widget) int {
	n := 0
	treetest.Walk(w, func(x widget.Widget) {
		if d, ok := x.(*widget.Deferred); ok && d.Waiting() {
			n++
		}
	})
	return n
}

// pickFirstFrame draws the first frame of the switch pick makes, and
// counts what it does to the page coming in: the pages built, and the
// widgets of the page open after it styled and arranged.
func pickFirstFrame(t *testing.T, d *frames, win *window, pick func()) (built, restyles, arranges int) {
	t.Helper()
	builds := win.k.builds
	restyled, arranged := map[*settingsPage]int{}, map[*settingsPage]int{}
	for _, p := range win.pages {
		restyled[p.root], arranged[p.root] = widget.RestyleCount(p.widget()), widget.ArrangeCount(p.widget())
	}
	d.input(pick)
	d.frame(t)
	return win.k.builds - builds, widget.RestyleCount(win.page) - restyled[win.page], widget.ArrangeCount(win.page) - arranged[win.page]
}

// keyPick moves the keys onto the sidebar row of the page id and picks
// it with Enter, at once: no rest on the row builds it.
func keyPick(t *testing.T, d *frames, win *window, id string) func() {
	t.Helper()
	spec, ok := pageByID(win.sections, id)
	if !ok {
		t.Fatalf("no page %q", id)
	}
	row := sidebarItem(t, win, spec.navKey)
	return func() {
		if err := d.pointer.SetFocus(row); err != nil {
			t.Fatal(err)
		}
		d.pointer.KeyAction(widget.KeyEnter, 0)
	}
}

// pointAtOn brings the sidebar's row for the page id where a pointer
// at its centre reaches it, revealing it when it lay outside the window
// or under another widget (the sidebar's search), and moves the pointer
// onto that centre, which it returns.
func pointAtOn(t *testing.T, d *frames, win *window, id string) widget.Point {
	t.Helper()
	spec, ok := pageByID(win.sections, id)
	if !ok {
		t.Fatalf("no page %q", id)
	}
	row := sidebarItem(t, win, spec.navKey)
	if !reaches(win, row) {
		widget.RevealRect(row, row.Bounds())
		d.frame(t)
	}
	if !reaches(win, row) {
		t.Fatalf("a pointer at the centre of the sidebar row of %q at %v reaches %T, not the row, after revealing it", id, row.Bounds(), win.root.HitTest(midpoint(row)))
	}
	at := midpoint(row)
	d.input(func() { d.pointer.Move(at) })
	return at
}

// reaches reports whether a pointer at the centre of w's bounds lands on
// w or a widget inside it.
func reaches(win *window, w *widget.Button) bool {
	if w.Bounds().Empty() {
		return false
	}
	hit := win.root.HitTest(midpoint(w))
	in := false
	treetest.Walk(w, func(x widget.Widget) { in = in || x == hit })
	return in
}

// quickClick moves the pointer onto the sidebar row of the page id,
// draws the frame its hover paints, and returns the click on it, too
// soon after for the rest on the row to have built the page ahead.
func quickClick(t *testing.T, d *frames, win *window, id string) func() {
	t.Helper()
	settle(t, d)
	at := pointAtOn(t, d, win, id)
	d.frame(t)
	return func() {
		d.pointer.Press(evdev.BTNLeft, at, 0, widget.NoInputTime)
		d.pointer.Release(evdev.BTNLeft, at, widget.NoInputTime)
	}
}

// searchJump types query into the search, which rests on its hits,
// and returns Enter's jump to the first.
func searchJump(t *testing.T, d *frames, win *window, query string) func() {
	t.Helper()
	d.input(func() { win.search.SetText(query) })
	settle(t, d)
	return func() { win.search.OnActivate(win.search.Text()) }
}

// The first frame of a key pick of the page below the open one, and of
// a search's jump to its first hit, switches to a page built ahead once
// the window was idle (#577): it builds no page, and styles and arranges
// as little of the page coming in as a switch to a page shown before,
// where a page built for the switch styles and arranges its view, at
// least the hundreds TestTheFirstFrameOfANewPageLaysOutItsView bounds.
func TestAKeyPickOrSearchJumpSwitchesToAPageBuiltAhead(t *testing.T) {
	d, win := frameWindow(t, treetest.DrawRecorded, gateSize(), "launcher")
	_, next := neighbours(win.sections, "launcher")
	for _, sw := range []struct {
		name string
		pick func() func()
		page func() string
	}{
		{"a key pick of " + next, func() func() { return keyPick(t, d, win, next) }, func() string { return next }},
		{"a search jump", func() func() { return searchJump(t, d, win, "borders") }, func() string { hit, _ := win.results.first(); return hit.page }},
	} {
		pick := sw.pick()
		want := sw.page()
		built, restyles, arranges := pickFirstFrame(t, d, win, pick)
		if win.pageID != want {
			t.Fatalf("%s opened %q, want %q", sw.name, win.pageID, want)
		}
		if built != 0 {
			t.Errorf("the first frame of %s built %d pages, want the one built ahead shown", sw.name, built)
		}
		if limit := aheadSwitchWork; restyles > limit || arranges > limit {
			t.Errorf("the first frame of %s styled %d and arranged %d of the page's widgets, want at most %d each", sw.name, restyles, arranges, limit)
		}
		settle(t, d)
	}
	win.navigate("launcher")
	settle(t, d)
	win.drop(next)
	built, restyles, _ := pickFirstFrame(t, d, win, keyPick(t, d, win, next))
	if built != 1 || restyles <= aheadSwitchWork {
		t.Errorf("a key pick of %q, not built ahead, built %d pages and styled %d widgets in its first frame, want it built and its view styled", next, built, restyles)
	}
}

// aheadSwitchWork bounds the widgets of a page built ahead that the
// first frame of a switch to it styles, and arranges.
const aheadSwitchWork = 64

// wheelToEnd scrolls the page open in win from its top to its end a
// wheel step a frame, the first pass over its rows, drawing each step.
func wheelToEnd(t *testing.T, d *frames, win *window) scenario {
	t.Helper()
	s := scenario{name: "wheel to the end"}
	for range 400 {
		_, before := win.page.Offset()
		wheelStep(win.page.Scroll)
		if _, y := win.page.Offset(); y == before {
			return s
		}
		s.frames = append(s.frames, d.frame(t))
	}
	t.Fatal("the page still scrolls after 400 wheel steps")
	return s
}

// everyStepCopies fails each step of s that repainted the page's view
// rather than copying it.
func everyStepCopies(t *testing.T, page string, s scenario) {
	t.Helper()
	if len(s.frames) == 0 {
		t.Fatalf("%s does not scroll", page)
	}
	for i, f := range s.frames {
		if f.Copied != 1 {
			t.Errorf("%s wheel step %d of %d copied %d of %d moves and painted %d device px, want its view copied", page, i+1, len(s.frames), f.Copied, f.Moves, f.Painted)
		}
	}
}

// The first scroll through a page of dropdowns showing a swatch copies
// every step (#537): a dropdown's face icon is laid out with the page,
// so painting a dropdown as it comes into view drops no layout.
func TestTheFirstScrollOverFaceIconsCopiesEveryStep(t *testing.T) {
	d, win := frameWindow(t, treetest.DrawRecorded, gateSize(), "wm-windows")
	everyStepCopies(t, "wm-windows", wheelToEnd(t, d, win))
}

// A wheel step reaching the end of a page whose end falls between
// device pixels at the owner's scale copies its view (#538), as every
// step before it does.
func TestAScrollOntoAPagesEndCopiesItsLastStep(t *testing.T) {
	for _, page := range []string{"osd", "lock", "dock"} {
		d, win := frameWindow(t, treetest.DrawRecorded, gateSize(), page)
		wheelToEnd(t, d, win)
		win.page.SetOffset(0, 0)
		settle(t, d)
		everyStepCopies(t, page, wheelToEnd(t, d, win))
	}
}

// TestResizeFocusAndThemeFramesDoBoundedWork is the gate of the
// interactions a window owes as much as a scroll: an edge drag, a frame
// a configure, lays the page out once, readies its pixel buffer only as
// it outgrows it, moves the centred page column by whole device pixels
// and repaints what the size changed, the window then showing what
// painting it whole would, allocating little; a Tab step through the
// window, from its first stop on, repaints the two focus rings and
// nothing else; and an accent change restyles the window in one frame
// within its allocation budget and then rests. It counts work, never
// time.
func TestResizeFocusAndThemeFramesDoBoundedWork(t *testing.T) {
	size := gateSize()
	d, win := frameWindow(t, treetest.DrawRecorded, size, "launcher")
	drag := scenario{name: "edge drag"}
	buffers := 0
	for i := range 60 {
		step := min(i, 59-i) + 1
		d.Resize(size.W-12*step, size.H-8*step)
		f := d.frame(t)
		drag.frames = append(drag.frames, f)
		buffers += f.Buffers
		if f.Arranges > 1 {
			t.Errorf("resize frame %d arranged the root %d times, want once", i, f.Arranges)
		}
		if i%15 == 0 {
			d.CheckWhole(t)
		}
	}
	if got, limit := median(drag.frames, func(f frameStat) uint64 { return f.Allocs }), uint64(128); testbuild.AllocBudgetsHold && got > limit {
		t.Errorf("a resize frame allocates %d times at the median, budget %d", got, limit)
	}
	window := d.DeviceRect(render.Rect{W: size.W, H: size.H})
	if got, limit := median(drag.frames, func(f frameStat) int { return f.Painted }), window.W*window.H/20; got > limit {
		t.Errorf("a corner drag frame paints %d device px at the median, want the bands the size changed and the strip the page column left, at most %d", got, limit)
	}
	if got := median(drag.frames, func(f frameStat) int { return f.Copied }); got != 1 {
		t.Errorf("a corner drag frame copies %d moves at the median, want the page column moved by whole device pixels", got)
	}
	if buffers > 0 {
		t.Errorf("a drag within the window's first size readied %d pixel buffers, want none", buffers)
	}
	d.Resize(size.W, size.H)
	settle(t, d)
	bottom := scenario{name: "bottom edge drag"}
	for i := range 20 {
		d.Resize(size.W, size.H-8*(min(i, 19-i)+1))
		bottom.frames = append(bottom.frames, d.frame(t))
	}
	if got, limit := median(bottom.frames, func(f frameStat) int { return f.Painted }), d.DeviceRect(render.Rect{W: size.W}).W*40; got > limit {
		t.Errorf("a bottom edge drag frame paints %d device px at the median, want the bands along the bottom, at most %d", got, limit)
	}
	d.Resize(size.W, size.H)
	settle(t, d)
	if err := d.pointer.SetFocus(nil); err != nil {
		t.Fatal(err)
	}
	settle(t, d)
	tab := scenario{name: "Tab"}
	ring := func(w widget.Widget) int {
		if w == nil {
			return 0
		}
		r := d.DeviceRect(render.UniformInsets(2).Grow(widget.FocusRingRect(w)))
		return r.W * r.H
	}
	for i := range 12 {
		left := d.pointer.Focused()
		d.input(func() { d.pointer.FocusNext() })
		f := d.frame(t)
		if _, ok := d.pointer.Focused().(widget.Boundser); !ok {
			t.Fatalf("Tab step %d focuses %T, which has no bounds", i, d.pointer.Focused())
		}
		if got, limit := f.Painted, ring(left)+ring(d.pointer.Focused()); got > limit {
			t.Errorf("Tab step %d onto %T paints %d device px, want the two focus rings, at most %d", i, d.pointer.Focused(), got, limit)
		}
		tab.frames = append(tab.frames, f)
	}
	if got, limit := median(tab.frames, func(f frameStat) uint64 { return f.Allocs }), uint64(128); testbuild.AllocBudgetsHold && got > limit {
		t.Errorf("a Tab step allocates %d times at the median, budget %d", got, limit)
	}
	settle(t, d)
	next := *win.k.store.svc.Config()
	next.Styling.Palette.Primary, _ = config.ParseHexColor("#ff8800")
	d.theme.Precompile(&next)
	cascades := widget.CascadeCount(win.root)
	d.input(func() { d.theme.SetConfig(&next) })
	f := d.frame(t)
	if f.Arranges > 2 {
		t.Errorf("the accent change arranged the root %d times, want at most twice", f.Arranges)
	}
	if got, limit := widget.CascadeCount(win.root)-cascades, 150; got > limit {
		t.Errorf("the accent change ran %d cascades, budget %d", got, limit)
	}
	if got, limit := f.Painted, 2_100_000; got > limit {
		t.Errorf("the accent change's frame paints %d device px, want what reads the theme, at most %d", got, limit)
	}
	if got, limit := f.Allocs, uint64(1100); testbuild.AllocBudgetsHold && got > limit {
		t.Errorf("the accent change's frame allocates %d times, budget %d", got, limit)
	}
	for i := range 3 {
		if f := d.frame(t); f.Painted > d.DeviceRect(render.Rect{W: size.W, H: size.H}).W*8 {
			t.Errorf("frame %d after the accent change still paints %d device px, want the window at rest", i+1, f.Painted)
		}
	}
}

// shownOps is what showing the page first records, in a window of its
// own that switches at once: its first paint.
func shownOps(t *testing.T, page string) int {
	t.Helper()
	d, win := frameWindow(t, treetest.DrawRecorded, gateSize(), "launcher")
	win.stack.SetTransition(widget.StackNone, 0)
	win.navigate(page)
	return d.frame(t).Ops
}

// switchOps bounds what a switch's first frame records besides the page
// coming in: the stack's box and the cross-fade's composite.
const switchOps = 16

// pageOps is what painting the open page whole records, once the window
// settled: the most a switch's first frame may paint of the pages.
func pageOps(t *testing.T, d *frames, win *window) int {
	t.Helper()
	settle(t, d)
	win.page.Invalidate()
	return d.frame(t).Ops
}

// TestFrameCostReport measures scrolling the longest page, switching
// between heavy pages, to one shown before, to one built ahead and to
// each of reportPages built for the switch, picked in code and by a
// click too quick for the rest on its row to build it ahead, and as the
// first switch in a new window once it settled, at the owner's laptop
// size and at 1920x1080, on the CPU renderer and on Vulkan when
// LYS_TEST_GPU names a device (the numbers
// ui/bench/baseline.md records), under the collector setting lys-settings
// runs with (gcpolicy), whose cycles the frames share the CPU with. It
// runs only when LYS_FRAMECOST is set: the times are for reading, not
// for gating.
func TestFrameCostReport(t *testing.T) {
	treetest.RequireFrameCost(t)
	percent := debug.SetGCPercent(-1)
	debug.SetGCPercent(percent)
	limit := debug.SetMemoryLimit(-1)
	t.Cleanup(func() {
		debug.SetGCPercent(percent)
		debug.SetMemoryLimit(limit)
	})
	gcpolicy.Apply(gcpolicy.Application)
	for _, mode := range treetest.ReportModes() {
		for _, size := range treetest.ReportSizes {
			d, win := frameWindow(t, mode, size, "launcher")
			tag := size.Tag(mode) + " "
			t.Log(tag, scrollSteps(t, d, win, "launcher wheel", 20, wheelStep))
			t.Log(tag, scrollSteps(t, d, win, "launcher touchpad 7.3 px", 60, touchpadStep))
			for _, sw := range [][3]string{{"launcher", "wm-binds", "new"}, {"wm-binds", "launcher", "kept"}, {"bar", "theme", "new"}, {"theme", "bar", "kept"}} {
				first, fade := switchPages(t, d, win, sw[0], sw[1], sw[2])
				t.Log(tag, first)
				t.Log(tag, fade)
			}
			t.Log(tag, restOn(t, d, win, "osd"))
			first, fade := switchTo(t, d, win, "osd", "bar -> osd, built ahead")
			t.Log(tag, first)
			t.Log(tag, fade)
			t.Log(tag, typeQuery(t, d, win, "display"))
			for _, page := range reportPages {
				win.navigate("osd")
				settle(t, d)
				win.drop(page)
				first, _ := switchTo(t, d, win, page, "osd -> "+page+", new")
				t.Log(tag, first)
			}
			for _, page := range reportPages {
				win.navigate("osd")
				settle(t, d)
				win.drop(page)
				first, fade := switchBy(t, d, win, quickClick(t, d, win, page), "osd -> "+page+", quick click")
				t.Log(tag, first)
				t.Log(tag, fade)
				pointAway(d.pointer, win)
			}
			for _, page := range reportPages {
				previous, next := neighbours(win.sections, page)
				win.navigate(page)
				settle(t, d)
				for _, nb := range []string{next, previous} {
					first, _ := switchBy(t, d, win, keyPick(t, d, win, nb), page+" -> "+nb+", key pick")
					t.Log(tag, first)
					win.navigate(page)
					settle(t, d)
				}
			}
			for _, query := range []string{"focus", "dock", "repeat", "accent"} {
				win.navigate("osd")
				settle(t, d)
				first, _ := switchBy(t, d, win, searchJump(t, d, win, query), "osd -> search "+query+" jump")
				t.Log(tag, first)
			}
			for _, page := range reportPages {
				t.Run(page, func(t *testing.T) {
					d, win := presentedWindow(t, mode, size, "osd")
					first, _ := switchTo(t, d, win, page, "osd -> "+page+", the first in a new window")
					t.Log(tag, first)
				})
			}
		}
	}
}

// Each report size points at its own layout: the pointer away from the
// sidebar lands on that window's corner, and every page the report
// quick-clicks has its sidebar row laid out in that window, where a
// click reaches it, once the report brings it there: the click switches
// to the page, where one landing on the sidebar's search over a row
// scrolled under it measured no switch at all.
func TestEveryReportSizePointsAtItsOwnLayout(t *testing.T) {
	for _, size := range treetest.ReportSizes {
		d, win := frameWindow(t, treetest.DrawRecorded, size, "launcher")
		b := win.root.Bounds()
		at := awayPoint(win)
		if !b.Contains(at.X, at.Y) {
			t.Errorf("the pointer points away at %v, outside the %v window %v", at, size.Tag(treetest.DrawRecorded), b)
		}
		if want := (widget.Point{X: b.X + b.W - 1, Y: b.Y + b.H - 1}); at != want {
			t.Errorf("the pointer points away at %v in the %v window, want its own corner %v", at, size.Tag(treetest.DrawRecorded), want)
		}
		if s := win.stack.Bounds(); !s.Contains(at.X, at.Y) {
			t.Errorf("the pointer points away at %v, off the page %v of the %v window", at, s, size.Tag(treetest.DrawRecorded))
		}
		for _, id := range reportPages {
			win.navigate("osd")
			settle(t, d)
			d.input(quickClick(t, d, win, id))
			d.frame(t)
			if win.pageID != id {
				t.Errorf("a quick click on the sidebar row of %s in the %v window left %s open", id, size.Tag(treetest.DrawRecorded), win.pageID)
			}
			pointAway(d.pointer, win)
		}
	}
}

// reportPages are the pages whose first frames cost the most (#523).
var reportPages = []string{"bar", "thresholds", "launcher", "motion", "wm-pointer", "wm-keyboard", "wm-windows", "launcher-modes", "wm-binds"}

// buildCost is what building a page costs in allocations, and the
// parses of lys-wm's files and scans of the installed apps it ran.
func buildCost(k *kit, spec pageSpec) (allocs uint64, parses, scans int) {
	parsed, scanned := 0, 0
	if k.wm != nil {
		parsed = k.wm.parses
	}
	if k.installed != nil {
		scanned = k.installed.scans
	}
	var p *settingsPage
	allocs = testbuild.Mallocs(func() { p = buildPage(k, spec) })
	p.close()
	if k.wm != nil {
		parses = k.wm.parses - parsed
	}
	if k.installed != nil {
		scans = k.installed.scans - scanned
	}
	return allocs, parses, scans
}

// TestAFreshPageBuildReadsNothingShared gates what building a page
// again costs, on the heaviest pages: lys-wm's schema asked for once a
// window, its files parsed and the installed apps scanned once a change,
// not again for each page or row, and the build's allocations.
func TestAFreshPageBuildReadsNothingShared(t *testing.T) {
	k := testKit(t, "")
	sections := layout(k.store.svc.Config(), k.parts)
	for _, page := range []struct {
		id     string
		allocs uint64
	}{{"launcher", 18000}, {"wm-binds", 26000}, {"theme", 8700}, {"wm-outputs", 6800}} {
		spec, ok := pageByID(sections, page.id)
		if !ok {
			t.Fatalf("no %s page", page.id)
		}
		buildCost(k, spec)
		wm := k.wm
		allocs, parses, scans := buildCost(k, spec)
		if testbuild.AllocBudgetsHold && allocs > page.allocs {
			t.Errorf("building %s again allocates %d times, budget %d", page.id, allocs, page.allocs)
		}
		if k.wm != wm {
			t.Errorf("building %s again asked lys-wm for its schema again", page.id)
		}
		if parses != 0 || scans != 0 {
			t.Errorf("building %s again parsed lys-wm's files %d times and scanned the installed apps %d times, want neither", page.id, parses, scans)
		}
	}
}
