package bar

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/geo"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/shell/service/launcher/search"
	"github.com/stubbedev/lys/shell/service/weather"
)

// fakeWeatherSource knows Berlin, fetching any place it is asked for;
// what it was asked is kept.
type fakeWeatherSource struct {
	asked    []string
	fetchErr error
}

func (f *fakeWeatherSource) Geocode(_ context.Context, name, language string) (geo.Place, error) {
	f.asked = append(f.asked, "geocode "+name+" "+language)
	if name != "berlin" {
		return geo.Place{}, weather.ErrPlaceNotFound
	}
	at, _ := geo.NewCoordinates(52.52, 13.41)
	return geo.NewPlace("Berlin, Deutschland", at), nil
}

func (f *fakeWeatherSource) Fetch(_ context.Context, s weather.Settings, _ time.Time) (*weather.Weather, error) {
	f.asked = append(f.asked, "fetch "+s.Location.Name())
	if f.fetchErr != nil {
		return nil, f.fetchErr
	}
	return weatherAt(s.Location), nil
}

func weatherAt(place geo.Place) *weather.Weather {
	return &weather.Weather{
		Location: place,
		Current:  weather.Current{Temperature: 12, FeelsLike: 10, Condition: weather.CondRain, Humidity: 80, WindSpeed: 20, IsDay: true},
		Daily: []weather.Daily{
			{Date: time.Date(2026, 12, 14, 0, 0, 0, 0, time.UTC), TempHigh: 13, TempLow: 5, Condition: weather.CondRain},
			{Date: time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC), TempHigh: 9, TempLow: 2, Condition: weather.CondClear},
		},
	}
}

func forecastsOver(src *fakeWeatherSource, cached *weather.Weather) launcherForecasts {
	at, _ := geo.NewCoordinates(55.68, 12.57)
	home := geo.NewPlace("Copenhagen", at)
	return launcherForecasts{
		source: src, settings: func() weather.Settings { return weather.Settings{Location: home} },
		cached: func() *weather.Weather { return cached }, units: weatherUnitsOf(config.TemperatureUnitMetric), language: "de", now: time.Now,
	}
}

func TestTheConfiguredPlacesWeatherIsTheModulesWhenItHasIt(t *testing.T) {
	src := &fakeWeatherSource{}
	at, _ := geo.NewCoordinates(55.68, 12.57)
	f, err := forecastsOver(src, weatherAt(geo.NewPlace("Copenhagen", at))).Forecast(context.Background(), "")
	if err != nil || f.Place != "Copenhagen" || len(src.asked) != 0 {
		t.Fatalf("forecast %+v, %v, asked %q", f, err, src.asked)
	}
	want := shelllocale.T("launcher-weather-summary", i18n.Str("temp", "12°C"), i18n.Str("condition", shelllocale.T("weather-rain")))
	if f.Summary != want || f.Icon != symbolic.CloudRain {
		t.Errorf("summary %q icon %q, want %q", f.Summary, f.Icon, want)
	}
	if len(f.Facts) != 6 || f.Facts[4].Label != shelllocale.T("dropdown-weather-today") || f.Facts[5].Label != shelllocale.Desktop().Weekday(time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC)) {
		t.Errorf("facts %+v", f.Facts)
	}
	if _, err := forecastsOver(src, nil).Forecast(context.Background(), ""); err != nil || !slices.Equal(src.asked, []string{"fetch Copenhagen"}) {
		t.Errorf("without the module's weather: %v, asked %q", err, src.asked)
	}
}

func TestAnotherPlaceIsFoundByNameInTheSessionsLanguage(t *testing.T) {
	src := &fakeWeatherSource{}
	f, err := forecastsOver(src, nil).Forecast(context.Background(), "berlin")
	if err != nil || f.Place != "Berlin, Deutschland" || !slices.Equal(src.asked, []string{"geocode berlin de", "fetch Berlin, Deutschland"}) {
		t.Errorf("forecast %+v, %v, asked %q", f, err, src.asked)
	}
	if _, err := forecastsOver(src, nil).Forecast(context.Background(), "atlantis"); !errors.Is(err, search.ErrPlaceUnknown) {
		t.Errorf("an unknown place: %v", err)
	}
	src.fetchErr = errors.New("HTTP request to open-meteo failed")
	if _, err := forecastsOver(src, nil).Forecast(context.Background(), "berlin"); !errors.Is(err, src.fetchErr) || errors.Is(err, search.ErrPlaceUnknown) {
		t.Errorf("a failed fetch: %v", err)
	}
}
