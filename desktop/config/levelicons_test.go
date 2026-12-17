package config

import (
	"io/fs"
	"path"
	"slices"
	"testing"

	"github.com/stubbedev/lys/desktop/resources"
	"github.com/stubbedev/lys/lib/render"
)

func TestLevelIndexFloor(t *testing.T) {
	for _, tc := range []struct {
		percent float64
		n, want int
	}{{0, 8, 0}, {12.5, 8, 1}, {50, 8, 4}, {100, 8, 7}, {100, 3, 2}, {99.9, 3, 2}, {150, 3, 2}, {-5, 3, 0}, {0, 0, 0}} {
		if got := levelIndexFloor(tc.percent, tc.n); got != tc.want {
			t.Errorf("levelIndexFloor(%v, %d) = %d, want %d", tc.percent, tc.n, got, tc.want)
		}
	}
}

// The volume spans 1-33%, 34-66% and 67-100% over three icons, as the
// speaker-icons doc says, and two icons split at 50%.
func TestLevelIndexSpan(t *testing.T) {
	for _, tc := range []struct{ percent, n, want int }{
		{-5, 3, 0},
		{0, 3, 0},
		{1, 3, 0},
		{33, 3, 0},
		{34, 3, 1},
		{35, 3, 1},
		{66, 3, 1},
		{67, 3, 2},
		{100, 3, 2},
		{150, 3, 2},
		{50, 2, 0},
		{51, 2, 1},
		{100, 2, 1},
		{1, 1, 0},
		{100, 1, 0},
		{25, 4, 0},
		{26, 4, 1},
		{75, 4, 2},
		{76, 4, 3},
		{5, 0, 0},
	} {
		if got := levelIndexSpan(tc.percent, tc.n); got != tc.want {
			t.Errorf("levelIndexSpan(%d, %d) = %d, want %d", tc.percent, tc.n, got, tc.want)
		}
	}
}

func TestSignalIndexBuckets(t *testing.T) {
	for _, tc := range []struct {
		strength uint8
		icons    int
		want     int
	}{{0, 3, 0}, {32, 3, 0}, {33, 3, 1}, {100, 3, 2}, {100, 4, 3}, {255, 5, 4}, {50, 0, 0}} {
		if got := SignalIndex(tc.strength, tc.icons); got != tc.want {
			t.Errorf("SignalIndex(%d, %d) = %d, want %d", tc.strength, tc.icons, got, tc.want)
		}
	}
}

func choice(name string, state IconState) IconChoice { return IconChoice{Name: name, State: state} }

// A backlight's level icons split 0-100% into equal bands, the last
// closing at 100%, and its state is bucketed over BrightnessLevels
// however many icons the list holds; none names no icon but keeps the
// state.
func TestBrightnessLevelIconBands(t *testing.T) {
	c := BrightnessConfig{LevelIcons: []string{"low", "high"}}
	for _, tc := range []struct {
		percent float64
		want    IconChoice
	}{
		{-5, choice("low", BrightnessLow)},
		{0, choice("low", BrightnessLow)},
		{33, choice("low", BrightnessLow)},
		{34, choice("low", BrightnessMedium)},
		{49, choice("low", BrightnessMedium)},
		{50, choice("high", BrightnessMedium)},
		{66, choice("high", BrightnessMedium)},
		{67, choice("high", BrightnessHigh)},
		{100, choice("high", BrightnessHigh)},
		{150, choice("high", BrightnessHigh)},
	} {
		if got := c.LevelIcon(tc.percent); got != tc.want {
			t.Errorf("%v%% = %+v, want %+v", tc.percent, got, tc.want)
		}
	}
	if got := (BrightnessConfig{}).LevelIcon(50); got != choice("", BrightnessMedium) {
		t.Errorf("no icons = %+v, want no name in the medium state", got)
	}
}

// A battery's level list is bucketed by its own length and its state by
// BatteryLevels; without a list it shows the alert icon in the alert
// state, never a level.
func TestBatteryLevelIconBuckets(t *testing.T) {
	c := BatteryConfig{LevelIcons: []string{"b0", "b1", "b2", "b3", "b4"}, AlertIcon: "alert"}
	for _, tc := range []struct {
		percent float64
		want    IconChoice
	}{
		{-5, choice("b0", BatteryEmpty)},
		{0, choice("b0", BatteryEmpty)},
		{19.9, choice("b0", BatteryEmpty)},
		{20, choice("b1", BatteryEmpty)},
		{24.9, choice("b1", BatteryEmpty)},
		{25, choice("b1", BatteryLow)},
		{49.9, choice("b2", BatteryLow)},
		{50, choice("b2", BatteryMedium)},
		{74.9, choice("b3", BatteryMedium)},
		{75, choice("b3", BatteryFull)},
		{80, choice("b4", BatteryFull)},
		{100, choice("b4", BatteryFull)},
		{150, choice("b4", BatteryFull)},
	} {
		if got := c.LevelIcon(tc.percent); got != tc.want {
			t.Errorf("%v%% = %+v, want %+v", tc.percent, got, tc.want)
		}
	}
	c.LevelIcons = nil
	if got := c.LevelIcon(60); got != choice("alert", BatteryAlert) || got != c.AlertChoice() {
		t.Errorf("no level list = %+v, want the alert icon in the alert state", got)
	}
}

// The speaker's level list spans 1-100% by its own length and its state
// by SpeakerLevels; muted, or without a list, it is the muted icon in
// the muted state whatever the level.
func TestSpeakerIconSpans(t *testing.T) {
	c := AudioConfig{SpeakerIcons: []string{"quiet", "loud"}, SpeakerIconMuted: "muted"}
	for _, tc := range []struct {
		percent int
		want    IconChoice
	}{
		{0, choice("quiet", SpeakerLow)},
		{1, choice("quiet", SpeakerLow)},
		{33, choice("quiet", SpeakerLow)},
		{34, choice("quiet", SpeakerMedium)},
		{50, choice("quiet", SpeakerMedium)},
		{51, choice("loud", SpeakerMedium)},
		{66, choice("loud", SpeakerMedium)},
		{67, choice("loud", SpeakerHigh)},
		{100, choice("loud", SpeakerHigh)},
		{150, choice("loud", SpeakerHigh)},
	} {
		if got := c.SpeakerIcon(tc.percent, false); got != tc.want {
			t.Errorf("%d%% = %+v, want %+v", tc.percent, got, tc.want)
		}
	}
	for _, percent := range []int{0, 50, 100} {
		if got := c.SpeakerIcon(percent, true); got != choice("muted", SpeakerMuted) {
			t.Errorf("muted at %d%% = %+v, want the muted icon in the muted state", percent, got)
		}
	}
	c.SpeakerIcons = nil
	if got := c.SpeakerIcon(80, false); got != choice("muted", SpeakerMuted) {
		t.Errorf("no level list = %+v, want the muted icon in the muted state", got)
	}
}

// A connected wifi's signal list is bucketed by its own length and its
// state by WifiLevels; without a list it is the connected icon, still in
// the signal's state.
func TestWifiSignalIconBuckets(t *testing.T) {
	c := NetworkConfig{WifiSignalIcons: []string{"weak", "strong"}, WifiConnectedIcon: "connected"}
	for _, tc := range []struct {
		strength uint8
		want     IconChoice
	}{
		{0, choice("weak", WifiZero)},
		{24, choice("weak", WifiZero)},
		{25, choice("weak", WifiLow)},
		{49, choice("weak", WifiLow)},
		{50, choice("strong", WifiHigh)},
		{74, choice("strong", WifiHigh)},
		{75, choice("strong", WifiFull)},
		{100, choice("strong", WifiFull)},
		{255, choice("strong", WifiFull)},
	} {
		if got := c.WifiSignalIcon(tc.strength); got != tc.want {
			t.Errorf("%d%% = %+v, want %+v", tc.strength, got, tc.want)
		}
	}
	c.WifiSignalIcons = nil
	if got := c.WifiSignalIcon(60); got != choice("connected", WifiHigh) {
		t.Errorf("no signal list = %+v, want the connected icon in the high state", got)
	}
}

// A config written with lists of plain icons keeps the names it showed
// before states existed, at every level.
func TestPlainIconListsKeepTheirNames(t *testing.T) {
	battery := BatteryConfig{LevelIcons: []string{"ld-battery-symbolic", "ld-battery-low-symbolic", "ld-battery-medium-symbolic", "ld-battery-full-symbolic"}}
	brightness := BrightnessConfig{LevelIcons: []string{"ld-sun-dim-symbolic", "ld-sun-medium-symbolic", "ld-sun-symbolic"}}
	audio := AudioConfig{SpeakerIcons: []string{"ld-volume-symbolic", "ld-volume-1-symbolic", "ld-volume-2-symbolic"}, SpeakerIconMuted: "ld-volume-x-symbolic"}
	network := NetworkConfig{WifiSignalIcons: []string{"ld-wifi-low-symbolic", "ld-wifi-high-symbolic", "ld-wifi-symbolic"}}
	for percent, want := range map[int]string{0: "ld-battery-symbolic", 24: "ld-battery-symbolic", 25: "ld-battery-low-symbolic", 50: "ld-battery-medium-symbolic", 75: "ld-battery-full-symbolic", 100: "ld-battery-full-symbolic"} {
		if got := battery.LevelIcon(float64(percent)).Name; got != want {
			t.Errorf("battery at %d%% = %q, want %q", percent, got, want)
		}
	}
	for percent, want := range map[int]string{0: "ld-sun-dim-symbolic", 33: "ld-sun-dim-symbolic", 34: "ld-sun-medium-symbolic", 67: "ld-sun-symbolic"} {
		if got := brightness.LevelIcon(float64(percent)).Name; got != want {
			t.Errorf("backlight at %d%% = %q, want %q", percent, got, want)
		}
	}
	for percent, want := range map[int]string{0: "ld-volume-symbolic", 33: "ld-volume-symbolic", 34: "ld-volume-1-symbolic", 66: "ld-volume-1-symbolic", 67: "ld-volume-2-symbolic"} {
		if got := audio.SpeakerIcon(percent, false).Name; got != want {
			t.Errorf("speaker at %d%% = %q, want %q", percent, got, want)
		}
	}
	for strength, want := range map[uint8]string{0: "ld-wifi-low-symbolic", 32: "ld-wifi-low-symbolic", 33: "ld-wifi-high-symbolic", 65: "ld-wifi-high-symbolic", 66: "ld-wifi-symbolic", 255: "ld-wifi-symbolic"} {
		if got := network.WifiSignalIcon(strength).Name; got != want {
			t.Errorf("wifi at %d%% = %q, want %q", strength, got, want)
		}
	}
}

// On the defaults a level change keeps the one animated icon and moves
// only its state; a list of plain icons swaps the name instead.
func TestALevelChangeMovesTheDefaultIconsState(t *testing.T) {
	d := Defaults()
	for _, tc := range []struct {
		module   string
		icon     string
		low, top IconChoice
	}{
		{"battery", BatteryAnimatedIcon, d.Battery.LevelIcon(10), d.Battery.LevelIcon(90)},
		{"brightness", BrightnessAnimatedIcon, d.Brightness.LevelIcon(10), d.Brightness.LevelIcon(90)},
		{"audio", SpeakerAnimatedIcon, d.Audio.SpeakerIcon(10, false), d.Audio.SpeakerIcon(90, false)},
		{"network", WifiAnimatedIcon, d.Network.WifiSignalIcon(10), d.Network.WifiSignalIcon(90)},
	} {
		if tc.low.Name != tc.icon || tc.top.Name != tc.icon {
			t.Errorf("%s: names %q and %q, want %q for both", tc.module, tc.low.Name, tc.top.Name, tc.icon)
		}
		if tc.low.State == tc.top.State {
			t.Errorf("%s: 10%% and 90%% share the state %q", tc.module, tc.low.State)
		}
	}
	d.Battery.LevelIcons = []string{"empty", "full"}
	if low, top := d.Battery.LevelIcon(10), d.Battery.LevelIcon(90); low.Name == top.Name {
		t.Errorf("a plain list keeps the name %q across levels", low.Name)
	}
}

// The microphone shows one icon in two states: the live icon in the on
// state while the input is live, the muted icon in the off state while
// it is muted, so the default animated icon draws the change.
func TestMicIconChoices(t *testing.T) {
	for _, tc := range []struct {
		name  string
		muted bool
		shown string
		state IconState
	}{
		{"live", false, MicAnimatedIcon, MicOn},
		{"muted", true, MicAnimatedIcon, MicOff},
	} {
		if got := DefaultsMicrophone().MicIcon(tc.muted); got != (IconChoice{Name: tc.shown, State: tc.state}) {
			t.Errorf("%s = %+v, want %s in the %s state", tc.name, got, tc.shown, tc.state)
		}
	}
	plain := MicrophoneConfig{IconLive: "mic", IconMuted: "mic-off"}
	if got := plain.MicIcon(false); got != choice("mic", MicOn) {
		t.Errorf("a plain live icon = %+v, want mic in the on state", got)
	}
	if got := plain.MicIcon(true); got != choice("mic-off", MicOff) {
		t.Errorf("a plain muted icon = %+v, want mic-off in the off state", got)
	}
}

// withVpnMarks is in and each markable state of in marked by each mark.
func withVpnMarks(in []IconState) []IconState {
	out := slices.Clone(in)
	for _, m := range []VpnMark{VpnMarkConnected, VpnMarkConnecting} {
		for _, s := range in {
			if marked := s.MarkedBy(m); marked != s {
				out = append(out, marked)
			}
		}
	}
	return out
}

func TestAVpnMarksOnlyTheLinksConnectedStates(t *testing.T) {
	for _, tc := range []struct {
		state IconState
		mark  VpnMark
		want  IconState
	}{
		{WifiFull, VpnMarkConnected, "full-vpn"},
		{WifiZero, VpnMarkConnecting, "zero-vpn-connecting"},
		{WiredConnected, VpnMarkConnected, "connected-vpn"},
		{WifiFull, VpnUnmarked, WifiFull},
		{WifiAcquiring, VpnMarkConnected, WifiAcquiring},
		{WifiOffline, VpnMarkConnecting, WifiOffline},
		{WifiDisabled, VpnMarkConnected, WifiDisabled},
		{WiredDisconnected, VpnMarkConnected, WiredDisconnected},
	} {
		if got := tc.state.MarkedBy(tc.mark); got != tc.want {
			t.Errorf("%q marked by %d = %q, want %q", tc.state, tc.mark, got, tc.want)
		}
	}
}

// The animated icons lys bundles declare exactly the states of their
// module's vocabulary, so a state the bar picks always exists and the
// icon has none the bar never picks.
func TestTheBundledAnimatedIconsDeclareTheirVocabulary(t *testing.T) {
	for icon, vocabulary := range map[string][]IconState{
		WifiAnimatedIcon:          withVpnMarks(append([]IconState{WifiDisabled, WifiOffline, WifiAcquiring}, WifiLevels...)),
		WiredAnimatedIcon:         withVpnMarks([]IconState{WiredConnected, WiredAcquiring, WiredDisconnected}),
		BatteryAnimatedIcon:       append([]IconState{BatteryCharging, BatteryAlert}, BatteryLevels...),
		BrightnessAnimatedIcon:    BrightnessLevels,
		SpeakerAnimatedIcon:       append([]IconState{SpeakerMuted}, SpeakerLevels...),
		MicAnimatedIcon:           {MicOn, MicOff},
		BluetoothAnimatedIcon:     {BluetoothDisabled, BluetoothDisconnected, BluetoothConnected, BluetoothSearching},
		NotificationAnimatedIcon:  {NotificationIdle, NotificationUnread, NotificationDnd},
		IdleInhibitAnimatedIcon:   {IdleInhibitActive, IdleInhibitInactive},
		ControlCenterAnimatedIcon: {ControlCenterClosed, ControlCenterOpen},
		TreemanAnimatedIcon:       {TreemanReady, TreemanPreparing, TreemanTearingDown, TreemanTearingDownPreparing, TreemanFailed, TreemanFailedPreparing, TreemanFailedTearingDown, TreemanFailedTearingDownPreparing},
	} {
		svg, err := fs.ReadFile(resources.Icons, path.Join(resources.IconsDir, icon+".svg"))
		if err != nil {
			t.Errorf("%s is not bundled: %v", icon, err)
			continue
		}
		decoded, err := render.LoadStatefulSVG(svg, 16, 16, render.StrokeRegular)
		if err != nil || decoded.Stateful() == nil {
			t.Errorf("%s does not decode as a stateful icon: %v", icon, err)
			continue
		}
		want := make([]string, len(vocabulary))
		for i, s := range vocabulary {
			want[i] = string(s)
		}
		got := slices.Clone(decoded.Stateful().States())
		slices.Sort(got)
		slices.Sort(want)
		if !slices.Equal(got, want) {
			t.Errorf("%s declares %v, its module's vocabulary is %v", icon, got, want)
		}
	}
}

// Every icon a module shows by default and every state those defaults
// pick at any level is one the bundled animated icon declares.
func TestEveryDefaultStateIsDeclared(t *testing.T) {
	d := Defaults()
	var choices []IconChoice
	for percent := -5; percent <= 105; percent++ {
		choices = append(choices,
			d.Battery.LevelIcon(float64(percent)),
			d.Brightness.LevelIcon(float64(percent)),
			d.Audio.SpeakerIcon(percent, false),
			d.Audio.SpeakerIcon(percent, true),
			d.Microphone.MicIcon(false),
			d.Microphone.MicIcon(true),
			d.Network.WifiSignalIcon(uint8(max(percent, 0))),
		)
	}
	for _, m := range []VpnMark{VpnMarkConnected, VpnMarkConnecting} {
		for _, level := range WifiLevels {
			choices = append(choices, IconChoice{Name: d.Network.WifiConnectedIcon, State: level.MarkedBy(m)})
		}
		choices = append(choices, IconChoice{Name: d.Network.WiredConnectedIcon, State: WiredConnected.MarkedBy(m)})
	}
	for _, icon := range d.IdleInhibit.Icons() {
		choices = append(choices, icon.IconChoice)
	}
	for _, a := range TreemanActivities() {
		choices = append(choices, d.Treeman.ActivityIcon(a))
	}
	choices = append(choices, d.ControlCenter.IconWhile(false), d.ControlCenter.IconWhile(true))
	for _, m := range []BarModule{ModuleAudio, ModuleMicrophone, ModuleBattery, ModuleBluetooth, ModuleBrightness, ModuleNetwork, ModuleNotifications, ModuleIdleInhibit} {
		pre, _ := d.ModuleIcon(m)
		sample, _ := d.SampleIcon(m)
		choices = append(choices, pre.IconChoice, sample.IconChoice)
	}
	declared := map[string][]string{}
	for _, c := range choices {
		states, ok := declared[c.Name]
		if !ok {
			svg, err := fs.ReadFile(resources.Icons, path.Join(resources.IconsDir, c.Name+".svg"))
			if err != nil {
				t.Fatalf("default icon %s is not bundled: %v", c.Name, err)
			}
			decoded, err := render.LoadStatefulSVG(svg, 16, 16, render.StrokeRegular)
			if err != nil {
				t.Fatalf("default icon %s is not stateful: %v", c.Name, err)
			}
			states = decoded.Stateful().States()
			declared[c.Name] = states
		}
		if !slices.Contains(states, string(c.State)) {
			t.Errorf("%s is put in %q, which it does not declare (%v)", c.Name, c.State, states)
		}
	}
}

// The bar's samples showed each module's pre-report icon beside a label
// of another state: Keep Awake's bed beside "On", the battery's alert at
// 45%, the network's weakest signal. Every sample's icon is the icon of
// the state its label reads, from the same sampled values.
func TestEverySampleIconIsItsSampledStatesIcon(t *testing.T) {
	c := Defaults()
	for m, want := range map[BarModule]IconChoice{
		ModuleAudio:       c.Audio.SpeakerIcon(sampleSpeakerPercent, false),
		ModuleBattery:     c.Battery.LevelIcon(sampleBatteryPercent),
		ModuleBrightness:  c.Brightness.LevelIcon(sampleBrightnessPercent),
		ModuleNetwork:     c.Network.WifiSignalIcon(sampleWifiStrength),
		ModuleIdleInhibit: {Name: c.IdleInhibit.IconActive, State: IdleInhibitActive},
		ModuleRecorder:    {Name: c.Recorder.IconRecording},
		ModuleBitwarden:   {Name: c.Bitwarden.IconUnlocked},
		ModuleNightlight:  {Name: c.Nightlight.IconOff},
	} {
		icon, ok := c.SampleIcon(m)
		if !ok || icon.IconChoice != want {
			t.Errorf("%s's sample shows %+v, want %+v", m, icon.IconChoice, want)
		}
		if pre, _ := c.ModuleIcon(m); m != ModuleNightlight && pre.IconChoice == icon.IconChoice {
			t.Errorf("%s's sample still shows its pre-report icon %+v", m, pre.IconChoice)
		}
	}
	samples := PlaceholderSamples("modules.battery.format")
	if samples["percent"] != itoa(sampleBatteryPercent) {
		t.Errorf("the battery's label samples %q, its icon %d%%", samples["percent"], sampleBatteryPercent)
	}
	if icon, ok := c.SampleIcon(ModuleCPU); !ok || icon != c.CPU.Icon() {
		t.Errorf("the CPU's sample shows %+v, want its one icon", icon)
	}
}

// Each activity has its own state, and the fixed icons fall back from a
// failure to a teardown to a setup to rest.
func TestTreemanActivityPicksItsStateAndIcon(t *testing.T) {
	c := TreemanConfig{IconName: "rest", IconPreparing: "up", IconTearingDown: "down", IconFailed: "x"}
	for _, tc := range []struct {
		activity TreemanActivity
		state    IconState
		icon     string
	}{
		{TreemanActivity{}, TreemanReady, "rest"},
		{TreemanActivity{Preparing: true}, TreemanPreparing, "up"},
		{TreemanActivity{TearingDown: true}, TreemanTearingDown, "down"},
		{TreemanActivity{TearingDown: true, Preparing: true}, TreemanTearingDownPreparing, "down"},
		{TreemanActivity{Failed: true}, TreemanFailed, "x"},
		{TreemanActivity{Failed: true, Preparing: true}, TreemanFailedPreparing, "x"},
		{TreemanActivity{Failed: true, TearingDown: true}, TreemanFailedTearingDown, "x"},
		{TreemanActivity{Failed: true, TearingDown: true, Preparing: true}, TreemanFailedTearingDownPreparing, "x"},
	} {
		if got := c.ActivityIcon(tc.activity); got != (IconChoice{Name: tc.icon, State: tc.state}) {
			t.Errorf("%+v: %+v, want %s in %s", tc.activity, got, tc.icon, tc.state)
		}
	}
	seen := map[IconState]TreemanActivity{}
	for _, a := range TreemanActivities() {
		if prev, ok := seen[a.State()]; ok {
			t.Errorf("%+v and %+v share state %q", prev, a, a.State())
		}
		seen[a.State()] = a
	}
	if len(seen) != 8 {
		t.Errorf("%d activities, want all eight", len(seen))
	}
}
