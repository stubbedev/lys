package bar

import (
	"slices"
	"testing"

	"github.com/stubbedev/lys/shell/shell/menutest"
	"github.com/stubbedev/lys/ui/widget"
)

var btListSize = widget.Size{W: 380, H: 300}

func TestBtDeviceRowsContextMenus(t *testing.T) {
	d, src := newTestBtDropdown(t, btWorld())
	connect, disconnect, forget := btText("dropdown-bluetooth-connect"), btText("dropdown-bluetooth-disconnect"), btText("dropdown-bluetooth-forget")
	menu := func(list *widget.ItemGroup, name string) []widget.MenuItem {
		return menutest.RightClick(t, list, rowNamed(t, d, name), btListSize)
	}
	for _, tc := range []struct {
		list *widget.ItemGroup
		name string
		want []string
	}{
		{d.availList, "Speaker", []string{connect}},
		{d.myList, "Headset", []string{disconnect, forget}},
		{d.myList, "Mouse", []string{connect, forget}},
	} {
		if got := menutest.Labels(menu(tc.list, tc.name)); !slices.Equal(got, tc.want) {
			t.Errorf("%s's menu = %q, want %q", tc.name, got, tc.want)
		}
	}

	menutest.Choose(t, menu(d.myList, "Headset"), disconnect)
	if got := src.Calls(); !slices.Equal(got, []string{"disconnect " + string(pathHeadset)}) {
		t.Fatalf("calls = %v, want a disconnect", got)
	}
	for _, it := range menu(d.myList, "Headset") {
		if it.Enabled() {
			t.Errorf("%q is enabled while the device is disconnecting", it.Label)
		}
	}

	alerts := &fakeAlert{}
	d.ctx.Alert = alerts.ask
	menutest.Choose(t, menu(d.myList, "Mouse"), forget)
	if len(alerts.specs) != 1 {
		t.Fatalf("alerts = %+v, want Forget to ask first", alerts.specs)
	}
}
