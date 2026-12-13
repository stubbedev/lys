package bar

import (
	"errors"
	"strconv"
	"time"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/jinja"
	"github.com/stubbedev/lys/desktop/shell/barview"
	"github.com/stubbedev/lys/ui/widget"

	"github.com/stubbedev/lys/shell/service/weather"
)

// weatherLook is how a condition shows: its _weather.ftl message, its
// glyph by day and by night (one glyph where the set has no night
// variant), and the dropdown's tint.
type weatherLook struct {
	label, day, night, tint string
}

// weatherLooks holds every condition's look.
var weatherLooks = map[weather.Condition]weatherLook{
	weather.CondClear:        {"weather-clear", "ld-sun-symbolic", "ld-moon-symbolic", "sunny"},
	weather.CondPartlyCloudy: {"weather-partly-cloudy", "ld-cloud-sun-symbolic", "ld-cloud-moon-symbolic", "sunny"},
	weather.CondCloudy:       {"weather-cloudy", "ld-cloudy-symbolic", "ld-cloudy-symbolic", "cloudy"},
	weather.CondOvercast:     {"weather-overcast", "ld-cloud-symbolic", "ld-cloud-symbolic", "cloudy"},
	weather.CondMist:         {"weather-mist", "ld-haze-symbolic", "ld-haze-symbolic", "cloudy"},
	weather.CondFog:          {"weather-fog", "ld-cloud-fog-symbolic", "ld-cloud-fog-symbolic", "cloudy"},
	weather.CondLightRain:    {"weather-light-rain", "ld-cloud-sun-rain-symbolic", "ld-cloud-moon-rain-symbolic", "rainy"},
	weather.CondRain:         {"weather-rain", "ld-cloud-rain-symbolic", "ld-cloud-rain-symbolic", "rainy"},
	weather.CondHeavyRain:    {"weather-heavy-rain", "ld-cloud-rain-wind-symbolic", "ld-cloud-rain-wind-symbolic", "rainy"},
	weather.CondDrizzle:      {"weather-drizzle", "ld-cloud-drizzle-symbolic", "ld-cloud-drizzle-symbolic", "rainy"},
	weather.CondLightSnow:    {"weather-light-snow", "ld-cloud-snow-symbolic", "ld-cloud-snow-symbolic", "snowy"},
	weather.CondSnow:         {"weather-snow", "ld-cloud-snow-symbolic", "ld-cloud-snow-symbolic", "snowy"},
	weather.CondHeavySnow:    {"weather-heavy-snow", "ld-cloud-snow-symbolic", "ld-cloud-snow-symbolic", "snowy"},
	weather.CondSleet:        {"weather-sleet", "ld-cloud-hail-symbolic", "ld-cloud-hail-symbolic", "snowy"},
	weather.CondThunderstorm: {"weather-thunderstorm", "ld-cloud-lightning-symbolic", "ld-cloud-lightning-symbolic", "stormy"},
	weather.CondWindy:        {"weather-windy", "ld-wind-symbolic", "ld-wind-symbolic", "cloudy"},
	weather.CondHail:         {"weather-hail", "ld-cloud-hail-symbolic", "ld-cloud-hail-symbolic", "stormy"},
	weather.CondUnknown:      {"weather-unknown", "ld-cloud-symbolic", "ld-cloud-symbolic", "cloudy"},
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
func weatherConditionLabel(c weather.Condition) string { return i18n.T(weatherLookOf(c).label) }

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
	s.VisualCrossingKey = resolvedSecret(cfg.VisualCrossingKey)
	s.WeatherAPIKey = resolvedSecret(cfg.WeatherapiKey)
	return s
}

func resolvedSecret(value *string) string {
	if value == nil {
		return ""
	}
	key, _ := config.ResolveSecret(*value)
	return key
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
		detail = i18n.T("weather-stale", i18n.Str("reading", label), i18n.Str("reason", weatherErrorText(st)))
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
