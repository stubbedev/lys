package settings

import (
	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/ui/widget"
)

const (
	iconCapSmall = 16
	iconCapLarge = 32
	iconCapName  = symbolic.AppWindow
)

// iconScaleControl is an icon size on a slider between a small and a
// large icon, read in pixels and written as a scale of its base.
type iconScaleControl struct {
	onBox
	slider *slider
}

// iconScale is an icon size slid over the scales lo to hi of baseRem.
func iconScale(baseRem, lo, hi float64) rowOpt {
	return withEditor(func(k *kit, s valuePlace, _ config.FieldMeta) control {
		return newIconScale(k, slotOf[config.Size](s), baseRem*remBasePx, lo, hi)
	})
}

func newIconScale(k *kit, s slot[config.Size], basePx, lo, hi float64) *iconScaleControl {
	c := &iconScaleControl{}
	c.root = rootBox{gapBox(widget.Row), owned{c}}
	px := unitPixels.format(0)
	c.slider = newSlider(k, scaleOfSize(s, basePx), sliderSpec{lo: lo, hi: hi, precision: hundredths, format: func(v float64) string { return px(v * basePx) }})
	c.root.AppendAligned(widget.NewThemeIcon(iconCapName, iconCapSmall), false, widget.AlignCenter)
	c.root.Append(c.slider.widget(), true)
	c.root.AppendAligned(widget.NewThemeIcon(iconCapName, iconCapLarge), false, widget.AlignCenter)
	return c
}

func (c *iconScaleControl) refresh() { c.slider.refresh() }

// scaleOfSize is a size as the scale of basePx it comes to: a stored
// "<n>px" reads as its scale, and a scale is written.
func scaleOfSize(s slot[config.Size], basePx float64) slot[float64] {
	return mapped(s,
		func(size config.Size) (float64, error) { return size.ResolvePx(basePx, 1) / basePx, nil },
		func(scale float64) (config.Size, error) { return config.Scale(float32(scale)), nil })
}
