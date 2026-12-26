package settings

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/fakeclock"
	"github.com/stubbedev/lys/desktop/service/outputs"
	"github.com/stubbedev/lys/desktop/shell/apptheme"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/settings/internal/displays"
	"github.com/stubbedev/lys/settings/internal/locale"
	"github.com/stubbedev/lys/settings/internal/wmtest"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/widget"
)

const secondOutput = "HEADLESS-2"

type wmOutput struct {
	Name    string `json:"name"`
	Primary bool   `json:"primary"`
	Rect    struct {
		X      int `json:"x"`
		Y      int `json:"y"`
		Width  int `json:"width"`
		Height int `json:"height"`
	} `json:"rect"`
}

type displaysRig struct {
	s     *wmtest.Session
	k     *kit
	l     *loop
	p     *displaysPanel
	shown []shownOverlay
	clock *fakeclock.Clock
}

// shownOverlay is an overlay the displays panel opened: on which output,
// placed where.
type shownOverlay struct {
	output string
	at     overlayPlacement
}

func twoOutputs(t *testing.T) (*wmtest.Session, *kit, *loop) {
	t.Helper()
	s := wmtest.Start(t, "xwayland:\n  enabled: false\n")
	if out, err := s.Ctl("output", "create", "--name", secondOutput, "800x600"); err != nil {
		t.Fatalf("create %s: %v %s", secondOutput, err, out)
	}
	s.Display()
	k := testKit(t, "")
	k.connectDisplays = connectOutputs
	k.lysWM = runningLysWM(os.Getenv)
	l := &loop{t: t, queue: make(chan func(), 64)}
	k.invoke = func(fn func()) { l.queue <- fn }
	w, err := openWM(k, installedLysWM())
	if err != nil {
		t.Fatal(err)
	}
	k.wm = w
	return s, k, l
}

func startDisplays(t *testing.T) *displaysRig {
	t.Helper()
	s, k, l := twoOutputs(t)
	clock := fakeclock.New()
	k.clock = clock
	r := &displaysRig{s: s, k: k, l: l, clock: clock}
	k.overlays = func(output string, _ widget.Widget, at overlayPlacement) (func(), error) {
		r.shown = append(r.shown, shownOverlay{output, at})
		return func() {}, nil
	}
	r.p = mustPartAt[*displaysPanel](displaysLead(k))
	t.Cleanup(r.p.close)
	l.until("both outputs and the manager", func() bool { return len(r.p.heads) == 2 && r.p.mgr != nil })
	r.p.root.Arrange(render.Rect{W: 900, H: 1200})
	return r
}

func (r *displaysRig) outputs(t *testing.T) map[string]wmOutput {
	t.Helper()
	out, err := r.s.Ctl("output", "list", "--json")
	if err != nil {
		t.Fatal(err)
	}
	var list []wmOutput
	if err := json.Unmarshal([]byte(out), &list); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	byName := map[string]wmOutput{}
	for _, o := range list {
		byName[o.Name] = o
	}
	return byName
}

func (r *displaysRig) config(t *testing.T) []byte {
	t.Helper()
	var out []byte
	for _, path := range []string{r.s.Path, r.k.wm.file.Runtime()} {
		b, err := os.ReadFile(path)
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			t.Fatal(err)
		}
		out = append(append(out, b...), 0)
	}
	return out
}

func tileCenter(c *displaysCanvas, i int) widget.Point {
	b := c.screen(c.rects[i])
	return widget.Point{X: b.X + b.W/2, Y: b.Y + b.H/2}
}

func (r *displaysRig) dragSecondLeft(t *testing.T) []int {
	t.Helper()
	c := r.p.canvas
	i := slices.Index(c.index, slices.IndexFunc(r.p.draft, func(s outputs.Setting) bool { return s.Name == secondOutput }))
	widget.CollectDamage(r.p.widget())
	from := tileCenter(c, i)
	c.PressAt(from)
	widget.CollectDamage(r.p.widget())
	var regions []int
	left := c.screen(c.rects[1-i]).X
	for step := 1; step <= 10; step++ {
		c.DragMove(widget.Point{X: from.X - step*(from.X-left+40)/10, Y: from.Y})
		rects, _ := widget.CollectDamage(r.p.widget())
		regions = append(regions, len(rects))
		for _, d := range rects {
			if d != c.Bounds() {
				t.Fatalf("a motion damaged %v, outside the canvas %v", d, c.Bounds())
			}
		}
	}
	c.PressEnd()
	return regions
}

func confirmButton(t *testing.T, p *displaysPanel, key string) *widget.Button {
	t.Helper()
	if p.confirm == nil {
		t.Fatal("no confirmation")
	}
	return treetest.Button(t, p.confirm.boxes[0].widget(), locale.T().Get(key))
}

func TestDraggingTheSecondOutputLeftAndKeepingWritesPositionsLysWMTakes(t *testing.T) {
	r := startDisplays(t)
	before := r.config(t)
	regions := r.dragSecondLeft(t)
	for i, n := range regions {
		if n != 1 {
			t.Fatalf("motion %d damaged %d regions, want one", i, n)
		}
	}
	if string(r.config(t)) != string(before) {
		t.Fatal("dragging wrote the config")
	}
	first := slices.IndexFunc(r.p.draft, func(s outputs.Setting) bool { return s.Name != secondOutput })
	second := 1 - first
	if r.p.draft[second].X != 0 || r.p.draft[first].X != displays.Logical(r.p.draft[second]).W {
		t.Fatalf("the draft is %+v", r.p.draft)
	}
	r.p.apply.OnClick()
	if string(r.config(t)) != string(before) {
		t.Fatal("applying wrote the config before Keep")
	}
	if len(r.p.confirm.overlays) != 2 {
		t.Fatalf("the confirmation shows on %d outputs, want both", len(r.p.confirm.overlays))
	}
	for _, o := range r.shown[len(r.shown)-2:] {
		if o.at != overlayCentred {
			t.Errorf("the confirmation on %s is placed %d, want centred", o.output, o.at)
		}
	}
	confirmButton(t, r.p, "settings-displays-keep").OnClick()
	if string(r.config(t)) == string(before) {
		t.Fatal("Keep wrote nothing")
	}
	waittest.UntilSlow(t, func() bool {
		o := r.outputs(t)
		return o[secondOutput].Rect.X == 0 && o["HEADLESS-1"].Rect.X == o[secondOutput].Rect.Width
	}, "lys-wm reporting the kept layout")
	if _, err := r.s.Ctl("compositor", "reload"); err != nil {
		t.Fatal(err)
	}
	o := r.outputs(t)
	if o[secondOutput].Rect.X != 0 || o["HEADLESS-1"].Rect.X != o[secondOutput].Rect.Width {
		t.Fatalf("after a reload from the config lys-wm reports %+v", o)
	}
}

func TestATimeoutWithoutKeepRestoresThePositionsAndWritesNothing(t *testing.T) {
	r := startDisplays(t)
	file := r.config(t)
	original := r.outputs(t)
	r.dragSecondLeft(t)
	r.p.apply.OnClick()
	if r.p.confirm == nil {
		t.Fatalf("no confirmation: %s", r.p.status.Text())
	}
	waittest.UntilSlow(t, func() bool { return r.outputs(t)[secondOutput].Rect.X == 0 }, "the applied layout")
	for range outputs.RevertAfter/time.Second - 1 {
		r.clock.Advance(time.Second)
		r.l.settle()
	}
	if r.p.confirm == nil {
		t.Fatal("the layout reverted before its time ran out")
	}
	r.clock.Advance(time.Second)
	r.l.until("the revert", func() bool { return r.p.confirm == nil })
	waittest.UntilSlow(t, func() bool {
		o := r.outputs(t)
		return o[secondOutput].Rect == original[secondOutput].Rect && o["HEADLESS-1"].Rect == original["HEADLESS-1"].Rect
	}, "the original layout back")
	if got := r.config(t); string(got) != string(file) {
		t.Fatalf("the config changed:\n%s\nwas\n%s", got, file)
	}
}

func TestALayoutLysWMRefusesChangesNothing(t *testing.T) {
	r := startDisplays(t)
	file := r.config(t)
	for i := range r.p.draft {
		r.p.selectOutput(i)
		r.p.enabled.SetOn(false)
	}
	r.p.apply.OnClick()
	if r.p.confirm != nil || r.p.status.Text() != locale.T().Get("settings-displays-refused") {
		t.Fatalf("status %q, confirming %v", r.p.status.Text(), r.p.confirm != nil)
	}
	if got := r.config(t); string(got) != string(file) {
		t.Fatal("a refused layout wrote the config")
	}
	if n := len(r.outputs(t)); n != 2 {
		t.Fatalf("lys-wm reports %d outputs", n)
	}
}

func TestTheKeyboardAloneArrangesTheOutputs(t *testing.T) {
	_, k, l := twoOutputs(t)
	cfg := k.store.svc.Config()
	w := newWindow(k, cfg, func(_ time.Duration, fn func()) { fn() })
	w.stack.SetTransition(widget.StackNone, 0)
	t.Cleanup(func() {
		for _, p := range w.pages {
			p.root.close()
		}
	})
	apptheme.New(cfg).Attach(w.root)
	w.show(displaysID)
	p := firstPart[*displaysPanel](t, w.page)
	l.until("both outputs", func() bool { return len(p.heads) == 2 && p.mgr != nil })
	w.root.Arrange(render.Rect{W: 1400, H: 6000})
	router := &widget.Router{Root: w.root}
	if err := router.SetFocus(w.search); err != nil {
		t.Fatal(err)
	}
	visited := map[widget.Widget]bool{}
	for range maxTabStops {
		router.FocusNext()
		f := router.Focused()
		if f == widget.Widget(w.search) {
			break
		}
		if !widget.FocusVisible(f) {
			t.Errorf("Tab landed on %T without a visible focus", f)
		}
		visited[f] = true
	}
	for _, c := range append(shownControls(p.widget()), p.canvas.Children()...) {
		reached := false
		treetest.Walk(c, func(x widget.Widget) { reached = reached || visited[widget.TabStopOf(x)] })
		if !reached {
			name, _ := c.(interface{ AccessibleName() string })
			t.Errorf("%T %q is out of Tab's reach", c, name.AccessibleName())
		}
	}
	second := slices.IndexFunc(p.canvas.index, func(i int) bool { return p.draft[i].Name == secondOutput })
	for router.Focused() != widget.Widget(p.canvas.handles[second]) {
		router.FocusNext()
	}
	if p.draft[p.selected].Name != secondOutput {
		t.Fatalf("focusing %s selected %s", secondOutput, p.draft[p.selected].Name)
	}
	router.KeyAction(widget.KeyDown, widget.ModShift)
	if p.draft[p.selected].Y == 0 || !p.apply.Enabled() {
		t.Fatalf("Shift+Down left %+v", p.draft[p.selected])
	}
	before := p.draft[p.selected].Y
	router.KeyAction(widget.KeyUp, 0)
	if p.draft[p.selected].Y != before-1 {
		t.Fatalf("Up moved %s from %d to %d", secondOutput, before, p.draft[p.selected].Y)
	}
}

func TestTheArrangementsActionsSitInsetInItsCard(t *testing.T) {
	r := startDisplays(t)
	if r.p.status.root.Visible() {
		t.Fatalf("the arrangement says %q", r.p.status.Text())
	}
	var actions *reflow
	for _, w := range ancestors(r.p.widget(), r.p.identify) {
		if a, ok := behind(w).(*reflow); ok {
			actions = a
		}
	}
	if actions == nil {
		t.Fatal("Identify sits in no reflowing actions row")
	}
	column := actions.Parent().(*widget.Box).Bounds()
	canvas, row := r.p.canvas.Bounds(), actions.Bounds()
	identify, apply := r.p.identify.Bounds(), r.p.apply.Bounds()
	inset := cardInsets()
	if got := identify.X - column.X; got != inset.Left {
		t.Errorf("Identify sits %dpx from the card's left, want %d", got, inset.Left)
	}
	if got := column.X + column.W - (apply.X + apply.W); got != inset.Right {
		t.Errorf("Apply sits %dpx from the card's right, want %d", got, inset.Right)
	}
	for name, b := range map[string]render.Rect{"Identify": identify, "Apply": apply} {
		if got := column.Y + column.H - (b.Y + b.H); got < inset.Bottom {
			t.Errorf("%s sits %dpx from the card's bottom, want at least %d", name, got, inset.Bottom)
		}
	}
	if canvas.X != column.X || canvas.W != column.W || canvas.Y != column.Y {
		t.Errorf("the canvas moved to %v inside the card's %v", canvas, column)
	}
	if row.X != column.X || row.W != column.W || row.Y != canvas.Y+canvas.H+widget.Current().Spacing || row.Y+row.H != column.Y+column.H {
		t.Errorf("the action row moved to %v under the canvas %v in the card's %v", row, canvas, column)
	}
}

func TestAnOutputTurnedOffWaitsInTheOffRowToBeChosen(t *testing.T) {
	r := startDisplays(t)
	if r.p.offTray.Visible() {
		t.Fatal("the off row shows with every output on")
	}
	second := slices.IndexFunc(r.p.draft, func(s outputs.Setting) bool { return s.Name == secondOutput })
	r.p.selectOutput(second)
	r.p.enabled.OnChanged(false)
	if !r.p.offTray.Visible() {
		t.Fatal("an output turned off is not in the off row")
	}
	r.p.selectOutput(1 - second)
	var off *widget.Button
	for _, b := range treetest.All[*widget.Button](r.p.offTray) {
		off = b
	}
	if off == nil {
		t.Fatal("the off row holds no output")
	}
	off.OnClick()
	if r.p.selected != second || r.p.enabled.On() {
		t.Errorf("choosing the off output selected %d (want %d), enabled %v", r.p.selected, second, r.p.enabled.On())
	}
}

func TestTheSelectedDisplayOffersOnlyWhatItCanDo(t *testing.T) {
	r := startDisplays(t)
	r.l.until("lys-wm to say what the outputs can do", func() bool { return r.p.caps.read })
	if r.p.caps.err != nil {
		t.Fatal(r.p.caps.err)
	}
	tr := locale.T()
	vrr, depth, shader := tr.Get(wmKey(outputsPath+".vrr")), tr.Get(wmKey(outputsPath+".bitdepth")), tr.Get(wmKey(outputsPath+".shader"))
	for name, deep := range map[string]bool{"HEADLESS-1": true, secondOutput: false} {
		r.p.selectOutput(slices.IndexFunc(r.p.draft, func(s outputs.Setting) bool { return s.Name == name }))
		labels := extraLabels(r.p)
		if slices.Contains(labels, vrr) {
			t.Errorf("%s, which has no adaptive sync, offers it: %v", name, labels)
		}
		if slices.Contains(labels, depth) != deep {
			t.Errorf("%s offers a bit depth: %t, want %t: %v", name, !deep, deep, labels)
		}
		if !slices.Contains(labels, shader) {
			t.Errorf("%s lost the shader, which every display takes: %v", name, labels)
		}
		if !r.p.capsNote.root.Visible() || r.p.capsNote.Text() != tr.Get("settings-displays-caps-hidden") {
			t.Errorf("%s says %q over its options, want that some are hidden", name, r.p.capsNote.Text())
		}
		if !onCard(ancestors(r.p.widget(), r.p.capsRow.widget())) || !treetest.Contains(r.p.rows, r.p.capsRow.widget()) || !treetest.Contains(r.p.capsRow.widget(), r.p.capsNote.widget()) {
			t.Errorf("%s: the note that options are hidden is no inset row of the display's card", name)
		}
		if kids := r.p.rows.Children()[0].(interface{ Children() []widget.Widget }).Children(); kids[len(kids)-1] != r.p.capsRow.widget() {
			t.Errorf("%s: the note that options are hidden is not the card's last row", name)
		}
	}
}

func (r *displaysRig) primaries(t *testing.T) []string {
	t.Helper()
	var out []string
	for name, o := range r.outputs(t) {
		if o.Primary {
			out = append(out, name)
		}
	}
	slices.Sort(out)
	return out
}

func TestMakingTheSelectedDisplayPrimaryWritesTheOneKeyLysWMReports(t *testing.T) {
	r := startDisplays(t)
	if r.p.primaryAt != -1 || r.p.primary.On() || !r.p.primary.Enabled() {
		t.Fatalf("with no primary_output, primary at %d, switch on %v, enabled %v", r.p.primaryAt, r.p.primary.On(), r.p.primary.Enabled())
	}
	mark := locale.T().Get("settings-displays-primary-mark")
	for _, name := range []string{secondOutput, "HEADLESS-1"} {
		at := slices.IndexFunc(r.p.draft, func(s outputs.Setting) bool { return s.Name == name })
		r.p.selectOutput(at)
		r.p.primary.OnChanged(true)
		if r.p.primaryAt != at || !r.p.primary.On() || r.p.primary.Enabled() {
			t.Fatalf("making %s primary left it at %d, switch on %v, enabled %v", name, r.p.primaryAt, r.p.primary.On(), r.p.primary.Enabled())
		}
		for i, h := range r.p.canvas.handles {
			marked := strings.HasSuffix(h.AccessibleName(), ", "+mark)
			if want := r.p.canvas.index[i] == at; marked != want {
				t.Errorf("with %s primary, the tile %q is marked %v, want %v", name, h.AccessibleName(), marked, want)
			}
		}
		waittest.UntilSlow(t, func() bool { return slices.Equal(r.primaries(t), []string{name}) }, "lys-wm reporting "+name+" alone as primary")
	}
	if !strings.Contains(string(r.config(t)), primaryPath+": ") {
		t.Fatalf("the config holds no %s:\n%s", primaryPath, r.config(t))
	}
}

func TestADisplayTurnedOffCannotBeMadePrimary(t *testing.T) {
	r := startDisplays(t)
	before := r.config(t)
	r.p.selectOutput(slices.IndexFunc(r.p.draft, func(s outputs.Setting) bool { return s.Name == secondOutput }))
	r.p.enabled.OnChanged(false)
	if r.p.primary.Enabled() {
		t.Fatal("a display turned off offers to become primary")
	}
	if got := r.config(t); string(got) != string(before) {
		t.Fatal("turning a display off wrote the config")
	}
}

// A display's scale is a preset chip or a custom multiple typed into a
// number input: the stored scale checks its chip, a scale off the
// presets checks Custom… and shows it, and the input holds anything
// typed to the range lys-wm takes or refuses it. No free-text entry
// reads a scale.
func TestTheDisplayScaleIsAPresetOrAClampedNumber(t *testing.T) {
	k := testKit(t, "")
	var stored any = 1.25
	p := displayScalePicker(k, slotOf[float64](memoryPlace(&stored, nil)))
	if got := chipLabels(p); len(got) != len(outputs.ScalePresets) || got[0] != scalePercent(1) || got[len(got)-1] != scalePercent(3) {
		t.Fatalf("the scale chips read %q", got)
	}
	if !slices.Equal(p.root.Checked(), []int{slices.Index(outputs.ScalePresets, 1.25)}) || p.typed.Visible() {
		t.Fatalf("1.25 checks %v with the input shown %v", p.root.Checked(), p.typed.Visible())
	}
	if entries := treetest.All[*widget.Entry](p.widget()); len(entries) != 0 {
		t.Fatalf("the scale has %d free-text entries", len(entries))
	}
	stored = 1.33
	p.refresh()
	if !slices.Equal(p.root.Checked(), []int{len(outputs.ScalePresets)}) || !p.typed.Visible() || p.custom.root.Value() != 1.33 {
		t.Fatalf("1.33 checks %v, the input shown %v at %v", p.root.Checked(), p.typed.Visible(), p.custom.root.Value())
	}
	for _, tc := range []struct {
		typed string
		want  float64
	}{{"50", maxCustomScale}, {"0.01", minCustomScale}, {"-3", minCustomScale}, {"1.5", 1.5}, {"abc", 1.5}, {"", 1.5}} {
		p.custom.root.SetText(tc.typed)
		p.custom.root.KeyAction(widget.KeyEnter, 0)
		if stored != tc.want {
			t.Errorf("typing %q stored %v, want %v", tc.typed, stored, tc.want)
		}
		if p.custom.root.Text() == tc.typed && tc.want != 1.5 {
			t.Errorf("typing %q left it in the input", tc.typed)
		}
	}
	pressChip(p.root.ChoiceChips, 0)
	if stored != outputs.ScalePresets[0] || p.typed.Visible() || !slices.Equal(p.root.Checked(), []int{0}) {
		t.Errorf("the first chip stored %v, the input shown %v, %v checked", stored, p.typed.Visible(), p.root.Checked())
	}
}

// extraLabels is every label text of the selected display's own rows.
func extraLabels(p *displaysPanel) []string {
	var out []string
	for _, row := range p.extra {
		out = append(out, treetest.Labels(row)...)
	}
	return out
}

// extraButtons is every button among the selected display's own rows
// whose tooltip is tooltip.
func extraButtons(p *displaysPanel, tooltip string) []*widget.Button {
	var out []*widget.Button
	for _, row := range p.extra {
		out = append(out, buttonsTitled(row, tooltip)...)
	}
	return out
}

// Identify names each output in a label in its corner, clear of the
// settings window centred on it; the labels take no keys.
func TestIdentifyLabelsSitInTheOutputsCorner(t *testing.T) {
	r := startDisplays(t)
	r.shown = nil
	r.p.identify.OnClick()
	if len(r.shown) != 2 {
		t.Fatalf("Identify named %v, want both outputs", r.shown)
	}
	for _, o := range r.shown {
		if o.at != overlayCorner {
			t.Errorf("%s's label is placed %d, want its corner", o.output, o.at)
		}
	}
}

// A corner overlay anchors to the top-left edges inset by a margin and
// takes no keys; a centred one anchors to no edge, which centres it, and
// takes the keys on demand; a placement outside the two is a bug.
func TestAnOverlayPlacementIsItsLayersAnchorMarginAndKeys(t *testing.T) {
	anchor, margins, keys := overlayCorner.layer()
	if anchor != app.AnchorTop|app.AnchorLeft || margins.Top <= 0 || margins.Left <= 0 || margins.Right != 0 || margins.Bottom != 0 || keys != app.KeyboardNone {
		t.Errorf("a corner overlay anchors %v inset %+v with keys %v", anchor, margins, keys)
	}
	anchor, margins, keys = overlayCentred.layer()
	if anchor != 0 || margins != (app.Margins{}) || keys != app.KeyboardOnDemand {
		t.Errorf("a centred overlay anchors %v inset %+v with keys %v", anchor, margins, keys)
	}
	defer func() {
		if recover() == nil {
			t.Error("an unknown placement gave a layer")
		}
	}()
	overlayPlacement(9).layer()
}
