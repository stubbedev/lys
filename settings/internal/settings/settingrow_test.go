package settings

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/service/outputs"
	"github.com/stubbedev/lys/desktop/service/pulse"
	"github.com/stubbedev/lys/desktop/shell/apptheme"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/settings/internal/locale"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

// walkAncestry is walkOwn with the widgets above each, from the root
// down.
func walkAncestry(w widget.Widget, above []widget.Widget, visit func(w widget.Widget, above []widget.Widget)) {
	visit(w, above)
	c, ok := w.(interface{ Children() []widget.Widget })
	if !ok || othersInside(w) {
		return
	}
	above = append(above, w)
	for _, k := range c.Children() {
		walkAncestry(k, slices.Clip(above), visit)
	}
}

// rowDescription is row's own description label: the first in its tree.
func rowDescription(row rowPart) *widget.Label {
	return treetest.WithClass(row.widget(), "description")[0].(*widget.Label)
}

// rowsAreTheRowType holds on every page: every row is the row type (an
// item no row type builds is a hand-built row), every shown row's
// description reads whole, and every row sits in an item
// group on a card. Each of titles is a row some page shows.
func rowsAreTheRowType(titles ...string) pageCheck {
	rows := 0
	met := map[string]bool{}
	return pageCheck{visit: func(t *testing.T, w *window) {
		checkRowsAreTheRowType(t, w.pageID, w.page, func(row rowPart) {
			rows++
			met[row.asRow().Title()] = true
		})
	}, done: func(t *testing.T) {
		if rows == 0 {
			t.Error("no page laid out a row")
		}
		for _, title := range titles {
			if !met[title] {
				t.Errorf("no page showed %q as a row", title)
			}
		}
	}}
}

// checkRowsAreTheRowType checks the rows under root, laid out, as
// rowsAreTheRowType does, handing each shown one to each.
func checkRowsAreTheRowType(t *testing.T, id string, root widget.Widget, each func(rowPart)) {
	t.Helper()
	walkAncestry(root, nil, func(x widget.Widget, above []widget.Widget) {
		if _, ok := partAt[*insetRow](x); ok {
			return
		}
		row, isRow := partAt[rowPart](x)
		if !isRow {
			if el, ok := x.(interface{ Element() string }); ok && el.Element() == "item" {
				t.Errorf("%s: a %T is a row no row type builds", id, x)
			}
			return
		}
		if !shown(row.widget()) {
			return
		}
		each(row)
		if d := rowDescription(row); shown(d) {
			if whole := uncappedHeight(d); d.Bounds().H < whole {
				t.Errorf("%s: %q's description is cut to %dpx of its %dpx", id, row.asRow().Title(), d.Bounds().H, whole)
			}
		}
		if !onCard(above) {
			t.Errorf("%s: the %q row is in no item group on a card", id, row.asRow().Title())
		}
	})
}

// onCard reports the widgets above a row holding it in an item group
// that is on a card.
func onCard(above []widget.Widget) bool {
	for i, a := range slices.Backward(above) {
		if _, ok := a.(*widget.ItemGroup); !ok {
			continue
		}
		for _, a := range above[:i] {
			if widget.HasClass(a, css.Card) {
				return true
			}
		}
		return false
	}
	return false
}

// columnEdges is the x span of each control in a column, keyed for the
// error it names.
type columnEdges map[string]render.Rect

// shareEdges reports every control of edges not spanning the first's x.
func (edges columnEdges) shareEdges(t *testing.T, what string) {
	t.Helper()
	if len(edges) < 2 {
		t.Fatalf("%s: %d controls in the column, want several", what, len(edges))
	}
	var ref render.Rect
	var refName string
	for name, b := range edges {
		if refName == "" || name < refName {
			ref, refName = b, name
		}
	}
	for name, b := range edges {
		if b.X != ref.X || b.W != ref.W {
			t.Errorf("%s: %s spans x %d..%d, %s %d..%d", what, name, b.X, b.X+b.W, refName, ref.X, ref.X+ref.W)
		}
	}
}

// spinIn is the bounds of the spin field under w, false for none.
func spinIn(w widget.Widget) (render.Rect, bool) {
	var at render.Rect
	found := false
	treetest.Walk(w, func(x widget.Widget) {
		if _, ok := partAt[interface{ spin() }](x); ok && !found {
			at, found = x.(widget.Boundser).Bounds(), true
		}
	})
	return at, found
}

// endOnTheEdgeOf checks the spins share one width and end where the
// column's fields end.
func (spins columnEdges) endOnTheEdgeOf(t *testing.T, what string, fields columnEdges) {
	t.Helper()
	if len(spins) == 0 {
		t.Fatalf("%s: no spin to check", what)
	}
	edge, width := -1, -1
	for _, b := range fields {
		edge = b.X + b.W
	}
	for name, b := range spins {
		if b.X+b.W != edge {
			t.Errorf("%s: %s ends at %d, the column at %d", what, name, b.X+b.W, edge)
		}
		if width < 0 {
			width = b.W
		} else if b.W != width {
			t.Errorf("%s: %s is %dpx wide beside a %dpx spin", what, name, b.W, width)
		}
	}
}

// On Mouse & Touchpad every card's dropdowns, spins, switches and
// entries end at one x, whatever their choices, and its entries and
// other column fields start at one x too; a control marked full-width
// takes the row's width under its text instead.
func TestPointerCardsShareOneControlEdge(t *testing.T) {
	p := laidOutPage(t, "", "wm-pointer", sweepW).page
	cards, wide := 0, 0
	for _, g := range treetest.All[*widget.ItemGroup](p) {
		column := columnEdges{}
		ends := map[int][]string{}
		for _, r := range p.rows {
			if !shown(r.widget()) || !treetest.Contains(g, r.widget()) {
				continue
			}
			b := r.ctl.widget().(widget.Boundser).Bounds()
			switch r.root.ControlFit() {
			case widget.ItemControlWide:
				wide++
				if rb := r.root.Bounds(); b.W < rb.W*3/4 {
					t.Errorf("full-width %s is %dpx wide in its %dpx row", r.path, b.W, rb.W)
				}
				continue
			case widget.ItemControlColumn:
				column[r.path] = b
			}
			ends[b.X+b.W] = append(ends[b.X+b.W], r.path)
		}
		if len(column) > 1 {
			column.shareEdges(t, fmt.Sprintf("wm-pointer card %d", cards+1))
		}
		if len(ends) == 0 {
			continue
		}
		cards++
		if len(ends) > 1 {
			t.Errorf("wm-pointer card %d's controls end at %v, want one x", cards, ends)
		}
	}
	if cards == 0 || wide == 0 {
		t.Fatalf("%d cards with controls and %d full-width controls, want both", cards, wide)
	}
}

// The night light's switch is the first row of its section's card, the
// temperature row's card, not a row on its own above it.
func TestNightLightSwitchJoinsTheTemperatureCard(t *testing.T) {
	k := testKit(t, "")
	p := layoutPage(t, k, displaysID)
	sw := partsIn[*shellSwitch[bool]](p)
	if len(sw) != 1 {
		t.Fatalf("%d night light switches on the page, want 1", len(sw))
	}
	var temperature *fieldRow
	for _, r := range p.rows {
		if r.path == config.ModuleNightlight.Path()+".temperature" {
			temperature = r
		}
	}
	if temperature == nil {
		t.Fatal("no temperature row")
	}
	for _, g := range treetest.All[*widget.ItemGroup](p) {
		if treetest.Contains(g, temperature.widget()) {
			if !treetest.Contains(g, sw[0].widget()) {
				t.Error("the night light switch is not in the temperature row's card")
			}
			return
		}
	}
	t.Fatal("the temperature row is in no item group")
}

// On Warning Levels every card's color dropdowns start and end at one
// x, its spins one width ending where the dropdowns end, beside labels
// sharing one column; a custom colour's button stands ahead of its
// dropdown, the control last on its line.
func TestWarningLevelCardsShareOneControlColumn(t *testing.T) {
	p := laidOutPage(t, geometryYAML(t), thresholdsPageID, sweepW).page
	cards := 0
	for _, body := range treetest.WithClass(p, "card-form-body") {
		edges, spins := columnEdges{}, columnEdges{}
		labels := map[int]bool{}
		for i, row := range treetest.WithClass(body, "threshold-row") {
			kids := row.(*reflow).Children()
			ctl := kids[len(kids)-1]
			if spin, ok := spinIn(ctl); ok {
				spins[fmt.Sprintf("spin %d", i)] = spin
			} else {
				edges[fmt.Sprintf("field %d", i)] = ctl.(widget.Boundser).Bounds()
			}
			labels[kids[0].(widget.Boundser).Bounds().X] = true
		}
		if len(edges) == 0 {
			continue
		}
		cards++
		what := fmt.Sprintf("warning level card %d", cards)
		edges.shareEdges(t, what)
		spins.endOnTheEdgeOf(t, what, edges)
		if len(labels) != 1 {
			t.Errorf("warning level card %d: labels start at %v, want one x", cards, labels)
		}
	}
	if cards == 0 {
		t.Fatal("no warning level card laid out")
	}
}

// styledLayOut lays w out w pixels wide under the shell's stylesheet.
func styledLayOut(k *kit, root *widget.Box, w int) {
	apptheme.New(k.store.svc.Config()).Attach(root)
	sz := widget.SizeWithin(root, widget.Size{W: w, H: sweepH})
	root.Arrange(render.Rect{W: w, H: sz.H})
}

// On Displays, for a display offering no mode, the empty resolution and
// refresh rate dropdowns hold the card's control column, not the stub their content asks for, and the
// scale picker takes its row's width under the text instead.
func TestDisplaysDropdownsHoldTheColumnWhenEmpty(t *testing.T) {
	k := testKit(t, "")
	fakeHeads(k, []outputs.Head{{Name: "DP-1", Enabled: true, Scale: 1}}, nil)
	p := mustPartAt[*displaysPanel](displaysLead(k))
	t.Cleanup(p.close)
	box := widget.NewBox(widget.Column, 0, 0)
	box.Append(p.widget(), false)
	styledLayOut(k, box, 900)
	columnEdges{"resolution": p.resolution.Bounds(), "refresh rate": p.refresh.Bounds()}.shareEdges(t, "displays")
	if w := p.resolution.Bounds().W; w < widget.ItemColumnWidth() || w <= p.resolution.Measure(widget.Row, widget.Unknown).Nat {
		t.Errorf("the empty resolution dropdown is %dpx wide, want the column's, at least %d, past its content's %d", w, widget.ItemColumnWidth(), p.resolution.Measure(widget.Row, widget.Unknown).Nat)
	}
	if s, r := p.scale.root.Bounds(), p.resolution.Bounds(); s.W <= r.W || s.X >= r.X {
		t.Errorf("the scale picker at %v did not take its row's width beside the column at %v", s, r)
	}
}

// The Sound page's device dropdown with no devices to list is as wide
// as the control column.
func TestAnEmptySoundDeviceDropdownHoldsTheColumn(t *testing.T) {
	k := testKit(t, "")
	c := newDeviceControls(&soundPanel{k: k}, pulse.DeviceOutput)
	c.show(nil, pulse.Device{}, true, nil)
	styledLayOut(k, c.body, 900)
	if w := c.devices.Bounds().W; w != widget.ItemColumnWidth() || w <= c.devices.Measure(widget.Row, widget.Unknown).Nat {
		t.Errorf("the empty device dropdown is %dpx wide, want the column's %d", w, widget.ItemColumnWidth())
	}
}

// In the password dialog the entries with a reveal button start and end
// at one x with the one without: each reveal sits on its field's title
// line, above its entry and clear of every entry.
func TestPasswordEntriesLineUpWithAndWithoutTheirReveal(t *testing.T) {
	k := testKit(t, "")
	f := (&usersPanel{k: k}).newPasswordForm()
	box := widget.NewBox(widget.Column, 0, 0)
	box.Append(f.widget(), false)
	styledLayOut(k, box, passwordDialogWidth)
	columnEdges{"current": f.current.Bounds(), "new": f.next.Bounds(), "confirm": f.confirm.Bounds()}.shareEdges(t, "password dialog")
	var reveals []*widget.Button
	for _, b := range treetest.All[*widget.Button](f.widget()) {
		if shown(b) {
			reveals = append(reveals, b)
		}
	}
	if len(reveals) != 2 {
		t.Fatalf("%d buttons shown in the form, want the two reveals", len(reveals))
	}
	entries := []*widget.Entry{f.current, f.next, f.confirm}
	for i, b := range reveals {
		r := b.Bounds()
		for _, e := range entries {
			if !r.Intersect(e.Bounds()).Empty() {
				t.Errorf("reveal %d at %+v overlaps the entry at %+v", i, r, e.Bounds())
			}
		}
		if own := entries[i].Bounds(); r.Y+r.H > own.Y || r.X+r.W > own.X+own.W {
			t.Errorf("reveal %d at %+v is not on the title line above its entry at %+v, within its width", i, r, own)
		}
	}
}

// A choice editor is a field of its card's control column: its combobox
// starts and ends at the x an entry of the card does, and with the
// unknown badge beside it the editor still ends at the column's end.
func TestAChoiceEditorFitsTheControlColumn(t *testing.T) {
	k := testKit(t, "")
	value := "foot"
	s := partPlace{read: func() (any, error) { return value, nil }, write: func(v any) error { value, _ = v.(string); return nil }, drop: func() error { value = ""; return nil }, say: func(error) {}}
	choice := newChoiceEditor(k, slotOf[string](s), choiceSpec{list: fixed("foot", "kitty")})
	entry := k.entry()
	rows := widget.NewItemGroup(k.row("Terminal", "").withControl(choice.widget()), k.row("Name", "").withControl(entry))
	box := widget.NewBox(widget.Column, 0, 0)
	box.Append(rows, false)
	styledLayOut(k, box, 900)
	columnEdges{"choice": choice.combo.Bounds(), "entry": entry.Bounds()}.shareEdges(t, "a known choice")
	value = "unlisted"
	choice.refresh()
	styledLayOut(k, box, 900)
	if !choice.unknown.Visible() {
		t.Fatal("an unlisted value shows no unknown badge")
	}
	columnEdges{"choice": choice.root.Bounds(), "entry": entry.Bounds()}.shareEdges(t, "an unknown choice")
	if c, e := choice.combo.Bounds(), entry.Bounds(); c.X+c.W != e.X+e.W {
		t.Errorf("beside the badge the combobox ends at x %d, the column at %d", c.X+c.W, e.X+e.W)
	}
}

// A device picker with its level under it is a field of its card's
// control column: it and its level start and end at one x with an entry
// of the card, its dropdown, as wide as its value, ending on the
// column's end, for a device list and for a choice editor alike.
func TestALevelledDeviceFitsTheControlColumn(t *testing.T) {
	for _, tc := range []struct {
		name, path string
		opts       []rowOpt
		dropdown   func(*levelledDevice) widget.Boundser
	}{
		{"microphone", "modules.recorder.microphone-device", []rowOpt{microphoneDevice}, func(c *levelledDevice) widget.Boundser { return mustPartAt[*choiceControl](c.pick.widget()).pick.drop }},
		{"cava source", "modules.cava.source", nil, func(c *levelledDevice) widget.Boundser { return mustPartAt[*choiceEditor](c.pick.widget()).combo }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, k, _ := levelledRow(t, soundServer(t), "", tc.path, tc.opts...)
			entry := k.entry()
			row := k.row("Device", "").withControl(c.widget())
			rows := widget.NewItemGroup(row, k.row("Name", "").withControl(entry))
			box := widget.NewBox(widget.Column, 0, 0)
			box.Append(rows, false)
			styledLayOut(k, box, 900)
			if fit := row.ControlFit(); fit != widget.ItemControlColumn {
				t.Fatalf("the %s row holds its picker at fit %d, want the column", tc.name, fit)
			}
			if !shown(c.level.meter) {
				t.Fatal("the level meter is not shown")
			}
			columnEdges{"device": c.root.Bounds(), "level": c.level.meter.Bounds(), "entry": entry.Bounds()}.shareEdges(t, tc.name)
			if d, dev := tc.dropdown(c).Bounds(), c.root.Bounds(); d.X < dev.X || d.X+d.W != dev.X+dev.W {
				t.Errorf("%s: the picker spans x %d..%d, not ending on the column's end in %d..%d", tc.name, d.X, d.X+d.W, dev.X, dev.X+dev.W)
			}
		})
	}
}

func TestALevelledDevicesFailureLeavesTheControlColumnItsWidth(t *testing.T) {
	const path = "modules.recorder.microphone-device"
	layOut := func(k *kit, c *levelledDevice) (column int, entry widget.Boundser) {
		e := k.entry()
		rows := widget.NewItemGroup(k.row("Device", "").withControl(c.widget()), k.row("Name", "").withControl(e))
		box := widget.NewBox(widget.Column, 0, 0)
		box.Append(rows, false)
		styledLayOut(k, box, 900)
		return c.root.Bounds().W, e
	}
	working, wk, _ := levelledRow(t, soundServer(t), "", path, microphoneDevice)
	wantColumn, _ := layOut(wk, working)
	if shown(working.level.state.widget()) {
		t.Fatal("a working level shows a failure")
	}

	unreachable := errors.New("no sound server answered on any of the sockets this test points at, which makes for a long line of text")
	k := testKit(t, "")
	k.sound = func(context.Context) (*pulse.Service, error) { return nil, unreachable }
	failing := mustPartAt[*levelledDevice](fieldControl(k, k.store, field(path, microphoneDevice)).widget())
	t.Cleanup(failing.close)
	column, entry := layOut(k, failing)
	if !shown(failing.level.state.widget()) || failing.level.state.Text() != locale.T().Get("settings-sound-unreachable") {
		t.Fatalf("an unreachable server shows %q, shown %v", failing.level.state.Text(), shown(failing.level.state.widget()))
	}
	if column != wantColumn {
		t.Errorf("the failure widened the control column from %d to %d", wantColumn, column)
	}
	columnEdges{"device": failing.root.Bounds(), "entry": entry.Bounds()}.shareEdges(t, "a failed level")
	if st := failing.level.state.root.Bounds(); st.X >= failing.root.Bounds().X {
		t.Errorf("the failure sits in the control column at x %d, the column starts at %d; want it under the row's text", st.X, failing.root.Bounds().X)
	}
}

// The composite editors outside the control column keep their own width
// at the row's end beside a card's column, however wide the column: a
// path field and its browse button, a button choice with its code spin, a
// size's mode and spin with or without a slider, a soft range's slider
// and an offset's two.
func TestCompositeEditorsKeepTheirOwnWidth(t *testing.T) {
	k := testKit(t, "")
	stored := func(v any) valuePlace { return memoryPlace(&v, nil) }
	whole := config.FieldMeta{Min: 0, Max: 1000}
	editors := []struct {
		name string
		ctl  widget.Widget
	}{
		{"path", newFileEditor(k, slotOf[string](stored("/usr/share/backgrounds/default.png"))).widget()},
		{"button", newNamedOrWhole(k, slotOf[any](stored(int64(275))), config.FieldMeta{Variants: []string{"left", "right", "middle"}, Min: 0, Max: 1000}).widget()},
		{"size", newSizeEditor(k, slotOf[config.Size](stored(1.0)), 1).widget()},
		{"size slider", newSizeSliderEditor(k, slotOf[config.Size](stored(1.0)), 1, 100, 800).widget()},
		{"soft range", newSoftRange(k, slotOf[float64](stored(int64(10))), whole, softSpan{hi: 100, step: 1, unit: unitPixels}).widget()},
		{"offset", newOffsetEditor(k, codedSlot(stored([]any{int64(0), int64(4)}), decodeOffset, offset.value), -32, 32).widget()},
	}
	for _, e := range editors {
		t.Run(e.name, func(t *testing.T) {
			wide := k.entry()
			wide.SetWidthChars(150, 150)
			row := k.row(e.name, "").withControl(e.ctl)
			rows := widget.NewItemGroup(row, k.row("Name", "").withControl(wide))
			box := widget.NewBox(widget.Column, 0, 0)
			box.Append(rows, false)
			styledLayOut(k, box, 3200)
			if fit := row.ControlFit(); fit != widget.ItemControlNatural {
				t.Fatalf("the %s row holds its editor at fit %d, want its own width", e.name, fit)
			}
			b, w := e.ctl.(widget.Boundser).Bounds(), wide.Bounds()
			if nat := e.ctl.Measure(widget.Row, widget.Unknown).Nat; b.W != nat {
				t.Errorf("the %s editor is %dpx wide, not its own %dpx", e.name, b.W, nat)
			}
			if b.W >= w.W {
				t.Errorf("the %s editor is %dpx wide, stretched to the %dpx column", e.name, b.W, w.W)
			}
			if b.X+b.W != w.X+w.W {
				t.Errorf("the %s editor ends at x %d, not at the row's end %d", e.name, b.X+b.W, w.X+w.W)
			}
		})
	}
}

// uncappedHeight is the height d's text takes at its width without its
// line cap.
func uncappedHeight(d *widget.Label) int {
	capped := d.MaxLines()
	d.SetMaxLines(0)
	defer d.SetMaxLines(capped)
	return d.Measure(widget.Column, d.Bounds().W).Nat
}

// PAM Service and Screen Reader set their "not found" badge in the
// control column, beside the field, and squeezed the row's description
// to make room. A row's unknown badge stands on its title line, after
// the title, out of the control.
func TestARowsUnknownBadgeStandsOnItsTitleLine(t *testing.T) {
	win := laidOutPage(t, "login:\n  lock:\n    pam-service: nosuch\n  greeter:\n    screen-reader: orca\n", "lock", windowWidth)
	for _, f := range win.page.advanced {
		f.setOpen(true)
	}
	layOut(win, windowWidth)
	unknown := locale.T().Get("settings-choice-unknown")
	checked := 0
	for _, r := range win.page.rows {
		if r.path != "login.lock.pam-service" && r.path != "login.greeter.screen-reader" {
			continue
		}
		var title *widget.Label
		for _, l := range treetest.All[*widget.Label](r.widget()) {
			if l.Text() == r.root.Title() {
				title = l
			}
		}
		for _, b := range treetest.All[*widget.Badge](r.widget()) {
			if b.Text() != unknown || !shown(b) {
				continue
			}
			checked++
			bb, tb, cb := b.Bounds(), title.Bounds(), boundsOf(r.ctl.widget())
			if treetest.Contains(r.ctl.widget(), b) || bb.X+bb.W > cb.X {
				t.Errorf("%s: the badge at %v stands in the control at %v", r.path, bb, cb)
			}
			if bb.X < tb.X+tb.W || bb.Y > tb.Y+tb.H || bb.Y+bb.H < tb.Y {
				t.Errorf("%s: the badge at %v is not on the title line at %v", r.path, bb, tb)
			}
		}
	}
	if checked != 2 {
		t.Fatalf("%d of the two rows show their unknown badge", checked)
	}
}

// On Launcher, Width's Scale or Pixels, slider and spin took about
// 330px beside the row's text and squeezed its description into a
// narrow column: 3 rows at 1400px, 6 at 900px. The control wraps under
// the text instead, which keeps the description to the rows its whole
// line needs.
func TestASizeSlidersRowLeavesItsDescriptionItsLine(t *testing.T) {
	for _, w := range []int{windowWidth, sweepW} {
		win := laidOutPage(t, "", "launcher", w)
		i := slices.IndexFunc(win.page.rows, func(r *fieldRow) bool { return r.path == "launcher.width" })
		if i < 0 {
			t.Fatal("the launcher page shows no Width row")
		}
		r := win.page.rows[i]
		label := treetest.LabelReading(t, r.widget(), r.root.Description())
		desc, ctl := label.Bounds(), boundsOf(r.ctl.widget())
		line := label.Measure(widget.Column, 1<<20).Nat
		if rows := desc.H / line; rows > 2 {
			t.Errorf("at %dpx the description %v takes %d rows beside the control %v", w, desc, rows, ctl)
		}
		if ctl.Y < desc.Y+desc.H {
			t.Errorf("at %dpx the control %v stands beside the description %v", w, ctl, desc)
		}
	}
}

// Popup Layer's description ran four narrow rows beside its segments at
// the default width, where its whole line takes two: the item counted
// the rows its control cut as if the control stood at the top, while it
// stands centred on the text. A row's control beside its text costs the
// description one row at most, on every row of the page.
func TestARowsControlBesideItsTextCostsItsDescriptionOneRowAtMost(t *testing.T) {
	win := laidOutPage(t, "", "notifications", windowWidth)
	for _, d := range win.page.advanced {
		d.setOpen(true)
	}
	layOut(win, windowWidth)
	checked := 0
	for _, r := range win.page.rows {
		if !shown(r.widget()) || r.root.Description() == "" || r.root.ControlFit() == widget.ItemControlWide {
			continue
		}
		label := rowDescription(r)
		desc, ctl := label.Bounds(), boundsOf(r.ctl.widget())
		if ctl.Y >= desc.Y+desc.H {
			continue
		}
		checked++
		bare := win.k.row(r.root.Title(), r.root.Description())
		themed(win.k, bare).Arrange(render.Rect{W: r.root.Bounds().W, H: 600})
		line := label.Measure(widget.Column, 1<<20).Nat
		if rows, whole := desc.H/line, rowDescription(bare).Bounds().H/line; rows > whole+1 {
			t.Errorf("%s's description takes %d rows beside its control, %d on its whole line", r.path, rows, whole)
		}
	}
	if checked == 0 {
		t.Fatal("no row of the page stands its control beside its description")
	}
}
