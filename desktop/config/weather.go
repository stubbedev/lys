package config

import "github.com/stubbedev/lys/desktop/resources/symbolic"

// WeatherConfig configures the weather module.
//
// Current conditions with hourly and daily forecasts in a dropdown.
type WeatherConfig struct {
	// Weather data provider.
	Provider WeatherProvider `cfg:"provider"`
	// Where the forecast is for: `name` as shown, `latitude` and `longitude`.
	//
	// The former `"latitude,longitude"` string still reads, as a place
	// without a name; a city name alone is refused, since looking it up
	// picked the first of every place with that name.
	Location Place `cfg:"location"`
	// Temperature unit.
	Units TemperatureUnit `cfg:"units"`
	// Format string for the label.
	//
	// ## Examples
	//
	// - `"{{ temp }}{{ temp_unit }}"` - "22°C"
	// - `"{{ temp }}{{ temp_unit }} {{ condition }}"` - "22°C Partly Cloudy"
	// - `"{{ temp }}{{ temp_unit }} H:{{ high }} L:{{ low }}"` - "22°C H:25 L:18"
	Format string `cfg:"format"`
	// Time display format for sunrise/sunset and hourly forecast.
	TimeFormat TimeFormat `cfg:"time-format"`
	// Polling interval in seconds.
	RefreshIntervalSeconds uint32 `cfg:"refresh-interval-seconds"`
	// Visual Crossing API key. Supports `$VAR_NAME` syntax to reference
	// environment variables from `.*.env` files in the config directory.
	VisualCrossingKey *string `cfg:"visual-crossing-key,type=Secret"`
	// WeatherAPI.com API key. Supports `$VAR_NAME` syntax to reference
	// environment variables from `.*.env` files in the config directory.
	WeatherapiKey *string `cfg:"weatherapi-key,type=Secret"`
	// Fallback icon for weather.
	IconName string `cfg:"icon-name"`
	// Display border around button.
	BorderShow bool `cfg:"border-show"`
	// Border color token.
	BorderColor ColorValue `cfg:"border-color"`
	// Display module icon.
	IconShow bool `cfg:"icon-show"`
	// Show the module's state in a tooltip on hover.
	Tooltip bool `cfg:"tooltip"`
	// Icon foreground color. Auto selects based on variant for contrast.
	IconColor ColorValue `cfg:"icon-color"`
	// Icon container background color token.
	IconBgColor ColorValue `cfg:"icon-bg-color"`
	// Display temperature label.
	LabelShow bool `cfg:"label-show"`
	// Label text color token.
	LabelColor ColorValue `cfg:"label-color"`
	// Max label characters before truncation with ellipsis. Set to 0 to disable.
	LabelMaxLength uint32 `cfg:"label-max-length"`
	// Button background color token.
	ButtonBgColor ColorValue `cfg:"button-bg-color"`
	// Action on left click.
	LeftClick ClickAction `cfg:"left-click"`
	// Action on right click.
	RightClick ClickAction `cfg:"right-click"`
	// Action on middle click.
	MiddleClick ClickAction `cfg:"middle-click"`
	// Action on scroll up.
	ScrollUp ClickAction `cfg:"scroll-up"`
	// Action on scroll down.
	ScrollDown ClickAction `cfg:"scroll-down"`
}

// DefaultsWeather returns the schema defaults.
func DefaultsWeather() WeatherConfig {
	return WeatherConfig{
		Provider:               WeatherProviderOpenMeteo,
		Location:               mustPlace("San Francisco", 37.7749, -122.4194),
		Units:                  TemperatureUnitRegion,
		Format:                 "{{ temp }}{{ temp_unit }}",
		TimeFormat:             TimeFormatRegion,
		RefreshIntervalSeconds: 1800,
		IconName:               symbolic.Sun,
		BorderShow:             false,
		BorderColor:            mustColor("border-accent"),
		IconShow:               true,
		Tooltip:                true,
		IconColor:              mustColor("auto"),
		IconBgColor:            mustColor("accent"),
		LabelShow:              true,
		LabelColor:             mustColor("fg-default"),
		LabelMaxLength:         0,
		ButtonBgColor:          mustColor("bg-surface-elevated"),
		LeftClick:              ParseClickAction("dropdown:weather"),
		RightClick:             ClickAction{},
		MiddleClick:            ClickAction{},
		ScrollUp:               ClickAction{},
		ScrollDown:             ClickAction{},
	}
}

// Clicks returns the five input bindings.
func (c WeatherConfig) Clicks() ClickConfig {
	return ClickConfig{c.LeftClick, c.RightClick, c.MiddleClick, c.ScrollUp, c.ScrollDown}
}

// WeatherProvider is part of the weather module's configuration.
//
// Weather data provider selection.
type WeatherProvider string

// WeatherProvider values.
const (
	// Open-Meteo (no API key required).
	WeatherProviderOpenMeteo WeatherProvider = "open-meteo"
	// Visual Crossing (requires API key).
	WeatherProviderVisualCrossing WeatherProvider = "visual-crossing"
	// WeatherAPI.com (requires API key).
	WeatherProviderWeatherApi WeatherProvider = "weather-api"
)

func (WeatherProvider) variants() []string {
	return names(WeatherProviderOpenMeteo, WeatherProviderVisualCrossing, WeatherProviderWeatherApi)
}

// TemperatureUnit is part of the weather module's configuration.
//
// Temperature unit for display.
type TemperatureUnit string

// TemperatureUnit values.
const (
	// Celsius (metric).
	TemperatureUnitMetric TemperatureUnit = "metric"
	// Fahrenheit (imperial).
	TemperatureUnitImperial TemperatureUnit = "imperial"
	// The unit of the session's region: Fahrenheit where it measures in
	// US customary units, Celsius elsewhere.
	TemperatureUnitRegion TemperatureUnit = "region"
)

func (TemperatureUnit) variants() []string {
	return names(TemperatureUnitMetric, TemperatureUnitImperial, TemperatureUnitRegion)
}

// Imperial reports whether temperatures read in Fahrenheit, given
// whether the session's region measures in US customary units.
func (u TemperatureUnit) Imperial(regionImperial bool) bool {
	if u == TemperatureUnitRegion {
		return regionImperial
	}
	return u == TemperatureUnitImperial
}
