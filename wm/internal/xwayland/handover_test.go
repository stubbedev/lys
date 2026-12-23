package xwayland

import (
	"errors"
	"image"
	"slices"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/mediatype"
	"github.com/stubbedev/lys/wm/internal/data"
	"github.com/stubbedev/lys/wm/internal/loop"
	"github.com/stubbedev/lys/wm/internal/server"
	"github.com/stubbedev/lys/wm/third_party/xgb"
	"github.com/stubbedev/lys/wm/third_party/xgb/xproto"
)

func TestHandoverStateCarriesX11WindowsPropsAndSelections(t *testing.T) {
	m := &wm{
		root: 0x100, rootVisual: 0x21, check: testWMBase | 0x10, sel: testWMBase | 0x20, proxy: testWMBase | 0x30, trayWindow: testWMBase | 0x40,
		ids:     idSpace{base: testWMBase, mask: testMask},
		windows: map[xproto.Window]*Window{}, clients: []xproto.Window{0x400001}, stacking: []xproto.Window{0x400001},
		focused: 0x400001, workArea: image.Rect(0, 0, 100, 80),
	}
	m.atoms[atomWMClass] = 7
	m.atoms[atomWMName] = 8
	m.atoms[atomClipboard] = 9
	m.selections[data.Clipboard] = &selection{
		kind: data.Clipboard, atom: 9,
		x: &xSource{m: m, mimes: []string{mediatype.Text}, atoms: map[string]xproto.Atom{mediatype.Text: 10}},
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
	if st.Check != testWMBase|0x10 || st.Sel != testWMBase|0x20 || st.Proxy != testWMBase|0x30 || st.TrayWindow != testWMBase|0x40 {
		t.Fatalf("owned windows in root state %+v", st)
	}
	if !slices.Equal(st.Retained, []uint32{testWMBase}) {
		t.Fatalf("retained window managers %v, want this one", st.Retained)
	}
	if len(st.Selections) != 1 || st.Selections[0].Kind != data.Clipboard || st.Selections[0].Source == nil || st.Selections[0].Source.Atoms[mediatype.Text] != 10 {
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
	p.wm.incoming = nil
	p.wm.outgoing = map[outKey]*outgoing{{requestor: 1, property: 2}: {done: true}}
	if why := s.Busy(); why != "" {
		t.Fatalf("a finished selection transfer reports %q busy", why)
	}
	p.wm.outgoing = map[outKey]*outgoing{{requestor: 1, property: 2}: {}}
	if why := s.Busy(); why == "" {
		t.Fatal("an incremental selection transfer in flight is not reported busy")
	}
	p.wm.outgoing = nil
	p.wm.reading = 1
	if why := s.Busy(); why == "" {
		t.Fatal("a selection transfer being read is not reported busy")
	}
}

type handoverSource struct{ mimes []string }

func (*handoverSource) Client() *server.Client { return nil }
func (s *handoverSource) Mimes() []string      { return s.mimes }
func (*handoverSource) Send(string, int) error { return nil }
func (*handoverSource) Cancel() error          { return nil }

type selectionRecorder struct {
	current data.Source
	set     map[data.Kind]data.Source
	calls   int
}

func (r *selectionRecorder) CurrentSelection(k data.Kind) data.Source {
	if r.current != nil {
		return r.current
	}
	return r.set[k]
}

func (r *selectionRecorder) SetSelection(k data.Kind, src data.Source) error {
	r.calls++
	if r.set == nil {
		r.set = map[data.Kind]data.Source{}
	}
	r.set[k] = src
	return nil
}

func TestHandoverStateCarriesWaylandSelectionTargets(t *testing.T) {
	src := &handoverSource{mimes: []string{mediatype.HTML, mediatype.Text}}
	m := &wm{}
	m.selections[data.Clipboard] = &selection{
		kind: data.Clipboard, atom: 9, owned: true, wayland: src,
		targets: map[xproto.Atom]string{10: mediatype.Text, 11: mediatype.HTML},
		x:       &xSource{m: m, mimes: []string{mediatype.Text}, atoms: map[string]xproto.Atom{mediatype.Text: 12}},
	}
	st := m.handoverState()
	if len(st.Selections) != 1 {
		t.Fatalf("selections %+v", st.Selections)
	}
	ss := st.Selections[0]
	if !ss.Owned || ss.Source == nil {
		t.Fatalf("a Wayland-owned selection lost its ownership or targets: %+v", ss)
	}
	if !slices.Equal(ss.Source.Mimes, []string{mediatype.HTML, mediatype.Text}) {
		t.Fatalf("mimes %v", ss.Source.Mimes)
	}
	if ss.Source.Atoms[mediatype.Text] != 10 || ss.Source.Atoms[mediatype.HTML] != 11 {
		t.Fatalf("targets %v, want the Wayland selection's atoms and not the stale X source", ss.Source.Atoms)
	}
}

func TestRestoreSelectionsRestoresBothOwners(t *testing.T) {
	rec := &selectionRecorder{}
	m := &wm{selectionEvents: rec}
	m.selections[data.Clipboard] = &selection{kind: data.Clipboard, atom: 9}
	m.selections[data.Primary] = &selection{kind: data.Primary, atom: 12}
	err := m.restoreSelections(&WMState{Selections: []SelectionState{
		{Kind: data.Clipboard, Owned: true, Source: &SourceState{Mimes: []string{mediatype.Text}, Atoms: map[string]uint32{mediatype.Text: 10}}},
		{Kind: data.Primary, Source: &SourceState{Mimes: []string{mediatype.Text}, Atoms: map[string]uint32{mediatype.Text: 11}}},
	}})
	if err != nil {
		t.Fatal(err)
	}
	clip := m.selections[data.Clipboard]
	if !clip.owned || clip.targets[10] != mediatype.Text || clip.wayland != nil || clip.x != nil {
		t.Fatalf("restored clipboard %+v", clip)
	}
	if rec.set[data.Clipboard] != nil {
		t.Fatalf("a Wayland-owned selection was offered to Wayland clients as an X source: %#v", rec.set[data.Clipboard])
	}
	prim := m.selections[data.Primary]
	if prim.owned || prim.x == nil || !slices.Equal(prim.x.mimes, []string{mediatype.Text}) || prim.x.atoms[mediatype.Text] != 11 {
		t.Fatalf("restored primary %+v", prim)
	}
	if rec.calls != 1 || rec.set[data.Primary] != prim.x {
		t.Fatalf("restored X selection offered %d times, last %#v", rec.calls, rec.set[data.Primary])
	}
}

func TestRestoredWaylandSelectionKeepsTheNewOwner(t *testing.T) {
	r := newTrayRig(t)
	sel := &selection{kind: data.Clipboard, atom: r.m.atoms[atomClipboard], owned: true, targets: map[xproto.Atom]string{1005: mediatype.Text}}
	r.m.selections[data.Clipboard] = sel
	r.m.sel = testWMBase | 0x60
	if err := r.m.selectionChanged(data.Clipboard, &handoverSource{mimes: []string{mediatype.Text}}); err != nil {
		t.Fatal(err)
	}
	reqs := r.x.take()
	set, ok := find(reqs, opSetSelectionOwner, on(r.m.sel))
	if !ok || set.word(1) != uint32(sel.atom) {
		t.Fatalf("the restored Wayland selection did not stay owned by the new X window manager: %+v", reqs)
	}
	if cleared, ok := find(reqs, opSetSelectionOwner, func(r xRequest) bool { return r.word(0) == 0 }); ok {
		t.Fatalf("the restored Wayland selection was cleared first: %+v", cleared)
	}
	if sel.wayland == nil || len(sel.targets) != 1 {
		t.Fatalf("the restored selection became %+v", sel)
	}
}

func TestRestoreSelectionsLeavesAnUnownedSelectionAlone(t *testing.T) {
	rec := &selectionRecorder{}
	m := &wm{selectionEvents: rec}
	m.selections[data.Clipboard] = &selection{kind: data.Clipboard, atom: 9}
	if err := m.restoreSelections(&WMState{Selections: []SelectionState{{Kind: data.Clipboard}}}); err != nil {
		t.Fatal(err)
	}
	sel := m.selections[data.Clipboard]
	if sel.owned || sel.x != nil || sel.wayland != nil || rec.calls != 0 {
		t.Fatalf("an unowned selection was restored as %+v with %d offers", sel, rec.calls)
	}
}

func TestHandoverStateAccumulatesRetainedWindowManagerBases(t *testing.T) {
	m := &wm{
		ids:      idSpace{base: 0x400000, mask: testMask},
		retained: []uint32{testWMBase},
		windows:  map[xproto.Window]*Window{},
	}
	st := m.handoverState()
	if !slices.Equal(st.Retained, []uint32{testWMBase, 0x400000}) {
		t.Fatalf("retained window managers %v, want both", st.Retained)
	}
	fresh := &wm{ids: idSpace{base: testWMBase, mask: testMask}, windows: map[xproto.Window]*Window{}}
	if got := fresh.handoverState().Retained; !slices.Equal(got, []uint32{testWMBase}) {
		t.Fatalf("fresh window manager retained %v, want only itself", got)
	}
}

type restoringListener struct {
	quietListener
	unmapped []xproto.Window
}

func (l *restoringListener) XWindowUnmapped(w *Window) error {
	l.unmapped = append(l.unmapped, w.id)
	return nil
}

func TestXwaylandExitDropsWindowsRestoredBeforeTheClaim(t *testing.T) {
	l, err := loop.New()
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	idle, err := l.AddTimer(func() error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	list := &restoringListener{}
	s := &Server{
		loop:  l,
		idle:  idle,
		opts:  Options{Listener: list, Report: func(error) {}, TransferTimeout: time.Second},
		watch: []*loop.Source{{}},
	}
	p := &process{notify: -1, restored: -1}
	s.proc = p
	s.closed = true
	s.handover = &WMState{Atoms: make([]uint32, atomCount), Retained: []uint32{testWMBase}}
	if err := s.RestoreHandover(); err != nil {
		t.Fatal(err)
	}
	if s.restoring == nil || !slices.Equal(s.restoring.retained, []uint32{testWMBase}) {
		t.Fatalf("restored window manager %+v, want the retained bases carried", s.restoring)
	}
	s.restoring.windows[0x400001] = &Window{wm: s.restoring, id: 0x400001, shown: true}
	if err := s.exited(&process{notify: -1, restored: -1}, errors.New("another process")); err != nil {
		t.Fatal(err)
	}
	if s.restoring == nil || len(list.unmapped) != 0 {
		t.Fatalf("another process's exit dropped restoring %v and unmapped %v", s.restoring, list.unmapped)
	}
	if err := s.exited(p, errors.New("exit")); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(list.unmapped, []xproto.Window{0x400001}) {
		t.Fatalf("unmapped windows %v, want the restored one", list.unmapped)
	}
	if s.restoring != nil || s.handover != nil {
		t.Fatalf("after Xwayland left: restoring %+v, handover %+v", s.restoring, s.handover)
	}
}

func TestHandoverCapturesTheClientWindowsInStackingOrder(t *testing.T) {
	r := newTrayRig(t)
	r.x.mu.Lock()
	r.x.tree = []xproto.Window{0x400002, testWMBase | 0x20, 0x400001, 0x400003}
	r.x.mu.Unlock()
	order, err := r.m.clientOrder()
	if err != nil {
		t.Fatal(err)
	}
	if want := []xproto.Window{0x400002, 0x400001, 0x400003}; !slices.Equal(order, want) {
		t.Fatalf("captured order %v, want the client windows in X's stacking order %v", order, want)
	}
}

func TestMergeStacking(t *testing.T) {
	const a, b, c, n, o xproto.Window = 0x400001, 0x400002, 0x400003, 0x600001, 0x600002
	cases := map[string]struct {
		captured, current, kept, raised []xproto.Window
	}{
		"nothing happened in the gap":       {captured: []xproto.Window{a, b, c}, current: []xproto.Window{a, b, c}, kept: []xproto.Window{a, b, c}},
		"a window made in the gap":          {captured: []xproto.Window{a, b, c}, current: []xproto.Window{a, b, c, n}, kept: []xproto.Window{a, b, c}, raised: []xproto.Window{n}},
		"a window made and lowered":         {captured: []xproto.Window{a, b, c}, current: []xproto.Window{n, a, b, c}, kept: []xproto.Window{a, b, c}, raised: []xproto.Window{n}},
		"a carried window raised":           {captured: []xproto.Window{a, b, c}, current: []xproto.Window{b, c, a}, kept: []xproto.Window{b, c}, raised: []xproto.Window{a}},
		"a carried window lowered":          {captured: []xproto.Window{a, b, c}, current: []xproto.Window{c, a, b}, kept: []xproto.Window{a, b}, raised: []xproto.Window{c}},
		"two windows swapped by a raise":    {captured: []xproto.Window{a, b}, current: []xproto.Window{b, a}, kept: []xproto.Window{b}, raised: []xproto.Window{a}},
		"a carried window gone":             {captured: []xproto.Window{a, b, c}, current: []xproto.Window{a, c}, kept: []xproto.Window{a, c}},
		"made and raised between carried":   {captured: []xproto.Window{a, b, c}, current: []xproto.Window{b, n, c, a, o}, kept: []xproto.Window{b, c}, raised: []xproto.Window{n, a, o}},
		"nothing carried":                   {current: []xproto.Window{n, o}, raised: []xproto.Window{n, o}},
		"nothing left of the carried order": {captured: []xproto.Window{a, b}},
	}
	for name, tc := range cases {
		got := mergeStacking(tc.captured, tc.current)
		if !slices.Equal(got.kept, tc.kept) || !slices.Equal(got.raised, tc.raised) {
			t.Errorf("%s: kept %v and raised %v, want %v and %v", name, got.kept, got.raised, tc.kept, tc.raised)
		}
	}
}

const (
	opGrabServer   = 36
	opUngrabServer = 37
)

type restack struct {
	window, sibling xproto.Window
	mode            uint32
}

func TestRestoringTheStackingMovesOnlyTheKeptWindowsBelowTheGapsWindows(t *testing.T) {
	const a, b, c, n xproto.Window = 0x400001, 0x400002, 0x400003, 0x600001
	cases := map[string]struct {
		captured, tree []xproto.Window
		want           []restack
	}{
		"nothing happened in the gap": {captured: []xproto.Window{a, b, c}, tree: []xproto.Window{a, testWMBase | 0x20, b, c}},
		"raised and made in the gap":  {captured: []xproto.Window{a, b, c}, tree: []xproto.Window{b, c, a, n}},
		"made and lowered in the gap": {
			captured: []xproto.Window{a, b, c}, tree: []xproto.Window{n, a, b, c},
			want: []restack{{a, n, xproto.StackModeBelow}, {b, n, xproto.StackModeBelow}, {c, n, xproto.StackModeBelow}},
		},
		"a carried window lowered in the gap": {
			captured: []xproto.Window{a, b, c}, tree: []xproto.Window{c, a, b},
			want: []restack{{a, c, xproto.StackModeBelow}, {b, c, xproto.StackModeBelow}},
		},
	}
	for name, tc := range cases {
		r := newTrayRig(t)
		r.x.mu.Lock()
		r.x.tree = tc.tree
		r.x.mu.Unlock()
		if err := r.m.restoreStacking(tc.captured); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		reqs := r.x.take()
		var got []restack
		for _, q := range reqs {
			if q.op == opConfigureWindow {
				if q.word(1) != xproto.ConfigWindowSibling|xproto.ConfigWindowStackMode {
					t.Fatalf("%s: configured window %#x with mask %#x, want only its sibling and stack mode", name, q.word(0), q.word(1))
				}
				got = append(got, restack{xproto.Window(q.word(0)), xproto.Window(q.word(2)), q.word(3)})
			}
		}
		if !slices.Equal(got, tc.want) {
			t.Errorf("%s: restacked %v, want %v", name, got, tc.want)
		}
		if len(reqs) < 2 || reqs[0].op != opGrabServer || reqs[len(reqs)-1].op != opUngrabServer {
			t.Errorf("%s: requests %v, want the restack read and made under a server grab", name, reqs)
		}
	}
}

const (
	compositeOpRedirectSubwindows   = 2
	compositeOpUnredirectSubwindows = 4
	badAccess                       = 10
)

func TestTheRetiringWindowManagerLeavesItsClientsRedirected(t *testing.T) {
	r := newTrayRig(t)
	xgb.RegisterExtension(r.x.x, "Composite", compositeOpcode, 0, 0)
	s := &Server{proc: &process{kept: true, wm: r.m}}
	if err := s.RetainHandover(); err != nil {
		t.Fatal(err)
	}
	reqs := r.x.take()
	if _, ok := find(reqs, compositeOpcode, func(q xRequest) bool { return q.data == compositeOpUnredirectSubwindows }); ok {
		t.Fatal("the retiring window manager unredirected the root's subwindows, leaving Xwayland's windows without a pixmap until the next one redirects them")
	}
	if _, ok := find(reqs, opSetCloseDownMode, func(q xRequest) bool { return q.data == xproto.CloseDownRetainPermanent }); !ok {
		t.Fatal("the retiring window manager did not retain its resources, its redirect among them")
	}
}

func TestTheAdoptingWindowManagerAcceptsOnlyTheRetainedRedirect(t *testing.T) {
	for _, tc := range []struct {
		name    string
		taken   bool
		reuse   *WMState
		refused bool
	}{
		{name: "fresh, free", reuse: nil},
		{name: "adopting, retained", taken: true, reuse: &WMState{}},
		{name: "adopting, free", reuse: &WMState{}},
		{name: "fresh, another window manager", taken: true, reuse: nil, refused: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := startFakeX(t)
			xgb.RegisterExtension(f.x, "Composite", compositeOpcode, 0, 0)
			if tc.taken {
				f.refuse(xOp{compositeOpcode, compositeOpRedirectSubwindows}, badAccess)
			}
			err := redirectSubwindows(f.x, testRoot, tc.reuse).Check()
			_, access := errors.AsType[xproto.AccessError](err)
			switch {
			case tc.refused && !access:
				t.Fatalf("redirect = %v, want the BadAccess of another window manager's redirect", err)
			case !tc.refused && err != nil:
				t.Fatalf("redirect = %v, want it accepted", err)
			}
		})
	}
}
