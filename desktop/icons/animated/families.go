package animated

import (
	"slices"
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

func s(icon string, path int) Stroke { return lucideStroke{icon: icon, path: path} }

func a(art, id string) Stroke { return artStroke{art: art, id: id} }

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
	return Layer{Stroke: stroke, States: in, Loop: l, Motion: faded}
}

// Families are the animated icons lys bundles, one per module.
func Families() []Family {
	return []Family{wifi(), wired(), battery(), brightness(), speaker(), microphone(), bluetooth(), notifications(), idleInhibit(), controlCenter(), treeman()}
}

const (
	blendTime     = 320 * time.Millisecond
	sproutTime    = 160 * time.Millisecond
	sproutStagger = 30 * time.Millisecond
	growTime      = 1400 * time.Millisecond
)

var blended = Blend{Duration: blendTime, Easing: EaseInOut}

func posed(stroke Stroke, in states, pose Pose) Layer {
	return Layer{Stroke: stroke, States: in, Pose: &pose}
}

func toned(l Layer) Layer {
	l.Dim = true
	return l
}

// idleInhibit is an eye: open while something holds the session awake,
// its lids closing over the pupil into a sleeping eye with lashes while
// idle may come.
func idleInhibit() Family {
	const (
		active   = config.IdleInhibitActive
		inactive = config.IdleInhibitInactive
	)
	both := states{active, inactive}
	closing := func(shape string) Pose {
		return Pose{States: states{inactive}, Shape: a("idle-inhibit", shape), Blend: blended}
	}
	layers := []Layer{
		toned(posed(a("idle-inhibit", "white"), both, closing("white-closed"))),
		posed(a("idle-inhibit", "lid-upper"), both, closing("lid-closed")),
		posed(a("idle-inhibit", "lid-lower"), both, closing("lid-closed")),
		posed(a("idle-inhibit", "pupil"), both, closing("pupil-closed")),
	}
	for i, lash := range []string{"lash-middle", "lash-left", "lash-right"} {
		sprout := Motion{Transition: Draw, Duration: sproutTime, Delay: time.Duration(i) * sproutStagger, Easing: EaseOut, Origin: FromStart}
		layers = append(layers, lit(a("idle-inhibit", lash), states{inactive}, sprout))
	}
	return Family{
		Name:    config.IdleInhibitAnimatedIcon,
		States:  both,
		Initial: inactive,
		Layers:  layers,
	}
}

// marked is each of in, then each of in marked by each of marks.
func marked(in states, marks ...config.VpnMark) states {
	out := append(states{}, in...)
	for _, m := range marks {
		for _, st := range in {
			out = append(out, st.MarkedBy(m))
		}
	}
	return out
}

// vpnMarks are the marks a VPN puts on the link: connected and
// connecting.
var vpnMarks = []config.VpnMark{config.VpnMarkConnected, config.VpnMarkConnecting}

// chase runs a quarter of a closed stroke around it, as wired links
// and VPNs being brought up show.
var chase = &Loop{Direction: Segment, Duration: 1200 * time.Millisecond, Easing: Linear, Segment: 0.25}

// locked is a VPN's lock in a link glyph, named by its art prefix: a
// piece of its body chasing around the body's track while the VPN
// connects, and once it is connected the body drawn on and filled in,
// a shut lock.
func locked(lock string, at states) []Layer {
	connected, connecting := marked(at, config.VpnMarkConnected)[len(at):], marked(at, config.VpnMarkConnecting)[len(at):]
	body := a("vpn-lock", lock+"-body")
	return []Layer{
		lit(a("vpn-lock", lock+"-fill"), connected, Motion{Transition: Fade, Duration: fadeTime, Delay: drawTime, Easing: EaseInOut}),
		lit(body, connected, drawn(FromStart, stagger)),
		track(body, connecting),
		looping(body, connecting, chase),
	}
}

// wifi is Lucide's Wi-Fi glyph lit arc by arc with the signal. While a
// VPN marks it the dot fades and the inner arc folds down into a lock's
// shackle, which keeps the inner arc's part in the signal, over a lock
// body drawn where the dot was.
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
	dot, outer, middle, slash := s("wifi", 0), s("wifi", 1), s("wifi", 2), s("wifi-off", 6)
	inner := a("vpn-lock", "wifi-inner")
	levels := config.WifiLevels
	vpn := marked(levels, vpnMarks...)[len(levels):]
	every := append(states{disabled, offline, acquiring}, marked(levels, vpnMarks...)...)
	unlocked := states{disabled, offline, acquiring, zero, low, high, full}
	shackle := func(l Layer) Layer {
		l.Pose = &Pose{States: slices.DeleteFunc(slices.Clone(l.States), func(st config.IconState) bool { return !slices.Contains(vpn, st) }), Shape: a("vpn-lock", "wifi-lock-shackle"), Blend: blended}
		return l
	}
	lifted := states{low, high, full}
	layers := []Layer{
		track(dot, unlocked),
		shackle(track(inner, every)),
		track(middle, every),
		track(outer, every),
		lit(dot, levels, faded),
		shackle(lit(inner, marked(lifted, vpnMarks...), drawn(FromMiddle, 0))),
		lit(middle, marked(states{high, full}, vpnMarks...), drawn(FromMiddle, stagger)),
		lit(outer, marked(states{full}, vpnMarks...), drawn(FromMiddle, 2*stagger)),
		looping(inner, states{acquiring}, pulse),
		looping(middle, states{acquiring}, pulse),
		looping(outer, states{acquiring}, pulse),
		lit(slash, states{disabled}, drawn(FromStart, 0)),
	}
	return Family{
		Name:    config.WifiAnimatedIcon,
		States:  every,
		Initial: offline,
		Layers:  append(layers, locked("wifi-lock", levels)...),
	}
}

// wired is Lucide's Ethernet port with its pins drawn in while
// connected. While a VPN marks it the pins give way to a lock in the
// port.
func wired() Family {
	const (
		connected    = config.WiredConnected
		acquiring    = config.WiredAcquiring
		disconnected = config.WiredDisconnected
	)
	plugged := marked(states{connected}, vpnMarks...)
	body := s("ethernet-port", 3)
	layers := []Layer{
		cut(body, plugged),
		track(body, states{connected, acquiring}),
		looping(body, states{acquiring}, chase),
		lit(a("vpn-lock", "wired-lock-shackle"), plugged[1:], drawn(FromStart, 0)),
	}
	for i, pin := range []int{4, 0, 1, 2} {
		layers = append(layers, lit(s("ethernet-port", pin), states{connected}, drawn(FromStart, time.Duration(i)*stagger/2)))
	}
	for i := range 6 {
		layers = append(layers, cut(s("unplug", i), states{disconnected}))
	}
	return Family{
		Name:    config.WiredAnimatedIcon,
		States:  append(plugged, acquiring, disconnected),
		Initial: disconnected,
		Layers:  append(layers, locked("wired-lock", states{connected})...),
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

// controlCenter is two switches, one off and one on, that slide over
// while the control center is open: each knob glides along its track
// and the tone under it follows, filling the track it turns on.
func controlCenter() Family {
	const (
		closed = config.ControlCenterClosed
		open   = config.ControlCenterOpen
	)
	both := states{closed, open}
	flip := func(shape string, delay time.Duration) Pose {
		return Pose{States: states{open}, Shape: a("control-center", shape), Blend: Blend{Duration: blendTime, Delay: delay, Easing: EaseInOut}}
	}
	const follow = 40 * time.Millisecond
	return Family{
		Name:    config.ControlCenterAnimatedIcon,
		States:  both,
		Initial: closed,
		Layers: []Layer{
			toned(posed(a("control-center", "fill-top"), both, flip("fill-top-on", 0))),
			toned(posed(a("control-center", "fill-bottom"), both, flip("fill-bottom-off", follow))),
			cut(a("control-center", "track-top"), both),
			cut(a("control-center", "track-bottom"), both),
			posed(a("control-center", "knob-top"), both, flip("knob-top-on", 0)),
			posed(a("control-center", "knob-bottom"), both, flip("knob-bottom-off", follow)),
		},
	}
}

// treeman is a repository and its worktrees: the repository a ring at
// the top, a trunk, and two branches curving out into a ring each. The
// left branch shows worktrees ending, the right those being set up, so
// both show while they happen together. While one is set up, the right
// branch waits faint and grows from the trunk halfway round its ring
// again and again; while one is torn down, the left one waits faint and
// flows from halfway round its ring back into the trunk again and again.
// Held still, each stops halfway, apart from the resting tree. On a
// failure the left ring unwinds to the branch's end and a cross the
// ring's size is drawn in its place.
func treeman() Family {
	var every, endingLeft, tearingDown, failed, settingUp, idleRight states
	for _, act := range config.TreemanActivities() {
		st := act.State()
		every = append(every, st)
		switch act.Ending {
		case config.TreemanEndingTearingDown:
			tearingDown = append(tearingDown, st)
		case config.TreemanEndingFailed:
			failed = append(failed, st)
			endingLeft = append(endingLeft, st)
		default:
			endingLeft = append(endingLeft, st)
		}
		if act.Preparing {
			settingUp = append(settingUp, st)
		} else {
			idleRight = append(idleRight, st)
		}
	}
	sprout := Motion{Transition: Draw, Duration: blendTime, Easing: EaseOut, Origin: FromStart}
	flow := &Loop{Direction: Grow, Duration: growTime, Easing: EaseInOut}
	return Family{
		Name:    config.TreemanAnimatedIcon,
		States:  every,
		Initial: config.TreemanActivity{}.State(),
		Layers: []Layer{
			cut(a("treeman", "root"), every),
			cut(a("treeman", "trunk"), every),
			{Stroke: a("treeman", "branch-left"), States: endingLeft, Motion: sprout, Pose: &Pose{States: failed, Keep: 1, Blend: blended}},
			track(a("treeman", "branch-left"), tearingDown),
			{Stroke: a("treeman", "flow-left"), States: tearingDown, Motion: Motion{Transition: Fade, Duration: fadeTime, Easing: EaseInOut, Origin: FromEnd}, Loop: flow},
			lit(a("treeman", "cross-a"), failed, drawn(FromMiddle, 0)),
			lit(a("treeman", "cross-b"), failed, drawn(FromMiddle, stagger)),
			{Stroke: a("treeman", "branch-right"), States: idleRight, Motion: sprout},
			track(a("treeman", "branch-right"), settingUp),
			looping(a("treeman", "flow-right"), settingUp, flow),
		},
	}
}
