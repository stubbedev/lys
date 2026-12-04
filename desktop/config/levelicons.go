package config

// levelIndexFloor is the level math of a battery and a backlight: the
// percentage divided evenly across n icons from the emptiest, clamped.
func levelIndexFloor(percent float64, n int) int {
	if n <= 0 {
		return 0
	}
	return max(0, min(int(percent/100*float64(n)), n-1))
}

// levelIndexSpan is the volume's level math: 1..100% divide evenly
// among n icons, icon i taking the percentages up to ceil(100(i+1)/n),
// so with n=3 1-33% lands on the first, 34-66% on the second and
// 67-100% on the third; 0% and below take the first, above 100% the
// last.
func levelIndexSpan(percent int, n int) int {
	if n <= 0 || percent <= 0 {
		return 0
	}
	return (min(percent, 100)*n+99)/100 - 1
}

// SignalIndex is which of numIcons a signal strength percentage takes,
// weakest first: strength over 100/numIcons, clamped.
func SignalIndex(strength uint8, numIcons int) int {
	if numIcons == 0 {
		return 0
	}
	bucket := max(100/numIcons, 1)
	return min(min(int(strength), 100)/bucket, numIcons-1)
}

// LevelIcon is the battery's icon discharging at percent: its level
// list bucketed over the percentage, in the level state BatteryLevels
// buckets it into, the alert icon without a list.
func (c BatteryConfig) LevelIcon(percent float64) IconChoice {
	if len(c.LevelIcons) == 0 {
		return c.AlertChoice()
	}
	return IconChoice{
		Name:  c.LevelIcons[levelIndexFloor(percent, len(c.LevelIcons))],
		State: BatteryLevels[levelIndexFloor(percent, len(BatteryLevels))],
	}
}

// AlertChoice is the battery's icon while it is absent or its state is
// unknown.
func (c BatteryConfig) AlertChoice() IconChoice {
	return IconChoice{Name: c.AlertIcon, State: BatteryAlert}
}

// LevelIcon is the backlight's icon at percent, in the level state
// BrightnessLevels buckets it into; its name is "" without a level list.
func (c BrightnessConfig) LevelIcon(percent float64) IconChoice {
	choice := IconChoice{State: BrightnessLevels[levelIndexFloor(percent, len(BrightnessLevels))]}
	if len(c.LevelIcons) > 0 {
		choice.Name = c.LevelIcons[levelIndexFloor(percent, len(c.LevelIcons))]
	}
	return choice
}

// SpeakerIcon is the speaker's icon at percent: the muted icon while
// muted or without a level list, else the level list spanned over it,
// in the level state SpeakerLevels spans it into.
func (c AudioConfig) SpeakerIcon(percent int, muted bool) IconChoice {
	if muted || len(c.SpeakerIcons) == 0 {
		return IconChoice{Name: c.SpeakerIconMuted, State: SpeakerMuted}
	}
	return IconChoice{
		Name:  c.SpeakerIcons[levelIndexSpan(percent, len(c.SpeakerIcons))],
		State: SpeakerLevels[levelIndexSpan(percent, len(SpeakerLevels))],
	}
}

// MicIconChoice is the microphone's icon: the muted icon in the off
// state while the input is muted, else the live icon in the on state.
func (c AudioConfig) MicIconChoice(muted bool) IconChoice {
	if muted {
		return IconChoice{Name: c.MicIconMuted, State: MicOff}
	}
	return IconChoice{Name: c.MicIcon, State: MicOn}
}

// WifiSignalIcon is a connected wifi's icon at strength: the signal list
// bucketed over it, the connected icon without one, in the level state
// WifiLevels buckets it into.
func (c NetworkConfig) WifiSignalIcon(strength uint8) IconChoice {
	choice := IconChoice{Name: c.WifiConnectedIcon, State: WifiLevels[SignalIndex(strength, len(WifiLevels))]}
	if len(c.WifiSignalIcons) > 0 {
		choice.Name = c.WifiSignalIcons[SignalIndex(strength, len(c.WifiSignalIcons))]
	}
	return choice
}

// OfflineChoice is the network's icon without a connection.
func (c NetworkConfig) OfflineChoice() IconChoice {
	return IconChoice{Name: c.WifiOfflineIcon, State: WifiOffline}
}

// NoInternetChoice is the network's icon for a connected link that
// carries nothing.
func (c NetworkConfig) NoInternetChoice() IconChoice {
	return IconChoice{Name: c.NoInternetIcon}
}

// SignInChoice is the network's icon for a connected link that asks
// for a sign-in.
func (c NetworkConfig) SignInChoice() IconChoice {
	return IconChoice{Name: c.SignInIcon}
}
