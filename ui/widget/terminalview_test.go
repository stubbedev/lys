package widget

import (
	"errors"
	"io"
	"strconv"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/evdev"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/testbuild"
	"github.com/stubbedev/lys/lib/vt"
	"github.com/stubbedev/lys/lib/xkb"
	"github.com/stubbedev/lys/ui/internal/uifont"
)

// monoTestFace resolves "monospace" to the toolkit's own mono face for
// the test, and returns the fixture face.
func monoTestFace(tb testing.TB) render.Font {
	tb.Helper()
	mono, err := render.LoadFont(uifont.Mono)
	if err != nil {
		tb.Fatalf("load the mono face: %v", err)
	}
	bold := mono.WithVariations(render.Variation{Tag: "wght", Value: weightBold})
	SetFaceResolver(func(family string, weight int) (render.Font, bool) {
		if family != "monospace" && !strings.Contains(family, uifont.MonoFamily) {
			return nil, false
		}
		if weight >= weightBoldFrom {
			return bold, true
		}
		return mono, true
	})
	tb.Cleanup(func() { SetFaceResolver(nil) })
	return goldenFace(tb)
}

// terminalRig is a TerminalView of 20 by 6 cells, or near it, with what
// it sends to its program.
type terminalRig struct {
	*TerminalView
	host   *clipboardHost
	router *Router
	sent   strings.Builder
	links  []string
	sizes  []vt.Size
}

func newTerminalRig(t *testing.T) *terminalRig {
	t.Helper()
	r := &terminalRig{host: &clipboardHost{present: true}}
	r.TerminalView = NewTerminalView(TextFace{Font: monoTestFace(t), Px: 14}, TerminalConfig{
		History:  100,
		Input:    func(b []byte) { r.sent.Write(b) },
		OnLink:   func(s string) { r.links = append(r.links, s) },
		OnResize: func(s vt.Size) { r.sizes = append(r.sizes, s) },
	})
	SetSurfaceHost(r.TerminalView, r.host)
	arrangeStill(t, r.TerminalView, 200, 120)
	r.router = &Router{Root: r.TerminalView}
	if err := r.router.SetFocus(r.FocusTarget()); err != nil {
		t.Fatal(err)
	}
	r.sent.Reset()
	return r
}

func (r *terminalRig) show(t *testing.T, s string) {
	t.Helper()
	if _, err := r.Write([]byte(s)); err != nil {
		t.Fatal(err)
	}
}

// cell is the middle of the cell at row and column of the screen.
func (r *terminalRig) cell(row, column int) Point {
	g := r.grid
	return Point{X: g.view.X + column*g.cellW + g.cellW/4, Y: g.view.Y + row*g.cellH + g.cellH/2}
}

func (r *terminalRig) lines(n int) string {
	var b strings.Builder
	for i := range n {
		b.WriteString("line " + strconv.Itoa(i) + "\r\n")
	}
	return b.String()
}

func TestTerminalTakesTheSizeOfItsView(t *testing.T) {
	r := newTerminalRig(t)
	g := r.grid
	if want := (vt.Size{Columns: g.view.W / g.cellW, Rows: g.view.H / g.cellH}); r.Terminal().Size() != want || len(r.sizes) != 1 || r.sizes[0] != want {
		t.Fatalf("terminal is %v and told %v, want %v", r.Terminal().Size(), r.sizes, want)
	}
	r.Arrange(render.Rect{W: 200, H: 120})
	if len(r.sizes) != 1 {
		t.Errorf("an arrange to the same size told the program again: %v", r.sizes)
	}
	r.Arrange(render.Rect{W: 200, H: 60})
	if len(r.sizes) != 2 || r.sizes[1].Rows >= r.sizes[0].Rows {
		t.Errorf("sizes = %v, want a shorter one after the shorter view", r.sizes)
	}
}

func TestTerminalKeys(t *testing.T) {
	for _, tc := range []struct {
		name  string
		sym   xkb.Keysym
		mods  Mods
		taken bool
		want  string
	}{
		{"a chord is the program's", 'c', ModCtrl, true, "\x03"},
		{"alt is escape", 'b', ModAlt, true, "\x1bb"},
		{"tab", xkb.KeyTab, 0, true, "\t"},
		{"back tab", xkb.KeyISOLeftTab, ModShift, true, "\x1b[Z"},
		{"escape", xkb.KeyEscape, 0, true, "\x1b"},
		{"function key", xkb.KeyF1 + 4, 0, true, "\x1b[15~"},
		{"arrow", xkb.KeyUp, 0, true, "\x1b[A"},
		{"arrow with ctrl", xkb.KeyRight, ModCtrl, true, "\x1b[1;5C"},
		{"return", xkb.KeyReturn, 0, true, "\r"},
		{"text goes on to compose", 'c', 0, false, ""},
		{"ctrl shift stays the window's", 'T', ModCtrl | ModShift, false, ""},
		{"super stays the desktop's", 'c', ModSuper, false, ""},
		{"a caps lock changes no chord", 'c', ModCtrl | ModCapsLock, true, "\x03"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := newTerminalRig(t)
			if got := r.grid.TakeKey(tc.sym, tc.mods); got != tc.taken || r.sent.String() != tc.want {
				t.Errorf("took %v and sent %q, want %v and %q", got, r.sent.String(), tc.taken, tc.want)
			}
		})
	}
	t.Run("a disabled terminal takes none", func(t *testing.T) {
		r := newTerminalRig(t)
		r.SetEnabled(false)
		if r.grid.TakeKey('c', ModCtrl) || r.sent.Len() != 0 {
			t.Errorf("took a key and sent %q", r.sent.String())
		}
	})
}

func TestTerminalTypesTextAndPastes(t *testing.T) {
	r := newTerminalRig(t)
	r.router.Type('å')
	r.grid.Insert("ê")
	r.grid.Insert("two\nlines")
	r.show(t, "\x1b[?2004h")
	r.host.held = "x\ny"
	r.grid.TakeKey('V', ModCtrl|ModShift)
	if want := "åêtwo\rlines\x1b[200~x\ry\x1b[201~"; r.sent.String() != want {
		t.Errorf("sent %q, want %q", r.sent.String(), want)
	}
}

func TestTerminalSelects(t *testing.T) {
	for _, tc := range []struct {
		name     string
		clicks   int
		from, to [2]int
		want     string
	}{
		{"cells", 1, [2]int{0, 1}, [2]int{0, 5}, "s -l"},
		{"across lines", 1, [2]int{0, 5}, [2]int{1, 4}, "a\n/usr"},
		{"word", 2, [2]int{1, 2}, [2]int{1, 2}, "/usr/bin"},
		{"line", 3, [2]int{1, 9}, [2]int{1, 9}, "/usr/bin two"},
		{"a click alone selects nothing", 1, [2]int{0, 1}, [2]int{0, 1}, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := newTerminalRig(t)
			r.show(t, "ls -la\r\n/usr/bin two")
			at, to := r.cell(tc.from[0], tc.from[1]), r.cell(tc.to[0], tc.to[1])
			for i := range tc.clicks {
				if i > 0 {
					r.router.Release(evdev.BTNLeft, at, InputTime(i))
				}
				r.router.Press(evdev.BTNLeft, at, 0, InputTime(i+1))
			}
			r.router.Move(to)
			r.router.Release(evdev.BTNLeft, to, NoInputTime)
			if got, _ := r.SelectedText(); got != tc.want {
				t.Errorf("selected %q, want %q", got, tc.want)
			}
			if r.sent.Len() != 0 {
				t.Errorf("the pointer was told to a program that did not ask: %q", r.sent.String())
			}
		})
	}
	t.Run("copy, and output over the selection ends it", func(t *testing.T) {
		r := newTerminalRig(t)
		r.show(t, "abc")
		r.grid.SelectAll()
		r.grid.TakeKey('C', ModCtrl|ModShift)
		if got := strings.Join(r.host.copied, "|"); strings.TrimRight(got, "\n") != "abc" {
			t.Errorf("copied %q, want abc", got)
		}
		r.show(t, "\rxyz")
		if got, ok := r.SelectedText(); ok {
			t.Errorf("%q still selected after the text under it changed", got)
		}
	})
}

func TestTerminalTellsThePointer(t *testing.T) {
	const tracked = "\x1b[?1002h\x1b[?1006h"
	press := func(r *terminalRig, mods Mods) {
		r.router.Press(evdev.BTNLeft, r.cell(1, 2), mods, NoInputTime)
		r.router.Move(r.cell(1, 4))
		r.router.Release(evdev.BTNLeft, r.cell(1, 4), NoInputTime)
	}
	t.Run("press, drag and release", func(t *testing.T) {
		r := newTerminalRig(t)
		r.show(t, "abcdef\r\nghijkl"+tracked)
		press(r, 0)
		if want := "\x1b[<0;3;2M\x1b[<32;5;2M\x1b[<0;5;2m"; r.sent.String() != want {
			t.Errorf("sent %q, want %q", r.sent.String(), want)
		}
		if got, ok := r.SelectedText(); ok {
			t.Errorf("selected %q in a program that takes the pointer", got)
		}
	})
	t.Run("shift selects", func(t *testing.T) {
		r := newTerminalRig(t)
		r.show(t, "abcdef\r\nghijkl"+tracked)
		press(r, ModShift)
		if got, _ := r.SelectedText(); got != "ij" || r.sent.Len() != 0 {
			t.Errorf("selected %q and sent %q, want ij and nothing", got, r.sent.String())
		}
	})
	t.Run("right button and wheel", func(t *testing.T) {
		r := newTerminalRig(t)
		r.show(t, tracked)
		r.router.Press(evdev.BTNRight, r.cell(0, 0), 0, NoInputTime)
		r.router.Release(evdev.BTNRight, r.cell(0, 0), NoInputTime)
		r.grid.wheel(ScrollEvent{DY: 1, At: r.cell(0, 0)})
		if want := "\x1b[<2;1;1M\x1b[<2;1;1m\x1b[<65;1;1M"; r.sent.String() != want {
			t.Errorf("sent %q, want %q", r.sent.String(), want)
		}
	})
}

func TestTerminalOpensLinks(t *testing.T) {
	const marked = "\x1b]8;;https://example.org/doc\x1b\\docs\x1b]8;;\x1b\\"
	for _, tc := range []struct {
		name, shown string
		mods        Mods
		want        string
	}{
		{"marked", marked, ModCtrl, "https://example.org/doc"},
		{"in the text", "https://a.org/x.", ModCtrl, "https://a.org/x"},
		{"without ctrl", marked, 0, ""},
		{"no address", "words here", ModCtrl, ""},
		{"no address of the web", "\x1b]8;;file:///etc/passwd\x1b\\docs\x1b]8;;\x1b\\", ModCtrl, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := newTerminalRig(t)
			r.show(t, tc.shown)
			r.router.Press(evdev.BTNLeft, r.cell(0, 2), tc.mods, NoInputTime)
			r.router.Release(evdev.BTNLeft, r.cell(0, 2), NoInputTime)
			if got := strings.Join(r.links, ""); got != tc.want {
				t.Errorf("opened %q, want %q", got, tc.want)
			}
		})
	}
}

func TestTerminalHistory(t *testing.T) {
	r := newTerminalRig(t)
	r.show(t, r.lines(30))
	g := r.grid
	if g.back != 0 {
		t.Fatalf("the view stands %dpx back while following", g.back)
	}
	r.router.Move(r.cell(1, 1))
	r.router.Axis(0, -1, 0)
	if g.back != terminalWheelLines*g.cellH {
		t.Fatalf("a wheel step went back %dpx, want %d", g.back, terminalWheelLines*g.cellH)
	}
	top := g.cellAt(r.cell(0, 0)).Line
	r.show(t, "more\r\nand more\r\n")
	if got := g.cellAt(r.cell(0, 0)).Line; got != top {
		t.Errorf("output moved what is read from line %d to %d", top, got)
	}
	r.router.Type('q')
	if g.back != 0 || r.sent.String() != "q" {
		t.Errorf("typing left the view %dpx back and sent %q", g.back, r.sent.String())
	}
	g.TakeKey(xkb.KeyHome, ModShift)
	if rng := r.AxisRange(Column); rng.Offset != 0 || rng.Total != g.furthest()+g.view.H {
		t.Errorf("Shift+Home stands at %+v", rng)
	}
	g.TakeKey(xkb.KeyEnd, ModShift)
	if g.back != 0 {
		t.Errorf("Shift+End left the view %dpx back", g.back)
	}
	r.sent.Reset()
	r.show(t, "\x1b[?1049h")
	r.router.Move(r.cell(1, 1))
	r.router.Axis(0, -1, 0)
	if want := strings.Repeat("\x1b[A", terminalWheelLines); r.sent.String() != want || g.back != 0 {
		t.Errorf("a wheel step in a full-screen program sent %q and went back %d, want %q", r.sent.String(), g.back, want)
	}
}

func TestTerminalHoldsAFrameBeingDrawn(t *testing.T) {
	r := newTerminalRig(t)
	CollectDamage(r.TerminalView)
	r.show(t, "\x1b[?2026hhalf")
	if _, owed := CollectDamage(r.TerminalView); owed {
		t.Error("a half-drawn frame is shown")
	}
	if !r.grid.sync.Pending() {
		t.Error("nothing shows the frame of a program that never ends it")
	}
	r.show(t, " whole\x1b[?2026l")
	if _, owed := CollectDamage(r.TerminalView); !owed || r.grid.sync.Pending() {
		t.Error("the frame is not shown when it is whole")
	}
}

func TestTerminalComposes(t *testing.T) {
	r := newTerminalRig(t)
	g := r.grid
	g.IMEPreedit("に", 3, 3)
	if r.sent.Len() != 0 || string(g.pe) != "に" {
		t.Errorf("composing sent %q and shows %q", r.sent.String(), string(g.pe))
	}
	g.IMECommit("日")
	if r.sent.String() != "日" || len(g.pe) != 0 {
		t.Errorf("committing sent %q and still shows %q", r.sent.String(), string(g.pe))
	}
}

func TestTerminalReadsToAssistiveTechnology(t *testing.T) {
	r := newTerminalRig(t)
	r.show(t, "one\r\ntwo")
	st := r.grid.a11yContent(A11yState{})
	if r.grid.Role() != RoleTerminal || !strings.HasPrefix(st.Text, "one\ntwo") || st.Caret != len("one\ntwo") {
		t.Errorf("role %v, text %q, caret %d", r.grid.Role(), st.Text, st.Caret)
	}
}

// TestTerminalPaintsWhatChanged gates the work output costs: a character
// owes its line, a line fed at the bottom a move of the pixels and the
// lines touched.
func TestTerminalPaintsWhatChanged(t *testing.T) {
	r := newTerminalRig(t)
	g := r.grid
	r.show(t, r.lines(30))
	var damage DamageCollector
	damage.CollectFrame(r.TerminalView)
	area := func() int {
		rects, _, _ := damage.CollectFrame(r.TerminalView)
		seen := map[int]bool{}
		for _, d := range rects {
			for y := range d.H {
				if d.W > g.cellW {
					seen[d.Y+y] = true
				}
			}
		}
		return len(seen)
	}
	r.show(t, "x")
	if got := area(); got == 0 || got > g.cellH {
		t.Errorf("a character repaints %dpx of height, want at most the line's %d", got, g.cellH)
	}
	r.show(t, "\r\nnext")
	if got := area(); got > 4*g.cellH {
		t.Errorf("a line fed repaints %dpx of height, want at most %d", got, 4*g.cellH)
	}
}

func TestTerminalFrameAllocatesNothing(t *testing.T) {
	testbuild.SkipAllocBudget(t)
	r := newTerminalRig(t)
	r.show(t, "\x1b[31mred\x1b[0m plain \x1b[1mbold\x1b[0m ─│█\r\n"+strings.Repeat("abc def ghi\r\n", 10))
	const w, h = 200, 120
	cv := render.New(make([]byte, render.Stride(w)*h), render.Stride(w), w, h)
	frame := func() { r.Paint(cv) }
	frame()
	if allocs := testbuild.AllocsPerRun(50, frame); allocs != 0 {
		t.Errorf("a frame allocates %v times, want 0", allocs)
	}
}

// fakeProgram is a program's stream: what it writes, and what it read.
type fakeProgram struct {
	out  io.Reader
	read chan string
	err  error
}

func (p *fakeProgram) Read(b []byte) (int, error) {
	n, err := p.out.Read(b)
	if errors.Is(err, io.EOF) && p.err != nil {
		err = p.err
	}
	return n, err
}

func (p *fakeProgram) Write(b []byte) (int, error) {
	p.read <- string(b)
	return len(b), nil
}

func TestTerminalAttach(t *testing.T) {
	broken := errors.New("broken")
	for _, tc := range []struct {
		name string
		err  error
	}{{"an end", nil}, {"a failure", broken}} {
		t.Run(tc.name, func(t *testing.T) {
			r := newTerminalRig(t)
			loop := make(chan func())
			program := &fakeProgram{out: strings.NewReader("\x1b[6nhello"), read: make(chan string, 1), err: tc.err}
			var ended []error
			r.Attach(program, func(fn func()) { loop <- fn }, func(err error) { ended = append(ended, err) })
			for len(ended) == 0 {
				(<-loop)()
			}
			if got := r.Terminal().Screen(); !strings.HasPrefix(got, "hello") {
				t.Errorf("the screen shows %q", got)
			}
			if !errors.Is(ended[0], tc.err) || tc.err == nil && ended[0] != nil {
				t.Errorf("ended with %v, want %v", ended[0], tc.err)
			}
			if want := "\x1b[1;1R"; r.sent.String() != want {
				t.Errorf("the input told %q, want %q", r.sent.String(), want)
			}
		})
	}
	t.Run("input reaches the program until it is let go", func(t *testing.T) {
		r := newTerminalRig(t)
		out, hold := io.Pipe()
		program := &fakeProgram{out: out, read: make(chan string)}
		detach := r.Attach(program, func(fn func()) { fn() }, func(error) { t.Error("ended after it was let go") })
		r.router.Type('a')
		if got := <-program.read; got != "a" {
			t.Errorf("the program read %q, want a", got)
		}
		detach()
		_ = hold.Close()
	})
}

func TestTerminalInputIsBounded(t *testing.T) {
	in := newTerminalInput()
	if !in.add(make([]byte, terminalUnread)) || in.add([]byte("x")) {
		t.Error("the input a program never reads is not refused at its bound")
	}
}

func terminalSample() string {
	var b strings.Builder
	b.WriteString("\x1b[1;32mlys\x1b[0m:\x1b[1;34m~/src/lys\x1b[0m$ git status -sb\r\n")
	b.WriteString("## \x1b[32mmain\x1b[0m...\x1b[31morigin/main\x1b[0m\r\n")
	b.WriteString(" \x1b[31mM\x1b[0m ui/widget/terminalview.go   \x1b[2mfaint\x1b[0m \x1b[4munder\x1b[0m \x1b[4:3mcurly\x1b[0m \x1b[9mstruck\x1b[0m\r\n")
	b.WriteString("\x1b[31m??\x1b[0m naïve.txt   \x1b[7m inverse \x1b[0m \x1b]8;;https://example.org\x1b\\link\x1b]8;;\x1b\\\r\n")
	b.WriteString("┌──────┬───────┐ ╭──────╮ ┏━━━━┓\r\n│ cell │ value │ │ soft │ ┃ ██ ┃ ▁▂▃▄▅▆▇█\r\n├──────┼───────┤ ╰──────╯ ┗━━━━┛ ░▒▓\r\n└──────┴───────┘\r\n")
	for i := range 16 {
		b.WriteString("\x1b[38;5;" + strconv.Itoa(i) + "m" + "Aa\x1b[48;5;" + strconv.Itoa(i) + "m  \x1b[0m")
	}
	b.WriteString("\r\n")
	for i := range 64 {
		b.WriteString("\x1b[48;2;" + strconv.Itoa(4*i) + ";96;" + strconv.Itoa(255-4*i) + "m \x1b[0m")
	}
	b.WriteString("\r\n\x1b[1;32mlys\x1b[0m:\x1b[1;34m~/src/lys\x1b[0m$ ")
	return b.String()
}

func TestGoldenTerminal(t *testing.T) {
	face := monoTestFace(t)
	for name, focused := range map[string]bool{"terminal": true, "terminal-unfocused": false} {
		goldenEverywhere(t, name, 560, 260, func() (Widget, []goldenOption) {
			v := NewTerminalView(TextFace{Font: face, Px: 13}, TerminalConfig{History: 100})
			return v, []goldenOption{goldenAfterArrange(func() {
				_, _ = v.Write([]byte(terminalSample()))
				v.grid.focused = focused
				v.grid.selection = gridSelection{
					anchor: vt.Place{Line: 1, Column: 3}, head: vt.Place{Line: 2, Column: 12}, on: true,
				}
			})}
		})
	}
}
