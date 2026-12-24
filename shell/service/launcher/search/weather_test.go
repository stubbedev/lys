package search

import (
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/shell/service/launcher"
)

// fakeForecasts answers every place but Atlantis, counting the places
// asked for.
type fakeForecasts struct {
	mu    sync.Mutex
	asked []string
	err   error
}

func (f *fakeForecasts) Forecast(_ context.Context, place string) (Forecast, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.asked = append(f.asked, place)
	if f.err != nil {
		return Forecast{}, f.err
	}
	if place == "atlantis" {
		return Forecast{}, fmt.Errorf("weather in %q: %w", place, ErrPlaceUnknown)
	}
	name := place
	if name == "" {
		name = "Home"
	}
	return Forecast{Place: name, Summary: "12°C, Rain", Icon: symbolic.CloudRain, Facts: []launcher.PreviewFact{{Label: "Humidity", Value: "80%"}}}, nil
}

func (f *fakeForecasts) places() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.asked)
}

// rests is an After that lets the query rest only when told to.
type rests struct{ rested chan struct{} }

func (r rests) after(ctx context.Context, _ time.Duration) bool {
	select {
	case <-r.rested:
		return true
	case <-ctx.Done():
		return false
	}
}

func weatherOver(f Forecasts) (*WeatherAnswer, rests) {
	r := rests{rested: make(chan struct{})}
	return NewWeather(WeatherDeps{Forecasts: f, Settle: WeatherSettle, After: r.after}), r
}

func TestTheWeatherIsAskedOnlyOnceTheQueryRests(t *testing.T) {
	f := &fakeForecasts{}
	w, r := weatherOver(f)
	s := &sink{}
	e := start(t, s, nil, w)
	e.SetQuery("weather ber", 1)
	until(t, s, "#"+SectionAnswer.Title(), shelllocale.T("launcher-weather-at", i18n.Str("place", "ber")))
	e.SetQuery("weather berlin", 2)
	until(t, s, "#"+SectionAnswer.Title(), shelllocale.T("launcher-weather-at", i18n.Str("place", "berlin")))
	if asked := f.places(); len(asked) != 0 {
		t.Fatalf("asked %q before the query rested", asked)
	}
	close(r.rested)
	until(t, s, "#"+SectionAnswer.Title(), "12°C, Rain")
	if asked := f.places(); !slices.Equal(asked, []string{"berlin"}) {
		t.Errorf("asked %q", asked)
	}
	row := rowTitled(t, s.last(), "12°C, Rain").Entry
	if row.Subtitle != "berlin" || len(row.Preview.Facts) != 1 {
		t.Errorf("forecast row %+v", row)
	}
}

func TestAnyOtherQueryAsksForNoWeather(t *testing.T) {
	w, _ := weatherOver(&fakeForecasts{})
	for _, q := range []string{"weath", "weatherman", "the weather", "w", ""} {
		if w.Asks(q) {
			t.Errorf("%q asks for the weather", q)
		}
	}
	for _, q := range []string{"weather", "Weather Berlin", " weather  oslo "} {
		if !w.Asks(q) {
			t.Errorf("%q asks for no weather", q)
		}
	}
}

func TestEnterShowsTheWeatherAtOnce(t *testing.T) {
	f := &fakeForecasts{}
	w, _ := weatherOver(f)
	var rows []Entry
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	w.Query(ctx, "weather", func(e []Entry) { rows = e })
	if len(rows) != 1 || rows[0].Title != shelllocale.T("launcher-weather-here") {
		t.Fatalf("waiting rows %+v", rows)
	}
	if asked := f.places(); len(asked) != 0 {
		t.Fatalf("a query overtaken before it rested asked %q", asked)
	}
	push, ok := w.Actions(rows[0])[0].Run(context.Background()).(Push)
	if !ok || push.Level.Title != "Home" {
		t.Fatalf("Show Weather: %#v", push)
	}
	s := &sink{}
	startLevel(t, s, push.Level, nil)
	until(t, s, "12°C, Rain")
	if o, ok := w.Actions(*rowTitled(t, s.last(), "12°C, Rain").Entry)[0].Run(context.Background()).(Copy); !ok || o.Text != "Home: 12°C, Rain" {
		t.Errorf("copy %#v", o)
	}
}

func TestAPlaceNoOneKnowsSaysSo(t *testing.T) {
	w, r := weatherOver(&fakeForecasts{})
	close(r.rested)
	var rows []Entry
	w.Query(context.Background(), "weather atlantis", func(e []Entry) { rows = e })
	if len(rows) != 1 || rows[0].Title != shelllocale.T("launcher-weather-unknown-place", i18n.Str("place", "atlantis")) {
		t.Errorf("rows %+v", rows)
	}
	o, ok := w.Actions(waitingEntry("atlantis"))[0].Run(context.Background()).(Failed)
	if !ok || !errors.Is(o.Err, ErrPlaceUnknown) {
		t.Errorf("Enter on an unknown place: %#v", o)
	}
}

func TestAProviderThatCannotBeAskedShowsNoWeather(t *testing.T) {
	w, r := weatherOver(&fakeForecasts{err: errors.New("Cannot reach the weather service.")})
	close(r.rested)
	var rows []Entry
	calls := 0
	w.Query(context.Background(), "weather", func(e []Entry) { rows, calls = e, calls+1 })
	if calls != 2 || len(rows) != 0 {
		t.Errorf("after %d publishes rows %+v, want the waiting row taken back", calls, rows)
	}
}

func TestTheWeatherAnswerFollowsTheConfigAndItsProvider(t *testing.T) {
	cfg := config.DefaultsLauncher().Search
	cfg.Providers = []config.LauncherSearchProvider{config.SearchWeather}
	w := WeatherDeps{Forecasts: &fakeForecasts{}, After: Wait}
	if got := len(NewRoot(cfg, config.DefaultsPower(), Deps{Getenv: os.Getenv, Now: time.Now, Weather: w}, t.TempDir()).Providers); got != 1 {
		t.Errorf("providers %d with a provider", got)
	}
	if got := len(NewRoot(cfg, config.DefaultsPower(), Deps{Getenv: os.Getenv, Now: time.Now}, t.TempDir()).Providers); got != 0 {
		t.Errorf("providers %d without one", got)
	}
}
