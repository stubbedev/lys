package client

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/xkb"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/widget"

	"github.com/stubbedev/lys/mail/internal/client/locale"
	"github.com/stubbedev/lys/mail/mailapi"
)

var layoutNames = map[layout]string{wideLayout: "wide", stackedLayout: "stacked", narrowLayout: "narrow"}

func (l layout) String() string { return layoutNames[l] }

func TestTheLayoutIsTheRoomiestTheWidthHoldsAndAThresholdKeepsTheLayoutItHas(t *testing.T) {
	r := room{sidebar: 240, list: 400, reader: 576, slack: 32}
	wideHidden, wideShown, stacked := 400+576, 240+400+576, 240+400
	for _, c := range []struct {
		showing layout
		width   int
		sidebar Sidebar
		want    layout
	}{
		{wideLayout, 1440, SidebarShown, wideLayout},
		{wideLayout, wideShown, SidebarShown, wideLayout},
		{wideLayout, wideShown - 1, SidebarShown, stackedLayout},
		{wideLayout, wideShown - 1, SidebarHidden, wideLayout},
		{wideLayout, wideHidden - 1, SidebarHidden, stackedLayout},
		{stackedLayout, wideHidden, SidebarHidden, stackedLayout},
		{stackedLayout, wideHidden + r.slack - 1, SidebarHidden, stackedLayout},
		{stackedLayout, wideHidden + r.slack, SidebarHidden, wideLayout},
		{stackedLayout, wideShown + r.slack, SidebarShown, wideLayout},
		{stackedLayout, 970, SidebarShown, stackedLayout},
		{stackedLayout, stacked, SidebarHidden, stackedLayout},
		{stackedLayout, stacked - 1, SidebarHidden, narrowLayout},
		{narrowLayout, stacked, SidebarHidden, narrowLayout},
		{narrowLayout, stacked + r.slack, SidebarHidden, stackedLayout},
		{narrowLayout, wideHidden + r.slack, SidebarHidden, wideLayout},
		{narrowLayout, 600, SidebarShown, narrowLayout},
		{wideLayout, 600, SidebarHidden, narrowLayout},
		{wideLayout, 0, SidebarHidden, narrowLayout},
	} {
		t.Run(fmt.Sprintf("%v-%d-%s", c.showing, c.width, sidebarNames[c.sidebar]), func(t *testing.T) {
			got := r.fit(c.showing, c.width, c.sidebar)
			if got != c.want {
				t.Fatalf("got %v, want %v", got, c.want)
			}
			for range 5 {
				if again := r.fit(got, c.width, c.sidebar); again != got {
					t.Fatalf("laid out again at %d the window went %v from %v", c.width, again, got)
				}
			}
		})
	}
}

// resize lays the window out w x h and reports the layout it took.
func (hs *harness) resize(w, h int) layout {
	var l layout
	hs.run(func() {
		widget.ArrangeOwn(hs.c.Root(), render.Rect{W: w, H: h})
		l = hs.c.panes.showing()
	})
	return l
}

// dividers are the split panes of the layout showing, outermost first.
func (hs *harness) dividers() []*widget.Paned {
	var out []*widget.Paned
	hs.run(func() { out = treetest.All[*widget.Paned](hs.c.panes.adaptive) })
	return out
}

func (hs *harness) bounds(w widget.Boundser) render.Rect {
	var b render.Rect
	hs.run(func() { b = w.Bounds() })
	return b
}

func TestTheWindowStacksTheReaderUnderTheListWhenNarrowAndSwitchesBackKeepingEachLayoutsDividers(t *testing.T) {
	hs := newHarness(t, busyMailbox(t))
	hs.start()
	hs.pickMessage(t, readingSubject)
	r := hs.c.cfg.room()
	list, read := hs.c.messages.root, hs.c.reader.root
	for _, c := range []struct {
		w, h int
		want layout
	}{{1440, 900, wideLayout}, {970, 1730, stackedLayout}, {600, 900, narrowLayout}} {
		if got := hs.resize(c.w, c.h); got != c.want {
			t.Fatalf("at %dx%d the window is %v, want %v", c.w, c.h, got, c.want)
		}
		lb, rb := hs.bounds(list), hs.bounds(read)
		if c.want == wideLayout {
			if rb.X < lb.X+lb.W || rb.W < r.reader {
				t.Errorf("wide, the reader at %+v is not beside the list at %+v, %d wide at least", rb, lb, r.reader)
			}
			continue
		}
		if rb.Y < lb.Y+lb.H || rb.W != c.w || lb.W != c.w {
			t.Errorf("%v, the reader at %+v is not under the list at %+v across the %d px", c.want, rb, lb, c.w)
		}
	}

	wideNeed, stackedNeed := r.need(wideLayout, SidebarHidden), r.need(stackedLayout, SidebarHidden)
	hs.resize(1440, 900)
	wideList := hs.dividers()[1]
	hs.run(func() { wideList.SetPosition(1440) })
	hs.resize(1440, 900)
	if rb := hs.bounds(read); rb.W < r.reader {
		t.Errorf("with the list dragged to the far side the reader is %d wide, under its %d", rb.W, r.reader)
	}
	hs.run(func() { wideList.SetPosition(hs.c.cfg.px(listW) + 60) })
	for _, step := range []struct {
		w    int
		want layout
	}{
		{wideNeed, wideLayout},
		{wideNeed, wideLayout},
		{wideNeed - 1, stackedLayout},
		{wideNeed, stackedLayout},
		{wideNeed + r.slack - 1, stackedLayout},
		{wideNeed + r.slack, wideLayout},
		{stackedNeed - 1, narrowLayout},
		{stackedNeed, narrowLayout},
		{stackedNeed + r.slack, stackedLayout},
		{stackedNeed + r.slack, stackedLayout},
	} {
		if got := hs.resize(step.w, 900); got != step.want {
			t.Fatalf("at %d the window is %v, want %v", step.w, got, step.want)
		}
	}
	stackedList := hs.dividers()[1]
	hs.run(func() { stackedList.SetPosition(300) })
	hs.resize(600, 900)
	narrowList := hs.dividers()[0]
	hs.run(func() { narrowList.SetPosition(250) })
	for _, step := range []struct {
		w     int
		want  layout
		split *widget.Paned
		at    int
	}{
		{1440, wideLayout, wideList, hs.c.cfg.px(listW) + 60},
		{970, stackedLayout, stackedList, 300},
		{600, narrowLayout, narrowList, 250},
		{970, stackedLayout, stackedList, 300},
		{1440, wideLayout, wideList, hs.c.cfg.px(listW) + 60},
	} {
		if got := hs.resize(step.w, 900); got != step.want {
			t.Fatalf("at %d the window is %v, want %v", step.w, got, step.want)
		}
		var at int
		hs.run(func() { at = step.split.Position() })
		if at != step.at || !slices.Contains(hs.dividers(), step.split) {
			t.Errorf("back %v, its list divider stands at %d, want the %d it was left at", step.want, at, step.at)
		}
	}
}

func TestAFirstStartHidesTheSidebarAndOpensOnAllInboxes(t *testing.T) {
	hs := newHarness(t, twoAccounts(t))
	hs.start()
	if got := hs.resize(1440, 900); got != wideLayout {
		t.Fatalf("at 1440 the window is %v", got)
	}
	var visible bool
	hs.run(func() { visible = widget.IsVisible(hs.c.side.root) })
	if src := hs.c.messages.source(); src != Unified() || visible {
		t.Fatalf("a first start opened %+v with the sidebar shown %t; want All Inboxes with it hidden", src, visible)
	}
	if lb := hs.bounds(hs.c.messages.root); lb.X != 0 {
		t.Errorf("the list starts %d px in, want the hidden sidebar's room", lb.X)
	}
	if want := locale.T().Get("mail-unified-inbox"); hs.title != want {
		t.Errorf("the window is titled %q, want %q", hs.title, want)
	}
}

func (hs *harness) sidebarButton(t *testing.T, key string) *widget.Button {
	t.Helper()
	var b *widget.Button
	hs.run(func() { b = treetest.Button(t, hs.c.messages.root, locale.T().Get(key)+" (F9)") })
	return b
}

func recalled(t *testing.T, m Memory) Sidebar {
	t.Helper()
	r, err := m.Recall()
	if err != nil {
		t.Fatal(err)
	}
	return r.Sidebar
}

func TestTheSidebarTogglesBesideTheListAndTheChoiceOutlivesARestart(t *testing.T) {
	memory := StateIn(t.TempDir())
	hs := newHarnessRemembering(t, twoAccounts(t), func(*config.StylingConfig) {}, memory)
	hs.start()
	shown := func() bool {
		var on bool
		hs.run(func() { on = widget.IsVisible(hs.c.side.root) && !hs.c.side.root.Bounds().Empty() })
		return on
	}
	for _, c := range []struct {
		w            int
		hidden, seen layout
	}{{1440, wideLayout, wideLayout}, {1100, wideLayout, stackedLayout}, {970, stackedLayout, stackedLayout}} {
		if got := hs.resize(c.w, 900); got != c.hidden || shown() {
			t.Fatalf("at %d with the sidebar hidden the window is %v, the sidebar shown %t", c.w, got, shown())
		}
		show := hs.sidebarButton(t, "mail-sidebar-show")
		hs.do(show.OnClick)
		if got := hs.resize(c.w, 900); got != c.seen || !shown() || recalled(t, memory) != SidebarShown {
			t.Fatalf("at %d the button left the window %v, the sidebar shown %t, remembered %v", c.w, got, shown(), recalled(t, memory))
		}
		if sb, lb := hs.bounds(hs.c.side.root), hs.bounds(hs.c.messages.root); sb.X != 0 || lb.X < sb.W {
			t.Errorf("at %d the sidebar at %+v is not beside the list at %+v", c.w, sb, lb)
		}
		hs.sidebarButton(t, "mail-sidebar-hide")
		hs.key(hs.c.side.list, xkb.KeyF9, 0)
		if got := hs.resize(c.w, 900); got != c.hidden || shown() || recalled(t, memory) != SidebarHidden {
			t.Fatalf("at %d F9 left the window %v, the sidebar shown %t, remembered %v", c.w, got, shown(), recalled(t, memory))
		}
		if hs.focus != widget.Widget(hs.c.messages.list) {
			t.Errorf("at %d hiding the sidebar it held left the keyboard on %T", c.w, hs.focus)
		}
	}

	hs.resize(1440, 900)
	hs.key(nil, xkb.KeyF9, 0)
	again := newHarnessRemembering(t, twoAccounts(t), func(*config.StylingConfig) {}, memory)
	again.start()
	again.resize(1440, 900)
	var visible bool
	again.run(func() {
		visible = widget.IsVisible(again.c.side.root) && again.c.side.root.Bounds().W == again.c.cfg.px(sidebarW)
	})
	if !visible {
		t.Error("after a restart the sidebar shown before is hidden")
	}
}

func TestTheNarrowWindowOpensTheSidebarOverTheListAndClosesItOnEscapeOrAFolder(t *testing.T) {
	memory := StateIn(t.TempDir())
	hs := newHarnessRemembering(t, twoAccounts(t), func(*config.StylingConfig) {}, memory)
	hs.start()
	overlaid := func() bool {
		var on bool
		hs.run(func() { on = widget.IsVisible(hs.c.side.root) && !hs.c.side.root.Bounds().Empty() })
		return on
	}
	if got := hs.resize(600, 900); got != narrowLayout || overlaid() {
		t.Fatalf("at 600 the window is %v, the sidebar shown %t", got, overlaid())
	}
	hs.key(hs.c.messages.list, xkb.KeyEscape, 0)
	if overlaid() || hs.focus != widget.Widget(hs.c.messages.list) {
		t.Fatalf("Escape with the sidebar closed opened it or moved the keyboard to %T", hs.focus)
	}
	hs.key(hs.c.messages.list, xkb.KeyF9, 0)
	hs.resize(600, 900)
	sb, lb := hs.bounds(hs.c.side.root), hs.bounds(hs.c.messages.root)
	if !overlaid() || sb.X != 0 || lb.X != 0 || lb.W != 600 || sb.W >= 600 {
		t.Fatalf("F9 at 600 shows the sidebar %t at %+v, the list at %+v; want it over the list's leading edge", overlaid(), sb, lb)
	}
	if hs.focus != widget.Widget(hs.c.side.list) || recalled(t, memory) != SidebarHidden {
		t.Errorf("the sidebar opened over the list with the keyboard on %T, remembering %v", hs.focus, recalled(t, memory))
	}
	hs.key(hs.c.side.list, xkb.KeyEscape, 0)
	if hs.resize(600, 900); overlaid() || hs.focus != widget.Widget(hs.c.messages.list) {
		t.Fatalf("Escape left the sidebar open %t, the keyboard on %T", overlaid(), hs.focus)
	}

	show := hs.sidebarButton(t, "mail-sidebar-show")
	hs.do(show.OnClick)
	hs.resize(600, 900)
	lists := FolderOf("work", "Lists")
	hs.pickSource(t, lists)
	if !overlaid() {
		t.Fatal("moving through the folders closed the sidebar before one was chosen")
	}
	hs.key(hs.c.side.list, xkb.KeyReturn, 0)
	if hs.resize(600, 900); overlaid() || hs.c.messages.source() != lists {
		t.Fatalf("choosing %+v left the sidebar open %t, the list on %+v", lists, overlaid(), hs.c.messages.source())
	}

	hs.key(hs.c.messages.list, xkb.KeyF9, 0)
	hs.resize(600, 900)
	sb = hs.bounds(hs.c.side.root)
	hs.do(func() {
		r := &widget.Router{Root: hs.c.Root()}
		at := widget.Point{X: sb.X + sb.W + 40, Y: 600}
		r.Move(at)
		r.Press(widget.BTNLeft, at, 0, 0)
		r.Release(widget.BTNLeft, at, 0)
	})
	if hs.resize(600, 900); overlaid() || hs.focus != widget.Widget(hs.c.messages.list) {
		t.Fatalf("a click on the list beside the sidebar left it open %t, the keyboard on %T", overlaid(), hs.focus)
	}

	hs.key(hs.c.messages.list, xkb.KeyF9, 0)
	if got := hs.resize(1440, 900); got != wideLayout || overlaid() {
		t.Errorf("widened with the sidebar over the list the window is %v, the sidebar shown %t", got, overlaid())
	}
	if hs.resize(600, 900); overlaid() {
		t.Error("narrowed again, the sidebar opens over the list unasked")
	}
}

func TestAStateTheWindowCannotReadIsLoggedAndTheSidebarStartsHidden(t *testing.T) {
	memory := StateIn(t.TempDir())
	if err := os.WriteFile(memory.Path, []byte("{"), stateFileMode); err != nil {
		t.Fatal(err)
	}
	hs := newHarnessRemembering(t, twoAccounts(t), func(*config.StylingConfig) {}, memory)
	hs.start()
	hs.resize(1440, 900)
	var visible bool
	hs.run(func() { visible = widget.IsVisible(hs.c.side.root) })
	if visible || !strings.Contains(hs.logged.String(), filepath.Base(memory.Path)) {
		t.Errorf("an unreadable state showed the sidebar %t and logged %q", visible, hs.logged.String())
	}
}

func TestAMessageIsWrittenBelowTheReaderInEveryLayout(t *testing.T) {
	for _, c := range []struct {
		w, h int
		want layout
	}{{1440, 900, wideLayout}, {970, 1730, stackedLayout}, {600, 900, narrowLayout}} {
		t.Run(c.want.String(), func(t *testing.T) {
			f := twoAccounts(t)
			f.compose().identities = []mailapi.Identity{work}
			hs := newHarness(t, f)
			hs.start()
			if got := hs.resize(c.w, c.h); got != c.want {
				t.Fatalf("at %dx%d the window is %v", c.w, c.h, got)
			}
			hs.key(nil, 'n', app.ModCtrl)
			hs.composing(t)
			hs.resize(c.w, c.h)
			rb, mb, slot := hs.bounds(hs.c.reader.root), hs.bounds(hs.c.composer.root), hs.bounds(hs.c.readerSlot)
			if mb.Empty() || mb.Y < rb.Y+rb.H || mb.Y+mb.H > slot.Y+slot.H || mb.W != slot.W {
				t.Errorf("the message being written at %+v is not below the reader at %+v in its pane at %+v", mb, rb, slot)
			}
		})
	}
}

func TestTheLayoutThresholdsScaleWithTheDesktop(t *testing.T) {
	one, two := Config{Scale: 1}.room(), Config{Scale: 2}.room()
	if two != (room{sidebar: 2 * one.sidebar, list: 2 * one.list, reader: 2 * one.reader, slack: 2 * one.slack}) {
		t.Errorf("at scale 2 the room is %+v, want twice %+v", two, one)
	}
	if one.reader <= 0 || one.reader >= (Config{Scale: 1}).space(measure) {
		t.Errorf("the reader reads in %d px, want a width under its measure", one.reader)
	}
}

// A message written under the reader keeps its text's least height in
// the stacked and narrow layouts, the reader giving up its room before
// the list does; where the window is tall the reader keeps its share.
func TestTheMessageBeingWrittenKeepsItsTextsLeastHeightTheReaderGivingRoomFirst(t *testing.T) {
	for _, c := range []struct {
		w, h  int
		want  layout
		roomy bool
	}{{600, 900, narrowLayout, false}, {970, 1730, stackedLayout, true}} {
		t.Run(fmt.Sprintf("%dx%d", c.w, c.h), func(t *testing.T) {
			f := busyMailbox(t)
			f.compose().identities = []mailapi.Identity{work}
			hs := newHarness(t, f)
			hs.start()
			hs.pickMessage(t, readingSubject)
			if got := hs.resize(c.w, c.h); got != c.want {
				t.Fatalf("at %dx%d the window is %v, want %v", c.w, c.h, got, c.want)
			}
			hs.key(nil, 'n', app.ModCtrl)
			v := hs.composing(t)
			hs.resize(c.w, c.h)
			least := hs.c.cfg.space(leastText)
			if got := hs.bounds(v.pane).H; got < least {
				t.Errorf("the text is %d high, under its least %d", got, least)
			}
			read, list := hs.c.reader.root, hs.c.messages.root
			var readerLeast int
			hs.run(func() { readerLeast = read.Measure(widget.Column, widget.Unknown).Min })
			rb, lb, slot := hs.bounds(read), hs.bounds(list), hs.bounds(hs.c.readerSlot)
			if lb.H < hs.c.cfg.px(stackedListH) && rb.H > readerLeast {
				t.Errorf("the list gave up room, %d high, while the reader kept %d above its least %d", lb.H, rb.H, readerLeast)
			}
			if c.roomy && rb.H < slot.H*composeReaderShare/100-1 {
				t.Errorf("in a tall window the reader is %d high, under its share of the %d", rb.H, slot.H)
			}
			if !c.roomy && rb.H != readerLeast {
				t.Errorf("in a short window the reader is %d high, want its least %d", rb.H, readerLeast)
			}
		})
	}
}
