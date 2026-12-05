package xwayland

import (
	"slices"
	"testing"

	"github.com/stubbedev/lys/wm/third_party/xgb/xproto"
)

const (
	testMask   = 0x1fffff
	testWMBase = 0x200000
)

func programsOf(windows map[xproto.Window]props) *wm {
	m := &wm{ids: idSpace{base: testWMBase, mask: testMask}, windows: map[xproto.Window]*Window{}}
	for id, p := range windows {
		m.windows[id] = &Window{wm: m, id: id, props: p}
	}
	return m
}

func TestTheWindowManagersAndTheServersOwnWindowsAreNoProgram(t *testing.T) {
	m := programsOf(map[xproto.Window]props{
		testWMBase | 1: {class: Class{"lys-wm", "lys-wm"}},
		testWMBase | 2: {},
		0x00000020:     {},
	})
	if m.hasPrograms() {
		t.Fatal("the window manager's and the server's windows count as an X11 program")
	}
	if got := m.programs(); len(got) != 0 {
		t.Fatalf("programs %v, want none", got)
	}
}

func TestProgramsAreTheOwnersOfWindowsNamedByWhatTheirWindowsSay(t *testing.T) {
	m := programsOf(map[xproto.Window]props{
		testWMBase | 1: {},
		0x400001:       {},
		0x400002:       {class: Class{"xterm", "XTerm"}, pid: 42, title: "shell"},
		0x600005:       {title: "untitled"},
		0x800001:       {class: Class{Instance: "bare"}},
		0xa00001:       {pid: 7},
	})
	if !m.hasPrograms() {
		t.Fatal("windows of X11 programs count as none")
	}
	got := m.programs()
	want := []Program{
		{Class: Class{"xterm", "XTerm"}, Pid: 42, Title: "shell"},
		{Title: "untitled"},
		{Class: Class{Instance: "bare"}},
		{Pid: 7},
	}
	if !slices.Equal(got, want) {
		t.Fatalf("programs %+v, want %+v", got, want)
	}
	names := make([]string, len(got))
	for i, p := range got {
		names[i] = p.String()
	}
	if wantNames := []string{"XTerm (pid 42)", `"untitled"`, "bare", "an unnamed X11 program (pid 7)"}; !slices.Equal(names, wantNames) {
		t.Fatalf("names %q, want %q", names, wantNames)
	}
}
