package config

// IconConfig is the view of a module's icon the bar's icon helpers
// take: whether it shows, which theme icon in which state, and its
// color. Module configs build it from their own icon-* keys.
type IconConfig struct {
	Show bool
	IconChoice
	Color ColorValue
}
