package bar

import (
	"testing"

	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/shell/internal/apptest"
)

func TestAClosedBarsLatePresentationIsNotABarShowing(t *testing.T) {
	cfg := clockOnly()
	ctx := styledContext(t, cfg)
	a := apptest.Run(t)
	ctx.App, ctx.loop = a, a
	rt := &barRuntime{ctx: ctx, font: ctx.Font, style: *ctx.Style, moduleStyle: *ctx.Style}
	presented := make(chan string, 4)
	host := &barHost{app: a, rt: rt, presented: func(connector string) { presented <- connector }}
	outputs := a.Session().Outputs()
	if len(outputs) == 0 {
		t.Fatal("the headless sway shows no outputs")
	}
	apptest.On(a, func() bool { rt.mount(a, cfg); return true })
	var bar *barWindow
	if err := apptest.On(a, func() error {
		layer, err := host.open(outputs[0], cfg.Bar.Layout[0])
		if err == nil {
			bar = layer.(*barWindow)
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if got := waittest.For(t, presented, "the bar's first presentation"); got != outputs[0].Name {
		t.Errorf("the bar presented as %q, want %q", got, outputs[0].Name)
	}
	apptest.On(a, func() bool {
		bar.Close()
		bar.presented()
		return true
	})
	select {
	case got := <-presented:
		t.Errorf("a closed bar's late presentation showed the bar on %q", got)
	default:
	}
}
