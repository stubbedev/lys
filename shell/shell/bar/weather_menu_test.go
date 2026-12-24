package bar

import (
	"context"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/shell/service/weather"
	"github.com/stubbedev/lys/ui/menutest"
	"github.com/stubbedev/lys/ui/widget"
)

func TestTheForecastOpensAMenuWithRefresh(t *testing.T) {
	ctx := newTestContext(t, config.Defaults())
	var fetches atomic.Int32
	svc := followedWeather(t, weather.NewWith(weather.Settings{Interval: time.Hour}, func(context.Context, weather.Settings, time.Time) (*weather.Weather, error) {
		fetches.Add(1)
		return &weather.Weather{Zone: time.Local, Current: weather.Current{Temperature: 20, Condition: weather.CondClear, IsDay: true}}, nil
	}))
	t.Cleanup(svc.Close)
	ctx.Weather = svc
	waitHeadless(t, ctx.loop, "the loaded status", func() bool { return svc.Status().Kind == weather.Loaded })
	v := openView(t, ctx, weatherDropdown).(*weatherView)
	if got := onHeadlessLoop(ctx.loop, v.pages.Visible); got != "loaded" {
		t.Fatalf("page %q, want the forecast", got)
	}
	size := widget.Size{W: 420, H: 900}
	menu := func(target widget.Boundser) []widget.MenuItem {
		return onHeadlessLoop(ctx.loop, func() []widget.MenuItem { return menutest.RightClick(t, v, target, size) })
	}
	refresh := shelllocale.T("dropdown-weather-refresh")
	items := menu(v.loaded)
	if got := menutest.Labels(items); !slices.Equal(got, []string{refresh}) {
		t.Fatalf("the forecast's menu is %q, want Refresh", got)
	}
	before := fetches.Load()
	onHeadlessLoop(ctx.loop, func() bool { menutest.Choose(t, items, refresh); return true })
	waitHeadless(t, ctx.loop, "a fresh fetch", func() bool { return fetches.Load() > before })

	header := treetest.WithClass(v, "dropdown-header")[0].(widget.Boundser)
	if items := menu(header); items != nil {
		t.Errorf("the header opened %q", menutest.Labels(items))
	}
}
