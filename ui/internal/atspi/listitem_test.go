package atspi

import (
	"maps"
	"testing"

	"github.com/stubbedev/lys/ui/internal/atspi/proto"
	"github.com/stubbedev/lys/ui/widget"
)

func TestAnItemOfAListSaysItsPlaceAndIsChosen(t *testing.T) {
	f := newFixture(t)
	list := widget.NewListBox()
	list.SetAccessibleName("Folders")
	for _, name := range []string{"Inbox", "Sent"} {
		list.Append(widget.NewLabel(widget.TextFace{Font: f.face, Px: 13}, name, 0))
	}
	f.box.Append(list, false)
	f.br.Refresh()
	items := f.childrenOf(t, widgetPath(idOf(t, f.br, list)))
	if len(items) != 2 {
		t.Fatalf("the list has the children %v, want its rows", items)
	}
	second := f.obj(items[1].Path)
	role, states := uint32(0), []uint32{}
	var attributes map[string]string
	read := func() {
		t.Helper()
		for method, into := range map[string]any{"GetRole": &role, "GetState": &states, "GetAttributes": &attributes} {
			if err := second.Call(proto.IfaceAccessible+"."+method, 0).Store(into); err != nil {
				t.Fatalf("%s: %v", method, err)
			}
		}
	}
	read()
	if want := map[string]string{"posinset": "2", "setsize": "2"}; role != roleListItem || !maps.Equal(attributes, want) {
		t.Errorf("the row has the role %d and %v, want a list item with %v", role, attributes, want)
	}
	if !hasState(states, stateSelectable) || hasState(states, stateSelected) {
		t.Errorf("the row not chosen has the states %v", states)
	}
	f.bus.drainSignals()
	var done bool
	if err := second.Call(ifaceAction+".DoAction", 0, int32(0)).Store(&done); err != nil || !done {
		t.Fatalf("activating the row: %v, %v", done, err)
	}
	f.br.Refresh()
	if read(); list.Selected() != 1 || !hasState(states, stateSelected) {
		t.Errorf("activated, the list has row %d and the row the states %v", list.Selected(), states)
	}
	if ev := f.bus.nextSignal(t, items[1].Path, "org.a11y.atspi.Event.Object.StateChanged"); ev.Body[0] != "selected" || ev.Body[1] != int32(1) {
		t.Errorf("choosing the row announced %v", ev.Body)
	}
}
