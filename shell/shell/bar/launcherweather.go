package bar

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/stubbedev/lys/desktop/geo"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	engine "github.com/stubbedev/lys/shell/service/launcher"
	"github.com/stubbedev/lys/shell/service/launcher/search"
	"github.com/stubbedev/lys/shell/service/weather"
)

// forecastDays is how many days after today the Weather answer lists.
const forecastDays = 3

// weatherSource is where the Weather answer's forecasts come from
// (*weather.Providers): a place found by name, in a language, and its
// weather.
type weatherSource interface {
	Geocode(ctx context.Context, name, language string) (geo.Place, error)
	Fetch(ctx context.Context, s weather.Settings, now time.Time) (*weather.Weather, error)
}

// launcherForecasts asks the weather module's provider as the module is
// configured: the configured location as the module last fetched it,
// else fetched; another place found by its name first, in the session's
// language; each shown in the module's units.
type launcherForecasts struct {
	source   weatherSource
	settings func() weather.Settings
	cached   func() *weather.Weather
	units    weatherUnits
	language string
	now      func() time.Time
}

// Forecast implements search.Forecasts.
func (l launcherForecasts) Forecast(ctx context.Context, place string) (search.Forecast, error) {
	s := l.settings()
	if place == "" {
		if w := l.cached(); w != nil {
			return forecastOf(w, l.units), nil
		}
	} else {
		at, err := l.source.Geocode(ctx, place, l.language)
		if errors.Is(err, weather.ErrPlaceNotFound) {
			return search.Forecast{}, fmt.Errorf("weather in %q: %w", place, errors.Join(search.ErrPlaceUnknown, err))
		}
		if err != nil {
			return search.Forecast{}, fmt.Errorf("find %q: %w", place, err)
		}
		s.Location = at
	}
	w, err := l.source.Fetch(ctx, s, l.now())
	if err != nil {
		return search.Forecast{}, fmt.Errorf("weather in %q: %w", s.Location.Name(), err)
	}
	return forecastOf(w, l.units), nil
}

// forecastOf is w as the Weather answer shows it in units: the
// conditions now, their details, and the days ahead.
func forecastOf(w *weather.Weather, units weatherUnits) search.Forecast {
	c := w.Current
	degrees := func(t weather.Temperature) string { return units.temperature(t) + units.degreeSign }
	fact := func(key, value string) engine.PreviewFact {
		return engine.PreviewFact{Label: shelllocale.T(key), Value: value}
	}
	facts := []engine.PreviewFact{
		fact("launcher-weather-feels-like", degrees(c.FeelsLike)),
		fact("dropdown-weather-humidity", strconv.Itoa(int(c.Humidity))+"%"),
		fact("dropdown-weather-wind", units.windSpeed(c.WindSpeed)+" "+c.WindDirection.Cardinal()),
		fact("dropdown-weather-uv", strconv.Itoa(int(c.UVIndex))),
	}
	loader := shelllocale.Desktop()
	for i, d := range w.Daily[:min(len(w.Daily), forecastDays+1)] {
		label := shelllocale.T("dropdown-weather-today")
		if i > 0 {
			label = loader.Weekday(d.Date)
		}
		facts = append(facts, engine.PreviewFact{Label: label, Value: shelllocale.T("launcher-weather-day",
			i18n.Str("high", degrees(d.TempHigh)), i18n.Str("low", degrees(d.TempLow)), i18n.Str("condition", weatherConditionLabel(d.Condition)))})
	}
	return search.Forecast{
		Place:   w.Location.Name(),
		Summary: shelllocale.T("launcher-weather-summary", i18n.Str("temp", degrees(c.Temperature)), i18n.Str("condition", weatherConditionLabel(c.Condition))),
		Icon:    weatherLookOf(c.Condition).glyph(c.IsDay),
		Facts:   facts,
	}
}
