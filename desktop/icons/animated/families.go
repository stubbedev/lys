package animated

import (
	"time"

	"github.com/stubbedev/lys/desktop/config"
)

const (
	drawTime  = 260 * time.Millisecond
	fadeTime  = 200 * time.Millisecond
	stagger   = 70 * time.Millisecond
	pulseTime = 550 * time.Millisecond
)

type states = []config.IconState

func s(icon string, path int) Stroke { return Stroke{Icon: icon, Path: path} }

func drawn(origin Origin, delay time.Duration) Motion {
	return Motion{Transition: Draw, Duration: drawTime, Delay: delay, Easing: EaseOut, Origin: origin}
}

var faded = Motion{Transition: Fade, Duration: fadeTime, Easing: EaseInOut}

var pulse = &Loop{Direction: InOut, Duration: pulseTime, Easing: EaseInOut}

func lit(stroke Stroke, in states, m Motion) Layer {
	return Layer{Stroke: stroke, States: in, Motion: m}
}

func track(stroke Stroke, in states) Layer { return Layer{Stroke: stroke, States: in, Dim: true} }

func cut(stroke Stroke, in states) Layer { return Layer{Stroke: stroke, States: in} }

func looping(stroke Stroke, in states, l *Loop) Layer {
	return Layer{Stroke: stroke, States: in, Loop: l}
}

// Families are the animated icons lys bundles, one per module.
func Families() []Family {
	return []Family{wifi(), wired(), vpn(), battery(), brightness(), speaker(), microphone(), bluetooth(), notifications()}
}

func wifi() Family {
	const (
		disabled  = config.WifiDisabled
		offline   = config.WifiOffline
		acquiring = config.WifiAcquiring
		zero      = config.WifiZero
		low       = config.WifiLow
		high      = config.WifiHigh
		full      = config.WifiFull
	)
	dot, outer, middle, inner, slash := s("wifi", 0), s("wifi", 1), s("wifi", 2), s("wifi", 3), s("wifi-off", 6)
	every := states{disabled, offline, acquiring, zero, low, high, full}
	return Family{
		Name:    config.WifiAnimatedIcon,
		States:  every,
		Initial: offline,
		Layers: []Layer{
			track(dot, every),
			track(inner, every),
			track(middle, every),
			track(outer, every),
			lit(dot, states{zero, low, high, full}, faded),
			lit(inner, states{low, high, full}, drawn(FromMiddle, 0)),
			lit(middle, states{high, full}, drawn(FromMiddle, stagger)),
			lit(outer, states{full}, drawn(FromMiddle, 2*stagger)),
			looping(inner, states{acquiring}, pulse),
			looping(middle, states{acquiring}, pulse),
			looping(outer, states{acquiring}, pulse),
			lit(slash, states{disabled}, drawn(FromStart, 0)),
		},
	}
}

func wired() Family {
	const (
		connected    = config.WiredConnected
		acquiring    = config.WiredAcquiring
		disconnected = config.WiredDisconnected
	)
	body := s("ethernet-port", 3)
	layers := []Layer{
		cut(body, states{connected}),
		track(body, states{connected, acquiring}),
		looping(body, states{acquiring}, &Loop{Direction: Segment, Duration: 1200 * time.Millisecond, Easing: Linear, Segment: 0.25}),
	}
	for i, pin := range []int{4, 0, 1, 2} {
		layers = append(layers, lit(s("ethernet-port", pin), states{connected}, drawn(FromStart, time.Duration(i)*stagger/2)))
	}
	for i := range 6 {
		layers = append(layers, cut(s("unplug", i), states{disconnected}))
	}
	return Family{
		Name:    config.WiredAnimatedIcon,
		States:  states{connected, acquiring, disconnected},
		Initial: disconnected,
		Layers:  layers,
	}
}

func vpn() Family {
	const (
		connected    = config.VpnConnected
		connecting   = config.VpnConnecting
		disconnected = config.VpnDisconnected
	)
	body, shackle, open := s("lock", 0), s("lock", 1), s("lock-open", 1)
	return Family{
		Name:    config.VpnAnimatedIcon,
		States:  states{connected, connecting, disconnected},
		Initial: disconnected,
		Layers: []Layer{
			cut(body, states{connected, disconnected}),
			track(body, states{connected, connecting, disconnected}),
			lit(shackle, states{connected}, drawn(FromStart, 0)),
			lit(open, states{disconnected}, drawn(FromStart, 0)),
			track(shackle, states{connecting}),
			looping(shackle, states{connecting}, pulse),
		},
	}
}

func battery() Family {
	const (
		empty    = config.BatteryEmpty
		low      = config.BatteryLow
		medium   = config.BatteryMedium
		full     = config.BatteryFull
		charging = config.BatteryCharging
		alert    = config.BatteryAlert
	)
	levels := states{empty, low, medium, full}
	bars := []Stroke{s("battery-full", 3), s("battery-full", 0), s("battery-full", 1)}
	layers := []Layer{
		lit(s("battery", 0), states{empty, low, medium, full, charging, alert}, Motion{}),
		cut(s("battery", 1), levels),
		cut(s("battery-charging", 1), states{charging}),
		cut(s("battery-charging", 3), states{charging}),
		lit(s("battery-charging", 0), states{charging}, drawn(FromStart, 0)),
		cut(s("battery-warning", 2), states{alert}),
		cut(s("battery-warning", 4), states{alert}),
		lit(s("battery-warning", 1), states{alert}, drawn(FromStart, 0)),
		lit(s("battery-warning", 0), states{alert}, faded),
	}
	for i, bar := range bars {
		layers = append(layers,
			track(bar, levels),
			lit(bar, levels[i+1:], drawn(FromMiddle, time.Duration(i)*stagger)))
	}
	return Family{
		Name:    config.BatteryAnimatedIcon,
		States:  states{empty, low, medium, full, charging, alert},
		Initial: full,
		Layers:  layers,
	}
}

func brightness() Family {
	const (
		low    = config.BrightnessLow
		medium = config.BrightnessMedium
		high   = config.BrightnessHigh
	)
	layers := []Layer{lit(s("sun", 0), states{low, medium, high}, Motion{})}
	for i, ray := range []int{1, 6, 2, 5} {
		layers = append(layers, lit(s("sun", ray), states{medium, high}, drawn(FromHub, time.Duration(i)*stagger/2)))
	}
	for i, ray := range []int{8, 4, 7, 3} {
		layers = append(layers, lit(s("sun", ray), states{high}, drawn(FromHub, time.Duration(i)*stagger/2)))
	}
	for _, dot := range []int{1, 2, 3, 4} {
		layers = append(layers, lit(s("sun-dim", dot), states{low}, faded))
	}
	for _, dot := range []int{5, 6, 7, 8} {
		layers = append(layers, lit(s("sun-dim", dot), states{low, medium}, faded))
	}
	return Family{
		Name:    config.BrightnessAnimatedIcon,
		States:  states{low, medium, high},
		Initial: high,
		Layers:  layers,
	}
}

func speaker() Family {
	const (
		muted  = config.SpeakerMuted
		low    = config.SpeakerLow
		medium = config.SpeakerMedium
		high   = config.SpeakerHigh
	)
	near, far := s("volume-1", 1), s("volume-2", 2)
	return Family{
		Name:    config.SpeakerAnimatedIcon,
		States:  states{muted, low, medium, high},
		Initial: medium,
		Layers: []Layer{
			lit(s("volume", 0), states{muted, low, medium, high}, Motion{}),
			lit(near, states{medium, high}, drawn(FromMiddle, 0)),
			lit(far, states{high}, drawn(FromMiddle, stagger)),
			track(near, states{low, medium, high}),
			track(far, states{low, medium, high}),
			lit(s("volume-x", 1), states{muted}, drawn(FromStart, 0)),
			lit(s("volume-x", 2), states{muted}, drawn(FromStart, stagger)),
		},
	}
}

func microphone() Family {
	const (
		on  = config.MicOn
		off = config.MicOff
	)
	stem := s("mic", 0)
	return Family{
		Name:    config.MicAnimatedIcon,
		States:  states{on, off},
		Initial: on,
		Layers: []Layer{
			cut(stem, states{on, off}),
			lit(s("mic", 1), states{on}, Motion{}),
			lit(s("mic", 2), states{on}, Motion{}),
			lit(s("mic-off", 1), states{off}, Motion{}),
			lit(s("mic-off", 2), states{off}, Motion{}),
			lit(s("mic-off", 3), states{off}, Motion{}),
			lit(s("mic-off", 5), states{off}, Motion{}),
			lit(s("mic-off", 4), states{off}, drawn(FromStart, 0)),
		},
	}
}

func bluetooth() Family {
	const (
		disabled     = config.BluetoothDisabled
		disconnected = config.BluetoothDisconnected
		connected    = config.BluetoothConnected
		searching    = config.BluetoothSearching
	)
	wave := s("bluetooth-searching", 1)
	return Family{
		Name:    config.BluetoothAnimatedIcon,
		States:  states{disabled, disconnected, connected, searching},
		Initial: disconnected,
		Layers: []Layer{
			cut(s("bluetooth", 0), states{disconnected, connected, searching}),
			cut(s("bluetooth-off", 0), states{disabled}),
			cut(s("bluetooth-off", 2), states{disabled}),
			lit(s("bluetooth-off", 1), states{disabled}, drawn(FromStart, 0)),
			lit(s("bluetooth-connected", 1), states{connected}, drawn(FromHub, 0)),
			lit(s("bluetooth-connected", 2), states{connected}, drawn(FromHub, 0)),
			lit(s("bluetooth-searching", 2), states{searching}, faded),
			track(wave, states{searching}),
			looping(wave, states{searching}, pulse),
		},
	}
}

func notifications() Family {
	const (
		idle   = config.NotificationIdle
		unread = config.NotificationUnread
		dnd    = config.NotificationDnd
	)
	return Family{
		Name:    config.NotificationAnimatedIcon,
		States:  states{idle, unread, dnd},
		Initial: idle,
		Layers: []Layer{
			lit(s("bell", 0), states{idle, unread, dnd}, Motion{}),
			cut(s("bell", 1), states{idle}),
			cut(s("bell-dot", 1), states{unread}),
			lit(s("bell-dot", 2), states{unread}, drawn(FromStart, 0)),
			cut(s("bell-off", 1), states{dnd}),
			cut(s("bell-off", 3), states{dnd}),
			lit(s("bell-off", 2), states{dnd}, drawn(FromStart, 0)),
		},
	}
}
