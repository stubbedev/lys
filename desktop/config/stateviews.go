package config

// State views for the modules whose icon (and, for power profiles,
// color) follows a service state: the schema declares one key per
// state, the bar looks them up by state name.

import "github.com/stubbedev/lys/power/profile"

// RecorderState is a state the recorder module has an icon for.
type RecorderState uint8

// Recorder states.
const (
	RecorderIdle RecorderState = iota
	RecorderRecording
	RecorderPaused
	RecorderReplay
)

// Icons maps each recorder state to its icon.
func (c RecorderConfig) Icons() map[RecorderState]IconConfig {
	return map[RecorderState]IconConfig{
		RecorderIdle:      IconWith(c.IconShow, c.IconIdle, c.IconColor),
		RecorderRecording: IconWith(c.IconShow, c.IconRecording, c.IconColor),
		RecorderPaused:    IconWith(c.IconShow, c.IconPaused, c.IconColor),
		RecorderReplay:    IconWith(c.IconShow, c.IconReplay, c.IconColor),
	}
}

// BitwardenState is a vault state the bitwarden module has an icon for: a
// logged-out vault shows as locked.
type BitwardenState uint8

// Bitwarden vault states.
const (
	BitwardenLocked BitwardenState = iota
	BitwardenUnlocked
)

// Icons maps each vault state to its icon.
func (c BitwardenConfig) Icons() map[BitwardenState]IconConfig {
	return map[BitwardenState]IconConfig{
		BitwardenLocked:   IconWith(c.IconShow, c.IconLocked, c.IconColor),
		BitwardenUnlocked: IconWith(c.IconShow, c.IconUnlocked, c.IconColor),
	}
}

// Icons maps each idle-inhibit state to its icon, put in that state.
func (c IdleInhibitConfig) Icons() map[IconState]IconConfig {
	return map[IconState]IconConfig{
		IdleInhibitActive:   ChoiceIcon(c.IconShow, IconChoice{Name: c.IconActive, State: IdleInhibitActive}, c.IconColor),
		IdleInhibitInactive: ChoiceIcon(c.IconShow, IconChoice{Name: c.IconInactive, State: IdleInhibitInactive}, c.IconColor),
	}
}

// Icons maps each power profile to its icon.
func (c PowerProfilesConfig) Icons() map[profile.Profile]IconConfig {
	return map[profile.Profile]IconConfig{
		profile.PowerSaver:  IconWith(c.IconShow, c.IconPowerSaver, c.IconColor),
		profile.Balanced:    IconWith(c.IconShow, c.IconBalanced, c.IconColor),
		profile.Performance: IconWith(c.IconShow, c.IconPerformance, c.IconColor),
	}
}

// Colors maps each power profile to its icon color.
func (c PowerProfilesConfig) Colors() map[profile.Profile]ColorValue {
	return map[profile.Profile]ColorValue{
		profile.PowerSaver:  c.ColorPowerSaver,
		profile.Balanced:    c.ColorBalanced,
		profile.Performance: c.ColorPerformance,
	}
}

// IconOnView is the nightlight icon while the filter runs.
func (c NightlightConfig) IconOnView() IconConfig { return IconWith(c.IconShow, c.IconOn, c.IconColor) }

// IconOffView is the nightlight icon while the filter is off.
func (c NightlightConfig) IconOffView() IconConfig {
	return IconWith(c.IconShow, c.IconOff, c.IconColor)
}
