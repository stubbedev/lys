package xwayland

import (
	"image"
	"slices"
	"testing"

	"github.com/stubbedev/lys/wm/internal/data"
	"github.com/stubbedev/lys/wm/third_party/xgb/xproto"
)

func TestHandoverStateCarriesX11WindowsPropsAndSelections(t *testing.T) {
	m := &wm{
		root: 0x100, rootVisual: 0x21, ids: idSpace{base: testWMBase, mask: testMask},
		windows: map[xproto.Window]*Window{}, clients: []xproto.Window{0x400001}, stacking: []xproto.Window{0x400001},
		focused: 0x400001, workArea: image.Rect(0, 0, 100, 80),
	}
	m.atoms[atomWMClass] = 7
	m.atoms[atomWMName] = 8
	m.atoms[atomClipboard] = 9
	m.selections[data.Clipboard] = &selection{
		kind: data.Clipboard, atom: 9,
		x: &xSource{m: m, mimes: []string{"text/plain"}, atoms: map[string]xproto.Atom{"text/plain": 10}},
	}
	m.windows[0x400001] = &Window{
		wm: m, id: 0x400001, serial: 0x700000005, surface: nil, managed: true, mapped: true, shown: true,
		rect: image.Rect(10, 20, 50, 60), applied: State{Rect: image.Rect(10, 20, 50, 60), Activated: true},
		raw: rawProps{atomWMClass: []byte("XTerm\x00XTerm\x00"), atomWMName: []byte("kept")},
	}
	m.windows[testWMBase|1] = &Window{wm: m, id: testWMBase | 1, shown: true}

	st := m.handoverState()
	if len(st.Windows) != 1 || st.Windows[0].ID != 0x400001 {
		t.Fatalf("windows %+v, want only the client's window", st.Windows)
	}
	w := st.Windows[0]
	if w.Serial != 0x700000005 || !w.Managed || !w.Shown || w.Rect != image.Rect(10, 20, 50, 60) || !w.Applied.Activated {
		t.Fatalf("window state %+v", w)
	}
	if string(w.Props["WM_CLASS"]) != "XTerm\x00XTerm\x00" || string(w.Props["WM_NAME"]) != "kept" {
		t.Fatalf("window properties %+v", w.Props)
	}
	if !slices.Equal(st.Clients, []xproto.Window{0x400001}) || !slices.Equal(st.Stacking, []xproto.Window{0x400001}) || st.Focused != 0x400001 || st.WorkArea != image.Rect(0, 0, 100, 80) {
		t.Fatalf("root state %+v", st)
	}
	if len(st.Selections) != 1 || st.Selections[0].Kind != data.Clipboard || st.Selections[0].Source == nil || st.Selections[0].Source.Atoms["text/plain"] != 10 {
		t.Fatalf("selections %+v", st.Selections)
	}
}

func TestBusyReportsATransferInFlight(t *testing.T) {
	p := &process{wm: &wm{}}
	s := &Server{proc: p}
	p.kept = true
	if why := s.Busy(); why != "" {
		t.Fatalf("an idle X window manager reports %q busy", why)
	}
	p.wm.incoming = []*incoming{{}}
	if why := s.Busy(); why == "" {
		t.Fatal("a selection transfer in flight is not reported busy")
	}
}
