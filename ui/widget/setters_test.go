package widget

import (
	"go/ast"
	"image"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/diff"
	"github.com/stubbedev/lys/lib/exif"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/internal/surfx"
	"github.com/stubbedev/lys/ui/widget/richtext"
)

// setterRig is a tree and the widget in it, or the part of one, whose
// setters are called.
type setterRig struct {
	root Widget
	on   any
}

// setterName is a setter and the type that declares it.
type setterName struct{ typ, method string }

func (s setterName) String() string { return s.typ + "." + s.method }

// setterSources are the package's setters as its sources declare them.
type setterSources struct {
	declared []setterName
	has      map[setterName]bool
}

func readSetters(t *testing.T) setterSources {
	t.Helper()
	_, files, err := parseSources(".")
	if err != nil {
		t.Fatal(err)
	}
	s := setterSources{has: map[setterName]bool{}}
	for _, f := range files {
		for _, d := range f.Decls {
			fn, ok := d.(*ast.FuncDecl)
			if !ok || fn.Recv == nil || !strings.HasPrefix(fn.Name.Name, "Set") || fn.Type.Params.NumFields() == 0 {
				continue
			}
			name := setterName{typeName(fn.Recv.List[0].Type), fn.Name.Name}
			s.declared = append(s.declared, name)
			s.has[name] = true
		}
	}
	return s
}

// declares is the type whose method a call of it on a value of typ runs:
// typ or the nearest it embeds.
func (s setterSources) declares(typ reflect.Type, method string) string {
	for level := []reflect.Type{typ}; len(level) > 0; {
		var below []reflect.Type
		for _, t := range level {
			if t.Kind() == reflect.Pointer {
				t = t.Elem()
			}
			name, _, _ := strings.Cut(t.Name(), "[")
			if s.has[setterName{name, method}] {
				return name
			}
			if t.Kind() != reflect.Struct {
				continue
			}
			for f := range t.Fields() {
				if f.Anonymous {
					below = append(below, f.Type)
				}
			}
		}
		level = below
	}
	return ""
}

// argMaker makes the arguments of a setter from their types.
type argMaker struct {
	t     *testing.T
	fixed map[reflect.Type][2]any
}

func (m argMaker) args(method reflect.Type, other bool) []reflect.Value {
	in := make([]reflect.Value, method.NumIn())
	for i := range in {
		in[i] = m.value(method.In(i), i, other)
	}
	return in
}

// value is a value of typ, the i-th of its kind: a new one each time, equal to
// the one before, or another.
func (m argMaker) value(typ reflect.Type, i int, other bool) reflect.Value {
	if pair, ok := m.fixed[typ]; ok {
		if other {
			return reflect.ValueOf(pair[1])
		}
		return reflect.ValueOf(pair[0])
	}
	v := reflect.New(typ).Elem()
	pick := func(a, b int64) int64 {
		if other {
			return b
		}
		return a
	}
	switch typ.Kind() {
	case reflect.Bool:
		v.SetBool(!other)
	case reflect.String:
		v.SetString(strings.Repeat("ab", 1+i) + map[bool]string{false: "", true: " c"}[other])
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		v.SetInt(pick(1, 2) + int64(i))
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		v.SetUint(uint64(pick(1, 0)))
	case reflect.Float32, reflect.Float64:
		v.SetFloat(float64(pick(1, 2))/4 + float64(i))
	case reflect.Slice:
		n := int(pick(2, 3))
		v = reflect.MakeSlice(typ, n, n)
		for j := range n {
			v.Index(j).Set(m.value(typ.Elem(), j, other))
		}
	case reflect.Array:
		for j := range typ.Len() {
			v.Index(j).Set(m.value(typ.Elem(), j, other))
		}
	case reflect.Map:
		v = reflect.MakeMap(typ)
		v.SetMapIndex(m.value(typ.Key(), 0, false), m.value(typ.Elem(), 0, other))
	case reflect.Struct:
		for j := range typ.NumField() {
			if f := typ.Field(j); f.IsExported() && f.Type.Kind() != reflect.Func {
				v.Field(j).Set(m.value(f.Type, j, other))
			}
		}
	default:
		m.t.Fatalf("no value for a %v: give the setter's arguments in setterArguments, or the type's in fixedArgs", typ)
	}
	return v
}

// takesFunc reports a setter given a function, which equals no other.
func takesFunc(method reflect.Type) bool {
	for in := range method.Ins() {
		if in.Kind() == reflect.Func {
			return true
		}
	}
	return false
}

// fixedArgs are the values a test cannot make from their type alone: two of
// each that differ, the first the same one each time.
func fixedArgs(t *testing.T) map[reflect.Type][2]any {
	face := entryFace(t)
	pixels := func(side int) image.Image { return image.NewRGBA(image.Rect(0, 0, side, side)) }
	return map[reflect.Type][2]any{
		reflect.TypeFor[Widget]():              {NewSpacer(8, 8), NewSpacer(12, 12)},
		reflect.TypeFor[render.Font]():         {face, monoTestFace(t)},
		reflect.TypeFor[image.Image]():         {pixels(8), pixels(12)},
		reflect.TypeFor[exif.Orientation]():    {exif.TopLeft, exif.BottomRight},
		reflect.TypeFor[*CodeText]():           {NewCodeText("a\nb", nil), NewCodeText("a\nb\nc", nil)},
		reflect.TypeFor[*DiffText]():           {NewDiffText("a\n", "b\n", nil), NewDiffText("a\n", "b\nc\n", nil)},
		reflect.TypeFor[richtext.Doc]():        {richtext.FromPlain("one\ntwo"), richtext.FromPlain("one\nthree")},
		reflect.TypeFor[SpellChecker]():        {fakeSpelling{}, keenSpelling{}},
		reflect.TypeFor[Highlighter]():         {keywords{}, firstRune{}},
		reflect.TypeFor[SelectionController](): {&deafSelection{1}, &deafSelection{2}},
		reflect.TypeFor[*surfx.Profile]():      {&surfx.Profile{}, &surfx.Profile{}},
		reflect.TypeFor[CalendarNames]():       {CalendarCatalog{}, EventCatalog{}},
		reflect.TypeFor[EventNames]():          {EventCatalog{}, EventCatalog{TwelveHour: true}},
		reflect.TypeFor[*ItemWidths]():         {NewItemWidths(), NewItemWidths()},
		reflect.TypeFor[render.Color]():        {render.RGB(40, 90, 200), render.RGB(200, 60, 10)},
		reflect.TypeFor[Date]():                {october(14), october(23)},
		reflect.TypeFor[EventWhen]():           {EventDays{october(20), october(21)}, EventDays{october(20), october(22)}},
		reflect.TypeFor[*time.Location]():      {zoneOf(t, "Asia/Tokyo"), zoneOf(t, "America/New_York")},
		reflect.TypeFor[ColumnModel[string]](): {
			NewTypedItems("a", "b"), NewTypedItems("a", "b", "c"),
		},
	}
}

// firstPage is the argument of a setter that takes a page of its own view.
func firstPage(on any) any { return on.(*TabView).Pages()[0] }

// hidesAll is one filter of the view it is asked for, which hides every row.
func hidesAll() func(on any) any {
	var held *ViewFilter[string]
	return func(on any) any {
		if held == nil {
			held = on.(interface {
				AddFilter(keep func(string) bool) *ViewFilter[string]
			}).AddFilter(func(string) bool { return false })
		}
		return held
	}
}

func firstCell(on any) any { return on.(*Grid).Children()[0] }

// setterArguments are the arguments of the setters whose types do not say what
// they take: a value, and another. A func(any) any makes one from the widget.
func setterArguments(t *testing.T) map[setterName][2][]any {
	items := func(labels ...string) []MenuItem {
		out := make([]MenuItem, len(labels))
		for i, l := range labels {
			out[i] = MenuItem{Label: l}
		}
		return out
	}
	radio, other := NewCheckButton(false), NewCheckButton(false)
	columnFilter, listFilter := hidesAll(), hidesAll()
	linkTo := func(target string) richtext.Link {
		l, err := richtext.LinkTo(target)
		if err != nil {
			t.Fatal(err)
		}
		return l
	}
	one, two := NewSpacer(8, 8), NewSpacer(12, 12)
	toggle, peer := NewToggleButton(NewSpacer(8, 8), 4, 4), NewToggleButton(NewSpacer(8, 8), 4, 4)
	return map[setterName][2][]any{
		{"Combobox", "SetSelected"}:       {{[]string{"ab"}}, {[]string{"ab c"}}},
		{"DataTable", "SetColumnVisible"}: {{0, true}, {0, false}},
		{"ImageView", "SetBudget"}:        {{4096}, {8192}},
		{"Pagination", "SetCount"}:        {{9, 4}, {9, 6}},
		{"MediaControls", "SetStream"}:    {{testStream(t, 3)}, {testStream(t, 4)}},
		{"Video", "SetStream"}:            {{testStream(t, 3)}, {testStream(t, 4)}},
		{"Menu", "SetItems"}:              {{items("a", "b")}, {items("a", "c")}},
		{"MenuStack", "SetItems"}:         {{items("a", "b")}, {items("a", "c")}},
		{"CheckButton", "SetGroup"}:       {{radio}, {other}},
		{"ToggleButton", "SetGroup"}:      {{toggle}, {peer}},
		{"Box", "SetChildren"}:            {{[]Widget{one, two}}, {[]Widget{two}}},
		{"ItemGroup", "SetItems"}:         {{[]Widget{one, two}}, {[]Widget{two}}},
		{"ColumnView", "SetFilterStatus"}: {{columnFilter, true}, {columnFilter, false}},
		{"TypedList", "SetFilterStatus"}:  {{listFilter, true}, {listFilter, false}},
		{"BlockEditor", "SetLink"}:        {{linkTo("https://a.example")}, {linkTo("https://b.example")}},
		{"BlockEditor", "SetSought"}:      {{"some"}, {"lines"}},
		{"Notebook", "SetTabLabel"}:       {{"ab", one}, {"ab", two}},
		{"Notebook", "SetTabExpand"}:      {{"ab", true}, {"ab", false}},
		{"ShortcutRecorder", "SetTap"}:    {{NewTap(ModSuper, 0)}, {NewTap(ModAlt, 0)}},
		{"Sidebar", "SetWidth"}:           {{200}, {300}},
		{"SpinButton", "SetFitRange"}:     {{0.0, 100.0}, {0.0, 100000.0}},
		{"Grid", "SetAlign"}:              {{firstCell, AlignCenter, AlignStart}, {firstCell, AlignEnd, AlignStart}},
		{"TabView", "SetPinned"}:          {{firstPage, true}, {firstPage, false}},
		{"RichLabel", "SetRuns"}:          {{[]MarkupRun{{Text: "a"}}}, {[]MarkupRun{{Text: "b"}}}},
	}
}

// setterRigs are a tree for each type with setters. The first that runs the
// setter as it is declared has it called.
func setterRigs(t *testing.T) []func() setterRig {
	face := entryFace(t)
	text := TextFace{Font: face, Px: 14}
	label := func(s string) *Label { return NewLabel(text, s, 0) }
	own := func(build func() Widget) func() setterRig {
		return func() setterRig { w := build(); return setterRig{w, w} }
	}
	part := func(root Widget, is func(Widget) bool) setterRig {
		var found Widget
		walkTree(root, func(w Widget, _ int) {
			if found == nil && is(w) {
				found = w
			}
		})
		if found == nil {
			t.Fatalf("no such part in a %T", root)
		}
		return setterRig{root, found}
	}
	diary := func(i int) func() Widget {
		return func() Widget { return diaryViews(t)[i] }
	}
	pages := func() *Stack { return NewStack().Add("one", label("1")).Add("two", label("2")) }
	listBox := func() *ListBox {
		l := NewListBox()
		l.Append(label("one"))
		l.Append(label("two"))
		return l
	}
	flowBox := func() *FlowBox {
		f := NewFlowBox(2, 2)
		f.Append(label("one"))
		f.Append(label("two"))
		return f
	}
	rows := func() staticRows { return staticRows{label("one"), label("two"), label("three")} }
	groups := []CommandGroup{{Heading: "Group", Items: []CommandItem{{Label: "one"}, {Label: "two"}}}}
	columns := []TableColumn[string]{{Title: "Name", Cell: func(s string) Widget { return label(s) }}}
	factory := TypedFactory[string]{
		Setup: func() Widget { return label("") },
		Bind:  func(s string, w Widget) { w.(*Label).SetText(s) },
	}
	strings := func() *TypedItems[string] { return NewTypedItems("one", "two", "three") }
	changes := func() *DiffView {
		return NewDiffView(text, NewDiffText("a\nb\n", "a\nc\n", nil), DiffConfig{Context: 1})
	}
	pieces, err := diff.ReadUnified(diff.Lines("a\nb\n", "a\nc\n").Unified(1))
	if err != nil {
		t.Fatal(err)
	}
	terminal := func() *TerminalView {
		return NewTerminalView(TextFace{Font: monoTestFace(t), Px: 14}, TerminalConfig{})
	}
	return []func() setterRig{
		own(func() Widget { return NewSpacer(8, 8) }),
		own(func() Widget { return &setterBase{} }),
		own(func() Widget { return NewBadge(face, "badge") }),
		func() setterRig {
			a := NewAccordion(AccordionSingle)
			it := NewAccordionItem(face, "Title", label("content"))
			a.Append(it)
			return setterRig{a, it}
		},
		own(func() Widget { return NewAccordion(AccordionSingle) }),
		own(func() Widget {
			r := NewActionRow(text, "Title", "Subtitle")
			r.SetDisclosure(label("more"))
			return r
		}),
		own(func() Widget { return NewClamp(100, label("clamped")) }),
		own(func() Widget {
			return NewAdaptive(func(_, width int) int { return min(width/600, 1) }, []Widget{label("narrow"), label("wide")})
		}),
		own(func() Widget {
			return NewViewSwitcher(text, pages(), map[string]string{"one": "One", "two": "Two"}, nil)
		}),
		own(func() Widget {
			c := NewCarousel(text)
			for _, s := range []string{"one", "two", "three"} {
				c.Append(label(s))
			}
			return c
		}),
		own(func() Widget { return NewToggleGroup(label("one"), label("two"), label("three")) }),
		own(func() Widget { return NewButtonContent(text, "go-next", "Next") }),
		own(func() Widget { return NewStatusPage(face, "go-next", "Title", "Description") }),
		own(func() Widget { return NewBanner(text, "Title", "Do") }),
		own(func() Widget { return NewAvatar(face, 32, "Ada") }),
		own(diary(0)),
		own(diary(1)),
		own(diary(2)),
		own(func() Widget { return NewAlert(face, "Title", "Description") }),
		own(func() Widget { return NewBar(BarTop) }),
		own(func() Widget { return NewBarButton(face, NewSpacer(8, 8), "label") }),
		own(func() Widget { return NewSegmentIndicator(4) }),
		own(func() Widget {
			e := NewBlockEditor(text, 0)
			e.SetText("some text\nof thw lines")
			e.Select(0, 4)
			return e
		}),
		own(func() Widget {
			return NewBox(Row, 2, 2).Append(label("one"), false).Append(label("three"), false)
		}),
		own(func() Widget { return NewBreadcrumb(face, "a", "b", "c", "d", "e") }),
		own(func() Widget { return NewButton(label("button"), 4, 4) }),
		own(func() Widget { return NewCalendar(text, october(21), october(21)) }),
		own(func() Widget {
			c := NewCard(face, "Title")
			c.AppendFooter(label("foot"))
			return c
		}),
		own(func() Widget { return NewCenterBox(label("start"), nil, label("end")) }),
		own(func() Widget {
			return NewChart(face, ChartBar, []string{"a", "b"}, ChartSeries{Name: "one", Values: []float64{1, 2}})
		}),
		own(func() Widget {
			g := NewChoiceChips(ChooseMany)
			g.Append(label("one"))
			g.Append(label("two"))
			g.Append(label("three"))
			return g
		}),
		own(func() Widget { return NewChip(face, "chip") }),
		own(func() Widget { return NewHeaderBar(text) }),
		own(func() Widget {
			a := NewTextArea(text, 0)
			a.SetText("some text\nof two lines")
			return a
		}),
		own(func() Widget { return NewCodeLines(text, NewCodeText("one\ntwo", nil)) }),
		own(func() Widget { return NewColorChooser(text, render.RGB(9, 9, 9)) }),
		own(func() Widget { return NewColorSwatch(render.RGB(9, 9, 9)) }),
		own(func() Widget {
			return NewSwatchPicker(text, []render.Color{render.RGB(40, 90, 200), render.RGB(200, 60, 10)}, render.RGB(9, 9, 9))
		}),
		own(func() Widget { return NewColumnView[string](text, strings(), columns) }),
		own(func() Widget {
			return NewCombobox(face, "Choose", ComboboxOption[string]{Value: "ab", Label: "ab"}, ComboboxOption[string]{Value: "ab c", Label: "c"})
		}),
		own(func() Widget { return NewComboboxEntry(text, ComboboxOption[string]{Value: "a", Label: "a"}) }),
		own(func() Widget { return NewCommand(text, "Search", groups...) }),
		func() setterRig {
			return part(NewCommand(text, "Search", groups...), func(w Widget) bool { _, ok := w.(*commandRow); return ok })
		},
		own(func() Widget { return pages() }),
		own(func() Widget { return NewOverlay().Append(label("under")) }),
		own(func() Widget { return NewScroll(NewSpacer(2000, 2000)) }),
		own(func() Widget { return NewSwitchRow(text, "Title", "Subtitle", nil) }),
		own(func() Widget { return NewSpinRow(text, "Title", "Subtitle", 0, 10, 0.25, 2, nil) }),
		own(func() Widget { return NewComboRow(text, "Title", "Subtitle", []string{"a", "b", "c"}, 0, nil) }),
		own(func() Widget { return NewEntryRow(text, "Title", "text") }),
		own(func() Widget { return NewCrossfade(label("faded")) }),
		own(func() Widget { return NewDataTable[string](face, strings(), columns, nil) }),
		own(func() Widget { return NewDatePicker(face, "Pick") }),
		own(func() Widget { return NewColorButton(text, render.RGB(9, 9, 9)) }),
		own(func() Widget { return NewFontButton(text, FontChoice{Family: "Inter", Size: 12}) }),
		own(func() Widget { return changes() }),
		func() setterRig {
			return part(changes(), func(w Widget) bool { _, ok := w.(*diffLines); return ok })
		},
		own(func() Widget { return NewDrawingArea(8, 8) }),
		own(func() Widget { return NewDrawSurface(8, 8) }),
		own(func() Widget { return NewDropdown(text, []string{"a", "b", "c"}, 0) }),
		own(func() Widget {
			e := NewEntry(text, 0)
			e.SetText("some text")
			return e
		}),
		own(func() Widget { return NewExpander(face, "Title", label("content")) }),
		own(func() Widget { return NewFader(label("faded")) }),
		own(func() Widget { return NewField(face, "Label", NewEntry(text, 0)) }),
		own(func() Widget { return NewFieldSet(face, "Legend") }),
		own(func() Widget { return newChooser(t, FileModeSave, nil) }),
		own(func() Widget { return NewFixed().Put(label("put"), 4, 4) }),
		own(func() Widget { return NewFloatingPanel(label("header"), label("body")) }),
		own(func() Widget { return flowBox() }),
		func() setterRig { f := flowBox(); return setterRig{f, f.kids[0]} },
		func() setterRig { b := NewFoldButton(label("fold"), 4, 14, false); return setterRig{b.Button, b} },
		own(func() Widget { return NewFrame(face, "Label", label("framed")) }),
		own(func() Widget { return NewAspectFrame(label("framed"), 1) }),
		own(func() Widget { return NewGrid(1, 1).Attach(label("a"), 0, 0, 1, 1).Attach(label("b"), 1, 1, 1, 1) }),
		own(func() Widget { return NewGridView(rows(), 40, 40) }),
		own(func() Widget { return NewThemeIcon("go-next", 16) }),
		own(func() Widget { return NewImage(nil) }),
		own(func() Widget { return NewImageView(nil, exif.TopLeft) }),
		own(func() Widget { return NewInputOTP(face, OTPAlphanumeric, 3, 3) }),
		own(func() Widget { return NewInscription(text, "inscribed in a stone", 0) }),
		own(func() Widget { return NewItem(face, "Title", "Description") }),
		own(func() Widget { return NewButtonGroup(NewButton(label("a"), 4, 4), NewButton(label("b"), 4, 4)) }),
		own(func() Widget { return NewItemGroup(NewItem(face, "One", ""), NewItem(face, "Two", "")) }),
		own(func() Widget { return label("a label to wrap") }),
		own(func() Widget { return NewLevelBar(0.75) }),
		own(func() Widget { return listBox() }),
		func() setterRig { l := listBox(); return setterRig{l, l.Children()[0]} },
		own(func() Widget { return NewList(rows(), 20) }),
		func() setterRig {
			l := NewList(rows(), 20)
			settleSetters(l)
			return part(l, func(w Widget) bool { _, ok := w.(*listRow); return ok })
		},
		own(func() Widget { return NewMediaControls(text, testStream(t, 2)) }),
		own(func() Widget { return NewMenuBar(text, MenuBarMenu{Label: "File", Items: []MenuItem{{Label: "Open"}}}) }),
		own(func() Widget { return NewMenu(text, MenuItem{Label: "One"}, MenuItem{Label: "Two"}) }),
		own(func() Widget { return NewMenuStack(text, MenuItem{Label: "One"}, MenuItem{Label: "Two"}) }),
		own(func() Widget { return NewMorph(label("morphed")) }),
		own(func() Widget {
			n := NewNotebook(face)
			n.AppendTab("ab", label("1"))
			n.AppendTab("two", label("2"))
			return n
		}),
		own(func() Widget { return NewPagination(face, 9, 5) }),
		own(func() Widget { return NewPaned(Row, NewSpacer(40, 40), NewSpacer(40, 40)) }),
		own(func() Widget {
			return NewPatch(text, NewPatchText(nil, pieces), PatchConfig{Name: "file.go"})
		}),
		own(func() Widget {
			p := NewPile()
			p.Append(label("one"))
			p.Append(label("two"))
			return p
		}),
		own(func() Widget { return NewPreferencesGroup(text, "Title") }),
		own(func() Widget { return NewPreferencesPage() }),
		own(func() Widget { return NewProgressBar(0.75) }),
		own(func() Widget { return NewProgressRing(0.75) }),
		own(func() Widget { return NewToggleButton(label("toggle"), 4, 4) }),
		own(func() Widget { return NewCheckButton(false) }),
		own(func() Widget { return NewRevealer(label("revealed")) }),
		own(func() Widget { return NewRichLabel(text, "a <b>rich</b> label", 0) }),
		own(func() Widget { return NewSearchEntry(text, "Search") }),
		own(func() Widget { return NewSearchBar(text) }),
		own(func() Widget { return NewComboEntry(text, []string{"a", "b"}, "a") }),
		own(func() Widget { return NewElevation(label("raised")) }),
		own(func() Widget { return NewSheet(label("content"), label("body"), SheetRight) }),
		own(func() Widget { return NewShortcutRecorder(text, "Ctrl+P") }),
		own(func() Widget {
			s := NewSidebar(face, label("content"))
			s.AddGroup("Group", SidebarItem{ID: "ab", Label: "One"}, SidebarItem{ID: "ab c", Label: "Two"})
			return s
		}),
		func() setterRig {
			s := NewSidebar(face, label("content"))
			s.SetNarrowWidth(0)
			s.SetResizable(sidebarRail, sidebarMobile)
			return setterRig{s, s.edge}
		},
		own(func() Widget { return NewSlider(0, 10, 0.25, 5) }),
		own(func() Widget { return NewSpinButton(text, 0, 0, 10, 0.25, 2) }),
		own(func() Widget { return NewSpinner(16) }),
		own(func() Widget { return NewSymbol(SymbolCheck, 16) }),
		func() setterRig {
			v := NewTabView()
			p := v.Append(label("page"), "One")
			b := NewTabBar(text, v)
			return setterRig{NewBox(Column, 0, 0).Append(b, false).Append(v, true), p}
		},
		func() setterRig {
			v := NewTabView()
			v.Append(label("page"), "One")
			v.Append(label("page"), "Two")
			return setterRig{NewBox(Column, 0, 0).Append(NewTabBar(text, v), false).Append(v, true), v}
		},
		own(func() Widget {
			v := NewTabView()
			v.Append(label("page"), "One")
			return NewTabOverview(text, v, v)
		}),
		own(func() Widget { return terminal() }),
		func() setterRig { v := terminal(); return setterRig{v, v.grid} },
		own(func() Widget { return NewToast(face, "toast", 0) }),
		own(func() Widget { return NewSwitch(false) }),
		own(func() Widget { return NewToolbarView(label("content")) }),
		own(func() Widget { return NewTypedList(strings(), factory, 20) }),
		own(func() Widget { return NewTypedGrid(strings(), factory, 40, 40) }),
		own(func() Widget { return NewVideo(text, testStream(t, 2)) }),
		own(func() Widget { return NewWindowTitle(text, "Title", "Subtitle") }),
	}
}

// setterBase is a widget of an application's own.
type setterBase struct{ Base }

func (b *setterBase) Measure(Axis, int) Sizes { return FixedSizes(8) }
func (b *setterBase) Paint(*render.Canvas)    {}
func (b *setterBase) HitTest(p Point) Widget  { return b.HitLeaf(b, p) }

// deafSelection is a selection that nothing moves.
type deafSelection struct{ id int }

func (*deafSelection) SelectPress(Point)            {}
func (*deafSelection) SelectDrag(Point)             {}
func (*deafSelection) SelectClick(Point)            {}
func (*deafSelection) SelectedText() (string, bool) { return "", false }

// keenSpelling finds nothing wrong.
type keenSpelling struct{ fakeSpelling }

func (keenSpelling) Misspelled(string) []RuneRange { return nil }

// setterFrame is what a setter may cost: the marks of damage, the layout and
// the restyles of its tree, and the callbacks it ran.
type setterFrame struct {
	damaged                      uint64
	drawn                        int
	measured, arranged, restyled int
	told                         int
}

func (f setterFrame) since(was setterFrame) setterFrame {
	return setterFrame{f.damaged - was.damaged, f.drawn - was.drawn, f.measured - was.measured, f.arranged - was.arranged, f.restyled - was.restyled, f.told - was.told}
}

// settleSetters lays root out until nothing is owed, and is how many rounds
// drew anything.
func settleSetters(root Widget) int {
	size, drawn := Size{W: 700, H: 500}, 0
	for range 4 {
		SizeWithin(root, size)
		root.Arrange(render.Rect{W: size.W, H: size.H})
		if _, any := CollectDamage(root); any {
			drawn++
		}
	}
	return drawn
}

// listenAll gives every callback on has none of one that counts its calls.
func listenAll(on any, told *int) {
	v := reflect.ValueOf(on).Elem()
	if v.Kind() != reflect.Struct {
		return
	}
	for _, f := range reflect.VisibleFields(v.Type()) {
		if !f.IsExported() || f.Type.Kind() != reflect.Func || !strings.HasPrefix(f.Name, "On") {
			continue
		}
		hook, err := v.FieldByIndexErr(f.Index)
		if err != nil || !hook.CanSet() || !hook.IsNil() {
			continue
		}
		hook.Set(reflect.MakeFunc(f.Type, func([]reflect.Value) []reflect.Value {
			*told++
			out := make([]reflect.Value, f.Type.NumOut())
			for i := range out {
				out[i] = reflect.Zero(f.Type.Out(i))
			}
			return out
		}))
	}
}

// setterCall is one setter on a settled tree of its own.
type setterCall struct {
	name setterName
	rig  setterRig
	told int
}

func (c *setterCall) set(args []reflect.Value) setterFrame {
	return c.cost(func() {
		if m := reflect.ValueOf(c.rig.on).MethodByName(c.name.method); m.Type().IsVariadic() {
			m.CallSlice(args)
		} else {
			m.Call(args)
		}
	})
}

// cost is what change costs with the layout after it.
func (c *setterCall) cost(change func()) setterFrame {
	was := c.frame()
	change()
	settled := c.frame()
	drawn := settleSetters(c.rig.root)
	now := c.frame()
	now.drawn = drawn
	now.damaged = settled.damaged
	return now.since(was)
}

func (c *setterCall) frame() setterFrame {
	root := c.rig.root
	return setterFrame{DamageGeneration(), 0, MeasureCount(root), ArrangeCount(root), RestyleCount(root), c.told}
}

// quietSetters are the setters another value of which changes nothing on
// show, by why.
var quietSetters = map[string][]string{
	"it is said to assistive technology alone": {
		"node.SetAccessibleName", "node.SetAccessibleExpansion", "RichLabel.SetAccessibleRole", "ShortcutRecorder.SetAccessibleName", "Sidebar.SetEdgeName",
	},
	"it is what a pointer or a key does next": {
		"Accordion.SetCollapsible", "BlockEditor.SetReadOnly", "BlockEditor.SetCompletions", "TextArea.SetAutoIndent", "TextArea.SetIndent",
		"CodeLines.SetSelectionController", "RichLabel.SetSelectionController", "RichLabel.SetSelectable", "Combobox.SetMultiple",
		"DiffView.SetFocusOnClick", "Patch.SetFocusOnClick", "node.SetFocusOnClick", "node.SetCursorName", "FlowBox.SetSingleClickActivate",
		"List.SetSingleClickActivate", "ListBox.SetSingleClickActivate", "List.SetModifierClicks", "List.SetRowControls", "List.SetHoverSelect",
		"ListBoxRow.SetSelectable", "SearchEntry.SetDelay", "ShortcutRecorder.SetRecordTaps", "Sidebar.SetResizable", "SpinButton.SetStep",
	},
	"it is for what holds or finds the widget": {
		"ActionRow.SetSearchable", "Base.SetInkBounds", "Base.SetPaintsOnlyChildren", "Base.SetScrollView", "node.SetDebugName",
		"PreferencesPage.SetIconName", "PreferencesPage.SetTitle", "ToggleButton.SetGroup",
	},
	"no rule of the test's stylesheet tells it": {
		"ChoiceChips.SetChecked", "commandRow.SetHovered", "FlowBoxChild.SetPressed", "Item.SetTitleClass", "ListBoxRow.SetPressed", "listRow.SetHovered",
		"listRow.SetPressed", "node.SetClass", "node.SetState", "SegmentIndicator.SetSegmentState", "SegmentIndicator.SetSegmentUrgent",
		"Switch.SetPressed", "ToggleGroup.SetActive",
	},
	"the pointer is on none of its parts": {
		"BlockEditor.SetHovered", "Calendar.SetHovered", "Chart.SetHovered", "ImageView.SetPressed", "List.SetPressed", "Menu.SetHovered",
		"MenuStack.SetHovered", "Notebook.SetHovered", "RichLabel.SetHovered",
	},
	"what turns stops where it is": {"ProgressBar.SetPulsing", "Spinner.SetSpinning"},
	"its tree has nothing it changes": {
		"BlockEditor.SetCode", "BlockEditor.SetHandles", "BlockEditor.SetLinkText", "BlockEditor.SetPage",
		"BlockEditor.SetPictureImage", "BlockEditor.SetPlaceholder", "DatePicker.SetNames", "DatePicker.SetRange",
		"DatePicker.SetTime", "Icon.SetIconState", "ImageView.SetZoom", "ItemGroup.SetWidths", "List.SetAxisOffset", "TerminalView.SetAxisOffset",
		"terminalGrid.SetAxisOffset",
	},
	"it is how the next change moves": {
		"AccordionItem.SetDuration", "Revealer.SetDuration", "Revealer.SetGenieEdge", "Revealer.SetFadeFrom", "Stack.SetTransition", "Stack.SetInterpolateSize",
	},
	"it shows in what opens next": {
		"Combobox.SetSearchPlaceholder", "ComboboxEntry.SetOptions", "ComboboxEntry.SetSearchPlaceholder", "Command.SetEmptyText",
		"DatePicker.SetMode", "DatePicker.SetPresets", "DatePicker.SetTimeInput", "node.SetTooltip", "node.SetTooltipMarkup",
	},
}

// costlySetters are the setters that do their work again for the value they
// have, by why.
var costlySetters = map[string][]string{
	"it takes functions, and one equals no other": {"ColumnView.SetColumns"},
}

// setterReason is why name is among by, "" where it is not.
func setterReason(by map[string][]string, name setterName) string {
	for why, names := range by {
		if slices.Contains(names, name.String()) {
			return why
		}
	}
	return ""
}

// settersOutside are the types with setters that are in no tree.
var settersOutside = map[string]string{
	"actionCore":  "an action tells what it is bound to, and those are widgets",
	"StateAction": "an action tells what it is bound to, and those are widgets",
	"Binding":     "a value tells what it is bound to, and those are widgets",
	"Router":      "a router has the focus of a tree, and is not in it",
	"FlatTree":    "a model tells the list it is in",
	"TypedItems":  "a model tells the list it is in",
}

func TestASetterGivenWhatItHasCostsNothing(t *testing.T) {
	sources := readSetters(t)
	rigs := setterRigs(t)
	types := make([]reflect.Type, len(rigs))
	for i, rig := range rigs {
		types[i] = reflect.TypeOf(rig().on)
	}
	given := setterArguments(t)
	for _, by := range []map[string][]string{quietSetters, costlySetters} {
		for why, names := range by {
			for _, name := range names {
				if typ, method, _ := strings.Cut(name, "."); !sources.has[setterName{typ, method}] {
					t.Errorf("no setter is named %s, of which %s", name, why)
				}
			}
		}
	}
	for _, name := range sources.declared {
		if settersOutside[name.typ] != "" {
			continue
		}
		at := slices.IndexFunc(types, func(typ reflect.Type) bool { return sources.declares(typ, name.method) == name.typ })
		if at < 0 {
			t.Errorf("no tree in setterRigs has a %s: add one", name)
			continue
		}
		method, _ := types[at].MethodByName(name.method)
		signature := reflect.New(types[at]).Elem().Method(method.Index).Type()
		if takesFunc(signature) {
			continue
		}
		t.Run(name.String(), func(t *testing.T) {
			clock := pinAnimClock(t)
			maker := argMaker{t, fixedArgs(t)}
			c := &setterCall{name: name, rig: rigs[at]()}
			clock.host(t, c.rig.root)
			listenAll(c.rig.on, &c.told)
			settleSetters(c.rig.root)
			var equal, again, other []reflect.Value
			if g, ok := given[name]; !ok {
				equal, again, other = maker.args(signature, false), maker.args(signature, false), maker.args(signature, true)
			} else {
				equal, again, other = reflected(signature, c.rig.on, g[0]), reflected(signature, c.rig.on, g[0]), reflected(signature, c.rig.on, g[1])
			}
			c.set(equal)
			idle := c.cost(func() {})
			cost := c.set(again).since(idle)
			switch reason := setterReason(costlySetters, name); {
			case cost != setterFrame{} && reason == "":
				t.Errorf("given what it has, it cost %+v, want nothing", cost)
			case cost == setterFrame{} && reason != "":
				t.Errorf("costs nothing given what it has: take it out of costlySetters")
			}
			moved := c.set(other).since(idle) != setterFrame{} || clock.clock.Active()
			switch reason := setterReason(quietSetters, name); {
			case !moved && reason == "":
				t.Error("given another value, it damaged nothing")
			case moved && reason != "":
				t.Error("another value damages: take it out of quietSetters")
			}
		})
	}
}

// reflected are args as the parameters of signature, a setter of on, take them.
func reflected(signature reflect.Type, on any, args []any) []reflect.Value {
	in := make([]reflect.Value, len(args))
	for i, a := range args {
		in[i] = reflect.New(signature.In(i)).Elem()
		if of, ok := a.(func(any) any); ok {
			a = of(on)
		}
		if a != nil {
			in[i].Set(reflect.ValueOf(a))
		}
	}
	return in
}

func TestASetterGivenWhatItHasKeepsWhatThePersonDid(t *testing.T) {
	for name, c := range map[string]func(t *testing.T) (set func(other bool), kept func() bool){
		"the picks of a date picker": func(t *testing.T) (func(bool), func() bool) {
			p := NewDatePicker(goldenFace(t), "")
			p.SetDate(october(8))
			return func(other bool) {
				p.SetMode(map[bool]CalendarMode{false: CalendarSingle, true: CalendarRange}[other])
			}, func() bool { return p.Date() == october(8) }
		},
		"the handles beside a block": func(t *testing.T) (func(bool), func() bool) {
			e, r, _ := handled(t, "one\n\ntwo\n")
			beside(e, r, 0, grip)
			return func(other bool) { e.SetHandles(!other) }, func() bool { return e.handles.at == 0 }
		},
		"the text typed in a spin button": func(t *testing.T) (func(bool), func() bool) {
			s := NewSpinButton(TextFace{Font: goldenFace(t), Px: 14}, 0, 0, 10, 0.25, 2)
			s.SetText("7")
			return func(other bool) { s.SetDigits(map[bool]int{false: 2, true: 1}[other]) }, func() bool { return s.Text() == "7" }
		},
	} {
		t.Run(name, func(t *testing.T) {
			set, kept := c(t)
			if !kept() {
				t.Fatal("nothing to keep")
			}
			if set(false); !kept() {
				t.Error("gone for the value it had")
			}
			if set(true); kept() {
				t.Error("still there for another value")
			}
		})
	}
}
