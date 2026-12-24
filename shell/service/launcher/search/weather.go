package search

import (
	"context"
	"errors"
	"time"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/shell/service/launcher"
)

// Forecast is a place's weather as the Weather answer shows it: the
// place, its conditions in a line, their icon, and the facts the preview
// pane lists.
type Forecast struct {
	Place, Summary, Icon string
	Facts                []launcher.PreviewFact
}

// Forecasts asks the weather module's provider for the weather of the
// place named, or the configured location for "". A name no place has is
// ErrPlaceUnknown.
type Forecasts interface {
	Forecast(ctx context.Context, place string) (Forecast, error)
}

// ErrPlaceUnknown is a place the weather provider knows no place by.
var ErrPlaceUnknown = errors.New("no place of that name")

// WeatherDeps is what the Weather answer asks through: Forecasts, and
// After, which waits Settle or until ctx ends, reporting whether Settle
// passed: how long the query rests before the provider is asked.
type WeatherDeps struct {
	Forecasts Forecasts
	Settle    time.Duration
	After     func(ctx context.Context, d time.Duration) bool
}

// WeatherSettle is how long a weather query rests before the provider
// is asked: typing a place's name asks nothing.
const WeatherSettle = 600 * time.Millisecond

// weatherWord leads a weather query.
const weatherWord = "weather "

// weatherIconName leads a weather row before its conditions are known.
const weatherIconName = symbolic.CloudSun

var iconWeather launcher.Icon = launcher.IconName(weatherIconName)

// WeatherAnswer answers `weather`, and `weather berlin`, from the
// weather module's provider. The provider is asked only once the query
// has rested, or on Enter: until then the row says what Enter shows.
// Any other query asks nothing.
type WeatherAnswer struct{ d WeatherDeps }

// NewWeather answers through d.
func NewWeather(d WeatherDeps) *WeatherAnswer { return &WeatherAnswer{d: d} }

// Spec implements Provider.
func (*WeatherAnswer) Spec() Spec {
	return Spec{Section: SectionAnswer, MinQuery: len(weatherWord) - 1}
}

func (*WeatherAnswer) prefixes() []string { return []string{"weather"} }

// Asks implements Selective.
func (*WeatherAnswer) Asks(query string) bool {
	_, ok := typedArg(query, weatherWord)
	return ok
}

// weatherAsk is the waiting row's data: the place asked for, "" for the
// configured location.
type weatherAsk struct{ place string }

// Query implements Querier: the waiting row at once, the forecast once
// the query rested. A place no one knows says so; a provider that cannot
// be asked shows no row, said in the log.
func (w *WeatherAnswer) Query(ctx context.Context, query string, publish func([]Entry)) {
	place, ok := typedArg(query, weatherWord)
	if !ok {
		return
	}
	publish([]Entry{waitingEntry(place)})
	if !w.d.After(ctx, w.d.Settle) {
		return
	}
	f, err := w.d.Forecasts.Forecast(ctx, place)
	switch {
	case ctx.Err() != nil:
		return
	case errors.Is(err, ErrPlaceUnknown):
		publish([]Entry{unknownPlaceEntry(place)})
	case err != nil:
		logRead(ctx, "the weather", err)
		publish(nil)
	default:
		publish([]Entry{forecastEntry(f)})
	}
}

// waitingEntry is the row for place before its weather is asked for.
func waitingEntry(place string) Entry {
	title := shelllocale.T("launcher-weather-here")
	if place != "" {
		title = shelllocale.T("launcher-weather-at", i18n.Str("place", place))
	}
	return Entry{ID: "weather", Title: title, Subtitle: shelllocale.T("launcher-weather-waiting"), Icon: iconWeather, Data: weatherAsk{place: place}}
}

// unknownPlaceEntry says no place is called place.
func unknownPlaceEntry(place string) Entry {
	return Entry{ID: "weather", Title: shelllocale.T("launcher-weather-unknown-place", i18n.Str("place", place)), Icon: iconWeather}
}

// forecastEntry is f's row, its facts in the preview pane.
func forecastEntry(f Forecast) Entry {
	return Entry{
		ID: "weather", Title: f.Summary, Subtitle: f.Place, Icon: launcher.IconName(f.Icon),
		LargeType: largeType(f.Summary), Preview: launcher.Preview{Facts: f.Facts}, Data: f,
	}
}

// Actions implements Provider: on the waiting row Show Weather, which
// asks at once; on a forecast Copy.
func (w *WeatherAnswer) Actions(e Entry) []Action {
	switch d := e.Data.(type) {
	case weatherAsk:
		title := shelllocale.T("launcher-action-show-weather")
		return []Action{{Title: title, Icon: weatherIconName, Run: func(ctx context.Context) Outcome {
			f, err := w.d.Forecasts.Forecast(ctx, d.place)
			if errors.Is(err, ErrPlaceUnknown) {
				return Failed{Summary: shelllocale.T("launcher-weather-unknown-place", i18n.Str("place", d.place)), Err: err}
			}
			if err != nil {
				return failed(title, err)
			}
			return Push{Level: &Level{Title: f.Place, Providers: []Provider{&forecastLevel{entry: forecastEntry(f)}}}}
		}}}
	case Forecast:
		return forecastActions(d)
	}
	return nil
}

// forecastActions are a forecast's: Copy, the place and its weather.
func forecastActions(f Forecast) []Action {
	return []Action{copyAction(shelllocale.T("launcher-action-copy"), f.Place+": "+f.Summary)}
}

// forecastLevel is the forecast Show Weather fetched, with Copy.
type forecastLevel struct{ entry Entry }

func (*forecastLevel) Spec() Spec { return Spec{Section: SectionNone} }

func (*forecastLevel) Immediate() {}

func (l *forecastLevel) Load(_ context.Context, publish func([]Entry)) { publish([]Entry{l.entry}) }

func (*forecastLevel) Actions(e Entry) []Action {
	f, ok := e.Data.(Forecast)
	if !ok {
		return nil
	}
	return forecastActions(f)
}
