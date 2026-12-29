package widget

import (
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/evdev"
	"github.com/stubbedev/lys/ui/transfer"
)

type clipboardHost struct {
	fakeSurfaceHost
	present bool
	refuses bool
	held    string
	copied  []string
}

func (h *clipboardHost) Clipboard() (TextClipboard, bool) { return h, h.present }

func (h *clipboardHost) CopyText(s string) bool {
	if h.refuses {
		return false
	}
	h.copied = append(h.copied, s)
	h.held = s
	return true
}

func (h *clipboardHost) CopyContent(c transfer.Content) bool {
	data, err := c.Bytes(transfer.TextMimes()[0])
	return err == nil && h.CopyText(string(data))
}

func (h *clipboardHost) PasteContent(p ContentPaster) {
	p.PasteContent(transfer.TextMimes()[0], []byte(h.held))
}

func (h *clipboardHost) Holds(mimes []string) bool {
	return h.held != "" && slices.ContainsFunc(mimes, transfer.IsTextMime)
}

func (h *clipboardHost) PasteText(paste func(string)) { paste(h.held) }

type menuEditor interface {
	textEditor
	ContextMenuOpener
	Boundser
	SetText(string)
	Text() string
	SetReadOnly(bool)
}

var menuEditors = []struct {
	name string
	new  func(t *testing.T) menuEditor
}{
	{"entry", func(t *testing.T) menuEditor { return NewEntry(TextFace{Font: testFace(t), Px: 14}, 0) }},
	{"textarea", func(t *testing.T) menuEditor { return NewTextArea(TextFace{Font: testFace(t), Px: 14}, 0) }},
}

func hostMenuEditor(t *testing.T, w Widget, host SurfaceHost) *Router {
	t.Helper()
	SetSurfaceHost(w, host)
	arrangeTree(t, w, 300, 80)
	return &Router{Root: w}
}

func lastMenu(t *testing.T, h *fakeSurfaceHost) []MenuItem {
	t.Helper()
	if len(h.menus) == 0 {
		t.Fatal("no menu opened")
	}
	return h.menus[len(h.menus)-1]
}

func menuRowLabelled(t *testing.T, items []MenuItem, label string) MenuItem {
	t.Helper()
	i := slices.IndexFunc(items, func(it MenuItem) bool { return it.Label == label })
	if i < 0 {
		t.Fatalf("no %q row in %v", label, menuLabels(items))
	}
	return items[i]
}

func menuLabels(items []MenuItem) []string {
	out := make([]string, len(items))
	for i, it := range items {
		out[i] = it.Label
	}
	return out
}

func enabledRows(items []MenuItem) []string {
	var out []string
	for _, it := range items {
		if it.Kind != ItemSeparator && it.Enabled() {
			out = append(out, it.Label)
		}
	}
	return out
}

func TestTextMenuRows(t *testing.T) {
	editing := []string{"Undo", "Redo", "", "Cut", "Copy", "Paste", "Delete", "", "Select All"}
	viewing := []string{"Copy", "Select All"}
	for _, ed := range menuEditors {
		for _, tc := range []struct {
			name      string
			setup     func(e menuEditor)
			clipboard bool
			held      string
			rows      []string
			enabled   []string
		}{
			{
				name: "empty", setup: func(menuEditor) {}, clipboard: true,
				rows: editing, enabled: nil,
			},
			{
				name: "empty with text on the clipboard", setup: func(menuEditor) {}, clipboard: true, held: "x",
				rows: editing, enabled: []string{"Paste"},
			},
			{
				name: "typed, nothing selected", setup: func(e menuEditor) { e.Insert("hello") }, clipboard: true,
				rows: editing, enabled: []string{"Undo", "Select All"},
			},
			{
				name: "typed and undone, all selected",
				setup: func(e menuEditor) {
					e.Insert("hello")
					e.Insert(" world")
					e.Undo()
					e.SelectAll()
				},
				clipboard: true, held: "x",
				rows: editing, enabled: []string{"Undo", "Redo", "Cut", "Copy", "Paste", "Delete", "Select All"},
			},
			{
				name: "selected under a host without a clipboard", setup: func(e menuEditor) { e.SetText("hello"); e.SelectAll() },
				rows: editing, enabled: []string{"Delete", "Select All"},
			},
			{
				name: "read-only, selected", setup: func(e menuEditor) { e.SetText("hello"); e.SetReadOnly(true); e.SelectAll() }, clipboard: true, held: "x",
				rows: viewing, enabled: []string{"Copy", "Select All"},
			},
			{
				name: "read-only, nothing selected", setup: func(e menuEditor) { e.SetText("hello"); e.SetReadOnly(true) }, clipboard: true, held: "x",
				rows: viewing, enabled: []string{"Select All"},
			},
			{
				name: "read-only, empty", setup: func(e menuEditor) { e.SetReadOnly(true) }, clipboard: true,
				rows: viewing, enabled: nil,
			},
		} {
			t.Run(ed.name+"/"+tc.name, func(t *testing.T) {
				e := ed.new(t)
				clip := &clipboardHost{present: tc.clipboard, held: tc.held}
				hostMenuEditor(t, e, clip)
				tc.setup(e)
				e.OpenContextMenu(Point{X: 4, Y: 4})
				items := lastMenu(t, &clip.fakeSurfaceHost)
				if got := menuLabels(items); !slices.Equal(got, tc.rows) {
					t.Errorf("rows %q, want %q", got, tc.rows)
				}
				if got := enabledRows(items); !slices.Equal(got, tc.enabled) {
					t.Errorf("enabled %q, want %q", got, tc.enabled)
				}
			})
		}
	}
}

func TestTextMenuRowsRunTheEditCommands(t *testing.T) {
	for _, ed := range menuEditors {
		t.Run(ed.name, func(t *testing.T) {
			e := ed.new(t)
			host := &clipboardHost{present: true}
			hostMenuEditor(t, e, host)
			choose := func(label string) {
				t.Helper()
				e.OpenContextMenu(Point{X: 4, Y: 4})
				row := menuRowLabelled(t, lastMenu(t, &host.fakeSurfaceHost), label)
				if !row.Enabled() {
					t.Fatalf("%s is disabled", label)
				}
				row.Run()()
			}
			e.Insert("hello world")

			choose("Select All")
			if got, _ := e.SelectedText(); got != "hello world" {
				t.Fatalf("Select All selected %q", got)
			}
			choose("Copy")
			if !slices.Equal(host.copied, []string{"hello world"}) || e.Text() != "hello world" {
				t.Fatalf("Copy put %q on the clipboard and left %q", host.copied, e.Text())
			}
			choose("Cut")
			if host.held != "hello world" || e.Text() != "" {
				t.Fatalf("Cut left %q on the clipboard and %q in the field", host.held, e.Text())
			}
			choose("Undo")
			if e.Text() != "hello world" {
				t.Fatalf("Undo after Cut left %q", e.Text())
			}
			choose("Redo")
			if e.Text() != "" {
				t.Fatalf("Redo of Cut left %q", e.Text())
			}
			choose("Paste")
			choose("Paste")
			if e.Text() != "hello worldhello world" {
				t.Fatalf("two Pastes left %q", e.Text())
			}
			choose("Select All")
			choose("Delete")
			if e.Text() != "" || !slices.Equal(host.copied, []string{"hello world", "hello world"}) {
				t.Fatalf("Delete left %q and copied %q", e.Text(), host.copied)
			}
		})
	}
}

func TestTextMenuOpensOnRightClickAndMenuKey(t *testing.T) {
	for _, ed := range menuEditors {
		t.Run(ed.name, func(t *testing.T) {
			e := ed.new(t)
			host := &clipboardHost{present: true}
			r := hostMenuEditor(t, e, host)
			b := e.Bounds()
			at := Point{X: b.X + 4, Y: b.Y + 4}
			r.Press(evdev.BTNLeft, at, 0, NoInputTime)
			r.Release(evdev.BTNLeft, at, NoInputTime)
			if len(host.menus) != 0 {
				t.Fatal("a left click opened a menu")
			}
			r.Press(evdev.BTNRight, at, 0, NoInputTime)
			if len(host.menus) != 1 || menuLabels(host.menus[0])[0] != "Undo" {
				t.Fatalf("a right click opened %v", host.menus)
			}
			if got := host.menuAnchors[0]; got.X != at.X || got.Y != at.Y {
				t.Errorf("the right click's menu opened at %v, want the pointer %v", got, at)
			}
			if err := r.SetFocus(e); err != nil {
				t.Fatal(err)
			}
			r.KeyAction(KeyContextMenu, 0)
			if len(host.menus) != 2 || menuLabels(host.menus[1])[0] != "Undo" {
				t.Fatalf("the Menu key opened %d menus in all, want 2", len(host.menus))
			}
		})
	}
}

func TestTextMenuOpensNothingWhereNoMenuApplies(t *testing.T) {
	face := testFace(t)
	disabled := NewEntry(TextFace{Font: face, Px: 14}, 0)
	disabled.SetEnabled(false)
	button := NewButton(NewLabel(TextFace{Font: face, Px: 14}, "plain", 0), 8, 8)
	root := NewBox(Column, 0, 0).Append(disabled, false).Append(button, false)
	host := &clipboardHost{present: true}
	r := hostMenuEditor(t, root, host)
	for _, w := range []Widget{disabled, button} {
		b := w.(Boundser).Bounds()
		r.Press(evdev.BTNRight, Point{X: b.X + 2, Y: b.Y + 2}, 0, NoInputTime)
	}
	if err := r.SetFocus(button); err != nil {
		t.Fatal(err)
	}
	r.KeyAction(KeyContextMenu, 0)
	if len(host.menus) != 0 {
		t.Errorf("a disabled entry and a plain button opened %d menus", len(host.menus))
	}
}

func TestTextMenuWinsOverAnEnclosingContextMenu(t *testing.T) {
	face := testFace(t)
	e := NewEntry(TextFace{Font: face, Px: 14}, 0)
	button := NewButton(NewLabel(TextFace{Font: face, Px: 14}, "plain", 0), 8, 8)
	c := NewContextMenu(face, NewBox(Column, 0, 0).Append(e, false).Append(button, false),
		MenuItem{Label: "Reload", OnClick: func() {}})
	host := &clipboardHost{present: true}
	r := hostMenuEditor(t, c, host)
	for _, w := range []Widget{e, button} {
		b := w.(Boundser).Bounds()
		r.Press(evdev.BTNRight, Point{X: b.X + 2, Y: b.Y + 2}, 0, NoInputTime)
	}
	if len(host.menus) != 2 || menuLabels(host.menus[0])[0] != "Undo" || menuLabels(host.menus[1])[0] != "Reload" {
		t.Errorf("right clicks on the entry and its sibling opened %v", host.menus)
	}
}

func TestTextMenuUnderAHostWithoutClipboardDisablesClipboardRows(t *testing.T) {
	for _, ed := range menuEditors {
		t.Run(ed.name, func(t *testing.T) {
			e := ed.new(t)
			host := &fakeSurfaceHost{}
			hostMenuEditor(t, e, host)
			e.Insert("hello")
			e.SelectAll()
			e.OpenContextMenu(Point{X: 4, Y: 4})
			if got, want := enabledRows(lastMenu(t, host)), []string{"Undo", "Delete", "Select All"}; !slices.Equal(got, want) {
				t.Errorf("enabled %q, want %q", got, want)
			}
		})
	}
}

func TestTextMenuLabelsRowsWithTheirKeys(t *testing.T) {
	e := NewEntry(TextFace{Font: testFace(t), Px: 14}, 0)
	host := &clipboardHost{present: true}
	hostMenuEditor(t, e, host)
	e.OpenContextMenu(Point{X: 4, Y: 4})
	want := map[string]string{
		"Undo": "Ctrl+Z", "Redo": "Ctrl+Shift+Z", "Cut": "Ctrl+X", "Copy": "Ctrl+C",
		"Paste": "Ctrl+V", "Delete": "Delete", "Select All": "Ctrl+A",
	}
	for _, it := range lastMenu(t, &host.fakeSurfaceHost) {
		if it.Kind == ItemSeparator {
			continue
		}
		if it.Accel != want[it.Label] {
			t.Errorf("%s shows %q, want %q", it.Label, it.Accel, want[it.Label])
		}
	}
}

func TestTextMenuCutKeepsTheTextWhenTheCopyFails(t *testing.T) {
	for _, ed := range menuEditors {
		t.Run(ed.name, func(t *testing.T) {
			e := ed.new(t)
			host := &clipboardHost{present: true, refuses: true}
			hostMenuEditor(t, e, host)
			e.Insert("hello")
			e.SelectAll()
			e.OpenContextMenu(Point{X: 4, Y: 4})
			menuRowLabelled(t, lastMenu(t, &host.fakeSurfaceHost), "Cut").Run()()
			if e.Text() != "hello" {
				t.Errorf("a Cut the clipboard refused left %q", e.Text())
			}
		})
	}
}

func TestAMaskedEntryGivesNoTextOut(t *testing.T) {
	dots := strings.Repeat(passwordDot, len("secret"))
	for _, tc := range []struct {
		name     string
		echo     Echo
		reveal   bool
		selected string
		copyable bool
		enabled  []string
		a11yRole Role
		a11yText string
		a11ySel  [2]int
		ime      IMEContent
		around   string
	}{
		{
			name: "plain", echo: EchoNormal, selected: "secret", copyable: true,
			enabled:  []string{"Cut", "Copy", "Paste", "Delete", "Select All"},
			a11yRole: RoleEntry, a11yText: "secret", a11ySel: [2]int{0, 6},
			ime: IMEContentSingleLine, around: "secret",
		},
		{
			name: "password", echo: EchoPassword,
			enabled:  []string{"Paste", "Delete", "Select All"},
			a11yRole: RolePasswordText, a11yText: dots, a11ySel: [2]int{0, 6},
			ime: IMEContentHidden,
		},
		{
			name: "invisible", echo: EchoNone,
			enabled:  []string{"Paste", "Delete", "Select All"},
			a11yRole: RolePasswordText, a11yText: "", a11ySel: [2]int{0, 0},
			ime: IMEContentHidden,
		},
		{
			name: "password revealed", echo: EchoPassword, reveal: true, selected: "secret", copyable: true,
			enabled:  []string{"Cut", "Copy", "Paste", "Delete", "Select All"},
			a11yRole: RoleEntry, a11yText: "secret", a11ySel: [2]int{0, 6},
			ime: IMEContentSingleLine, around: "secret",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := NewEntry(TextFace{Font: testFace(t), Px: 14}, 0)
			host := &clipboardHost{present: true, held: "x"}
			hostMenuEditor(t, e, host)
			e.SetEcho(tc.echo)
			e.EchoReveal(tc.reveal)
			e.SetText("secret")
			e.SelectAll()

			if got, ok := e.SelectedText(); got != tc.selected || ok != tc.copyable {
				t.Errorf("SelectedText = %q, %v; want %q, %v", got, ok, tc.selected, tc.copyable)
			}
			st := Describe(e)
			if st.Text != tc.a11yText || st.SelStart != tc.a11ySel[0] || st.SelEnd != tc.a11ySel[1] || st.HasSelection != (tc.a11ySel[0] != tc.a11ySel[1]) {
				t.Errorf("accessible text %q selected %d..%d (%v), want %q %d..%d", st.Text, st.SelStart, st.SelEnd, st.HasSelection, tc.a11yText, tc.a11ySel[0], tc.a11ySel[1])
			}
			if st.Role != tc.a11yRole || RoleOf(e) != RoleEntry {
				t.Errorf("accessible role %v and widget role %v, want %v and %v", st.Role, RoleOf(e), tc.a11yRole, RoleEntry)
			}
			if got := e.IMEContent(); got != tc.ime {
				t.Errorf("IMEContent = %d, want %d", got, tc.ime)
			}
			if around, cursor, anchor := e.IMESurrounding(100); around != tc.around || cursor != len(tc.around) || anchor != 0 {
				t.Errorf("IMESurrounding = %q %d..%d, want %q %d..0", around, cursor, anchor, tc.around, len(tc.around))
			}
			if st.Caret > len([]rune(st.Text)) {
				t.Errorf("accessible caret %d past the %d runes of its text", st.Caret, len([]rune(st.Text)))
			}

			e.OpenContextMenu(Point{X: 4, Y: 4})
			items := lastMenu(t, &host.fakeSurfaceHost)
			if got := enabledRows(items); !slices.Equal(got, tc.enabled) {
				t.Errorf("enabled %q, want %q", got, tc.enabled)
			}
			for _, label := range []string{"Copy", "Cut"} {
				if row := menuRowLabelled(t, items, label); row.Enabled() {
					row.Run()()
				}
			}
			if tc.copyable != (len(host.copied) > 0) || slices.ContainsFunc(host.copied, func(s string) bool { return s != "secret" }) {
				t.Errorf("the clipboard took %q", host.copied)
			}
		})
	}
}

func TestAPasswordEntryStillSelectsPastesTypesAndDeletes(t *testing.T) {
	e := NewEntry(TextFace{Font: testFace(t), Px: 14}, 0)
	host := &clipboardHost{present: true, held: "pass"}
	hostMenuEditor(t, e, host)
	e.SetEcho(EchoPassword)
	e.SetText("old")
	choose := func(label string) {
		t.Helper()
		e.OpenContextMenu(Point{X: 4, Y: 4})
		row := menuRowLabelled(t, lastMenu(t, &host.fakeSurfaceHost), label)
		if !row.Enabled() {
			t.Fatalf("%s is disabled", label)
		}
		row.Run()()
	}
	choose("Select All")
	if start, end, active := e.Selection(); !active || start != 0 || end != 3 {
		t.Fatalf("Select All selected %d..%d (%v)", start, end, active)
	}
	choose("Delete")
	if e.Text() != "" {
		t.Fatalf("Delete left %q", e.Text())
	}
	choose("Paste")
	e.InsertRune('1')
	if e.Text() != "pass1" || len(host.copied) != 0 {
		t.Errorf("paste and typing left %q and copied %q", e.Text(), host.copied)
	}
}
