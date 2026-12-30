package atspi

import (
	"slices"
	"testing"

	"github.com/stubbedev/lys/lib/render"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/ui/internal/atspi/proto"
	"github.com/stubbedev/lys/ui/widget"
)

func TestEntriesServeTheirRolesAndActions(t *testing.T) {
	for r, want := range map[widget.Role]atspiRoleInfo{
		widget.RoleMenuItem:      {35, "menu item"},
		widget.RoleCheckMenuItem: {8, "check menu item"},
		widget.RoleRadioMenuItem: {45, "radio menu item"},
		widget.RoleOption:        {32, "list item"},
	} {
		if got := atspiRoleOf(r); got != want || !ifacesForRole(r).has(ifAction) {
			t.Errorf("%v serves %+v, want %+v with an action", r, got, want)
		}
	}
	if got, want := atspiRoleOf(widget.RoleSeparator), (atspiRoleInfo{50, "separator"}); got != want || ifacesForRole(widget.RoleSeparator) != 0 {
		t.Errorf("a separator serves %+v, want %+v and nothing more", got, want)
	}
}

func TestTheOptionTheKeysActOnIsSelected(t *testing.T) {
	if stateSelectable != 22 || stateSelected != 23 {
		t.Fatalf("selectable, selected = %d, %d, want ATSPI_STATE_SELECTABLE (22), ATSPI_STATE_SELECTED (23)", stateSelectable, stateSelected)
	}
	list := func(selected bool) *tree {
		return &tree{nodes: map[int32]*anode{
			1: {id: 1, st: widget.A11yState{Role: widget.RoleOption, Enabled: true, Selectable: true, Selected: selected}},
		}, changed: []int32{1}}
	}
	b := &Bridge{}
	for _, on := range []bool{false, true} {
		s := b.statesOf(list(on), 1)
		if !slices.Contains(s, stateSelectable) || slices.Contains(s, stateSelected) != on {
			t.Errorf("an option selected %t has states %v", on, s)
		}
	}
	if got, want := stateEvents(list(false), list(true)), [][2]any{{"selected", int32(1)}}; !slices.Equal(got, want) {
		t.Errorf("selecting an option sent %v, want %v", got, want)
	}
}

// overFixture opens a popover holding an entry over the fixture's
// window, reaching past its right edge, and another nested in it.
func overFixture(t *testing.T, f *fixture) (popover *widget.Box, entry *widget.Entry, nested *widget.Switch) {
	t.Helper()
	entry = widget.NewEntry(widget.TextFace{Font: f.face, Px: 13}, 0)
	entry.SetText("inside")
	popover = widget.NewBox(widget.Column, 0, 0).Append(entry, true)
	arrange(t, popover, 120, 40)
	nested = widget.NewSwitch(false)
	arrange(t, nested, 60, 30)
	f.scene.popovers = []Root{
		{Widget: popover, Parent: f.root, Origin: widget.Point{X: 250, Y: 20}},
		{Widget: nested, Parent: popover, Origin: widget.Point{X: 380, Y: 30}},
	}
	return popover, entry, nested
}

func refTo(f *fixture, id int32) ref { return ref{Name: f.name, Path: widgetPath(id)} }

// A popover is the last child of the surface it opened over, a nested
// one of the popover it is in; both opening and closing are announced
// there, and a closed one is gone.
func TestAPopoverIsAChildOfTheSurfaceItOpenedOver(t *testing.T) {
	f := newFixture(t)
	window := widgetPath(idOf(t, f.br, f.root))
	own := len(f.childrenOf(t, window))
	popover, _, nested := overFixture(t, f)
	f.bus.drainSignals()
	f.br.Refresh()

	opened := refTo(f, idOf(t, f.br, popover))
	if kids := f.childrenOf(t, window); len(kids) != own+1 || kids[own] != opened {
		t.Fatalf("the window's children are %v, want its %d own and the popover %v", kids, own, opened)
	}
	deep := refTo(f, idOf(t, f.br, nested))
	if kids := f.childrenOf(t, opened.Path); len(kids) != 2 || kids[1] != deep {
		t.Errorf("the popover's children are %v, want its entry and the nested popover %v", kids, deep)
	}
	if kids := f.childrenOf(t, proto.RootPath); len(kids) != 1 {
		t.Errorf("the application's children are %v, want the window alone", kids)
	}
	const childrenChanged = "org.a11y.atspi.Event.Object.ChildrenChanged"
	if ev := f.bus.nextSignal(t, window, childrenChanged); ev.Body[0] != "add" || ev.Body[1] != int32(own) {
		t.Errorf("opening announced %v, want the popover added at %d", ev.Body, own)
	}

	f.scene.popovers = nil
	f.br.Refresh()
	if ev := f.bus.nextSignal(t, window, childrenChanged); ev.Body[0] != "remove" || ev.Body[1] != int32(own) {
		t.Errorf("closing announced %v, want the popover removed from %d", ev.Body, own)
	}
	if kids := f.childrenOf(t, window); len(kids) != own {
		t.Errorf("with the popover closed the window's children are %v", kids)
	}
	var role uint32
	for _, gone := range []ref{opened, deep} {
		if err := f.obj(gone.Path).Call(proto.IfaceAccessible+".GetRole", 0).Store(&role); err == nil {
			t.Errorf("closed %s still answers", gone.Path)
		}
	}
}

// A popover whose surface below is not served is not either, nor is what
// nests in it.
func TestAPopoverOverNothingServedIsNotServed(t *testing.T) {
	f := newFixture(t)
	popover, _, nested := overFixture(t, f)
	f.scene.popovers[0].Parent = widget.NewBox(widget.Column, 0, 0)
	f.br.Refresh()
	for _, w := range []widget.Widget{popover, nested} {
		if id, ok := f.br.ids[w]; ok {
			t.Errorf("%T is served as %d", w, id)
		}
	}
}

// What a popover holds reads its place in the window's coordinates,
// characters included, and is found there, outside the window too.
func TestAPopoverSitsInTheWindowsCoordinates(t *testing.T) {
	f := newFixture(t)
	_, entry, nested := overFixture(t, f)
	f.br.Refresh()
	window, entryPath, deep := widgetPath(idOf(t, f.br, f.root)), widgetPath(idOf(t, f.br, entry)), widgetPath(idOf(t, f.br, nested))

	var at atspiRect
	if err := f.obj(entryPath).Call(proto.IfaceComponent+".GetExtents", 0, uint32(1)).Store(&at); err != nil {
		t.Fatal(err)
	}
	if want := rectOf(entry.Bounds().Shifted(250, 20)); at != want {
		t.Errorf("the entry is at %+v, want %+v", at, want)
	}
	low := rectOf(nested.Bounds().Shifted(380, 30))
	hit := func(x, y int32) dbus.ObjectPath {
		t.Helper()
		var r ref
		if err := f.obj(window).Call(proto.IfaceComponent+".GetAccessibleAtPoint", 0, x, y, uint32(1)).Store(&r); err != nil {
			t.Fatal(err)
		}
		return r.Path
	}
	for _, c := range []struct {
		where string
		x, y  int32
		want  dbus.ObjectPath
	}{
		{"over the window", at.X + 5, at.Y + at.H/2, entryPath},
		{"past the window's edge", 340, at.Y + at.H/2, entryPath},
		{"in the nested popover", low.X + low.W/2, low.Y + low.H/2, deep},
		{"past them all", 900, 45, nullPath},
	} {
		if got := hit(c.x, c.y); got != c.want {
			t.Errorf("%s (%d, %d) is %s, want %s", c.where, c.x, c.y, got, c.want)
		}
	}

	own, ok := entry.CharExtents(2)
	if !ok {
		t.Fatal("the entry laid no text out")
	}
	want := rectOf(own.Shifted(250, 20))
	var ch atspiRect
	if err := f.obj(entryPath).Call(proto.IfaceText+".GetCharacterExtents", 0, int32(2), uint32(1)).Store(&ch.X, &ch.Y, &ch.W, &ch.H); err != nil {
		t.Fatal(err)
	}
	if ch != want {
		t.Errorf("the character is at %+v, want %+v", ch, want)
	}
	var offset int32
	if err := f.obj(entryPath).Call(proto.IfaceText+".GetOffsetAtPoint", 0, want.X+want.W/2, want.Y+want.H/2, uint32(1)).Store(&offset); err != nil || offset != 2 {
		t.Errorf("the character there is %d (%v), want 2", offset, err)
	}
}

// A popover the compositor moves is announced where it is now, and a
// pass that finds it as it was replaces nothing.
func TestAMovedPopoverIsAnnounced(t *testing.T) {
	scene := newCountingScene()
	br, _ := serveLabel(t, scene, nil)
	popover := widget.NewButton(widget.NewLabel(widget.TextFace{Font: faceOf(t), Px: 13}, "Open", 0), 4, 4)
	arrange(t, popover, 60, 30)
	scene.popovers = []Root{{Widget: popover, Parent: scene.roots[0], Origin: widget.Point{X: 10, Y: 10}}}
	scene.refresh(br)
	id := idOf(t, br, popover)
	scene.refresh(br)
	if cur := br.cur; len(cur.changed)+len(cur.fresh)+len(cur.gone) != 0 {
		t.Errorf("a pass over an unchanged popover changed %v, added %v and dropped %v", cur.changed, cur.fresh, cur.gone)
	}
	scene.popovers[0].Origin = widget.Point{X: 10, Y: 50}
	scene.refresh(br)
	if got, want := br.node(id).extents(), (render.Rect{X: 10, Y: 50, W: 60, H: 30}); got != want || !slices.Contains(br.cur.changed, id) {
		t.Errorf("the moved popover is at %v, changed %v, want %v", got, br.cur.changed, want)
	}
}
