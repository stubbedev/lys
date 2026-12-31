package bar

import (
	"context"
	"math"
	"strconv"
	"time"

	"github.com/stubbedev/lys/desktop/geo"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/shell/widgets"
	"github.com/stubbedev/lys/desktop/strftime"
	"github.com/stubbedev/lys/desktop/styling"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/shell/service/weather"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

// The dropdown's list lengths and the temperature bar track.
const (
	weatherHourlyItems  = 5
	weatherDailyDays    = 5
	weatherBarWidthRem  = 4.0
	weatherUpdatedEvery = time.Minute
)

// weatherHourLabel is "3 PM" or "15:00", the period in the given
// names' language.
func weatherHourLabel(t time.Time, clock clockTimes, names strftime.Names) string {
	return clock.forecastHour.FormatIn(t, names)
}

// weatherSunTime is "6:05 AM" or "06:05", the period in the given
// names' language.
func weatherSunTime(t weather.TimeOfDay, clock clockTimes, names strftime.Names) string {
	at := time.Date(0, time.January, 1, t.Hour, t.Minute, 0, 0, time.UTC)
	return clock.time.FormatIn(at, names)
}

// weatherDayLabel is the weekday's abbreviation.
func weatherDayLabel(date time.Time) string {
	ids := [...]string{
		"dropdown-weather-day-sun", "dropdown-weather-day-mon", "dropdown-weather-day-tue",
		"dropdown-weather-day-wed", "dropdown-weather-day-thu", "dropdown-weather-day-fri",
		"dropdown-weather-day-sat",
	}
	return shelllocale.T(ids[date.Weekday()])
}

// weatherLocationDisplay is the place's name, or its coordinates when
// it has none.
func weatherLocationDisplay(p geo.Place) string {
	if p.Name() != "" {
		return p.Name()
	}
	at := p.Coordinates()
	return shelllocale.T("dropdown-weather-coordinates", i18n.Float("latitude", math.Round(at.Latitude()*100)/100), i18n.Float("longitude", math.Round(at.Longitude()*100)/100))
}

// weatherUpdatedAgo is the header's "Updated Nm ago" (never negative).
func weatherUpdatedAgo(updated, now time.Time) string {
	minutes := max(int64(now.Sub(updated)/time.Minute), 0)
	return shelllocale.T("dropdown-weather-updated-ago", i18n.Str("minutes", strconv.FormatInt(minutes, 10)))
}

// weatherTempRange is the coldest low and warmest high,
// (0, 0) without days.
func weatherTempRange(days []weather.Daily) (lo, hi float32) {
	if len(days) == 0 {
		return 0, 0
	}
	lo, hi = math.MaxFloat32, -math.MaxFloat32
	for _, d := range days {
		lo = min(lo, d.TempLow.Celsius())
		hi = max(hi, d.TempHigh.Celsius())
	}
	return lo, hi
}

// weatherBarOffsets: where a day's low-to-high
// span sits on the week's range, in percent, at least 5% wide; a flat
// range fills the bar.
func weatherBarOffsets(low, high, rangeMin, rangeMax float32) (leftPct, widthPct float32) {
	span := rangeMax - rangeMin
	if span <= 0 {
		return 0, 100
	}
	clamp := func(v float32) float32 { return max(0, min(100, v)) }
	left := clamp((low - rangeMin) / span * 100)
	right := clamp((high - rangeMin) / span * 100)
	return left, max(right-left, 5)
}

func weatherErrorText(st weather.Status) string {
	switch st.Error {
	case weather.ErrAPIKeyMissing:
		return shelllocale.T("dropdown-weather-error-api-key", i18n.Str("provider", st.Provider))
	case weather.ErrKeyVariableUnset:
		return shelllocale.T("dropdown-weather-error-key-variable", i18n.Str("provider", st.Provider), i18n.Str("variable", st.Variable))
	case weather.ErrKeyRefused:
		return shelllocale.T("dropdown-weather-error-key-refused", i18n.Str("provider", st.Provider))
	case weather.ErrQuotaUsed:
		return shelllocale.T("dropdown-weather-error-quota", i18n.Str("provider", st.Provider))
	case weather.ErrNetwork:
		return shelllocale.T("dropdown-weather-error-network")
	case weather.ErrRateLimited:
		return shelllocale.T("dropdown-weather-error-rate-limit")
	}
	return shelllocale.T("dropdown-weather-error-unknown")
}

// weatherPage is the page a status shows: a failure over held data
// keeps the loaded page, which then carries the stale alert.
func weatherPage(st weather.Status, w *weather.Weather) string {
	switch {
	case st.Kind == weather.Loaded, weatherStale(st, w):
		return "loaded"
	case st.Kind == weather.Failed:
		return "error"
	}
	return "loading"
}

// weatherView is the weather dropdown (dropdowns/weather): a loading,
// error, or loaded page following the service while open.
type weatherView struct {
	ctx  ModuleContext
	svc  *weather.Service
	font render.Font
	px   float64

	*widget.Box
	pages     *widget.Stack
	errorText *widget.Label
	loaded    *widget.Box
	stale     *weatherSection[string]
	now       *weatherSection[weatherNow]
	stats     *weatherSection[[]weatherStat]
	hours     *weatherSection[[]weatherHour]
	days      *weatherSection[[]weatherDay]
	sun       *weatherSection[weatherSun]
	// updated is the data's age in the header.
	updated *widget.Label

	*openFollow
}

func weatherDropdown(ctx ModuleContext) widget.Widget {
	font, px := dropdownFont(ctx)
	v := &weatherView{ctx: ctx, svc: ctx.Weather, font: font, px: px}
	v.openFollow = newOpenFollow(ctx, v.follow)
	v.Box = widget.NewBox(widget.Column, 0, 0)
	v.AddClass("dropdown", "weather-dropdown")
	v.stale, v.now, v.stats = newWeatherSection(v.staleAlert), newWeatherSection(v.currentHeader), newWeatherSection(v.statsGrid)
	v.hours, v.days, v.sun = newWeatherSection(v.hourly), newWeatherSection(v.daily), newWeatherSection(v.sunTimes)
	header, refresh := v.header()
	v.Append(header, false)
	v.pages = pageStack()
	crossfade(v.pages, ctx.Config)
	v.pages.Add("loading", v.loadingPage())
	v.pages.Add("error", v.errorPage())
	v.loaded = widget.NewBox(widget.Column, 2*widget.Current().Spacing, 0)
	// The loaded child is vexpand inside the scroll:
	// the sections fill the viewport, top-anchored.
	scroll := dropdownScroll(v.loaded, "weather-scroll")
	scroll.FillY = true
	// The panel grows to
	// the content's height instead of scrolling at the base height.
	scroll.PropagateNaturalHeight = true
	v.pages.Add("loaded", widget.NewContextMenuFunc(font, scroll, func() []widget.MenuItem { return buttonItems(refresh) }))
	content := dropdownContent()
	content.Append(v.pages, true)
	v.Append(content, true)
	return v
}

// icon sizes a theme icon and carries the rule's classes; its ink
// follows the cascade color, and the stylesheet's -gtk-icon-size
// overrides the constructor size.
func (v *weatherView) icon(name string, scale float64, classes ...string) *widget.Icon {
	icon := widget.NewThemeIcon(name, int(math.Round(v.px*scale)))
	icon.AddClass(classes...)
	return icon
}

// label paints with the constructor ink unset (0): the classed rule
// the class selects supplies the color.
func (v *weatherView) label(text string, role styling.TextRole, class string) *widget.Label {
	l := widget.NewLabel(widget.TextFace{Font: v.font, Px: v.px * role.Ratio()}, text, 0)
	l.AddClass(class)
	return l
}

// header is the dropdown header: the title and the refresh action,
// which the forecast's context menu offers too. It is the one header
// that leaves the template's icon hidden.
func (v *weatherView) header() (widget.Widget, *widget.Button) {
	refresh := iconButton(v.icon(symbolic.RefreshCw, 1), shelllocale.T("dropdown-weather-refresh"), v.svc.Refresh, css.Ghost, css.Icon)
	row, glyph := dropdownHeaderIcon(v.font, symbolic.Sun, shelllocale.T("dropdown-weather-title"), refresh)
	glyph.SetVisible(false)
	return row, refresh
}

// vcentered fills a column page's height and centers its kids as a
// group — a filling stack page's valign Center, with each kid at the
// natural size the page's halign Fill renders centered.
func vcentered(col *widget.Box, kids ...widget.Widget) *widget.Box {
	col.Append(widget.NewBox(widget.Column, 0, 0), true)
	for _, k := range kids {
		col.AppendAligned(k, false, widget.AlignCenter)
	}
	col.Append(widget.NewBox(widget.Column, 0, 0), true)
	return col
}

// loadingPage is the status page the fetch shows.
func (v *weatherView) loadingPage() widget.Widget {
	page := widgets.EmptyState(widget.TextFace{Font: v.font, Px: v.px}, symbolic.Sun, shelllocale.T("dropdown-weather-loading"), "")
	page.AddClass("loading-weather")
	return vcentered(widget.NewBox(widget.Column, 0, 0), page)
}

// errorPage is the failure's status page: its reason and a retry as
// the page's child.
func (v *weatherView) errorPage() widget.Widget {
	page := widgets.EmptyState(widget.TextFace{Font: v.font, Px: v.px}, symbolic.Info, shelllocale.T("dropdown-weather-error-title"), "")
	page.AddClass("error-weather")
	v.errorText = v.label("", styling.Body, "error-text")
	v.errorText.AddClass(css.DimLabel)
	v.errorText.SetAlignment(render.AlignCenter)
	v.errorText.SetWrap(true)
	retry := dropdownButton(widget.NewLabel(widget.TextFace{Font: v.font, Px: v.px}, shelllocale.T("dropdown-weather-retry"), 0), v.svc.Refresh, "weather-retry-btn", css.Outline)
	child := widget.NewBox(widget.Column, widget.Current().Spacing, 0)
	child.Append(v.errorText, false)
	child.AppendAligned(retry, false, widget.AlignCenter)
	page.SetChild(child)
	return vcentered(widget.NewBox(widget.Column, 0, 0), page)
}

// weatherSection is a section of the loaded page, built from what it
// shows and kept while that stays as it is.
type weatherSection[T any] struct {
	shownRead[T]
	root widget.Widget
}

func newWeatherSection[T any](build func(T) widget.Widget) *weatherSection[T] {
	s := &weatherSection[T]{}
	s.apply = func(v T) { s.root = build(v) }
	return s
}

// of is the section showing v.
func (s *weatherSection[T]) of(v T) widget.Widget {
	s.follow(v)
	return s.root
}

// refresh shows the status's page and the loaded sections of the latest
// data. Every
// refetch crossfades to the loading page, after a success too; the
// loaded page keeps its last render until the new data lands, and a
// failed refetch over held data shows it under the stale alert.
func (v *weatherView) refresh() {
	if v.svc == nil {
		// No service: nothing to read (the builders sweep must not
		// panic).
		return
	}
	st := v.svc.Status()
	w := v.svc.Weather()
	v.errorText.SetText(weatherErrorText(st))
	v.pages.Show(weatherPage(st, w))
	if w == nil {
		return
	}
	cfg := v.ctx.Config.Weather
	units := weatherUnitsIn(v.ctx)
	clock := clockTimesFor(cfg.TimeFormat.TwelveHour(v.ctx.Region.TwelveHour))
	var sections []widget.Widget
	if weatherStale(st, w) {
		sections = append(sections, v.stale.of(weatherErrorText(st)))
	}
	sections = append(sections,
		v.now.of(weatherNowOf(w, units)),
		v.stats.of(weatherStats(w, units)),
		v.hours.of(weatherHours(w, units, clock)),
		v.days.of(weatherDays(w, units, v.ctx.Clock.Now())),
		v.sun.of(weatherSunOf(w, clock)))
	v.updated.SetText(weatherUpdatedAgo(w.UpdatedAt, v.ctx.Clock.Now()))
	v.loaded.SetChildren(sections...)
}

func (v *weatherView) staleAlert(reason string) widget.Widget {
	a := widget.NewAlert(v.font, shelllocale.T("dropdown-weather-stale-title"), reason)
	a.SetIcon(widget.NewThemeIcon(symbolic.Info, itemIconPx))
	a.AddClass("weather-stale-alert")
	return a
}

// condIcon is a condition's glyph at scale times the text size,
// colored by its condition class.
func (v *weatherView) condIcon(c weather.Condition, isDay bool, scale float64) *widget.Icon {
	look := weatherLookOf(c)
	return v.icon(look.glyph(isDay), scale, "weather-cond", look.tint)
}

// weatherNow is what the header shows of the current weather.
type weatherNow struct {
	condition               weather.Condition
	isDay                   bool
	temperature, sign, city string
}

func weatherNowOf(w *weather.Weather, units weatherUnits) weatherNow {
	c := w.Current
	return weatherNow{
		condition: c.Condition, isDay: c.IsDay,
		temperature: units.temperature(c.Temperature), sign: units.degreeSign,
		city: weatherLocationDisplay(w.Location),
	}
}

// currentHeader is the condition icon, the
// temperature in the display size over the condition, and the place
// and the data's age on the right.
func (v *weatherView) currentHeader(c weatherNow) widget.Widget {
	th := widget.Current()
	row := widget.NewBox(widget.Row, 2*th.Spacing, 0)
	row.AddClass("weather-header")
	row.AppendAligned(v.condIcon(c.condition, c.isDay, 3), false, widget.AlignCenter)
	temps := widget.NewBox(widget.Column, 0, 0)
	temp := widget.NewBox(widget.Row, th.Spacing/4, 0)
	temp.AppendAligned(v.label(c.temperature, styling.Display, "weather-temp"), false, widget.AlignBaseline)
	unit := v.label(c.sign, styling.Body, "weather-temp-unit")
	unit.AddClass(css.DimLabel)
	temp.AppendAligned(unit, false, widget.AlignBaseline)
	temps.Append(temp, false)
	cond := v.label(weatherConditionLabel(c.condition), styling.Body, "weather-condition")
	cond.AddClass(css.DimLabel)
	temps.Append(cond, false)
	row.AppendAligned(temps, false, widget.AlignCenter)
	// The place takes the free width; its right-aligned labels sit
	// mid-height.
	place := widget.NewBox(widget.Column, 0, 0)
	place.AddClass("weather-location")
	city := v.label(c.city, styling.Body, "weather-city")
	city.AddClass(css.Heading)
	city.SetEllipsize(widget.EllipsizeEnd)
	city.SetAlignment(render.AlignEnd)
	place.Append(city, false)
	v.updated = v.label("", styling.Body, "weather-updated")
	v.updated.AddClass(css.Caption, css.DimLabel)
	v.updated.SetAlignment(render.AlignEnd)
	place.Append(v.updated, false)
	row.AppendAligned(place, true, widget.AlignCenter)
	return row
}

// tileRow is a card around a homogeneous row (carrying class) of equal
// cells: the stats and the hourly forecast.
func tileRow(class string, cells ...widget.Widget) widget.Widget {
	row := widget.NewBox(widget.Row, 0, widget.Current().Padding)
	row.AddClass(class)
	row.SetHomogeneous(true)
	for _, c := range cells {
		row.Append(c, true)
	}
	card := widget.NewBox(widget.Column, 0, 0)
	card.AddClass(css.Card)
	card.Append(row, false)
	return card
}

// tile is one tileRow cell: its parts stacked the theme's half
// spacing apart and centered, the labels centering their text.
func tile(class string, parts ...widget.Widget) *widget.Box {
	th := widget.Current()
	cell := widget.NewBox(widget.Column, th.Spacing/2, th.Padding)
	cell.AddClass(class)
	for _, p := range parts {
		if l, ok := p.(*widget.Label); ok {
			l.SetAlignment(render.AlignCenter)
		}
		cell.AppendAligned(p, false, widget.AlignCenter)
	}
	return cell
}

type weatherStat struct{ icon, value, label, class string }

// weatherStats are humidity, wind, UV, and today's rain chance.
func weatherStats(w *weather.Weather, units weatherUnits) []weatherStat {
	rain := "--"
	if len(w.Daily) > 0 {
		rain = strconv.Itoa(int(w.Daily[0].RainChance)) + "%"
	}
	return []weatherStat{
		{symbolic.Droplets, strconv.Itoa(int(w.Current.Humidity)) + "%", "dropdown-weather-humidity", "humidity"},
		{symbolic.Wind, units.windSpeed(w.Current.WindSpeed), "dropdown-weather-wind", "wind"},
		{symbolic.Sun, strconv.Itoa(int(w.Current.UVIndex)), "dropdown-weather-uv", "uv"},
		{symbolic.CloudRain, rain, "dropdown-weather-rain", "rain"},
	}
}

func (v *weatherView) statsGrid(stats []weatherStat) widget.Widget {
	cells := make([]widget.Widget, 0, len(stats))
	for _, s := range stats {
		value := v.label(s.value, styling.Body, "weather-stat-value")
		value.AddClass(css.Heading)
		name := v.label(shelllocale.T(s.label), styling.Body, "weather-stat-label")
		name.AddClass(css.Caption, css.DimLabel)
		cells = append(cells, tile("weather-stat", v.icon(s.icon, 1.3, "weather-stat-icon", s.class), value, name))
	}
	return tileRow("weather-stats", cells...)
}

type weatherHour struct {
	when, temperature string
	condition         weather.Condition
	isDay             bool
}

// weatherHours is "Now" then the next four hours.
func weatherHours(w *weather.Weather, units weatherUnits, clock clockTimes) []weatherHour {
	hours := make([]weatherHour, min(len(w.Hourly), weatherHourlyItems))
	for i, h := range w.Hourly[:len(hours)] {
		when := shelllocale.T("dropdown-weather-now")
		if i > 0 {
			when = weatherHourLabel(h.Time, clock, shelllocale.ClockNames())
		}
		hours[i] = weatherHour{when: when, temperature: units.temperature(h.Temperature), condition: h.Condition, isDay: h.IsDay}
	}
	return hours
}

func (v *weatherView) hourly(hours []weatherHour) widget.Widget {
	cells := make([]widget.Widget, 0, len(hours))
	for _, h := range hours {
		at := v.label(h.when, styling.Body, "hourly-time")
		at.AddClass(css.Caption, css.DimLabel)
		temp := v.label(h.temperature, styling.Body, "hourly-temp")
		temp.AddClass(css.Heading)
		cells = append(cells, tile("hourly-item", at, v.condIcon(h.condition, h.isDay, 1.4), temp))
	}
	return dropdownSection(sectionLabel(v.font, shelllocale.T("dropdown-weather-hourly")), tileRow("hourly-forecast", cells...))
}

// weatherDay is a day and where its span sits on the week's range.
type weatherDay struct {
	name, high, low   string
	condition         weather.Condition
	isToday           bool
	leftPct, widthPct float32
}

func weatherDays(w *weather.Weather, units weatherUnits, now time.Time) []weatherDay {
	forecast := w.Daily[:min(len(w.Daily), weatherDailyDays)]
	lo, hi := weatherTempRange(forecast)
	today := now.In(w.Zone)
	days := make([]weatherDay, len(forecast))
	for i, d := range forecast {
		day := weatherDay{
			name: weatherDayLabel(d.Date), high: units.temperature(d.TempHigh), low: units.temperature(d.TempLow),
			condition: d.Condition,
			isToday:   d.Date.Year() == today.Year() && d.Date.YearDay() == today.YearDay(),
		}
		if day.isToday {
			day.name = shelllocale.T("dropdown-weather-today")
		}
		day.leftPct, day.widthPct = weatherBarOffsets(d.TempLow.Celsius(), d.TempHigh.Celsius(), lo, hi)
		days[i] = day
	}
	return days
}

// daily: five days in an item card, each day an Item
// (its condition icon, the day over the condition) with its span on
// the week's temperature range and its high and low. The span is a
// .daily-bar track with a .daily-bar-fill the stylesheet paints; the
// fill's offset and width are per-day geometry.
func (v *weatherView) daily(days []weatherDay) widget.Widget {
	card, list := itemCard()
	card.AddClass("daily-forecast")
	barPx := int(math.Round(weatherBarWidthRem * float64(v.ctx.Config.Styling.Scale) * styling.RemBase))
	for _, d := range days {
		row := widget.NewItem(v.font, d.name, weatherConditionLabel(d.condition))
		row.SetSmall(true)
		row.SetEllipsize(true)
		row.AddClass("daily-item")
		setClass(row, "today", d.isToday)
		row.SetMedia(v.condIcon(d.condition, true, 1.2), widget.MediaBare)
		leftPx := int(d.leftPct / 100 * float32(barPx))
		fillPx := min(int(max(d.widthPct/100*float32(barPx), 3)), barPx-leftPx)
		bar := widget.NewBox(widget.Row, 0, 0)
		bar.AddClass("daily-bar")
		bar.SetSizeRequest(barPx, weatherBarPx)
		fill := widget.NewBox(widget.Row, 0, 0)
		fill.AddClass("daily-bar-fill")
		fill.SetMargin(render.Insets{Left: leftPx})
		fill.SetSizeRequest(fillPx, weatherBarPx)
		bar.Append(fill, false)
		row.AddAction(bar)
		high := v.label(d.high, styling.Body, "daily-high")
		high.AddClass(css.Heading, css.Numeric)
		low := v.label(d.low, styling.Body, "daily-low")
		low.AddClass(css.DimLabel, css.Numeric)
		row.AddAction(high)
		row.AddAction(low)
		list.Append(row)
	}
	return dropdownSection(sectionLabel(v.font, shelllocale.T("dropdown-weather-daily")), card)
}

// weatherBarPx is the temperature span bar's thickness.
const weatherBarPx = 4

type weatherSun struct{ sunrise, sunset string }

func weatherSunOf(w *weather.Weather, clock clockTimes) weatherSun {
	names := shelllocale.ClockNames()
	return weatherSun{sunrise: weatherSunTime(w.Astronomy.Sunrise, clock, names), sunset: weatherSunTime(w.Astronomy.Sunset, clock, names)}
}

// sunTimes: today's sunrise and sunset, two tiles.
func (v *weatherView) sunTimes(sun weatherSun) widget.Widget {
	var cells []widget.Widget
	for _, s := range []struct {
		icon, label, class, at string
	}{
		{symbolic.Sunrise, "dropdown-weather-sunrise", "sunrise", sun.sunrise},
		{symbolic.Sunset, "dropdown-weather-sunset", "sunset", sun.sunset},
	} {
		at := v.label(s.at, styling.Body, "sun-value")
		at.AddClass(css.Heading)
		name := v.label(shelllocale.T(s.label), styling.Body, "sun-label")
		name.AddClass(css.Caption, css.DimLabel)
		cells = append(cells, tile("sun-time", v.icon(s.icon, 1.4, "sun-icon", s.class), at, name))
	}
	return tileRow("sun-times", cells...)
}

// follow keeps the view current while open: with the service, and the
// data's age every minute.
func (v *weatherView) follow(life context.Context) {
	if v.svc == nil {
		v.refresh()
		return
	}
	changes, unsubscribe := v.svc.Subscribe()
	v.refresh()
	if v.ctx.App == nil {
		context.AfterFunc(life, unsubscribe)
		return
	}
	v.ctx.Go(func() {
		defer unsubscribe()
		ticker := time.NewTicker(weatherUpdatedEvery)
		defer ticker.Stop()
		for {
			select {
			case <-life.Done():
				return
			case <-changes:
			case <-ticker.C:
			}
			v.ctx.Invoke(v.refresh)
		}
	})
}
