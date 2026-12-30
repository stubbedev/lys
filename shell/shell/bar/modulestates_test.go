package bar

import (
	"image"
	"slices"
	"testing"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/shell/barview"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/desktop/shell/windowtest"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/widget"
)

// statefulModules are the modules that have states of their own.
var statefulModules = []config.BarModule{
	config.ModuleAgents, config.ModuleMail, config.ModuleNightlight, config.ModuleRecorder, config.ModuleTreeman, config.ModuleWeather,
}

// A state that the button's own colors outrank says nothing, so each is painted in
// the button of each module, in every variant, and has to look like no other.
func TestEveryStateOfAModuleShows(t *testing.T) {
	for _, variant := range []config.BarButtonVariant{config.ButtonBasic, config.ButtonBlockPrefix, config.ButtonIconSquare} {
		for _, module := range statefulModules {
			t.Run(string(variant)+"/"+string(module), func(t *testing.T) {
				looks, _ := paintStates(t, variant, []config.BarModule{module})
				for i, one := range looks {
					for j, other := range looks[:i] {
						if slices.Equal(one.Pix, other.Pix) {
							t.Errorf("%v looks as %v does", barview.Look(i), barview.Look(j))
						}
					}
				}
			})
		}
	}
}

func TestTheStatesOfTheModules(t *testing.T) {
	_, whole := paintStates(t, config.ButtonBasic, statefulModules)
	windowtest.Goldens{}.Keep(t, whole, "shell-bar-states")
}

// paintStates paints a button of each of modules in every state, one after another,
// each by itself and all of them.
func paintStates(t *testing.T, variant config.BarButtonVariant, modules []config.BarModule) (looks []*image.NRGBA, whole *image.NRGBA) {
	t.Helper()
	width := 100 * len(modules) * len(barview.Looks())
	ctx := pictured(t, config.AppearanceDark)
	ctx.Config.Bar.ButtonVariant = variant
	bar := buildRootOnHeadlessLoop(ctx, config.BarLayout{Monitor: "*"}, "DP-1")
	d := treetest.NewFrames(treetest.DrawRaster)
	doOnLoopOf(ctx, func() {
		var buttons []*barButton
		for _, module := range modules {
			for _, look := range barview.Looks() {
				b := newBarButton(ctx, widget.NewThemeIcon(symbolic.Bot, 16), "12")
				b.Configure("", barview.ModuleButton(module, ctx.Config))
				b.SetLook(look)
				wrap := barview.ModuleBox(config.BarItem{Module: module})
				wrap.Append(b, false)
				bar.Center().Append(wrap, false)
				buttons = append(buttons, b)
			}
		}
		d.Start(t, bar, width, barThickness(bar, widget.Size{W: width, H: 400}), 2*render.FractionalDenom, render.Color(0))
		for range 12 {
			d.Frame(t)
		}
		for _, b := range buttons {
			looks = append(looks, windowtest.Shown(t, d, b.Bounds()))
		}
		whole = windowtest.Shown(t, d, bar.Bounds())
	})
	return looks, whole
}
