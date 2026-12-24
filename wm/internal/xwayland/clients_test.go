package xwayland

import (
	"slices"
	"testing"

	"github.com/stubbedev/lys/lib/wmipc"
	"github.com/stubbedev/lys/wm/internal/xres"
	"github.com/stubbedev/lys/wm/third_party/xgb/xproto"
)

const (
	testMask   = 0x1fffff
	testWMBase = 0x200000
)

func withWindows(windows map[xproto.Window]props) *wm {
	m := &wm{ids: idSpace{base: testWMBase, mask: testMask}, windows: map[xproto.Window]*Window{}}
	for id, p := range windows {
		m.windows[id] = &Window{wm: m, id: id, props: p}
	}
	return m
}

func TestTheServerAndTheWindowManagerAreNoClient(t *testing.T) {
	m := withWindows(map[xproto.Window]props{
		testWMBase | 1: {class: Class{wmipc.Program, wmipc.Program}},
		0x00000020:     {},
	})
	if got := m.foreignClients([]xres.Client{{Base: 0}, {Base: testWMBase, Pid: 1}}); len(got) != 0 {
		t.Fatalf("clients %+v, want none", got)
	}
}

func TestEveryOtherClientIsListedWindowedOrNotNamedByWhatItsWindowsSay(t *testing.T) {
	m := withWindows(map[xproto.Window]props{
		0x400001: {},
		0x400002: {class: Class{"xterm", "XTerm"}, pid: 42, title: "shell"},
		0x600005: {title: "untitled", pid: 9},
		0xa00001: {pid: 7},
	})
	got := m.foreignClients([]xres.Client{
		{Base: 0},
		{Base: testWMBase, Pid: 1},
		{Base: 0x400000, Pid: 42},
		{Base: 0x600000, Pid: 61},
		{Base: 0x800000, Pid: 1234},
		{Base: 0xa00000},
		{Base: 0xc00000},
	})
	want := []Client{
		{Pid: 42, Window: true, Class: Class{"xterm", "XTerm"}, Title: "shell"},
		{Pid: 61, Window: true, Title: "untitled"},
		{Pid: 1234},
		{Pid: 7, Window: true},
		{},
	}
	if !slices.Equal(got, want) {
		t.Fatalf("clients %+v, want %+v", got, want)
	}
}

func TestRetainedWindowManagersAreNoClients(t *testing.T) {
	m := withWindows(map[xproto.Window]props{})
	m.retained = []uint32{0x800000}
	got := m.foreignClients([]xres.Client{
		{Base: 0},
		{Base: testWMBase, Pid: 1},
		{Base: 0x800000, Pid: 2},
		{Base: 0xc00000, Pid: 3},
	})
	if want := []Client{{Pid: 3}}; !slices.Equal(got, want) {
		t.Fatalf("clients %+v, want only %+v", got, want)
	}
}
