package bar

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/geo"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/shell/barview"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/desktop/strftime"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/shell/internal/apptest"
	"github.com/stubbedev/lys/shell/service/weather"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

func TestWeatherSettingsMapsTheConfig(t *testing.T) {
	t.Setenv("LYS_SHELL_TEST_WEATHER_KEY", "s3cret")
	cfg := config.Defaults().Weather
	oslo := geo.NewPlace("Oslo", mustCoordinates(59.91, 10.75))
	cfg.Location = config.NewPlace(oslo)
	cfg.Provider = config.WeatherProviderWeatherApi
	ref := "${LYS_SHELL_TEST_WEATHER_KEY}"
	cfg.WeatherapiKey = &ref
	cfg.RefreshIntervalSeconds = 90
	s := weatherSettings(cfg)
	if s.Provider != weather.WeatherAPI || s.Location != oslo || s.Interval != 90*time.Second {
		t.Errorf("settings = %+v", s)
	}
	if s.WeatherAPIKey != (weather.Key{Value: "s3cret"}) {
		t.Errorf("weatherapi key = %+v, want the resolved $LYS_SHELL_TEST_WEATHER_KEY", s.WeatherAPIKey)
	}
	if s.VisualCrossingKey != (weather.Key{}) {
		t.Errorf("an unset key resolved to %+v", s.VisualCrossingKey)
	}
	const unset = "LYS_SHELL_TEST_WEATHER_UNSET"
	missing := "${" + unset + "}"
	cfg.WeatherapiKey = &missing
	if got := weatherSettings(cfg).WeatherAPIKey; got != (weather.Key{UnsetVariable: unset}) {
		t.Errorf("the key of an unset variable = %+v", got)
	}
}

func TestWeatherNamesItsPlaceOrElseItsCoordinates(t *testing.T) {
	at := mustCoordinates(59.9139, 10.7522)
	if got := weatherLocationDisplay(geo.NewPlace("Oslo", at)); got != "Oslo" {
		t.Errorf("a named place reads %q", got)
	}
	want := shelllocale.T("dropdown-weather-coordinates", i18n.Float("latitude", 59.91), i18n.Float("longitude", 10.75))
	if got := weatherLocationDisplay(geo.NewPlace("", at)); got != want || got == "" || strings.Contains(got, "Oslo") {
		t.Errorf("an unnamed place reads %q, want %q", got, want)
	}
}

func TestWeatherConditionIconsHaveDayAndNight(t *testing.T) {
	if weatherLookOf(weather.CondClear).glyph(true) != symbolic.Sun || weatherLookOf(weather.CondClear).glyph(false) != symbolic.Moon {
		t.Error("clear day/night icons")
	}
	if weatherLookOf(weather.CondRain).glyph(true) != weatherLookOf(weather.CondRain).glyph(false) {
		t.Error("rain has a single glyph")
	}
	if weatherLookOf(weather.CondUnknown).glyph(true) != symbolic.Cloud {
		t.Error("unknown condition icon")
	}
	if weatherLookOf(weather.CondHail).tint != "stormy" || weatherLookOf(weather.CondMist).tint != "cloudy" {
		t.Error("condition classes")
	}
}

func TestWeatherTimeLabels(t *testing.T) {
	at := time.Date(2026, 10, 1, 15, 0, 0, 0, time.Local)
	if got := weatherHourLabel(at, clock12h, strftime.English); got != "3 PM" {
		t.Errorf("12h hour = %q", got)
	}
	if got := weatherHourLabel(at, clock24h, strftime.English); got != "15:00" {
		t.Errorf("24h hour = %q", got)
	}
	for _, tc := range []struct {
		at   weather.TimeOfDay
		want string
	}{
		{weather.TimeOfDay{Hour: 0, Minute: 5}, "12:05 AM"},
		{weather.TimeOfDay{Hour: 12, Minute: 0}, "12:00 PM"},
		{weather.TimeOfDay{Hour: 18, Minute: 41}, "6:41 PM"},
	} {
		if got := weatherSunTime(tc.at, clock12h, strftime.English); got != tc.want {
			t.Errorf("12h %v = %q, want %q", tc.at, got, tc.want)
		}
	}
	if got := weatherSunTime(weather.TimeOfDay{Hour: 6, Minute: 5}, clock24h, strftime.English); got != "06:05" {
		t.Errorf("24h sun = %q", got)
	}
}

// The 12-hour period comes from the clock's names in the shell's
// language, not Go's fixed English layout.
func TestWeatherTwelveHourPeriodIsTranslated(t *testing.T) {
	spanish := clockNamesIn(t, "es")
	if got, want := weatherHourLabel(time.Date(2026, 10, 1, 9, 0, 0, 0, time.Local), clock12h, spanish), "9 a. m."; got != want {
		t.Errorf("9 in the morning = %q, want %q", got, want)
	}
	if got, want := weatherSunTime(weather.TimeOfDay{Hour: 20, Minute: 15}, clock12h, spanish), "8:15 p. m."; got != want {
		t.Errorf("a quarter past eight at night = %q, want %q", got, want)
	}
	if got, want := weatherSunTime(weather.TimeOfDay{Hour: 20, Minute: 15}, clock24h, spanish), "20:15"; got != want {
		t.Errorf("the 24-hour sunset = %q, want %q, without a period", got, want)
	}
}

func TestWeatherBarOffsets(t *testing.T) {
	if l, w := weatherBarOffsets(5, 10, 0, 20); l != 25 || w != 25 {
		t.Errorf("span = %v %v, want 25 25", l, w)
	}
	// A one-degree day still shows at least 5%.
	if _, w := weatherBarOffsets(10, 10.1, 0, 100); w != 5 {
		t.Errorf("min width = %v", w)
	}
	// A flat week fills the bar.
	if l, w := weatherBarOffsets(3, 3, 3, 3); l != 0 || w != 100 {
		t.Errorf("flat = %v %v", l, w)
	}
	if lo, hi := weatherTempRange(nil); lo != 0 || hi != 0 {
		t.Errorf("empty range = %v %v", lo, hi)
	}
	lo, hi := weatherTempRange([]weather.Daily{{TempLow: 2, TempHigh: 9}, {TempLow: -1, TempHigh: 7}})
	if lo != -1 || hi != 9 {
		t.Errorf("range = %v %v", lo, hi)
	}
}

func TestWeatherErrorTextNamesTheCause(t *testing.T) {
	if got := weatherErrorText(weather.Status{Kind: weather.Failed, Error: weather.ErrAPIKeyMissing, Provider: "weatherapi"}); got != shelllocale.T("dropdown-weather-error-api-key", i18n.Str("provider", "weatherapi")) {
		t.Errorf("api key = %q", got)
	}
	const variable = "LYS_SHELL_TEST_WEATHER_UNSET"
	unset := weather.Status{Kind: weather.Failed, Error: weather.ErrKeyVariableUnset, Provider: "weatherapi", Variable: variable}
	if got := weatherErrorText(unset); !strings.Contains(got, variable) || !strings.Contains(got, unset.Provider) {
		t.Errorf("a key whose variable is not set = %q", got)
	}
	if got := weatherErrorText(weather.Status{Kind: weather.Failed, Error: weather.ErrKeyRefused, Provider: "weatherapi"}); got != shelllocale.T("dropdown-weather-error-key-refused", i18n.Str("provider", "weatherapi")) {
		t.Errorf("a refused key = %q", got)
	}
	if got := weatherErrorText(weather.Status{Kind: weather.Failed, Error: weather.ErrQuotaUsed, Provider: "weatherapi"}); got != shelllocale.T("dropdown-weather-error-quota", i18n.Str("provider", "weatherapi")) {
		t.Errorf("a quota used up = %q", got)
	}
	if got := weatherErrorText(weather.Status{Kind: weather.Failed, Error: weather.ErrNetwork}); got != shelllocale.T("dropdown-weather-error-network") {
		t.Errorf("network = %q", got)
	}
	if got := weatherErrorText(weather.Status{Kind: weather.Failed}); got != shelllocale.T("dropdown-weather-error-unknown") {
		t.Errorf("other = %q", got)
	}
	if weatherPage(weather.Status{Kind: weather.Loading}, nil) != "loading" || weatherPage(weather.Status{Kind: weather.Failed}, nil) != "error" {
		t.Error("pages")
	}
	if got := weatherUpdatedAgo(time.Now().Add(time.Minute), time.Now()); got != shelllocale.T("dropdown-weather-updated-ago", i18n.Str("minutes", "0")) {
		t.Errorf("future update = %q, want 0 minutes", got)
	}
}

// A dropdown's width is its base at the global scale unless
// overridden; its height is its content's unless a pixel height caps
// it.
func TestDropdownDimsResolveTheOverrides(t *testing.T) {
	cfg := config.Defaults()
	cfg.Styling.Scale = 1
	if w, h, ok := dropdownDims(config.DropdownWeather, cfg); !ok || w != 395 || h != -1 {
		t.Errorf("weather base = %d×%d %v, want 395 wide at its content's height", w, h, ok)
	}
	if _, _, ok := dropdownDims("power", cfg); ok {
		t.Error("the power menu has no panel geometry")
	}
	cfg.Styling.Scale = 2
	scale := config.Size{Value: 1.5}
	px := config.PixelLength(480)
	cfg.Dropdowns.Weather = config.DropdownSize{Width: &scale, Height: &px}
	if w, h, _ := dropdownDims(config.DropdownWeather, cfg); w != 1185 || h != 480 {
		t.Errorf("weather override = %d×%d, want 1185×480", w, h)
	}
	cfg.Dropdowns.Calendar = config.DropdownSize{Width: &scale}
	if w, h, _ := dropdownDims(config.DropdownCalendar, cfg); w != int(dropdownWidths[config.DropdownCalendar]*3) || h != -1 {
		t.Errorf("calendar = %d×%d, want 1.5 × its base at scale 2 × natural", w, h)
	}
}

func fixedWeather(t *testing.T, w *weather.Weather, err error) *weather.Service {
	t.Helper()
	return followedWeather(t, weather.NewWith(weather.Settings{Interval: time.Hour}, func(context.Context, weather.Settings, time.Time) (*weather.Weather, error) {
		return w, err
	}))
}

func followedWeather(t *testing.T, svc *weather.Service) *weather.Service {
	t.Helper()
	_, stop := svc.Subscribe()
	t.Cleanup(stop)
	return svc
}

func TestWeatherModuleFollowsTheService(t *testing.T) {
	cfg := config.Defaults()
	ctx := newTestContext(t, cfg)
	if _, err := newWeather(ctx); err == nil {
		t.Fatal("a weather module without the service was built")
	}
	svc := fixedWeather(t, &weather.Weather{Zone: time.Local, Current: weather.Current{Temperature: 20, Condition: weather.CondClear, IsDay: false}}, nil)
	defer svc.Close()
	ctx.Weather = svc
	ctx.gen = newMountGen()
	defer ctx.gen.retire()
	m, err := newWeather(ctx)
	if err != nil {
		t.Fatal(err)
	}
	wm := m.(*weatherModule)
	waitForText(t, wm.ctx.loop, wm.btn.Label(), "20°C")
	waitHeadless(t, wm.ctx.loop, "the night icon", func() bool { return wm.icon.Name() == symbolic.Moon })
}

func weatherLabelIn(t *testing.T, units config.TemperatureUnit, imperialRegion bool) string {
	t.Helper()
	cfg := config.Defaults()
	cfg.Weather.Units = units
	ctx := newTestContext(t, cfg)
	ctx.Region.Imperial = imperialRegion
	svc := fixedWeather(t, &weather.Weather{Zone: time.Local, Current: weather.Current{Temperature: 20, Condition: weather.CondClear, IsDay: true}}, nil)
	t.Cleanup(svc.Close)
	ctx.Weather = svc
	ctx.gen = newMountGen()
	t.Cleanup(ctx.gen.retire)
	m, err := newWeather(ctx)
	if err != nil {
		t.Fatal(err)
	}
	wm := m.(*weatherModule)
	waitHeadless(t, wm.ctx.loop, "a temperature", func() bool { return strings.Contains(wm.btn.Label().Text(), "°") })
	return wm.btn.Label().Text()
}

func TestWeatherUnitsFollowTheRegionOnlyWhenSetTo(t *testing.T) {
	for _, c := range []struct {
		units    config.TemperatureUnit
		imperial bool
		want     string
	}{
		{config.TemperatureUnitRegion, true, "68°F"},
		{config.TemperatureUnitRegion, false, "20°C"},
		{config.TemperatureUnitMetric, true, "20°C"},
		{config.TemperatureUnitImperial, false, "68°F"},
	} {
		if got := weatherLabelIn(t, c.units, c.imperial); got != c.want {
			t.Errorf("%s in an imperial region %v reads %q, want %q", c.units, c.imperial, got, c.want)
		}
	}
}

func TestWeatherDropdownShowsTheStatusPage(t *testing.T) {
	cfg := config.Defaults()
	ctx := newTestContext(t, cfg)
	svc := fixedWeather(t, nil, &weather.Error{Kind: weather.ErrAPIKeyMissing, Provider: "weatherapi"})
	defer svc.Close()
	ctx.Weather = svc
	var v *weatherView
	waitHeadless(t, ctx.loop, "the failed status", func() bool { return svc.Status().Kind == weather.Failed })
	v = openView(t, ctx, weatherDropdown).(*weatherView)
	if got := v.pages.Visible(); got != "error" {
		t.Errorf("page = %q, want error", got)
	}
	if got := v.errorText.Text(); got != shelllocale.T("dropdown-weather-error-api-key", i18n.Str("provider", "weatherapi")) {
		t.Errorf("error text = %q", got)
	}

	ok := fixedWeather(t, &weather.Weather{
		Zone:    time.Local,
		Current: weather.Current{Temperature: 11, Condition: weather.CondRain},
		Hourly:  make([]weather.Hourly, 8),
		Daily:   []weather.Daily{{Date: time.Now(), TempLow: 4, TempHigh: 12}},
	}, nil)
	defer ok.Close()
	ctx.Weather = ok
	waitHeadless(t, ctx.loop, "the loaded status", func() bool { return ok.Status().Kind == weather.Loaded })
	v = openView(t, ctx, weatherDropdown).(*weatherView)
	if got := v.pages.Visible(); got != "loaded" {
		t.Errorf("page = %q, want loaded", got)
	}
	// Header, stats, hourly, daily, and sun times.
	if got := len(v.loaded.Children()); got != 5 {
		t.Errorf("loaded sections = %d, want 5", got)
	}
	if got := len(treetest.WithClass(v.loaded, "hourly-item")); got != weatherHourlyItems {
		t.Errorf("hourly items = %d, want %d of 8", got, weatherHourlyItems)
	}
}

// arrangeDropdown measures and lays a dropdown out at a fixed panel
// size over two passes — the first settles parenting, the second the
// rebuilt subtrees' bounds.
func arrangeDropdown(ctx ModuleContext, v widget.Widget, w, h int) {
	doOnLoopOf(ctx, func() {
		for range 2 {
			sz := widget.SizeWithin(v, widget.Size{W: w, H: h})
			v.Arrange(render.Rect{W: max(sz.W, w), H: h})
		}
	})
}

// classedWidget finds the first widget carrying class, failing the
// test when it is missing.
func classedWidget(t *testing.T, root widget.Widget, class string) widget.Widget {
	t.Helper()
	w := findByClass(root, class)
	if w == nil {
		t.Fatalf("no %s widget under the tree", class)
	}
	return w
}

// classedBox is classedWidget for boxes.
func classedBox(t *testing.T, root widget.Widget, class string) *widget.Box {
	t.Helper()
	w := classedWidget(t, root, class)
	b, ok := w.(*widget.Box)
	if !ok {
		t.Fatalf("the %s widget is %T, want a box", class, w)
	}
	return b
}

// abs is the integer distance helper the bounds assertions share.
func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

// The loading and error pages fill the stack and center their status
// page; the error page's child carries the reason and the retry.
func TestWeatherPagesCenterTheirContent(t *testing.T) {
	cfg := config.Defaults()
	ctx := newTestContext(t, cfg)
	// A fetch that never lands holds the loading page up.
	svc := weather.NewWith(weather.Settings{Interval: time.Hour}, func(ctx context.Context, _ weather.Settings, _ time.Time) (*weather.Weather, error) {
		<-ctx.Done()
		return nil, ctx.Err()
	})
	defer svc.Close()
	ctx.Weather = svc
	v := openView(t, ctx, weatherDropdown).(*weatherView)
	if got := v.pages.Visible(); got != "loading" {
		t.Fatalf("page = %q, want loading", got)
	}
	arrangeDropdown(ctx, v, 400, 600)
	centered := func(class string) {
		t.Helper()
		pb, sb := boundsOf(classedWidget(t, v, class)), boundsOf(v.pages)
		if abs((pb.Y+pb.H/2)-(sb.Y+sb.H/2)) > 3 {
			t.Errorf("the %s status page centers at %d, the stack at %d", class, pb.Y+pb.H/2, sb.Y+sb.H/2)
		}
	}
	centered("loading-weather")

	fail := fixedWeather(t, nil, &weather.Error{Kind: weather.ErrAPIKeyMissing, Provider: "weatherapi"})
	defer fail.Close()
	waitHeadless(t, ctx.loop, "the failed status", func() bool { return fail.Status().Kind == weather.Failed })
	ctx.Weather = fail
	v = openView(t, ctx, weatherDropdown).(*weatherView)
	arrangeDropdown(ctx, v, 400, 600)
	centered("error-weather")
	page := classedWidget(t, v, "error-weather")
	retry, isBtn := classedWidget(t, v, "weather-retry-btn").(*widget.Button)
	if !isBtn || !isUnder(retry, page) || !isUnder(v.errorText, page) {
		t.Error("the reason and the retry are not the error page's own")
	}
}

// Every refetch crossfades to the loading page — after a success too
// — and the loaded page keeps its sections at the top until the new
// data lands.
func TestWeatherRefetchShowsTheLoadingPage(t *testing.T) {
	cfg := config.Defaults()
	ctx := newTestContext(t, cfg)
	w := &weather.Weather{
		Zone:    time.Local,
		Current: weather.Current{Temperature: 11, Condition: weather.CondRain},
		Hourly:  make([]weather.Hourly, 8),
		Daily:   []weather.Daily{{Date: time.Now(), TempLow: 4, TempHigh: 12}},
	}
	var mu sync.Mutex
	gates := []chan struct{}{make(chan struct{}), make(chan struct{})}
	calls := 0
	svc := weather.NewWith(weather.Settings{Interval: time.Hour}, func(context.Context, weather.Settings, time.Time) (*weather.Weather, error) {
		mu.Lock()
		i := calls
		calls++
		var gate chan struct{}
		if i < len(gates) {
			gate = gates[i]
		}
		mu.Unlock()
		if gate != nil {
			<-gate
		}
		return w, nil
	})
	defer svc.Close()
	ctx.Weather = svc
	v := openView(t, ctx, weatherDropdown).(*weatherView)
	if got := v.pages.Visible(); got != "loading" {
		t.Fatalf("page = %q, want loading before the first fetch lands", got)
	}
	close(gates[0])
	waitHeadless(t, ctx.loop, "the loaded status", func() bool { return svc.Status().Kind == weather.Loaded })
	doOnLoopOf(ctx, v.refresh)
	if got := v.pages.Visible(); got != "loaded" {
		t.Fatalf("page = %q, want loaded", got)
	}
	// Negative: the loaded sections stay top-anchored — centering is
	// the loading and error pages' job.
	arrangeDropdown(ctx, v, 400, 600)
	scrollTop := classedWidget(t, v, "weather-scroll").(*widget.Scroll).Bounds().Y
	headerTop := classedBox(t, v, "weather-header").Bounds().Y
	if abs(headerTop-scrollTop) > 3 {
		t.Errorf("the loaded header sits at y=%d, the scroll content at %d", headerTop, scrollTop)
	}
	// A refetch after a success shows the loading page again.
	svc.Refresh()
	waitHeadless(t, ctx.loop, "the refetching status", func() bool { return svc.Status().Kind == weather.Loading })
	doOnLoopOf(ctx, v.refresh)
	if got := v.pages.Visible(); got != "loading" {
		t.Errorf("a refetch after a success kept page %q, want loading", got)
	}
	close(gates[1])
	waitHeadless(t, ctx.loop, "the reloaded status", func() bool { return svc.Status().Kind == weather.Loaded })
	doOnLoopOf(ctx, v.refresh)
	if got := v.pages.Visible(); got != "loaded" {
		t.Errorf("page = %q after the refetch landed, want loaded", got)
	}
}

// The header's refresh carries its i18n tooltip, the current weather
// reads the temperature beside its unit over the condition, and a daily
// row is an Item whose actions are its span and its high and low.
func TestWeatherHeaderAndDailyRows(t *testing.T) {
	cfg := config.Defaults()
	ctx := newTestContext(t, cfg)
	svc := fixedWeather(t, &weather.Weather{
		Zone:      time.Local,
		Current:   weather.Current{Temperature: 11, Condition: weather.CondRain},
		Hourly:    make([]weather.Hourly, 8),
		Daily:     []weather.Daily{{Date: time.Now(), TempLow: 4, TempHigh: 12}},
		Astronomy: weather.Astronomy{Sunrise: weather.TimeOfDay{Hour: 6}, Sunset: weather.TimeOfDay{Hour: 18}},
	}, nil)
	defer svc.Close()
	waitHeadless(t, ctx.loop, "the loaded status", func() bool { return svc.Status().Kind == weather.Loaded })
	ctx.Weather = svc
	v := openView(t, ctx, weatherDropdown).(*weatherView)

	var refresh *widget.Button
	walkTree(v, func(w widget.Widget) bool {
		if b, isBtn := w.(*widget.Button); isBtn && b.HasClass(css.Icon) {
			refresh = b
		}
		return true
	})
	if refresh == nil || refresh.TooltipText() != shelllocale.T("dropdown-weather-refresh") {
		t.Fatal("no refresh button with its tooltip")
	}
	header := classedBox(t, v, "weather-header")
	if temp := classedWidget(t, header, "weather-temp").(*widget.Label); temp.Text() != "11" {
		t.Errorf("the temperature reads %q", temp.Text())
	}
	if len(treetest.WithClass(header, "weather-temp-unit")) != 1 || len(treetest.WithClass(header, "weather-condition")) != 1 {
		t.Error("the header lacks the unit or the condition")
	}
	rows := treetest.WithClass(v.loaded, "daily-item")
	if len(rows) != 1 {
		t.Fatalf("daily rows = %d, want 1", len(rows))
	}
	row, isItem := rows[0].(*widget.Item)
	if !isItem {
		t.Fatalf("the daily row is %T, want lys-ui's Item", rows[0])
	}
	for _, class := range []string{"daily-bar", "daily-high", "daily-low"} {
		if len(treetest.WithClass(row, class)) != 1 {
			t.Errorf("the daily row lacks its %s", class)
		}
	}
}

// The loaded trees: the stats and hourly rows are homogeneous with no
// gaps between their cells, the cells center their image and text as
// GTK's fill-width image and labels do, the header leaves its icon
// hidden, and the forecast temperatures carry no degree sign.
func TestWeatherDropdownTrees(t *testing.T) {
	ctx := newTestContext(t, config.Defaults())
	ok := fixedWeather(t, &weather.Weather{
		Zone:    time.Local,
		Current: weather.Current{Temperature: 11, Condition: weather.CondRain},
		Hourly:  []weather.Hourly{{Temperature: 13}, {Temperature: 12}},
		Daily:   []weather.Daily{{Date: time.Now(), TempLow: 4, TempHigh: 12}},
	}, nil)
	defer ok.Close()
	ctx.Weather = ok
	waitHeadless(t, ctx.loop, "the loaded status", func() bool { return ok.Status().Kind == weather.Loaded })
	v := openView(t, ctx, weatherDropdown).(*weatherView)

	for _, class := range []string{"weather-stats", "hourly-forecast"} {
		row := classedBox(t, v.loaded, class)
		if !row.Homogeneous() || row.Spacing() != 0 {
			t.Errorf(".%s: homogeneous %v spacing %d, want homogeneous and 0", class, row.Homogeneous(), row.Spacing())
		}
	}
	for _, class := range []string{"weather-stat", "hourly-item"} {
		cell := classedBox(t, v.loaded, class)
		for _, l := range treetest.All[*widget.Label](cell) {
			if l.Alignment() != render.AlignCenter {
				t.Errorf(".%s label %q aligns %v, want centered", class, l.Text(), l.Alignment())
			}
		}
	}
	for _, class := range []string{"hourly-temp", "daily-high", "daily-low"} {
		if l := classedWidget(t, v.loaded, class).(*widget.Label); strings.Contains(l.Text(), "°") {
			t.Errorf(".%s = %q, want the bare number", class, l.Text())
		}
	}
	header := classedBox(t, v, "dropdown-header")
	if icons := treetest.WithClass(header, "dropdown-icon"); len(icons) != 1 || icons[0].(*widget.Icon).Visible() {
		t.Error("the weather header shows its icon; it should stay hidden")
	}
}

// "Today" is the location's today: for a location whose date is not the
// viewer's, the day it is there carries the label and the viewer's own
// date does not.
func TestWeatherTodayIsTheLocations(t *testing.T) {
	now := time.Now()
	zone := time.FixedZone("UTC+14", 14*3600)
	if now.In(zone).YearDay() == now.YearDay() {
		zone = time.FixedZone("UTC-12", -12*3600)
	}
	there := now.In(zone)
	midnight := func(t time.Time) time.Time { return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, zone) }
	locToday := midnight(there)
	other := midnight(now.In(time.Local))
	w := &weather.Weather{Zone: zone, Daily: []weather.Daily{{Date: other}, {Date: locToday}}}
	if other.Equal(locToday) {
		w.Daily = w.Daily[1:]
	}
	ctx := newTestContext(t, config.Defaults())
	v := openView(t, ctx, weatherDropdown).(*weatherView)
	days := treetest.WithClass(onLoopOf(ctx, func() widget.Widget {
		return v.daily(weatherDays(w, weatherUnitsOf(config.TemperatureUnitMetric), ctx.Clock.Now()))
	}), "daily-item")
	for i, d := range w.Daily {
		got := itemText(days[i], "title")
		isToday := d.Date.Equal(locToday)
		if isToday != (got == shelllocale.T("dropdown-weather-today")) {
			t.Errorf("day %v reads %q (location today %v)", d.Date, got, locToday)
		}
	}
}

func TestWeatherDropdownWithoutTheServiceFollowsNothing(t *testing.T) {
	ctx := newTestContext(t, config.Defaults())
	a := apptest.Run(t)
	ctx.App, ctx.loop = a, a
	v := openView(t, ctx, weatherDropdown).(*weatherView)
	if got := apptest.On(a, func() string { v.dropdownHidden(); v.dropdownOpened(); return v.pages.Visible() }); got != "loading" {
		t.Errorf("page = %q, want loading with no service to read", got)
	}

	svc := fixedWeather(t, &weather.Weather{Zone: time.Local, Current: weather.Current{Temperature: 7, Condition: weather.CondClear}}, nil)
	defer svc.Close()
	ctx.Weather = svc
	followed := openView(t, ctx, weatherDropdown).(*weatherView)
	apptest.Until(t, a, "the service's data on the followed dropdown", func() bool { return followed.pages.Visible() == "loaded" })
}

type scriptedWeather struct {
	mu  sync.Mutex
	w   *weather.Weather
	err error
}

func (s *scriptedWeather) set(w *weather.Weather, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.w, s.err = w, err
}

func (s *scriptedWeather) fetch(context.Context, weather.Settings, time.Time) (*weather.Weather, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.w, s.err
}

func rainyWeather() *weather.Weather {
	return &weather.Weather{
		Zone:    time.Local,
		Current: weather.Current{Temperature: 11, Condition: weather.CondRain},
		Hourly:  make([]weather.Hourly, 8),
		Daily:   []weather.Daily{{Date: time.Now(), TempLow: 4, TempHigh: 12}},
	}
}

func TestWeatherPageKeepsHeldDataOverAFailure(t *testing.T) {
	failed := weather.Status{Kind: weather.Failed, Error: weather.ErrNetwork}
	for _, tc := range []struct {
		st   weather.Status
		w    *weather.Weather
		want string
	}{
		{failed, rainyWeather(), "loaded"},
		{failed, nil, "error"},
		{weather.Status{Kind: weather.Loading}, rainyWeather(), "loading"},
		{weather.Status{Kind: weather.Loading}, nil, "loading"},
		{weather.Status{Kind: weather.Loaded}, rainyWeather(), "loaded"},
	} {
		if got := weatherPage(tc.st, tc.w); got != tc.want {
			t.Errorf("status %v with data %v: page %q, want %q", tc.st.Kind, tc.w != nil, got, tc.want)
		}
	}
}

func TestWeatherFailedRefreshShowsTheDataUnderAnAlert(t *testing.T) {
	ctx := newTestContext(t, config.Defaults())
	script := &scriptedWeather{w: rainyWeather()}
	svc := weather.NewWith(weather.Settings{Interval: time.Hour}, script.fetch)
	followedWeather(t, svc)
	defer svc.Close()
	ctx.Weather = svc
	waitHeadless(t, ctx.loop, "the loaded status", func() bool { return svc.Status().Kind == weather.Loaded })
	v := openView(t, ctx, weatherDropdown).(*weatherView)
	if findByClass(v, "weather-stale-alert") != nil {
		t.Error("a successful fetch shows the stale alert")
	}

	script.set(nil, &weather.Error{Kind: weather.ErrAPIKeyMissing, Provider: "weatherapi"})
	svc.Refresh()
	waitHeadless(t, ctx.loop, "the failed status", func() bool { return svc.Status().Kind == weather.Failed })
	doOnLoopOf(ctx, v.refresh)
	if got := v.pages.Visible(); got != "loaded" {
		t.Fatalf("a failure over held data shows page %q, want loaded", got)
	}
	alert, ok := classedWidget(t, v.loaded, "weather-stale-alert").(*widget.Alert)
	if !ok {
		t.Fatal("the stale alert is not lys-ui's Alert")
	}
	if alert.Title() != shelllocale.T("dropdown-weather-stale-title") || alert.Description() != shelllocale.T("dropdown-weather-error-api-key", i18n.Str("provider", "weatherapi")) {
		t.Errorf("alert = %q / %q", alert.Title(), alert.Description())
	}
	if got := len(v.loaded.Children()); got != 6 {
		t.Errorf("loaded children = %d, want the alert over the five sections", got)
	}
	if v.loaded.Children()[0] != widget.Widget(alert) {
		t.Error("the stale alert is not the loaded page's first row")
	}

	script.set(rainyWeather(), nil)
	svc.Refresh()
	waitHeadless(t, ctx.loop, "the reloaded status", func() bool { return svc.Status().Kind == weather.Loaded })
	doOnLoopOf(ctx, v.refresh)
	if findByClass(v.loaded, "weather-stale-alert") != nil {
		t.Error("the stale alert outlives a successful refresh")
	}
}

func TestWeatherFailureWithoutDataShowsNoStaleAlert(t *testing.T) {
	ctx := newTestContext(t, config.Defaults())
	svc := fixedWeather(t, nil, &weather.Error{Kind: weather.ErrAPIKeyMissing, Provider: "weatherapi"})
	defer svc.Close()
	ctx.Weather = svc
	waitHeadless(t, ctx.loop, "the failed status", func() bool { return svc.Status().Kind == weather.Failed })
	v := openView(t, ctx, weatherDropdown).(*weatherView)
	if got := v.pages.Visible(); got != "error" {
		t.Errorf("page = %q, want error", got)
	}
	if findByClass(v, "weather-stale-alert") != nil {
		t.Error("a failure with no data shows the stale alert")
	}
}

func TestWeatherModuleIsStaleOnlyWhileTheRefreshFails(t *testing.T) {
	cfg := config.Defaults()
	ctx := newTestContext(t, cfg)
	script := &scriptedWeather{w: rainyWeather()}
	svc := weather.NewWith(weather.Settings{Interval: time.Hour}, script.fetch)
	followedWeather(t, svc)
	defer svc.Close()
	ctx.Weather = svc
	ctx.gen = newMountGen()
	defer ctx.gen.retire()
	waitHeadless(t, ctx.loop, "the loaded status", func() bool { return svc.Status().Kind == weather.Loaded })
	m, err := createOnHeadlessLoop(config.ModuleWeather, ctx)
	if err != nil {
		t.Fatal(err)
	}
	wm := m.(*weatherModule)
	chrome := widget.NewBox(widget.Row, 0, 0)
	onHeadlessLoop(wm.ctx.loop, func() bool { wm.setChrome(chrome); return true })
	stale := func() bool { return wm.btn.Look() == barview.Stale }
	if onHeadlessLoop(ctx.loop, stale) || onHeadlessLoop(wm.ctx.loop, func() bool { return wm.btn.Detail() != "" }) {
		t.Fatal("a current reading is marked stale")
	}

	script.set(nil, &weather.Error{Kind: weather.ErrAPIKeyMissing, Provider: "weatherapi"})
	svc.Refresh()
	reason := shelllocale.T("dropdown-weather-error-api-key", i18n.Str("provider", "weatherapi"))
	want := shelllocale.T("weather-stale", i18n.Str("reading", "11°C"), i18n.Str("reason", reason))
	waitHeadless(t, wm.ctx.loop, "the stale look and its reason", func() bool { return stale() && wm.btn.Detail() == want })
	if got := onHeadlessLoop(wm.ctx.loop, func() string { return wm.btn.Label().Text() }); got != "11°C" {
		t.Errorf("the stale label = %q, want the held 11°C", got)
	}

	script.set(rainyWeather(), nil)
	svc.Refresh()
	waitHeadless(t, wm.ctx.loop, "the stale look cleared", func() bool { return !stale() && wm.btn.Detail() == "" })
}

func TestWeatherModuleWithoutDataIsNotStale(t *testing.T) {
	ctx := newTestContext(t, config.Defaults())
	svc := fixedWeather(t, nil, &weather.Error{Kind: weather.ErrAPIKeyMissing, Provider: "weatherapi"})
	defer svc.Close()
	ctx.Weather = svc
	ctx.gen = newMountGen()
	defer ctx.gen.retire()
	waitHeadless(t, ctx.loop, "the failed status", func() bool { return svc.Status().Kind == weather.Failed })
	m, err := createOnHeadlessLoop(config.ModuleWeather, ctx)
	if err != nil {
		t.Fatal(err)
	}
	wm := m.(*weatherModule)
	chrome := widget.NewBox(widget.Row, 0, 0)
	onHeadlessLoop(wm.ctx.loop, func() bool { wm.setChrome(chrome); return true })
	if onHeadlessLoop(ctx.loop, func() bool { return wm.btn.Look() == barview.Stale }) {
		t.Error("a module with no reading is marked stale")
	}
	if got := onHeadlessLoop(wm.ctx.loop, func() string { return wm.btn.Detail() }); got != shelllocale.T("dropdown-weather-error-api-key", i18n.Str("provider", "weatherapi")) {
		t.Errorf("detail = %q, want the failure's reason", got)
	}
}
