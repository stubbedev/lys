package widget

import "testing"

type boxWrapper struct{ *Box }

type labelWrapper struct{ Label }

// Each widget type matches the element name GTK gives it, and only by
// its own name: a type embedding a named widget names no element of its
// own, so a stylesheet's selector for the embedded type does not reach it.
func TestEachTypeNamesItsOwnElementAndNoEmbedderInheritsIt(t *testing.T) {
	for _, tc := range []struct {
		w    Widget
		want string
	}{
		{&Box{}, "box"},
		{&Button{}, "button"},
		{&ToggleButton{}, "button"},
		{&ColorButton{}, "button"},
		{&BarButton{}, "button"},
		{&Calendar{}, "calendar"},
		{&CheckButton{}, "checkbutton"},
		{&ColorChooser{}, "colorchooser"},
		{&Dropdown{}, "dropdown"},
		{&DropdownOf[any]{}, "dropdown"},
		{&Elevation{}, "elevation"},
		{&Entry{}, "entry"},
		{&Expander{}, "expander"},
		{&Fader{}, "fader"},
		{&Grid{}, "grid"},
		{&Icon{}, "image"},
		{&Image{}, "image"},
		{&Label{}, "label"},
		{&LevelBar{}, "levelbar"},
		{&List{}, "listview"},
		{&GridView{}, "gridview"},
		{&Inscription{}, "inscription"},
		{&listRow{}, "row"},
		{&Menu{}, "menu"},
		{&Notebook{}, "notebook"},
		{&Overlay{}, "overlay"},
		{&Paned{}, "paned"},
		{&ProgressBar{}, "progressbar"},
		{&RichLabel{}, "label"},
		{&Scroll{}, "scrolledwindow"},
		{&Separator{}, "separator"},
		{&Slider{}, "scale"},
		{&Spinner{}, "spinner"},
		{&Stack{}, "stack"},
		{&Switch{}, "switch"},
		{&TextArea{}, "textview"},
		{&Toast{}, "toast"},
		{&boxWrapper{Box: &Box{}}, ""},
		{&labelWrapper{}, ""},
		{&DropdownOf[string]{Dropdown: &Dropdown{}}, ""},
	} {
		if got := typeElementName(tc.w); got != tc.want {
			t.Errorf("%T names element %q, want %q", tc.w, got, tc.want)
		}
	}
}
