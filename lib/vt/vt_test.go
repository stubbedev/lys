package vt

import (
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func newTest(columns, rows int) *Terminal {
	return New(Config{Size: Size{columns, rows}, History: 100})
}

func feed(t *testing.T, term *Terminal, s string) {
	t.Helper()
	if n, err := term.Write([]byte(s)); n != len(s) || err != nil {
		t.Fatalf("Write = %d, %v; want %d", n, err, len(s))
	}
}

// screen is the terminal's rows, the blank ones at its foot left out.
func screen(term *Terminal) string { return strings.TrimRight(term.Screen(), "\n") }

func TestScreen(t *testing.T) {
	for _, tc := range []struct{ name, in, want string }{
		{"text", "hello\r\nworld", "hello\nworld"},
		{"a line feed keeps the column", "ab\ncd", "ab\n  cd"},
		{"text wraps", "0123456789ab", "0123456789\nab"},
		{"a full line waits to wrap", "0123456789\r\nab", "0123456789\nab"},
		{"no wrapping", "\x1b[?7l0123456789ab", "012345678b"},
		{"backspace", "abc\b\bX", "aXc"},
		{"tabs", "a\tb\tc", "a       bc"},
		{"a tab stop set", "\x1b[3g\x1b[4GH\x1bH\r\tx", "   Hx"},
		{"cursor to a place", "\x1b[2;3Hx\x1b[Hy", "y\n  x"},
		{"cursor stops at the edges", "\x1b[99;99Hx\x1b[99A\x1b[99Dy", "y\n\n\n         x"},
		{"cursor to a column and a row", "\x1b[3dabc\x1b[2Gx", "\n\naxc"},
		{"erase to the line's end", "abcdef\x1b[3G\x1b[K", "ab"},
		{"erase to the line's start", "abcdef\x1b[3G\x1b[1K", "   def"},
		{"erase the screen below", "ab\r\ncd\r\nef\x1b[2;2H\x1b[J", "ab\nc"},
		{"erase the screen above", "ab\r\ncd\r\nef\x1b[2;1H\x1b[1J", "\n d\nef"},
		{"erase cells", "abcdef\x1b[2G\x1b[2X", "a  def"},
		{"insert and delete cells", "abcdef\x1b[2G\x1b[2@\x1b[5G\x1b[P", "a  bdef"},
		{"insert mode", "abc\x1b[1G\x1b[4hXY\x1b[4lZ", "XYZbc"},
		{"insert lines", "a\r\nb\r\nc\x1b[2H\x1b[L", "a\n\nb\nc"},
		{"delete lines", "a\r\nb\r\nc\x1b[1H\x1b[2M", "c"},
		{"scrolling", "1\r\n2\r\n3\r\n4\r\n5", "2\n3\n4\n5"},
		{"scrolling rows", "1\r\n2\r\n3\r\n4\x1b[2;3r\x1b[3H\n", "1\n3\n\n4"},
		{"scroll up and down", "1\r\n2\r\n3\x1b[S\x1b[T", "\n2\n3"},
		{"reverse index scrolls down", "1\r\n2\x1b[H\x1bM0", "0\n1\n2"},
		{"origin mode", "\x1b[2;3r\x1b[?6h\x1b[Hx\x1b[9;1Hy", "\nx\ny"},
		{"drawing characters", "\x1b(0lqk\x1b(B lqk", "┌─┐ lqk"},
		{"shift to G1", "\x1b)0a\x0eq\x0fq", "a─q"},
		{"repeat", "-\x1b[4b", "-----"},
		{"utf-8", "æ→é", "æ→é"},
		{"bad utf-8", "a\xffb\xe2\x82", "a\uFFFDb"},
		{"wide characters", "日本x", "日本x"},
		{"a wide character wraps whole", "012345678日", "012345678\n日"},
		{"Devanagari after a space", "a क्षेत", "a क्षेत"},
		{"half a wide character overwritten", "日本\x1b[2Gx", " x本"},
		{"combining marks", "e\u0301x", "e\u0301x"},
		{"a mark on a wide character", "日\u0301x", "日\u0301x"},
		{"a mark on the last column", "0123456789\u0301", "0123456789\u0301"},
		{"a mark on nothing", "\u0301x", "x"},
		{"save and restore the cursor", "ab\x1b7\x1b[3;3Hx\x1b8c", "abc\n\n  x"},
		{"alignment", "\x1b#8\x1b[2J\x1b[Hx", "x"},
		{"a title is not text", "\x1b]0;title\x07x\x1b]2;other\x1b\\y", "xy"},
		{"unknown sequences are read whole", "\x1b[?9999h\x1b[>4;2m\x1b[1;2;3 zx\x1b_apc\x1b\\y\x1bPdcs\x1b\\z", "xyz"},
		{"a sequence given up", "\x1b[12\x18x\x1b[1\x1b[2Cy", "x  y"},
		{"controls within a sequence", "ab\x1b[1\rCx", "ax"},
		{"reset", "abc\x1b[2;3r\x1bcx", "x"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			whole, bytewise := newTest(10, 4), newTest(10, 4)
			feed(t, whole, tc.in)
			if got := screen(whole); got != tc.want {
				t.Errorf("screen:\n%q, want\n%q", got, tc.want)
			}
			for i := range len(tc.in) {
				feed(t, bytewise, tc.in[i:i+1])
			}
			if got := screen(bytewise); got != tc.want {
				t.Errorf("written a byte at a time the screen is\n%q, want\n%q", got, tc.want)
			}
			check(t, whole)
		})
	}
}

// TestPrograms replays what vim, Neovim and less wrote to an 80 by 24
// terminal as they were used, and compares the screen with tmux's.
func TestPrograms(t *testing.T) {
	for _, name := range []string{"vim", "nvim", "less"} {
		t.Run(name, func(t *testing.T) {
			read := func(suffix string) string {
				b, err := os.ReadFile(filepath.Join("testdata", "programs", name+suffix))
				if err != nil {
					t.Fatal(err)
				}
				return string(b)
			}
			term := newTest(80, 24)
			feed(t, term, read(".out"))
			check(t, term)
			want := strings.Split(strings.TrimRight(read(".screen"), "\n"), "\n")
			for i, got := range strings.Split(screen(term), "\n") {
				if got = strings.TrimRight(got, " "); i >= len(want) || got != strings.TrimRight(want[i], " ") {
					t.Fatalf("row %d is %q; the screen is\n%s\nwant\n%s", i, got, screen(term), strings.Join(want, "\n"))
				}
			}
		})
	}
}

func TestStyles(t *testing.T) {
	for _, tc := range []struct {
		in   string
		want Style
	}{
		{"\x1b[1;3;4mx", Style{Attrs: Bold | Italic | Underline}},
		{"\x1b[1;2m\x1b[22mx", Style{}},
		{"\x1b[31;102mx", Style{Foreground: Indexed(1), Background: Indexed(10)}},
		{"\x1b[38;5;200;1mx", Style{Foreground: Indexed(200), Attrs: Bold}},
		{"\x1b[48;2;1;2;3;4mx", Style{Background: RGB(1, 2, 3), Attrs: Underline}},
		{"\x1b[38:2::9:8:7mx", Style{Foreground: RGB(9, 8, 7)}},
		{"\x1b[38:2:9:8:7mx", Style{Foreground: RGB(9, 8, 7)}},
		{"\x1b[4:3;58:5:9mx", Style{Attrs: CurlyUnderline, UnderlineColor: Indexed(9)}},
		{"\x1b[4:3m\x1b[4:0mx", Style{}},
		{"\x1b[4m\x1b[21m\x1b[24mx", Style{}},
		{"\x1b[7;9;53mx", Style{Attrs: Inverse | Strikethrough | Overline}},
		{"\x1b[31;1m\x1b[39mx", Style{Attrs: Bold}},
		{"\x1b[31m\x1b[mx", Style{}},
		{"\x1b[38;5;999mx", Style{}},
		{"\x1b[38;5mx", Style{}},
		{"\x1b[38;2;1mx", Style{}},
		{"\x1b[38mx", Style{}},
		{"\x1b[999mx", Style{}},
	} {
		term := newTest(10, 2)
		feed(t, term, tc.in)
		if got := term.Line(term.Top()).Cells[0]; got.Style != tc.want || term.Text(got) != "x" {
			t.Errorf("%q sets %q in %+v, want %+v", tc.in, term.Text(got), got.Style, tc.want)
		}
	}
}

func TestErasingKeepsTheBackground(t *testing.T) {
	term := newTest(4, 2)
	feed(t, term, "\x1b[41;1m\x1b[2J")
	want := Cell{Style: Style{Background: Indexed(1)}}
	if got := term.Line(term.Top()).Cells[3]; got != want {
		t.Errorf("an erased cell = %+v, want %+v", got, want)
	}
}

func TestColors(t *testing.T) {
	p := Palette{1: {10, 20, 30}}
	for _, tc := range []struct {
		c       Color
		r, g, b uint8
		ok      bool
	}{
		{Default, 0, 0, 0, false},
		{Indexed(1), 10, 20, 30, true},
		{RGB(1, 2, 3), 1, 2, 3, true},
		{Indexed(16), 0, 0, 0, true},
		{Indexed(231), 255, 255, 255, true},
		{Indexed(110), 135, 175, 215, true},
		{Indexed(232), 8, 8, 8, true},
		{Indexed(255), 238, 238, 238, true},
	} {
		if r, g, b, ok := tc.c.RGB(&p); r != tc.r || g != tc.g || b != tc.b || ok != tc.ok {
			t.Errorf("%x is %d %d %d %v, want %d %d %d %v", uint32(tc.c), r, g, b, ok, tc.r, tc.g, tc.b, tc.ok)
		}
	}
}

func TestReplies(t *testing.T) {
	for _, tc := range []struct{ name, in, want string }{
		{"attributes", "\x1b[c", "\x1b[?62;22c"},
		{"status", "\x1b[5n", "\x1b[0n"},
		{"the cursor's place", "\x1b[2;3H\x1b[6n", "\x1b[2;3R"},
		{"its place in origin mode", "\x1b[2;3r\x1b[?6h\x1b[2;1H\x1b[6n", "\x1b[2;1R"},
		{"a mode set", "\x1b[?2004h\x1b[?2004$p", "\x1b[?2004;1$y"},
		{"a mode not set", "\x1b[?1049$p", "\x1b[?1049;2$y"},
		{"a mode unknown", "\x1b[?31337$p", "\x1b[?31337;0$y"},
		{"the size", "\x1b[18t", "\x1b[8;4;10t"},
		{"the background", "\x1b]11;?\x07", "\x1b]11;rgb:1010/2020/3030\x1b\\"},
		{"a capability", "\x1bP+q544e\x1b\\", "\x1bP0+r\x1b\\"},
		{"the clipboard is not told", "\x1b]52;c;?\x07", ""},
		{"nor is the title", "\x1b]0;x\x07\x1b[21t", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var got strings.Builder
			term := New(Config{Size: Size{10, 4}, Reply: func(b []byte) { got.Write(b) }})
			term.SetColors([3]uint8{0xff, 0xff, 0xff}, [3]uint8{0x10, 0x20, 0x30})
			feed(t, term, tc.in)
			if got.String() != tc.want {
				t.Errorf("reply = %q, want %q", got.String(), tc.want)
			}
		})
	}
}

func TestWhatAProgramTells(t *testing.T) {
	var got []string
	note := func(what string) func(string) { return func(s string) { got = append(got, what+" "+s) } }
	term := New(Config{
		Size: Size{10, 4}, Bell: func() { got = append(got, "bell") },
		Title: note("title"), Directory: note("directory"), Copy: note("copy"), Command: note("command"),
	})
	feed(t, term, "\a\x1b]2;one\a\x1b[22t\x1b]2;two\a\x1b[23t\x1b]7;file://h/tmp\a\x1b]52;c;aGk=\a\x1b]52;c;!\a\x1b]133;D;1\a")
	want := []string{"bell", "title one", "title two", "title one", "directory file://h/tmp", "copy hi", "command D;1"}
	if !slices.Equal(got, want) {
		t.Errorf("told %q, want %q", got, want)
	}
	if term.Title() != "one" {
		t.Errorf("title = %q", term.Title())
	}
	feed(t, term, "\x1b]2;"+strings.Repeat("x", mostString+1)+"\a")
	if term.Title() != "one" {
		t.Error("a string past the limit was acted on")
	}
}

func TestLinks(t *testing.T) {
	term := newTest(20, 2)
	feed(t, term, "\x1b]8;id=1;https://a.example\x1b\\\x1b[1mlink\x1b[m\x1b]8;;\x1b\\ text")
	cells := term.Line(term.Top()).Cells
	if got := term.LinkTarget(cells[3].Style.Link); got != "https://a.example" {
		t.Errorf("the link goes to %q", got)
	}
	if cells[5].Style.Link != 0 || term.LinkTarget(0) != "" {
		t.Errorf("the text after the link is linked")
	}
}

func TestHistory(t *testing.T) {
	term := New(Config{Size: Size{10, 3}, History: 8})
	for i := range 40 {
		feed(t, term, fmt.Sprintf("line %d\r\n", i))
	}
	held := term.Top() - term.First()
	if held < 8 || held > 10 {
		t.Errorf("%d lines of history held, want 8 to 10", held)
	}
	if got := term.Between(Place{37, 0}, Place{39, 10}); got != "line 37\nline 38\nline 39" {
		t.Errorf("lines 37 to 39 = %q", got)
	}
	if got := term.Line(0); got.Cells != nil {
		t.Errorf("a line dropped = %v", got)
	}
	epoch := term.Epoch()
	feed(t, term, "\x1b[3J")
	if term.First() != term.Top() || term.Epoch() != epoch || screen(term) != "line 38\nline 39" {
		t.Errorf("after the history went: %d to %d, screen %q", term.First(), term.Top(), screen(term))
	}
	feed(t, term, "\x1b[2;3r\x1b[3H\n\n\x1b[r\x1b[H\x1b[M")
	if term.First() != term.Top() {
		t.Error("lines scrolled within the screen or deleted went to the history")
	}
}

func TestAlternateScreen(t *testing.T) {
	term := newTest(10, 3)
	feed(t, term, "1\r\n2\r\n3\r\n4 shell")
	epoch, history := term.Epoch(), term.First()
	feed(t, term, "\x1b[?1049h\x1b[Hvim\r\n\n\n\n")
	if !term.Alternate() || term.First() != term.Top() || term.Epoch() == epoch {
		t.Errorf("the alternate screen shows a history")
	}
	feed(t, term, "\x1b[?1049l!")
	if got := screen(term); got != "2\n3\n4 shell!" || term.First() != history || term.Alternate() {
		t.Errorf("back on the main screen: %q", got)
	}
	feed(t, term, "\x1b[?1049h")
	if got := screen(term); got != "" {
		t.Errorf("the alternate screen used again holds %q", got)
	}
}

func TestChanged(t *testing.T) {
	term := newTest(10, 3)
	changed := func() (lines []int, all bool) {
		all = term.Changed(func(n int) { lines = append(lines, n) })
		return lines, all
	}
	if _, all := changed(); !all {
		t.Error("a new terminal did not change whole")
	}
	for _, tc := range []struct {
		name, in string
		want     []int
		all      bool
	}{
		{"nothing", "", nil, false},
		{"a cursor moved", "\x1b[2H", nil, false},
		{"one line", "x", []int{1}, false},
		{"scrolling changes the line that came in", "\x1b[3Hy\r\nz", []int{2, 3}, false},
		{"a line changed as it scrolled off", "\x1b[1Hw\x1b[3H\r\n", []int{1, 4}, false},
		{"scrolling part of the screen", "\x1b[2;3r\x1b[3H\n", []int{3, 4}, false},
		{"the other screen", "\x1b[?1049h", nil, true},
	} {
		feed(t, term, tc.in)
		if got, all := changed(); !slices.Equal(got, tc.want) || all != tc.all {
			t.Errorf("%s: changed %v, all %v; want %v, %v", tc.name, got, all, tc.want, tc.all)
		}
	}
}

func TestResize(t *testing.T) {
	const long = "0123456789abcdefghij"
	term := newTest(10, 4)
	feed(t, term, "one\r\n"+long+"\r\n$ ls")
	term.Resize(Size{25, 4})
	if got := screen(term); got != "one\n"+long+"\n$ ls" {
		t.Errorf("wider:\n%s", got)
	}
	feed(t, term, "!")
	term.Resize(Size{7, 4})
	if got := screen(term); got != "0123456\n789abcd\nefghij\n$ ls!" {
		t.Errorf("narrower:\n%s", got)
	}
	if got := term.Between(Place{term.First(), 0}, Place{term.End(), 0}); got != "one\n"+long+"\n$ ls!\n" {
		t.Errorf("the whole text = %q", got)
	}
	epoch := term.Epoch()
	term.Resize(Size{7, 2})
	if got := screen(term); got != "efghij\n$ ls!" || term.Epoch() != epoch {
		t.Errorf("lower:\n%s", got)
	}
	term.Resize(Size{10, 6})
	if got := screen(term); got != "one\n0123456789\nabcdefghij\n$ ls!" {
		t.Errorf("as before:\n%s", got)
	}
	if c := term.Cursor(); c.Line != term.Top()+3 || c.Column != 5 {
		t.Errorf("cursor = %+v", c)
	}
	check(t, term)
}

func TestResizeUnderAProgram(t *testing.T) {
	term := newTest(10, 3)
	feed(t, term, "0123456789abc\r\n$ vim\x1b[?1049h\x1b[Hfull\x1b[3;10Hx")
	term.Resize(Size{20, 2})
	if got := screen(term); got != "full" {
		t.Errorf("the program's screen = %q", got)
	}
	feed(t, term, "\x1b[?1049l.")
	if got := screen(term); got != "0123456789abc\n$ vim." {
		t.Errorf("the shell's screen = %q", got)
	}
}

func TestWideCharactersReflow(t *testing.T) {
	term := newTest(5, 4)
	feed(t, term, "ab日本語x")
	if got := screen(term); got != "ab日\n本語x" {
		t.Fatalf("screen = %q", got)
	}
	term.Resize(Size{4, 4})
	term.Resize(Size{12, 4})
	if got := screen(term); got != "ab日本語x" {
		t.Errorf("reflowed = %q", got)
	}
}

func TestKeys(t *testing.T) {
	for _, tc := range []struct {
		modes string
		key   Key
		mods  Mods
		want  string
	}{
		{"", KeyUp, 0, "\x1b[A"},
		{"\x1b[?1h", KeyUp, 0, "\x1bOA"},
		{"\x1b[?1h", KeyUp, Ctrl, "\x1b[1;5A"},
		{"", KeyHome, Shift, "\x1b[1;2H"},
		{"", KeyF1, 0, "\x1bOP"},
		{"", KeyF5, 0, "\x1b[15~"},
		{"", KeyDelete, Alt, "\x1b[3;3~"},
		{"", KeyEnter, 0, "\r"},
		{"", KeyEnter, Alt, "\x1b\r"},
		{"", KeyTab, Shift, "\x1b[Z"},
		{"", KeyBackspace, 0, "\x7f"},
		{"", KeyBackspace, Ctrl, "\b"},
	} {
		term := newTest(10, 2)
		feed(t, term, tc.modes)
		if got := string(term.Key(tc.key, tc.mods)); got != tc.want {
			t.Errorf("key %d with %b = %q, want %q", tc.key, tc.mods, got, tc.want)
		}
	}
}

func TestTyped(t *testing.T) {
	term := newTest(10, 2)
	for _, tc := range []struct {
		r    rune
		mods Mods
		want string
	}{
		{'a', 0, "a"},
		{'æ', 0, "æ"},
		{'c', Ctrl, "\x03"},
		{'C', Ctrl | Shift, "\x03"},
		{' ', Ctrl, "\x00"},
		{'[', Ctrl, "\x1b"},
		{'x', Alt, "\x1bx"},
		{'x', Alt | Ctrl, "\x1b\x18"},
		{'/', Ctrl, "\x1f"},
		{'5', Ctrl, "5"},
	} {
		if got := string(term.Typed(tc.r, tc.mods)); got != tc.want {
			t.Errorf("%q with %b = %q, want %q", tc.r, tc.mods, got, tc.want)
		}
	}
}

func TestPaste(t *testing.T) {
	term := newTest(10, 2)
	const text = "a\nb\r\nc\x1b[201~\x03\td"
	if got := string(term.Paste(text)); got != "a\rb\rc[201~\td" || term.PastesMarked() {
		t.Errorf("paste = %q", got)
	}
	feed(t, term, "\x1b[?2004h")
	if got := string(term.Paste(text)); got != "\x1b[200~a\rb\rc[201~\td\x1b[201~" || !term.PastesMarked() {
		t.Errorf("marked paste = %q", got)
	}
}

func TestFocusReports(t *testing.T) {
	term := newTest(10, 2)
	if got := term.Focus(true); got != nil {
		t.Errorf("focus not asked for = %q", got)
	}
	feed(t, term, "\x1b[?1004h")
	if got := string(term.Focus(true)) + string(term.Focus(false)); got != "\x1b[I\x1b[O" {
		t.Errorf("focus = %q", got)
	}
}

func TestMouse(t *testing.T) {
	press := Pointer{Button: ButtonLeft, Column: 4, Row: 1}
	release := Pointer{Button: ButtonLeft, Action: Release, Column: 4, Row: 1}
	drag := Pointer{Button: ButtonLeft, Action: Motion, Column: 400, Row: 1}
	hover := Pointer{Button: NoButton, Action: Motion}
	wheel := Pointer{Button: WheelDown, Mods: Ctrl}
	for _, tc := range []struct {
		modes string
		p     Pointer
		want  string
	}{
		{"", press, ""},
		{"\x1b[?9h", press, "\x1b[M %\""},
		{"\x1b[?9h", release, ""},
		{"\x1b[?1000h", release, "\x1b[M#%\""},
		{"\x1b[?1000h", drag, ""},
		{"\x1b[?1002;1006h", press, "\x1b[<0;5;2M"},
		{"\x1b[?1002;1006h", release, "\x1b[<0;5;2m"},
		{"\x1b[?1002;1006h", drag, "\x1b[<32;10;2M"},
		{"\x1b[?1002;1006h", hover, ""},
		{"\x1b[?1003;1006h", hover, "\x1b[<35;1;1M"},
		{"\x1b[?1000;1006h", wheel, "\x1b[<81;1;1M"},
		{"\x1b[?1003h\x1b[?1003l", press, ""},
	} {
		term := newTest(10, 2)
		feed(t, term, tc.modes)
		if got := string(term.Mouse(tc.p)); got != tc.want {
			t.Errorf("%q: %+v = %q, want %q", tc.modes, tc.p, got, tc.want)
		}
	}
}

func TestWheel(t *testing.T) {
	term := newTest(10, 2)
	if got := term.Wheel(2); got != nil {
		t.Errorf("the wheel over the shell = %q", got)
	}
	feed(t, term, "\x1b[?1049h")
	if got := string(term.Wheel(2)) + string(term.Wheel(-1)); got != "\x1b[B\x1b[B\x1b[A" {
		t.Errorf("the wheel over a program = %q", got)
	}
	feed(t, term, "\x1b[?1000h")
	if got := term.Wheel(1); got != nil {
		t.Errorf("the wheel over a program that tracks the pointer = %q", got)
	}
}

// check fails unless the terminal is one a view can draw.
func check(t *testing.T, term *Terminal) {
	t.Helper()
	size := term.Size()
	if len(term.lines) != size.Rows || term.other != nil && len(term.other) != size.Rows {
		t.Fatalf("%d rows, want %d", len(term.lines), size.Rows)
	}
	for _, lines := range [][]Line{term.lines, term.other} {
		for y, l := range lines {
			if len(l.Cells) != size.Columns {
				t.Fatalf("row %d is %d wide, want %d", y, len(l.Cells), size.Columns)
			}
			for x, c := range l.Cells {
				if (c.Kind == Tail) != (x > 0 && l.Cells[x-1].Kind == Wide) {
					t.Fatalf("row %d has half a wide character at %d", y, x)
				}
				if c.Kind == Wide && x == size.Columns-1 {
					t.Fatalf("row %d ends in half a wide character", y)
				}
				term.Text(c)
				term.LinkTarget(c.Style.Link)
			}
		}
	}
	if c := term.Cursor(); c.Column < 0 || c.Column >= size.Columns || c.Line < term.Top() || c.Line >= term.End() {
		t.Fatalf("the cursor %+v is off the screen", c)
	}
	if term.top < 0 || term.top >= term.bottom || term.bottom > size.Rows {
		t.Fatalf("the scrolling rows are %d to %d", term.top, term.bottom)
	}
	if limit := term.config.History; len(term.history) > limit+limit/4 {
		t.Fatalf("%d lines of history, keeping %d", len(term.history), limit)
	}
}

func FuzzTerminal(f *testing.F) {
	f.Add([]byte("a\x1b[?1049h日本\x1b[2;3r\n\n\x1b[5L\x1b[?1049l"), uint8(3))
	f.Add([]byte("\x1b[38;2;1;2;3mx\x1b[999b\x1b[2;4r\x1b[?6h\x1b[S\x1b[T"), uint8(200))
	f.Add([]byte("日本\x1b[2G\x1b[P\x1b[@\x1b[X\x1b[4h語\xe2\x82"), uint8(9))
	f.Fuzz(func(t *testing.T, in []byte, n uint8) {
		mk := func() *Terminal {
			return New(Config{Size: Size{int(n%13) + 1, int(n/13)%7 + 1}, History: int(n % 5)})
		}
		whole, parts := mk(), mk()
		half := len(in) / 2
		if _, err := whole.Write(in); err != nil {
			t.Fatal(err)
		}
		for _, p := range [][]byte{in[:half], in[half:]} {
			if _, err := parts.Write(p); err != nil {
				t.Fatal(err)
			}
		}
		check(t, whole)
		if whole.Screen() != parts.Screen() || whole.Cursor() != parts.Cursor() {
			t.Fatalf("written in two the screen is\n%q, whole\n%q", parts.Screen(), whole.Screen())
		}
		whole.Changed(func(line int) {
			if line < whole.First() || line >= whole.End() {
				t.Fatalf("line %d changed, held are %d to %d", line, whole.First(), whole.End())
			}
		})
		whole.Resize(Size{int(n%7) + 1, int(n%11) + 1})
		check(t, whole)
		if _, err := whole.Write(in); err != nil {
			t.Fatal(err)
		}
		check(t, whole)
	})
}

// TestReflowKeepsTheText resizes a terminal at random and finds the text
// written to it whole each time.
func TestReflowKeepsTheText(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	for range 200 {
		term := New(Config{Size: Size{20, 5}, History: 1000})
		var want []string
		for range r.IntN(12) {
			line := strings.Repeat([]string{"ab", "日本", "x y"}[r.IntN(3)], r.IntN(20))
			want = append(want, line)
			feed(t, term, line+"\r\n")
		}
		for range 6 {
			term.Resize(Size{2 + r.IntN(40), 1 + r.IntN(10)})
			check(t, term)
			got := strings.TrimRight(term.Between(Place{term.First(), 0}, Place{term.End(), 0}), "\n")
			if text := strings.TrimRight(strings.Join(want, "\n"), "\n"); got != text {
				t.Fatalf("at %v the text is\n%q, want\n%q", term.Size(), got, text)
			}
		}
	}
}

func BenchmarkWrite(b *testing.B) {
	term := New(Config{Size: Size{120, 40}, History: 10000})
	line := []byte("\x1b[32mok\x1b[0m   github.com/stubbedev/lys/lib/vt\t0.123s and some more text to fill a line\r\n")
	b.SetBytes(int64(len(line)))
	b.ReportAllocs()
	for b.Loop() {
		if _, err := term.Write(line); err != nil {
			b.Fatal(err)
		}
	}
}

func TestRune(t *testing.T) {
	term := New(Config{Size: Size{Columns: 4, Rows: 1}})
	if _, err := term.Write([]byte("ae\u0301")); err != nil {
		t.Fatal(err)
	}
	cells := term.Line(term.Top()).Cells
	if r, single := term.Rune(cells[0]); r != 'a' || !single {
		t.Errorf("a plain cell is %q, single %v", r, single)
	}
	if r, single := term.Rune(cells[1]); single {
		t.Errorf("a character with a mark is the one rune %q", r)
	}
	if r, single := term.Rune(Cell{}); r != ' ' || !single {
		t.Errorf("a blank is %q, single %v", r, single)
	}
}
