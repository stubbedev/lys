package widget

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stubbedev/lys/lib/render"
)

type scaledIcons struct {
	root  *Box
	icons map[string]*Icon
}

func newScaledIcons(t *testing.T) scaledIcons {
	t.Helper()
	iconTree(t)
	path := filepath.Join(t.TempDir(), "flag.svg")
	if err := os.WriteFile(path, []byte(testGreenSVG), 0o600); err != nil {
		t.Fatal(err)
	}
	sc := scaledIcons{root: NewBox(Row, 0, 0), icons: map[string]*Icon{
		"file":           NewFileIcon(path, 16),
		"svg":            NewSVGIcon([]byte(testGreenSVG), 16),
		"theme":          NewThemeIcon("flag", 16),
		"theme fallback": NewThemeIconFallback("flag-extra-name", 16),
	}}
	for _, name := range []string{"file", "svg", "theme", "theme fallback"} {
		sc.root.Append(sc.icons[name], false)
	}
	return sc
}

func (sc scaledIcons) paint(scale render.DeviceScale) []byte {
	const w, h = 64, 16
	dw, dh := (w*scale.Num+scale.Denom-1)/scale.Denom, (h*scale.Num+scale.Denom-1)/scale.Denom
	data := make([]byte, render.Stride(dw)*dh)
	SizeWithin(sc.root, Size{W: w, H: h})
	sc.root.Arrange(render.Rect{W: w, H: h})
	sc.root.Paint(render.NewScaled(data, render.Stride(dw), dw, dh, scale))
	return data
}

func (sc scaledIcons) assertExact(t *testing.T, scale render.DeviceScale) {
	t.Helper()
	for name, ic := range sc.icons {
		if ic.resolvedFrac != fracOf(scale) || (ic.ic == nil && !ic.retint.active) {
			t.Errorf("%s: painted from a raster made at %d, want the exact %d", name, ic.resolvedFrac, fracOf(scale))
		}
	}
}

func TestATreesFirstPaintAtItsScaleIsExactAndDecodesNothingOnTheLoop(t *testing.T) {
	for _, sc := range fractionalScales {
		t.Run(sc.name, func(t *testing.T) {
			f, onLoop, _ := countDecodesOnLoop(t)
			tree := newScaledIcons(t)
			SetDeviceScale(tree.root, sc.scale)
			settleAssets(t, f)
			tree.paint(sc.scale)
			tree.assertExact(t, sc.scale)
			if got := DeviceScaleOf(tree.icons["svg"]); fracOf(got) != fracOf(sc.scale) {
				t.Errorf("DeviceScaleOf = %d/%d", got.Num, got.Denom)
			}
			if n := onLoop.Load(); n != 0 {
				t.Errorf("%d decodes on the loop", n)
			}
		})
	}
}

func TestAnIconArrangedIntoAScaledTreePreparesBeforeItsPaint(t *testing.T) {
	f, onLoop, _ := countDecodesOnLoop(t)
	root := NewBox(Row, 0, 0)
	SetDeviceScale(root, render.DeviceScale{Num: 5, Denom: 4})
	late := NewSVGIcon([]byte(testGreenSVG), 16)
	root.Append(late, false)
	SizeWithin(root, Size{W: 16, H: 16})
	root.Arrange(render.Rect{W: 16, H: 16})
	settleAssets(t, f)
	data, dev := paintIcon(late, 16, render.DeviceScale{Num: 5, Denom: 4})
	if got := centerPx(data, dev); got != render.RGB(0, 0xff, 0) || late.resolvedFrac != fracOf(render.DeviceScale{Num: 5, Denom: 4}) {
		t.Errorf("center %v at %d, want green at the exact scale", got, late.resolvedFrac)
	}
	if n := onLoop.Load(); n != 0 {
		t.Errorf("%d decodes on the loop", n)
	}
}

func TestAScaleChangeDecodesBeforeTheNextPaintAndKeepsTheOldRasterMeanwhile(t *testing.T) {
	f, onLoop, _ := countDecodesOnLoop(t)
	tree := newScaledIcons(t)
	SetDeviceScale(tree.root, render.DeviceScale{Num: 5, Denom: 4})
	settleAssets(t, f)
	tree.paint(render.DeviceScale{Num: 5, Denom: 4})
	tree.assertExact(t, render.DeviceScale{Num: 5, Denom: 4})

	SetDeviceScale(tree.root, render.DeviceScale{Num: 3, Denom: 2})
	tree.paint(render.DeviceScale{Num: 3, Denom: 2})
	for name, ic := range tree.icons {
		if ic.ic == nil && !ic.retint.active {
			t.Errorf("%s: blank while its new raster decodes", name)
		}
	}
	settleAssets(t, f)
	tree.paint(render.DeviceScale{Num: 3, Denom: 2})
	tree.assertExact(t, render.DeviceScale{Num: 3, Denom: 2})
	if n := onLoop.Load(); n != 0 {
		t.Errorf("%d decodes on the loop", n)
	}
}

func TestATreeWithoutAScaleAsksForNothing(t *testing.T) {
	newFakeInvoker(t)
	tree := newScaledIcons(t)
	SizeWithin(tree.root, Size{W: 64, H: 16})
	tree.root.Arrange(render.Rect{W: 64, H: 16})
	assets.mu.Lock()
	queued := len(assets.jobs)
	assets.mu.Unlock()
	if queued != 0 {
		t.Errorf("an unscaled arrange queued %d decodes", queued)
	}
}

// A hidden container's icons decode nothing when the tree learns its
// scale, and decode for it as the container is first shown and
// arranged, ahead of their paint.
func TestAHiddenContainersIconsDecodeWhenFirstShown(t *testing.T) {
	f, onLoop, _ := countDecodesOnLoop(t)
	tree := newScaledIcons(t)
	tree.root.SetVisible(false)
	SetDeviceScale(tree.root, render.DeviceScale{Num: 5, Denom: 4})
	assets.mu.Lock()
	queued := len(assets.jobs)
	assets.mu.Unlock()
	if queued != 0 {
		t.Fatalf("a hidden tree queued %d decodes as it learned its scale", queued)
	}
	tree.root.SetVisible(true)
	SizeWithin(tree.root, Size{W: 64, H: 16})
	tree.root.Arrange(render.Rect{W: 64, H: 16})
	settleAssets(t, f)
	tree.paint(render.DeviceScale{Num: 5, Denom: 4})
	tree.assertExact(t, render.DeviceScale{Num: 5, Denom: 4})
	if n := onLoop.Load(); n != 0 {
		t.Errorf("%d decodes on the loop", n)
	}
}

// A laid-out icon given another name asks for the decode as it is
// given, since its tree arranges nothing for it again; one no layout
// has reached waits for its first.
func TestARenamedIconDecodesAheadOfItsPaintUnderASettledTree(t *testing.T) {
	scale := render.DeviceScale{Num: 5, Denom: 4}
	for _, laidOut := range []bool{true, false} {
		f, onLoop, _ := countDecodesOnLoop(t)
		tree := newScaledIcons(t)
		SetDeviceScale(tree.root, scale)
		settleAssets(t, f)
		if laidOut {
			tree.paint(scale)
			tree.paint(scale)
		}
		tree.icons["theme"].SetThemeName("face-symbolic")
		settleAssets(t, f)
		if decoded := ThemeIconPreloaded("face-symbolic", 16, scale); decoded != laidOut {
			t.Errorf("laid out %v: the renamed icon decoded ahead of its paint is %v", laidOut, decoded)
		}
		if n := onLoop.Load(); n != 0 {
			t.Errorf("laid out %v: %d decodes on the loop", laidOut, n)
		}
	}
}
