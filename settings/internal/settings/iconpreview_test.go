package settings

import (
	"bytes"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/resources"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/lib/icons"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/anim"
	"github.com/stubbedev/lys/ui/widget"
)

// animatedIcons are the stateful icons lys bundles, in name order.
var animatedIcons = slices.Sorted(slices.Values([]string{
	config.WifiAnimatedIcon, config.WiredAnimatedIcon, config.BatteryAnimatedIcon,
	config.BrightnessAnimatedIcon, config.SpeakerAnimatedIcon, config.MicAnimatedIcon, config.BluetoothAnimatedIcon,
	config.NotificationAnimatedIcon, config.IdleInhibitAnimatedIcon, config.ControlCenterAnimatedIcon, config.TreemanAnimatedIcon,
}))

// bundledIcons makes the icons lys bundles the only ones the icon theme
// resolves for the test.
func bundledIcons(t *testing.T) {
	t.Helper()
	base := t.TempDir()
	dir := filepath.Join(base, "hicolor", "scalable", "actions")
	if err := os.MkdirAll(dir, 0o750); err != nil {
		t.Fatal(err)
	}
	index := "[Icon Theme]\nName=Hicolor\nDirectories=scalable/actions\n\n[scalable/actions]\nSize=16\nMinSize=8\nMaxSize=512\nType=Scalable\n"
	if err := os.WriteFile(filepath.Join(base, "hicolor", "index.theme"), []byte(index), 0o600); err != nil {
		t.Fatal(err)
	}
	entries, err := fs.ReadDir(resources.Icons, resources.IconsDir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		data, err := fs.ReadFile(resources.Icons, path.Join(resources.IconsDir, e.Name()))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, e.Name()), data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	before := widget.IconSearchPaths()
	widget.SetIconSearchPaths([]string{base})
	widget.RefreshIcons()
	t.Cleanup(func() {
		widget.SetIconSearchPaths(before)
		widget.RefreshIcons()
	})
}

// hostedPreview is a preview of the icon called name in a tree hosted on
// a clock the test drives.
type hostedPreview struct {
	p     *iconPreview
	root  *widget.Box
	clock *anim.Clock
	now   time.Time
}

func newHostedPreview(t *testing.T, name string) *hostedPreview {
	t.Helper()
	h := &hostedPreview{p: newIconPreview(name, iconPreviewPx), root: widget.NewBox(widget.Column, 0, 0), now: time.Unix(1000, 0)}
	h.clock = anim.NewClock(func() time.Time { return h.now })
	h.root.Append(h.p, false)
	t.Cleanup(widget.Host(h.root, h.clock))
	return h
}

// paint lays the tree out and paints it, as a frame does.
func (h *hostedPreview) paint() []byte { return paintPreviewTree(h.root) }

func paintPreviewTree(root widget.Widget) []byte {
	const side = 2 * iconPreviewPx
	px := make([]byte, render.Stride(side)*side)
	root.Arrange(render.Rect{W: side, H: side})
	root.Paint(render.New(px, render.Stride(side), side, side))
	return px
}

// wait moves the clock on by d and ticks it.
func (h *hostedPreview) wait(d time.Duration) {
	h.now = h.now.Add(d)
	h.clock.Tick(h.now)
}

// initial is the index of the preview's icon's initial state among its
// states, failing t unless the icon declares it by name.
func (h *hostedPreview) initial(t *testing.T) (at int, states []string) {
	t.Helper()
	states = h.p.IconStates()
	at = slices.Index(states, h.p.InitialIconState())
	if len(states) < 2 || at < 0 {
		t.Fatalf("%s declares the states %v and the initial state %q", h.p.Name(), states, h.p.InitialIconState())
	}
	return at, states
}

// The picker offers the bundled animated icons, and searching for
// "animated" finds exactly them; they declare states, a plain icon and
// an unknown name do not.
func TestThePickerOffersTheAnimatedIcons(t *testing.T) {
	bundledIcons(t)
	_, c, _ := openIconPicker(t, "", installedIconNames()...)
	for _, name := range animatedIcons {
		if !slices.Contains(c.picker.all, name) {
			t.Errorf("the picker does not offer %s", name)
		}
		if stateful, err := iconHasStates(icons.Default(), name); err != nil || !stateful {
			t.Errorf("%s has states %v (%v), want it stateful", name, stateful, err)
		}
	}
	c.picker.filter("animated")
	if !slices.Equal(c.picker.shown.All(), animatedIcons) {
		t.Errorf("searching for animated shows %v, want %v", c.picker.shown.All(), animatedIcons)
	}
	for _, name := range []string{symbolic.Wifi, "no-such-icon-symbolic", ""} {
		if stateful, err := iconHasStates(icons.Default(), name); err != nil || stateful {
			t.Errorf("%q has states %v (%v), want it plain", name, stateful, err)
		}
	}
}

// Whether an icon has states is the answer of the icon cache the
// settings are given: the bundled animated icons are stateful in the
// cache serving them, and unknown to a cache over an empty directory.
func TestIconStatesAreTheGivenCachesAnswer(t *testing.T) {
	bundledIcons(t)
	empty := icons.New(func(string) string { return "" }, icons.DefaultTheme)
	empty.SetSearchPaths([]string{t.TempDir()})
	for _, name := range animatedIcons {
		if stateful, err := iconHasStates(empty, name); err != nil || stateful {
			t.Errorf("an empty cache gives %s states %v (%v), want it plain", name, stateful, err)
		}
		if stateful, err := iconHasStates(icons.Default(), name); err != nil || !stateful {
			t.Errorf("the bundled icons' cache gives %s states %v (%v), want it stateful", name, stateful, err)
		}
	}
}

// A preview of a stateful icon steps through its states one period
// apart from the state after its initial one while it is painted, stops
// while it is hidden, and resumes once it is painted again.
func TestAStatefulIconPreviewStepsThroughItsStatesWhileShown(t *testing.T) {
	bundledIcons(t)
	h := newHostedPreview(t, config.WifiAnimatedIcon)
	h.paint()
	initial, states := h.initial(t)
	n := len(states)
	h.wait(iconStatePeriod - time.Millisecond)
	if h.p.at != -1 {
		t.Fatalf("the preview stepped to state %d before a period passed", h.p.at)
	}
	h.wait(time.Millisecond)
	if want := (initial + 1) % n; h.p.at != want {
		t.Fatalf("a period on, the preview is at state %d, want %d, the one after the initial %d", h.p.at, want, initial)
	}
	h.paint()
	h.wait(iconStatePeriod)
	if want := (initial + 2) % n; h.p.at != want || h.p.Err() != nil {
		t.Fatalf("two periods on, the preview is at state %d (%v), want %d", h.p.at, h.p.Err(), want)
	}
	h.p.SetVisible(false)
	h.paint()
	h.wait(3 * iconStatePeriod)
	if want := (initial + 2) % n; h.p.at != want || h.p.next.Pending() {
		t.Fatalf("hidden, the preview moved on to state %d (step pending %v), want %d", h.p.at, h.p.next.Pending(), want)
	}
	h.p.SetVisible(true)
	h.paint()
	h.wait(iconStatePeriod)
	if want := (initial + 3) % n; h.p.at != want {
		t.Fatalf("shown again, the preview is at state %d, want %d", h.p.at, want)
	}
	for range n - 3 {
		h.paint()
		h.wait(iconStatePeriod)
	}
	if h.p.at != initial {
		t.Errorf("a whole tour on, the preview is at state %d, want it back at the initial %d", h.p.at, initial)
	}
}

// A preview swapped to another icon starts that icon's tour over from
// that icon's initial state.
func TestAnIconPreviewStartsOverWithANewIcon(t *testing.T) {
	bundledIcons(t)
	h := newHostedPreview(t, config.WifiAnimatedIcon)
	h.paint()
	h.wait(iconStatePeriod)
	h.p.SetThemeName(config.BatteryAnimatedIcon)
	if h.p.at != -1 || h.p.next.Pending() {
		t.Fatalf("a new icon kept the tour at state %d (step pending %v)", h.p.at, h.p.next.Pending())
	}
	h.paint()
	initial, states := h.initial(t)
	h.wait(iconStatePeriod)
	if want := (initial + 1) % len(states); h.p.at != want || h.p.Err() != nil {
		t.Errorf("the new icon's tour is at state %d (%v), want %d, the one after its initial %d", h.p.at, h.p.Err(), want, initial)
	}
}

// Under reduced motion a stateful icon's preview never steps: it holds
// the icon's initial state.
func TestAStatefulIconPreviewHoldsUnderReducedMotion(t *testing.T) {
	bundledIcons(t)
	h := newHostedPreview(t, config.WifiAnimatedIcon)
	h.clock.SetMotion(anim.MotionReduced)
	for range 3 {
		h.paint()
		h.wait(iconStatePeriod)
	}
	if len(h.p.IconStates()) < 2 {
		t.Fatalf("the animated wifi icon declares the states %v", h.p.IconStates())
	}
	if h.p.at != -1 || h.p.next.Pending() {
		t.Errorf("under reduced motion the preview stepped to state %d (step pending %v)", h.p.at, h.p.next.Pending())
	}
}

// Reduced motion turned on while a preview tours returns it to the
// icon's initial state, drawn as a preview started under reduced motion
// draws it, and it steps no more.
func TestAStatefulIconPreviewReturnsToItsInitialStateWhenMotionIsReduced(t *testing.T) {
	bundledIcons(t)
	h := newHostedPreview(t, config.WifiAnimatedIcon)
	h.paint()
	initial, _ := h.initial(t)
	for range 2 {
		h.wait(iconStatePeriod)
		h.paint()
	}
	if h.p.at == -1 || h.p.at == initial {
		t.Fatalf("two periods on, the preview is at state %d, want it away from the initial %d", h.p.at, initial)
	}
	h.wait(iconStatePeriod)
	toured := h.paint()
	h.clock.SetMotion(anim.MotionReduced)
	h.paint()
	got := h.paint()
	if h.p.at != -1 || h.p.next.Pending() {
		t.Fatalf("under reduced motion the preview stays at state %d (step pending %v)", h.p.at, h.p.next.Pending())
	}
	fresh := newIconPreview(config.WifiAnimatedIcon, iconPreviewPx)
	root := widget.NewBox(widget.Column, 0, 0)
	root.Append(fresh, false)
	t.Cleanup(widget.Host(root, h.clock))
	paintPreviewTree(root)
	want := paintPreviewTree(root)
	if !bytes.Equal(got, want) {
		t.Error("returned to rest, the preview draws otherwise than one started under reduced motion")
	}
	if bytes.Equal(toured, want) {
		t.Error("the toured state draws as the initial one, so the test proves nothing")
	}
	h.wait(3 * iconStatePeriod)
	h.paint()
	if h.p.at != -1 {
		t.Errorf("under reduced motion the preview stepped on to state %d", h.p.at)
	}
}

// A plain icon's preview is never moved to a state.
func TestAPlainIconPreviewNeverSteps(t *testing.T) {
	bundledIcons(t)
	h := newHostedPreview(t, symbolic.Wifi)
	for range 3 {
		h.paint()
		h.wait(iconStatePeriod)
	}
	if h.p.IconStates() != nil || h.p.InitialIconState() != "" || h.p.Err() != nil {
		t.Fatalf("the plain wifi icon has the states %v, initial %q (%v)", h.p.IconStates(), h.p.InitialIconState(), h.p.Err())
	}
	if h.p.at != -1 || h.p.next.Pending() {
		t.Errorf("a plain icon's preview stepped to state %d (step pending %v)", h.p.at, h.p.next.Pending())
	}
}

// The trigger and a grid cell preview the icon they show.
func TestTheIconPickerPreviewsItsIcons(t *testing.T) {
	bundledIcons(t)
	_, c, _ := openIconPicker(t, config.WifiAnimatedIcon, config.WifiAnimatedIcon)
	if c.icon.Name() != config.WifiAnimatedIcon {
		t.Errorf("the trigger previews %q", c.icon.Name())
	}
	var previews []string
	treetest.Walk(iconCell(config.WifiAnimatedIcon), func(w widget.Widget) {
		if p, ok := w.(*iconPreview); ok {
			previews = append(previews, p.Name())
		}
	})
	if !slices.Equal(previews, []string{config.WifiAnimatedIcon}) {
		t.Errorf("a grid cell previews %v", previews)
	}
}

// batteryIconList is the battery's level icon list editor over levels,
// its icon picker offering the battery's animated icon and plain ones.
func batteryIconList(t *testing.T, levels []string) (*kit, *listEditor[string]) {
	t.Helper()
	bundledIcons(t)
	k := testKit(t, "")
	k.iconNames = func() []string {
		return []string{config.BatteryAnimatedIcon, symbolic.BatteryFull, symbolic.BatteryLow, symbolic.BatteryMedium}
	}
	k.pickers = &fakePickers{}
	if err := k.store.set(batteryLevels, plainList(levels)); err != nil {
		t.Fatal(err)
	}
	return k, mustPartAt[*listEditor[string]](fieldControl(k, k.store, field(batteryLevels, iconList)).widget())
}

const batteryLevels = "modules.battery.level-icons"

// pickListIcon picks name in the icon list's row i.
func pickListIcon(t *testing.T, c *listEditor[string], i int, name string) {
	t.Helper()
	row := mustPartAt[*iconItem](c.items[i].widget())
	row.btn.ClickAt(widget.Point{})
	clickIcon(t, row.picker, name)
}

// An existing list of plain icons loads a row per icon and writes back
// unchanged.
func TestAnIconListRoundTripsUnchanged(t *testing.T) {
	levels := []string{symbolic.BatteryLow, symbolic.BatteryMedium, symbolic.BatteryFull}
	k, c := batteryIconList(t, levels)
	if got := c.values(); !slices.Equal(got, levels) {
		t.Fatalf("the list shows %v, want %v", got, levels)
	}
	for i, it := range c.items {
		if tip := mustPartAt[*iconItem](it.widget()).btn.TooltipText(); tip != levels[i] {
			t.Errorf("row %d shows %q, want %q", i, tip, levels[i])
		}
	}
	if !c.end.add.Visible() {
		t.Error("a list of plain icons takes no more")
	}
	c.commit()
	if got := slotAt[[]string](k.store, batteryLevels).shown(); !slices.Equal(got, levels) {
		t.Errorf("writing the list back stored %v, want %v", got, levels)
	}
	pickListIcon(t, c, 1, symbolic.BatteryFull)
	want := []string{symbolic.BatteryLow, symbolic.BatteryFull, symbolic.BatteryFull}
	if got := slotAt[[]string](k.store, batteryLevels).shown(); !slices.Equal(got, want) {
		t.Errorf("choosing a plain icon stored %v, want %v", got, want)
	}
}

// Choosing a stateful icon in a list of icons makes it the whole list,
// which then takes no more; choosing a plain icon over it makes it a list
// again.
func TestChoosingAStatefulIconWritesItAlone(t *testing.T) {
	k, c := batteryIconList(t, []string{symbolic.BatteryLow, symbolic.BatteryMedium, symbolic.BatteryFull})
	pickListIcon(t, c, 1, config.BatteryAnimatedIcon)
	want := []string{config.BatteryAnimatedIcon}
	if got := slotAt[[]string](k.store, batteryLevels).shown(); !slices.Equal(got, want) {
		t.Fatalf("choosing the animated icon stored %v, want %v", got, want)
	}
	if got := c.values(); !slices.Equal(got, want) {
		t.Errorf("the list shows %v, want %v", got, want)
	}
	if c.end.add.Visible() {
		t.Error("a list holding a stateful icon offers to add another")
	}
	pickListIcon(t, c, 0, symbolic.BatteryLow)
	want = []string{symbolic.BatteryLow}
	if got := slotAt[[]string](k.store, batteryLevels).shown(); !slices.Equal(got, want) {
		t.Errorf("choosing a plain icon over the animated one stored %v, want %v", got, want)
	}
	if !c.end.add.Visible() {
		t.Error("a list of a plain icon takes no more")
	}
}

// A list settles on the stateful icon just chosen over one it held
// before, and leaves lists of plain icons as they are.
func TestSettleIconListKeepsTheChosenStatefulIcon(t *testing.T) {
	bundledIcons(t)
	stored := []string{config.WifiAnimatedIcon, symbolic.WifiLow}
	if got := settleIconList(icons.Default(), stored, []string{config.WifiAnimatedIcon, config.BatteryAnimatedIcon}); !slices.Equal(got, []string{config.BatteryAnimatedIcon}) {
		t.Errorf("the list settled on %v, want the icon just chosen", got)
	}
	if got := settleIconList(icons.Default(), stored, []string{config.WifiAnimatedIcon, symbolic.WifiHigh}); !slices.Equal(got, []string{config.WifiAnimatedIcon}) {
		t.Errorf("the list settled on %v, want the stateful icon it held", got)
	}
	plain := []string{symbolic.WifiLow, symbolic.WifiHigh}
	if got := settleIconList(icons.Default(), plain, plain); !slices.Equal(got, plain) {
		t.Errorf("a list of plain icons settled on %v", got)
	}
}
