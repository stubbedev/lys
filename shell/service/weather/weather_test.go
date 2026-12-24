package weather

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/geo"
	"github.com/stubbedev/lys/desktop/service/powerprofiles"
	"github.com/stubbedev/lys/lib/waittest"
)

func TestFromWmoCodePinsTheEdges(t *testing.T) {
	for _, tc := range []struct {
		code uint8
		want Condition
	}{
		{0, CondClear},
		{1, CondPartlyCloudy},
		{2, CondPartlyCloudy},
		{3, CondOvercast},
		{45, CondFog},
		{48, CondFog},
		{51, CondDrizzle},
		{56, CondSleet},
		{61, CondLightRain},
		{63, CondRain},
		{65, CondHeavyRain},
		{66, CondSleet},
		{71, CondLightSnow},
		{73, CondSnow},
		{75, CondHeavySnow},
		{77, CondSnow},
		{80, CondRain},
		{85, CondSnow},
		{95, CondThunderstorm},
		{99, CondThunderstorm},
		{42, CondUnknown},
	} {
		if got := FromWmoCode(tc.code); got != tc.want {
			t.Errorf("wmo %d = %v, want %v", tc.code, got, tc.want)
		}
	}
}

func TestCardinalBuckets(t *testing.T) {
	for _, tc := range []struct {
		deg  uint16
		want string
	}{
		{0, "N"},
		{22, "N"},
		{359, "N"},
		{23, "NE"},
		{67, "NE"},
		{68, "E"},
		{112, "E"},
		{113, "SE"},
		{157, "SE"},
		{158, "S"},
		{202, "S"},
		{203, "SW"},
		{247, "SW"},
		{248, "W"},
		{292, "W"},
		{293, "NW"},
		{337, "NW"},
	} {
		if got := WindDirection(tc.deg).Cardinal(); got != tc.want {
			t.Errorf("cardinal(%d) = %q, want %q", tc.deg, got, tc.want)
		}
	}
}

// The stamps are the location's wall times: the hour in progress is
// judged in its zone, whatever the viewer's.
func TestCurrentHourIndexIsTheHourInProgress(t *testing.T) {
	now := time.Date(2026, 10, 1, 14, 30, 0, 0, time.UTC)
	times := []string{"2026-10-01T12:00", "2026-10-01T13:00", "2026-10-01T14:00", "2026-10-01T15:00"}
	if got := currentHourIndex(times, now, time.UTC); got != 2 {
		t.Errorf("index = %d, want 2 (14:00 is in progress)", got)
	}
	// A forecast entirely in the past falls back to 0.
	if got := currentHourIndex(times[:2], now, time.UTC); got != 0 {
		t.Errorf("stale forecast index = %d, want the fallback 0", got)
	}
	// Two hours east of UTC, 14:30 UTC is 16:30 there: past every stamp.
	if got := currentHourIndex(times, now, time.FixedZone("UTC+2", 2*3600)); got != 0 {
		t.Errorf("east index = %d, want the stale fallback", got)
	}
	// Seven hours west, 14:30 UTC is 07:30 there: before the first stamp.
	if got := currentHourIndex(times, now, time.FixedZone("UTC-7", -7*3600)); got != 0 {
		t.Errorf("west index = %d, want 0 (no stamp has started)", got)
	}
}

func openMeteoFixture(offset int, hours ...string) string {
	n := len(hours)
	arr := func(v float64) string {
		parts := make([]string, n)
		for i := range parts {
			parts[i] = fmt.Sprint(v)
		}
		return "[" + strings.Join(parts, ",") + "]"
	}
	quoted := make([]string, n)
	for i, h := range hours {
		quoted[i] = `"` + h + `"`
	}
	return fmt.Sprintf(`{"timezone":"Fixture","utc_offset_seconds":%d,`, offset) + `"hourly":{"time":[` + strings.Join(quoted, ",") + `],` +
		`"temperature_2m":` + arr(21.5) + `,"relative_humidity_2m":` + arr(60) + `,"apparent_temperature":` + arr(20) +
		`,"precipitation_probability":` + arr(30) + `,"precipitation":` + arr(0.2) + `,"weather_code":` + arr(61) +
		`,"cloud_cover":` + arr(140) + `,"pressure_msl":` + arr(1013) + `,"visibility":` + arr(24000) +
		`,"wind_speed_10m":` + arr(12) + `,"wind_direction_10m":` + arr(370) + `,"wind_gusts_10m":` + arr(-3) +
		`,"dew_point_2m":` + arr(9) + `,"uv_index":` + arr(20) + `,"is_day":` + arr(1) + `},` +
		`"daily":{"time":["2026-10-01"],"weather_code":[3],"temperature_2m_max":[24],"temperature_2m_min":[12],` +
		`"relative_humidity_2m_mean":[55],"sunrise":["2026-10-01T07:12"],"sunset":["2026-10-01T18:45"],"uv_index_max":[4],` +
		`"precipitation_sum":[1.5],"precipitation_probability_max":[40],"wind_speed_10m_max":[20]}}`
}

func serveJSON(t *testing.T, status int, body string, seen *atomic.Value) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if seen != nil {
			seen.Store(r.URL.String())
		}
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	return srv.URL
}

func mustCoordinates(t *testing.T, latitude, longitude float64) geo.Coordinates {
	t.Helper()
	at, err := geo.NewCoordinates(latitude, longitude)
	if err != nil {
		t.Fatal(err)
	}
	return at
}

func testPlace(t *testing.T, name string) geo.Place {
	t.Helper()
	return geo.NewPlace(name, mustCoordinates(t, 52.52, 13.405))
}

func TestOpenMeteoParsesAndClampsTheReadings(t *testing.T) {
	now := time.Date(2026, 10, 1, 14, 30, 0, 0, time.UTC)
	var seen atomic.Value
	p := At(serveJSON(t, 200, openMeteoFixture(0, "2026-10-01T14:00", "2026-10-01T15:00"), &seen))
	w, err := p.fetchOpenMeteo(context.Background(), geo.NewPlace("Berlin", mustCoordinates(t, 52.52, 13.405)), now)
	if err != nil {
		t.Fatal(err)
	}
	c := w.Current
	if c.Temperature != 21.5 || c.Condition != CondLightRain || !c.IsDay || c.Humidity != 60 {
		t.Errorf("current = %+v", c)
	}
	// Clamps: cloud cover 140 → 100, uv 20 → 15, direction 370 → 10, a
	// negative gust → 0, visibility in meters → km.
	if c.CloudCover != 100 || c.UVIndex != 15 || c.WindDirection != 10 || c.WindGust != 0 || c.Visibility != 24 {
		t.Errorf("clamped = cloud %d uv %d dir %d gust %v vis %v", c.CloudCover, c.UVIndex, c.WindDirection, c.WindGust, c.Visibility)
	}
	if len(w.Hourly) != 2 || w.Hourly[1].Time.Hour() != 15 {
		t.Errorf("hourly = %d entries", len(w.Hourly))
	}
	if len(w.Daily) != 1 || w.Daily[0].TempAvg != 18 || w.Daily[0].Condition != CondOvercast {
		t.Errorf("daily = %+v", w.Daily)
	}
	if w.Astronomy.Sunrise.String() != "07:12" || w.Astronomy.Sunset.String() != "18:45" {
		t.Errorf("astronomy = %v %v", w.Astronomy.Sunrise, w.Astronomy.Sunset)
	}
	if w.Location.Name() != "Berlin" {
		t.Errorf("location = %+v", w.Location)
	}
	if u := seen.Load().(string); !strings.Contains(u, "latitude=52.52&") || !strings.Contains(u, "longitude=13.405&") {
		t.Errorf("request = %s, want the place's own coordinates", u)
	}
}

func TestOpenMeteoMissingDataIsAParseError(t *testing.T) {
	body := `{"hourly":{"time":["2026-10-01T14:00"],"temperature_2m":[]},"daily":{"time":[]}}`
	p := At(serveJSON(t, 200, body, nil))
	_, err := p.fetchOpenMeteo(context.Background(), testPlace(t, ""), time.Date(2026, 10, 1, 14, 30, 0, 0, time.UTC))
	var e *Error
	if !errors.As(err, &e) || e.Kind != ErrOther || e.Retryable() || !strings.Contains(err.Error(), "missing data") {
		t.Fatalf("err = %v, want a non-retryable missing-data parse error", err)
	}
}

func TestHTTPStatusesMapToTheirErrors(t *testing.T) {
	for _, tc := range []struct {
		status    int
		access    access
		kind      ErrorKind
		retryable bool
	}{
		{429, openAccess, ErrRateLimited, true},
		{503, openAccess, ErrOther, true},
		{404, openAccess, ErrOther, false},
		{401, keyedAccess, ErrKeyRefused, false},
		{403, keyedAccess, ErrKeyRefused, false},
		// Open-Meteo has no key: its 401 is an ordinary status error.
		{401, openAccess, ErrOther, false},
	} {
		url := serveJSON(t, tc.status, `{}`, nil)
		err := At(url).getJSON(context.Background(), api{provider: "p", endpoint: url, access: tc.access}, nil, &struct{}{})
		var e *Error
		if !errors.As(err, &e) || e.Kind != tc.kind || e.Retryable() != tc.retryable {
			t.Errorf("status %d access %v: err = %v (kind %v retryable %v)", tc.status, tc.access, err, e.Kind, e.Retryable())
		}
	}
}

func TestWeatherAPITellsAUsedQuotaFromARefusedKey(t *testing.T) {
	for name, tc := range map[string]struct {
		status int
		body   string
		want   ErrorKind
	}{
		"month's quota used": {403, `{"error":{"code":2007,"message":"API key has exceeded calls per month quota."}}`, ErrQuotaUsed},
		"own cap reached":    {403, `{"error":{"code":2011,"message":"cap"}}`, ErrQuotaUsed},
		"key disabled":       {403, `{"error":{"code":2008,"message":"API key has been disabled."}}`, ErrKeyRefused},
		"key invalid":        {401, `{"error":{"code":2006,"message":"API key provided is invalid"}}`, ErrKeyRefused},
		"no reason given":    {403, `<html>`, ErrKeyRefused},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := At(serveJSON(t, tc.status, tc.body, nil)).fetchWeatherAPI(t.Context(), "k3y", testPlace(t, ""), time.Now())
			var e *Error
			if !errors.As(err, &e) || e.Kind != tc.want || e.Retryable() {
				t.Errorf("err = %v, want kind %v and no retry", err, tc.want)
			}
		})
	}
}

func TestVisualCrossingSkipsPastHoursAndReadsIcons(t *testing.T) {
	now := time.Date(2026, 10, 1, 14, 30, 0, 0, time.UTC)
	hour := func(at, icon string) string {
		return `{"datetime":"` + at + `","temp":10,"feelslike":9,"humidity":50,"dew":3,"windspeed":5,"winddir":90,` +
			`"pressure":1000,"visibility":10,"cloudcover":20,"uvindex":1,"icon":"` + icon + `","precipprob":70}`
	}
	body := `{"timezone":"UTC","tzoffset":0,"currentConditions":{"datetime":"20:00:00","temp":11,"feelslike":10,"humidity":40,"dew":2,"windspeed":4,` +
		`"winddir":180,"pressure":1001,"visibility":9,"cloudcover":10,"uvindex":0,"icon":"clear-night","sunrise":"07:00:00","sunset":"19:00:00"},` +
		`"days":[{"datetime":"2026-10-01","tempmax":15,"tempmin":5,"temp":10,"feelslike":9,"humidity":60,"dew":3,"windspeed":7,` +
		`"winddir":0,"pressure":1002,"cloudcover":30,"visibility":10,"uvindex":3,"sunrise":"07:00:00","sunset":"19:00:00",` +
		`"icon":"thunder-rain","hours":[` + hour("14:00:00", "rain") + `,` + hour("15:00:00", "snow-showers-day") + `]}]}`
	var seen atomic.Value
	p := At(serveJSON(t, 200, body, &seen))
	w, err := p.fetchVisualCrossing(context.Background(), "k3y", geo.NewPlace("New York", mustCoordinates(t, 40.7128, -74.006)), now)
	if err != nil {
		t.Fatal(err)
	}
	if u := seen.Load().(string); !strings.Contains(u, "/40.7128%2C-74.006?") || !strings.Contains(u, "key=k3y") {
		t.Errorf("request = %s", u)
	}
	if w.Current.Condition != CondClear || w.Current.IsDay {
		t.Errorf("20:00 after a 19:00 sunset: condition %v day %v", w.Current.Condition, w.Current.IsDay)
	}
	if len(w.Hourly) != 1 || w.Hourly[0].Condition != CondLightSnow || w.Hourly[0].RainChance != 70 {
		t.Errorf("hourly = %+v; 14:00 is past and skipped", w.Hourly)
	}
	if len(w.Daily) != 1 || w.Daily[0].TempAvg != 10 || w.Daily[0].Condition != CondThunderstorm {
		t.Errorf("daily = %+v", w.Daily)
	}
}

func TestWeatherAPIParses12HourSunTimes(t *testing.T) {
	now := time.Date(2026, 10, 1, 14, 30, 0, 0, time.UTC)
	h := func(at string, code int) string {
		return fmt.Sprintf(`{"time":%q,"temp_c":8,"is_day":1,"condition":{"code":%d},"wind_kph":3,"wind_degree":45,`+
			`"pressure_mb":990,"precip_mm":0,"humidity":80,"cloud":90,"feelslike_c":6,"vis_km":5,"uv":2,"gust_kph":9,"dewpoint_c":4,"chance_of_rain":55}`, at, code)
	}
	body := `{"location":{"tz_id":"UTC","localtime":"2026-10-01 14:30","localtime_epoch":` + strconv.FormatInt(now.Unix(), 10) + `},"current":` + h("", 1009) + `,"forecast":{"forecastday":[{"date":"2026-10-01",` +
		`"day":{"maxtemp_c":10,"mintemp_c":2,"avgtemp_c":7,"maxwind_kph":15,"totalprecip_mm":3,"avghumidity":70,"daily_chance_of_rain":60,"condition":{"code":1195},"uv":2},` +
		`"astro":{"sunrise":"06:58 AM","sunset":"06:41 pm"},"hour":[` + h("2026-10-01 14:00", 1183) + `,` + h("2026-10-01 15:00", 1279) + `]}]}}`
	p := At(serveJSON(t, 200, body, nil))
	w, err := p.fetchWeatherAPI(context.Background(), "k", geo.NewPlace("", mustCoordinates(t, 1, 2)), now)
	if err != nil {
		t.Fatal(err)
	}
	if w.Current.Condition != CondOvercast || w.Daily[0].Condition != CondHeavyRain || w.Daily[0].TempAvg != 7 {
		t.Errorf("current %v daily %+v", w.Current.Condition, w.Daily[0])
	}
	if w.Astronomy.Sunrise.String() != "06:58" || w.Astronomy.Sunset.String() != "18:41" {
		t.Errorf("sun = %v %v", w.Astronomy.Sunrise, w.Astronomy.Sunset)
	}
	if len(w.Hourly) != 1 || w.Hourly[0].Condition != CondThunderstorm {
		t.Errorf("hourly = %+v", w.Hourly)
	}
}

func TestKeyedProvidersWithoutAKeyFailFast(t *testing.T) {
	const variable = "LYS_SHELL_TEST_WEATHER_UNSET"
	for _, p := range []ProviderKind{VisualCrossing, WeatherAPI} {
		for _, tc := range []struct {
			key      Key
			kind     ErrorKind
			variable string
		}{
			{Key{}, ErrAPIKeyMissing, ""},
			{Key{UnsetVariable: variable}, ErrKeyVariableUnset, variable},
		} {
			s := Settings{Provider: p, Location: testPlace(t, "X"), VisualCrossingKey: tc.key, WeatherAPIKey: tc.key}
			_, err := Public().Fetch(context.Background(), s, time.Now())
			if st := failedStatus(err); st.Error != tc.kind || st.Variable != tc.variable || st.Provider == "" {
				t.Errorf("provider %v with the key %+v: %v is %+v", p, tc.key, err, st)
			}
			if e, ok := errors.AsType[*Error](err); !ok || e.Retryable() || strings.Contains(e.Error(), variable) {
				t.Errorf("provider %v with the key %+v: %v is retried or logs the name", p, tc.key, err)
			}
		}
	}
}

// quietWindow is how long a test watches for a fetch that must not happen.
const quietWindow = 40 * time.Millisecond

func TestServiceRetriesOnlyRetryableFailures(t *testing.T) {
	var calls atomic.Int32
	flaky := func(context.Context, Settings, time.Time) (*Weather, error) {
		if calls.Add(1) < 3 {
			return nil, rateLimited("p")
		}
		return &Weather{Location: testPlace(t, "ok")}, nil
	}
	svc := newService(Settings{Interval: time.Hour}, flaky, func() {}, func(error, int) time.Duration { return time.Millisecond })
	defer svc.Close()
	subscribe(t, svc)
	waittest.Until(t, func() bool { return svc.Status().Kind == Loaded }, "the third attempt to land")
	if calls.Load() != 3 || svc.Weather().Location.Name() != "ok" {
		t.Errorf("calls %d weather %+v", calls.Load(), svc.Weather())
	}

	calls.Store(0)
	fatal := func(context.Context, Settings, time.Time) (*Weather, error) {
		calls.Add(1)
		return nil, apiKeyMissing("p")
	}
	svc2 := newService(Settings{Interval: time.Hour}, fatal, func() {}, func(error, int) time.Duration { return time.Millisecond })
	defer svc2.Close()
	subscribe(t, svc2)
	waittest.Until(t, func() bool { return svc2.Status().Kind == Failed }, "the failure")
	if calls.Load() != 1 || svc2.Status().Error != ErrAPIKeyMissing || svc2.Weather() != nil {
		t.Errorf("a missing key was retried (%d calls) or mis-reported %+v", calls.Load(), svc2.Status())
	}
}

func subscribe(t *testing.T, svc *Service) {
	t.Helper()
	_, stop := svc.Subscribe()
	t.Cleanup(stop)
}

func TestServiceFetchesOnlyWhileSubscribed(t *testing.T) {
	var calls atomic.Int32
	count := func(context.Context, Settings, time.Time) (*Weather, error) {
		calls.Add(1)
		return &Weather{}, nil
	}
	svc := newService(Settings{Interval: 5 * time.Millisecond}, count, func() {}, retryDelay)
	defer svc.Close()
	time.Sleep(quietWindow)
	if n := calls.Load(); n != 0 {
		t.Fatalf("fetched %d times with nobody subscribed", n)
	}
	_, stop := svc.Subscribe()
	waittest.Until(t, func() bool { return calls.Load() >= 1 }, "the first subscriber's fetch")
	waittest.Until(t, func() bool { return calls.Load() >= 2 }, "a subscribed poll")
	stop()
	settled := calls.Load()
	time.Sleep(quietWindow)
	if n := calls.Load(); n > settled+1 {
		t.Errorf("fetched %d times after the last subscriber left", n-settled)
	}
}

func TestASubscriberWithinTheIntervalFetchesNothingNew(t *testing.T) {
	var calls atomic.Int32
	count := func(context.Context, Settings, time.Time) (*Weather, error) {
		calls.Add(1)
		return &Weather{}, nil
	}
	svc := newService(Settings{Interval: time.Hour}, count, func() {}, retryDelay)
	defer svc.Close()
	_, stop := svc.Subscribe()
	waittest.Until(t, func() bool { return calls.Load() == 1 }, "the first subscriber's fetch")
	stop()
	subscribe(t, svc)
	time.Sleep(quietWindow)
	if n := calls.Load(); n != 1 {
		t.Errorf("a second subscriber within the interval fetched again: %d fetches", n)
	}
}

func TestConfigureRestartsOnlyOnChange(t *testing.T) {
	var calls atomic.Int32
	count := func(context.Context, Settings, time.Time) (*Weather, error) {
		calls.Add(1)
		return &Weather{}, nil
	}
	s := Settings{Interval: time.Hour, Location: testPlace(t, "A")}
	svc := newService(s, count, func() {}, retryDelay)
	defer svc.Close()
	subscribe(t, svc)
	waittest.Until(t, func() bool { return calls.Load() == 1 }, "the first fetch")
	svc.Configure(s)
	time.Sleep(quietWindow)
	if calls.Load() != 1 {
		t.Fatal("unchanged settings refetched")
	}
	s.Location = testPlace(t, "B")
	svc.Configure(s)
	waittest.Until(t, func() bool { return calls.Load() == 2 }, "the refetch for the new location")
}

func TestRetryDelayBacksOffAndWaitsOutRateLimits(t *testing.T) {
	if d := retryDelay(httpError("p", errors.New("x")), 1); d != 5*time.Second {
		t.Errorf("attempt 1 = %v", d)
	}
	if d := retryDelay(httpError("p", errors.New("x")), 2); d != 10*time.Second {
		t.Errorf("attempt 2 = %v", d)
	}
	if d := retryDelay(rateLimited("p"), 1); d != time.Minute {
		t.Errorf("rate limit = %v", d)
	}
}

func TestUVRiskBands(t *testing.T) {
	for uv, want := range map[UVIndex]string{0: "Low", 2: "Low", 3: "Moderate", 6: "High", 8: "Very High", 11: "Extreme"} {
		if got := uv.RiskLevel(); got != want {
			t.Errorf("uv %d = %q, want %q", uv, got, want)
		}
	}
}

func TestRefreshRefetchesWithTheSameSettings(t *testing.T) {
	var calls atomic.Int32
	count := func(context.Context, Settings, time.Time) (*Weather, error) {
		calls.Add(1)
		return &Weather{}, nil
	}
	svc := newService(Settings{Interval: time.Hour}, count, func() {}, retryDelay)
	defer svc.Close()
	subscribe(t, svc)
	waittest.Until(t, func() bool { return calls.Load() == 1 }, "the first fetch")
	svc.Refresh()
	waittest.Until(t, func() bool { return calls.Load() == 2 }, "the refetch")
}

func TestFailedStatusCarriesTheProvider(t *testing.T) {
	if st := failedStatus(apiKeyMissing("weatherapi")); st.Kind != Failed || st.Error != ErrAPIKeyMissing || st.Provider != "weatherapi" {
		t.Errorf("key status = %+v", st)
	}
	if st := failedStatus(errors.New("plain")); st.Error != ErrOther {
		t.Errorf("plain error status = %+v", st)
	}
}

// A forecast for a location seven hours west of UTC reads in that
// location's zone: at 21:30 UTC it is 14:30 there, so the current
// conditions are its 14:00 hour and the days are its dates.
func TestOpenMeteoReadsTheLocationsZone(t *testing.T) {
	now := time.Date(2026, 10, 1, 21, 30, 0, 0, time.UTC)
	p := At(serveJSON(t, 200, openMeteoFixture(-7*3600, "2026-10-01T13:00", "2026-10-01T14:00", "2026-10-01T15:00"), nil))
	w, err := p.fetchOpenMeteo(context.Background(), testPlace(t, "San Francisco"), now)
	if err != nil {
		t.Fatal(err)
	}
	if len(w.Hourly) != 2 || w.Hourly[0].Time.Hour() != 14 || !w.Hourly[0].Time.Equal(time.Date(2026, 10, 1, 21, 0, 0, 0, time.UTC)) {
		t.Errorf("hourly starts %v, want the location's 14:00 (21:00 UTC)", w.Hourly[0].Time)
	}
	if _, off := now.In(w.Zone).Zone(); off != -7*3600 {
		t.Errorf("zone offset %d, want -7h", off)
	}
	if d := w.Daily[0].Date; !d.Equal(time.Date(2026, 10, 1, 7, 0, 0, 0, time.UTC)) {
		t.Errorf("day 0 is %v, want midnight Oct 1 there (07:00 UTC)", d)
	}
}

// WeatherAPI's location clock gives the zone: its local wall time beside
// the instant; Visual Crossing names its offset in hours.
func TestKeyedProvidersReadTheLocationsZone(t *testing.T) {
	now := time.Date(2026, 10, 1, 21, 30, 0, 0, time.UTC)
	wa := `{"location":{"tz_id":"America/Los_Angeles","localtime":"2026-10-01 14:30","localtime_epoch":` + strconv.FormatInt(now.Unix(), 10) + `},` +
		`"current":{"time":"","temp_c":8,"condition":{"code":1000}},"forecast":{"forecastday":[{"date":"2026-10-01",` +
		`"day":{"maxtemp_c":10,"mintemp_c":2,"condition":{"code":1000}},"astro":{"sunrise":"07:00 AM","sunset":"06:40 PM"},"hour":[` +
		`{"time":"2026-10-01 14:00","temp_c":8,"condition":{"code":1000}},{"time":"2026-10-01 15:00","temp_c":8,"condition":{"code":1000}}]}]}}`
	p := At(serveJSON(t, 200, wa, nil))
	w, err := p.fetchWeatherAPI(context.Background(), "k", geo.NewPlace("", mustCoordinates(t, 1, 2)), now)
	if err != nil {
		t.Fatal(err)
	}
	if _, off := now.In(w.Zone).Zone(); off != -7*3600 {
		t.Errorf("weatherapi zone offset %d, want -7h", off)
	}
	if len(w.Hourly) != 1 || w.Hourly[0].Time.Hour() != 15 {
		t.Errorf("weatherapi hourly %+v, want only the location's 15:00 ahead of its 14:30", w.Hourly)
	}
	p = At(serveJSON(t, 200, `{"location":{"localtime":"bogus"},"current":{},"forecast":{"forecastday":[]}}`, nil))
	if _, err := p.fetchWeatherAPI(context.Background(), "k", geo.NewPlace("", mustCoordinates(t, 1, 2)), now); err == nil || !strings.Contains(err.Error(), "localtime") {
		t.Errorf("an unreadable location clock = %v, want a parse error naming it", err)
	}

	vc := `{"timezone":"America/Los_Angeles","tzoffset":-7.0,"currentConditions":{"datetime":"14:30:00","icon":"clear-day","sunrise":"07:00:00","sunset":"18:40:00"},` +
		`"days":[{"datetime":"2026-10-01","tempmax":15,"tempmin":5,"icon":"clear-day","sunrise":"07:00:00","sunset":"18:40:00","hours":[` +
		`{"datetime":"14:00:00","icon":"clear-day"},{"datetime":"15:00:00","icon":"clear-day"}]}]}`
	p = At(serveJSON(t, 200, vc, nil))
	w, err = p.fetchVisualCrossing(context.Background(), "k", testPlace(t, "San Francisco"), now)
	if err != nil {
		t.Fatal(err)
	}
	if len(w.Hourly) != 1 || w.Hourly[0].Time.Hour() != 15 || !w.Hourly[0].Time.Equal(time.Date(2026, 10, 1, 22, 0, 0, 0, time.UTC)) {
		t.Errorf("visual crossing hourly %+v, want the location's 15:00 (22:00 UTC)", w.Hourly)
	}
}

func TestCloseReturnsOnceEveryPollHasEnded(t *testing.T) {
	var fetching, ended atomic.Int32
	hang := func(ctx context.Context, _ Settings, _ time.Time) (*Weather, error) {
		fetching.Add(1)
		<-ctx.Done()
		ended.Add(1)
		return nil, ctx.Err()
	}
	svc := newService(Settings{Interval: time.Hour}, hang, func() {}, retryDelay)
	subscribe(t, svc)
	waittest.Until(t, func() bool { return fetching.Load() == 1 }, "the first fetch")
	svc.Refresh()
	waittest.Until(t, func() bool { return fetching.Load() == 2 }, "the restarted fetch")
	svc.Close()
	if got := ended.Load(); got != 2 {
		t.Errorf("Close returned with %d of the 2 polls ended", got)
	}
}

func TestANewPlaceDropsTheOldForecastButANewIntervalKeepsIt(t *testing.T) {
	byCity := func(_ context.Context, s Settings, _ time.Time) (*Weather, error) {
		if s.Location == testPlace(t, "B") {
			return nil, httpError(openMeteoProvider, errors.New("unreachable"))
		}
		return &Weather{Location: testPlace(t, "A")}, nil
	}
	s := Settings{Interval: time.Hour, Location: testPlace(t, "A")}
	svc := newService(s, byCity, func() {}, func(error, int) time.Duration { return time.Millisecond })
	defer svc.Close()
	subscribe(t, svc)
	waittest.Until(t, func() bool { return svc.Status().Kind == Loaded }, "the forecast for A")

	s.Interval = 2 * time.Hour
	svc.Configure(s)
	waittest.Until(t, func() bool { return svc.Status().Kind == Loaded }, "the refetch at the new interval")
	if w := svc.Weather(); w == nil || w.Location.Name() != "A" {
		t.Fatalf("a new interval dropped the forecast: %+v", w)
	}

	s.Location = testPlace(t, "B")
	svc.Configure(s)
	waittest.Until(t, func() bool { return svc.Status().Kind == Failed }, "the failure for B")
	if w := svc.Weather(); w != nil {
		t.Errorf("after moving to B, which failed, the forecast for %q is still shown", w.Location.Name())
	}
}

func TestLowPowerStretchesTheWaitBetweenPolls(t *testing.T) {
	svc := newService(Settings{Interval: time.Hour}, func(context.Context, Settings, time.Time) (*Weather, error) { return &Weather{}, nil }, func() {}, retryDelay)
	t.Cleanup(svc.Close)
	if got := svc.wait(svc.settings); got != time.Hour {
		t.Errorf("an hourly poll waits %v outside Low Power, want 1h", got)
	}
	svc.SetLowPower(true)
	if got, want := svc.wait(svc.settings), powerprofiles.LowPowerStretch*time.Hour; got != want {
		t.Errorf("an hourly poll waits %v under Low Power, want %v", got, want)
	}
	if got, want := svc.wait(Settings{}), powerprofiles.LowPowerStretch*defaultInterval; got != want {
		t.Errorf("a poll without an interval waits %v under Low Power, want %v", got, want)
	}
	svc.SetLowPower(false)
	if got := svc.wait(svc.settings); got != time.Hour {
		t.Errorf("an hourly poll waits %v after Low Power, want 1h", got)
	}
}
