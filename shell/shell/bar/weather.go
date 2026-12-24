package bar

import (
	"errors"
	"strconv"
	"time"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/jinja"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/shell/barview"
	"github.com/stubbedev/lys/shell/service/weather"
	"github.com/stubbedev/lys/ui/widget"
)

// weatherLook is how a condition shows: its _weather.ftl message, its
// glyph by day and by night (one glyph where the set has no night
// variant), and the dropdown's tint.
type weatherLook struct {
	label, day, night, tint string
}

// weatherLooks holds every condition's look.
var weatherLooks = map[weather.Condition]weatherLook{
	weather.CondClear:        {"weather-clear", symbolic.Sun, symbolic.Moon, "sunny"},
	weather.CondPartlyCloudy: {"weather-partly-cloudy", symbolic.CloudSun, symbolic.CloudMoon, "sunny"},
	weather.CondCloudy:       {"weather-cloudy", symbolic.Cloudy, symbolic.Cloudy, "cloudy"},
	weather.CondOvercast:     {"weather-overcast", symbolic.Cloud, symbolic.Cloud, "cloudy"},
	weather.CondMist:         {"weather-mist", symbolic.Haze, symbolic.Haze, "cloudy"},
	weather.CondFog:          {"weather-fog", symbolic.CloudFog, symbolic.CloudFog, "cloudy"},
	weather.CondLightRain:    {"weather-light-rain", symbolic.CloudSunRain, symbolic.CloudMoonRain, "rainy"},
	weather.CondRain:         {"weather-rain", symbolic.CloudRain, symbolic.CloudRain, "rainy"},
	weather.CondHeavyRain:    {"weather-heavy-rain", symbolic.CloudRainWind, symbolic.CloudRainWind, "rainy"},
	weather.CondDrizzle:      {"weather-drizzle", symbolic.CloudDrizzle, symbolic.CloudDrizzle, "rainy"},
	weather.CondLightSnow:    {"weather-light-snow", symbolic.CloudSnow, symbolic.CloudSnow, "snowy"},
	weather.CondSnow:         {"weather-snow", symbolic.CloudSnow, symbolic.CloudSnow, "snowy"},
	weather.CondHeavySnow:    {"weather-heavy-snow", symbolic.CloudSnow, symbolic.CloudSnow, "snowy"},
	weather.CondSleet:        {"weather-sleet", symbolic.CloudHail, symbolic.CloudHail, "snowy"},
	weather.CondThunderstorm: {"weather-thunderstorm", symbolic.CloudLightning, symbolic.CloudLightning, "stormy"},
	weather.CondWindy:        {"weather-windy", symbolic.Wind, symbolic.Wind, "cloudy"},
	weather.CondHail:         {"weather-hail", symbolic.CloudHail, symbolic.CloudHail, "stormy"},
	weather.CondUnknown:      {"weather-unknown", symbolic.Cloud, symbolic.Cloud, "cloudy"},
}

// weatherLookOf is c's look, the unknown condition's for a value outside
// the enum.
func weatherLookOf(c weather.Condition) weatherLook {
	if l, ok := weatherLooks[c]; ok {
		return l
	}
	return weatherLooks[weather.CondUnknown]
}

// weatherConditionLabel is c's localized name.
func weatherConditionLabel(c weather.Condition) string { return shelllocale.T(weatherLookOf(c).label) }

// glyph is the look's glyph by day or by night.
func (l weatherLook) glyph(isDay bool) string {
	if isDay {
		return l.day
	}
	return l.night
}

// weatherUnits is the unit system the weather reads in: its degrees
// and their sign, and its wind speed and its unit.
type weatherUnits struct {
	degrees    func(weather.Temperature) float32
	degreeSign string
	speed      func(weather.Speed) float32
	speedUnit  string
}

// weatherUnitsIn is the unit system the weather config picks, the
// region's where it follows the region.
func weatherUnitsIn(ctx ModuleContext) weatherUnits {
	if ctx.Config.Weather.Units.Imperial(ctx.Region.Imperial) {
		return weatherUnits{degrees: weather.Temperature.Fahrenheit, degreeSign: "°F", speed: weather.Speed.Mph, speedUnit: " mph"}
	}
	return weatherUnits{degrees: weather.Temperature.Celsius, degreeSign: "°C", speed: weather.Speed.Kmh, speedUnit: " km/h"}
}

// temperature is whole degrees ({:.0} of the f32).
func (u weatherUnits) temperature(t weather.Temperature) string {
	return strconv.FormatFloat(float64(u.degrees(t)), 'f', 0, 32)
}

func (u weatherUnits) windSpeed(s weather.Speed) string {
	return strconv.FormatFloat(float64(u.speed(s)), 'f', 0, 32) + u.speedUnit
}

// weatherFormatLabel renders format over the schema's
// nine placeholders; today's high and low render empty without a
// daily forecast.
func weatherFormatLabel(format string, w *weather.Weather, units weatherUnits) string {
	return jinja.RenderOr(format, weatherVars(w, units))
}

func weatherVars(w *weather.Weather, units weatherUnits) map[string]any {
	c := w.Current
	high, low := "", ""
	if len(w.Daily) > 0 {
		high, low = units.temperature(w.Daily[0].TempHigh), units.temperature(w.Daily[0].TempLow)
	}
	return map[string]any{
		"temp":       units.temperature(c.Temperature),
		"temp_unit":  units.degreeSign,
		"feels_like": units.temperature(c.FeelsLike),
		"condition":  weatherConditionLabel(c.Condition),
		"humidity":   strconv.Itoa(int(c.Humidity)) + "%",
		"wind_speed": units.windSpeed(c.WindSpeed),
		"wind_dir":   c.WindDirection.Cardinal(),
		"high":       high,
		"low":        low,
	}
}

// weatherSettings maps [modules.weather] onto the service, resolving
// the API keys ($NAME reads the environment).
func weatherSettings(cfg config.WeatherConfig) weather.Settings {
	s := weather.Settings{
		Interval: time.Duration(cfg.RefreshIntervalSeconds) * time.Second,
		Location: cfg.Location.Place(),
	}
	switch cfg.Provider {
	case config.WeatherProviderVisualCrossing:
		s.Provider = weather.VisualCrossing
	case config.WeatherProviderWeatherApi:
		s.Provider = weather.WeatherAPI
	default:
		s.Provider = weather.OpenMeteo
	}
	s.VisualCrossingKey = weatherKey(cfg.VisualCrossingKey)
	s.WeatherAPIKey = weatherKey(cfg.WeatherapiKey)
	return s
}

func weatherKey(value *string) weather.Key {
	if value == nil {
		return weather.Key{}
	}
	key, unset := config.ResolveSecret(*value)
	return weather.Key{Value: key, UnsetVariable: string(unset)}
}

// weatherModule is the bar button: the formatted conditions and their
// icon, re-rendered on every service change.
type weatherModule struct {
	ctx    ModuleContext
	svc    *weather.Service
	btn    *barButton
	icon   *widget.Icon
	chrome moduleChrome
}

func newWeather(ctx ModuleContext) (Module, error) {
	if ctx.Weather == nil {
		return nil, errors.New("weather: no weather service")
	}
	m := &weatherModule{ctx: ctx, svc: ctx.Weather}
	m.icon = barview.Icon(ctx.Config.Weather.Icon())
	m.btn = newBarButton(ctx, m.icon, "--")
	changes, stop := m.svc.Subscribe()
	m.render()
	follow(ctx, changes, stop, func(struct{}) { m.render() })
	return m, nil
}

// render is the weather watcher: without data the configured icon
// stays and the label keeps its last text; with data the label is the
// format and the icon the condition's. A failed refresh over held data
// marks the module weather-stale and says why in its tooltip.
func (m *weatherModule) render() {
	cfg := m.ctx.Config.Weather
	w := m.svc.Weather()
	st := m.svc.Status()
	stale := weatherStale(st, w)
	setClass(m.chrome, weatherStaleClass, stale)
	if w == nil {
		m.setIcon(cfg.IconName)
		m.btn.SetDescription(weatherFailure(st))
		return
	}
	label := weatherFormatLabel(cfg.Format, w, weatherUnitsIn(m.ctx))
	m.btn.SetLabel(label)
	m.setIcon(weatherLookOf(w.Current.Condition).glyph(w.Current.IsDay))
	detail := ""
	if stale {
		detail = shelllocale.T("weather-stale", i18n.Str("reading", label), i18n.Str("reason", weatherErrorText(st)))
	}
	m.btn.SetDescription(detail)
}

const weatherStaleClass = "weather-stale"

func weatherStale(st weather.Status, w *weather.Weather) bool {
	return st.Kind == weather.Failed && w != nil
}

func weatherFailure(st weather.Status) string {
	if st.Kind != weather.Failed {
		return ""
	}
	return weatherErrorText(st)
}

func (m *weatherModule) setChrome(c moduleChrome) {
	m.chrome = c
	m.render()
}

func (m *weatherModule) setIcon(name string) {
	if m.icon != nil {
		m.icon.SetThemeName(name)
	}
}

func (m *weatherModule) Root() widget.Widget { return m.btn }

func (m *weatherModule) button() *barButton { return m.btn }
