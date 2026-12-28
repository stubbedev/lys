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
		{&TimeGrid{}, "timegrid"},
		{&MonthGrid{}, "monthgrid"},
		{&AgendaList{}, "agendalist"},
		{&eventView{}, "event"},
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
		{&Accordion{}, "accordion"},
		{&Carousel{}, "carousel"},
		{&StatusPage{}, "statuspage"},
		{&Banner{}, "banner"},
		{&Avatar{}, "avatar"},
		{&SplitButton{}, "splitbutton"},
		{&Alert{}, "alert"},
		{&Bar{}, "bar"},
		{&BarSeparator{}, "separator"},
		{&SegmentIndicator{}, "segments"},
		{&Breadcrumb{}, "breadcrumb"},
		{&Card{}, "card"},
		{&Chart{}, "chart"},
		{&Chip{}, "chip"},
		{&ChipBox{}, "chipbox"},
		{&HeaderBar{}, "headerbar"},
		{&ActionBar{}, "actionbar"},
		{&ColorSwatch{}, "colorswatch"},
		{&SwatchPicker{}, "swatchpicker"},
		{&ColumnView[any]{}, "columnview"},
		{&Combobox[int]{}, "combobox"},
		{&ComboboxEntry{}, "combobox"},
		{&Command{}, "command"},
		{&ContextMenu{}, "contextmenu"},
		{&DataTable[any]{}, "datatable"},
		{&DatePicker{}, "datepicker"},
		{&Badge{}, "badge"},
		{&DrawSurface{}, "drawsurface"},
		{&Field{}, "field"},
		{&FieldSet{}, "fieldset"},
		{&FloatingPanel{}, "floatingpanel"},
		{&FlowBoxChild{}, "flowboxchild"},
		{&Form{}, "form"},
		{&Frame{}, "frame"},
		{&AspectFrame{}, "aspectframe"},
		{&GPUArea{}, "gpuarea"},
		{&HoverCard{}, "hovercard"},
		{&ImageView{}, "imageview"},
		{&InputOTP{}, "inputotp"},
		{&ButtonGroup{}, "buttongroup"},
		{&ListBox{}, "list"},
		{&ListBoxRow{}, "row"},
		{&MediaControls{}, "controls"},
		{&MenuBar{}, "menubar"},
		{&NavigationMenu{}, "navigationmenu"},
		{&Pagination{}, "pagination"},
		{&Pile{}, "pile"},
		{&PreferencesGroup{}, "rows"},
		{&PreferencesView{}, "preferencesview"},
		{&Scrollbar{}, "scrollbar"},
		{&SegmentDrop{}, "indicator"},
		{&Sheet{}, "sheet"},
		{&ShortcutRecorder{}, "shortcutrecorder"},
		{&Sidebar{}, "sidebar"},
		{&SwipeDismiss{}, "swipedismiss"},
		{&Symbol{}, "image"},
		{&TabBar{}, "tabbar"},
		{&TabOverview{}, "taboverview"},
		{&TabView{}, "tabview"},
		{&ToolbarView{}, "toolbarview"},
		{&Video{}, "video"},
		{&WindowTitle{}, "windowtitle"},
		{&boxWrapper{Box: &Box{}}, ""},
		{&labelWrapper{}, ""},
		{&DropdownOf[string]{Dropdown: &Dropdown{}}, ""},
	} {
		if got := typeElementName(tc.w); got != tc.want {
			t.Errorf("%T names element %q, want %q", tc.w, got, tc.want)
		}
	}
}

type namedComposite struct{ composite }

func (c *namedComposite) elementName() (Widget, string) { return c, "namedcomposite" }

func newNamedComposite() *namedComposite {
	c := &namedComposite{}
	c.initComposite(c, NewSpacer(0, 0))
	return c
}

type namedCompositeHost struct{ *namedComposite }

func TestACompositeReportsItsTypeElementBeforeLayout(t *testing.T) {
	if got := newNamedComposite().Element(); got != "namedcomposite" {
		t.Errorf("a fresh composite reports element %q, want namedcomposite", got)
	}
	h := &namedCompositeHost{namedComposite: newNamedComposite()}
	h.setSelf(h)
	if got := h.Element(); got != "" {
		t.Errorf("a composite hosted by an embedder reports element %q, want none", got)
	}
}
