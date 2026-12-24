package capture

import (
	"slices"
	"testing"

	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/ctl/ops/opstest"
	"github.com/stubbedev/lys/lib/wmipc"
)

const (
	refused = "this can show a window that is not to be reached"
	shot    = `{"file":"/p/shot.png"}`
)

// onScreen is foot with the focus on DP-1, and the denied vault.
func onScreen(vault wmipc.Window) []wmipc.Window {
	vault.ID, vault.AppID = 7, "vault"
	return []wmipc.Window{{ID: 3, AppID: "foot", Output: "DP-1", Rect: wmipc.Rect{Width: 50, Height: 50}, Focused: true, Stack: new(int)}, vault}
}

func denied(verb, args string) opstest.Case {
	return opstest.Case{Verb: verb, Args: args, Denied: opstest.Denied{op.App: {"vault"}}}
}

func TestAPictureShowsNoWindowPastTheLimits(t *testing.T) {
	onLeft := wmipc.Window{Output: "DP-1", Rect: wmipc.Rect{X: 10, Width: 20, Height: 20}, Stack: new(int)}
	onRight := wmipc.Window{Output: "DP-2", Rect: wmipc.Rect{X: 110, Width: 20, Height: 20}, Stack: new(int)}
	across := wmipc.Window{Output: "DP-2", Rect: wmipc.Rect{X: 90, Width: 20, Height: 20}, Stack: new(int)}
	hidden := wmipc.Window{Output: "DP-1", Rect: wmipc.Rect{X: 10, Width: 20, Height: 20}}
	for _, tc := range []struct {
		verb, args string
		vault      wmipc.Window
		overview   bool
		did        string
	}{
		{"output", `{"output":"DP-1"}`, onLeft, false, ""},
		{"output", `{}`, onLeft, false, ""},
		{"output", `{"output":"DP-1"}`, across, false, ""},
		{"output", `{"output":"DP-1"}`, onRight, false, "capture output DP-1"},
		{"output", `{}`, onRight, false, "capture output DP-1"},
		{"output", `{"output":"DP-2"}`, onRight, false, ""},
		{"output", `{"output":"HDMI-A-1"}`, onRight, false, ""},
		{"output", `{"output":"HDMI-A-1"}`, onLeft, false, "capture output HDMI-A-1"},
		{"output", `{"output":"DP-1"}`, hidden, false, "capture output DP-1"},
		{"output", `{"output":"DP-1"}`, hidden, true, ""},
		{"region", `{}`, onRight, false, ""},
		{"region", `{}`, hidden, false, "capture region"},
		{"screen", `{}`, onRight, false, ""},
		{"screen", `{}`, hidden, false, "capture screen"},
		{"text", `{}`, onRight, false, ""},
		{"text", `{}`, hidden, false, "read text"},
		{"qr", `{}`, onRight, false, ""},
		{"qr", `{}`, hidden, false, "read qr"},
		{"color", `{}`, onLeft, false, "pick {Format: NoLoupe:false Copy:false}"},
	} {
		fake := &fakeShell{windows: onScreen(tc.vault), overview: tc.overview}
		c := denied(tc.verb, tc.args)
		want := []string(nil)
		if tc.did == "" {
			c.Fails = "the fake service: " + refused
		} else {
			want = []string{tc.did}
			switch tc.verb {
			case "text", "qr":
				c.Want = `{"text":"two\nlines"}`
			case "color":
				c.Want = `{"color":"#102030"}`
			default:
				c.Want = shot
			}
		}
		c.Run(t, noun(fake.services()))
		if !slices.Equal(fake.calls, want) {
			t.Errorf("%s %s with the vault at %+v called %q, want %q", tc.verb, tc.args, tc.vault, fake.calls, want)
		}
	}
}

func TestAWindowThatOpensMeanwhileIsNotShown(t *testing.T) {
	for _, verb := range []string{"region", "output", "screen", "text", "qr"} {
		vault := onScreen(wmipc.Window{Output: "DP-1", Stack: new(int)})[1]
		fake := &fakeShell{windows: onScreen(vault)[:1], opens: &vault}
		c := denied(verb, "{}")
		c.Fails = "the fake service: " + refused
		c.Run(t, noun(fake.services()))
	}
}

func TestAPictureOfAWindowIsOfOneWithinTheLimits(t *testing.T) {
	vault := wmipc.Window{Output: "DP-1", Stack: new(int)}
	vaultFocused := onScreen(vault)
	vaultFocused[0].Focused, vaultFocused[1].Focused = false, true
	for _, tc := range []struct {
		args    string
		windows []wmipc.Window
		fails   string
	}{
		{`{"window":3}`, onScreen(vault), ""},
		{`{}`, onScreen(vault), ""},
		{`{"window":7}`, onScreen(vault), "no window lys-wm-7"},
		{`{"window":9}`, onScreen(vault), "no window lys-wm-9"},
		{`{}`, vaultFocused, "no window that can be reached has the focus"},
	} {
		fake := &fakeShell{windows: tc.windows}
		c := denied("window", tc.args)
		want := []string{"capture window lys-wm-3"}
		if c.Want = shot; tc.fails != "" {
			c.Want, c.Fails, want = "", "the fake service: "+tc.fails, nil
		}
		c.Run(t, noun(fake.services()))
		if !slices.Equal(fake.calls, want) {
			t.Errorf("%s called %q, want %q", tc.args, fake.calls, want)
		}
	}
}

func TestNothingIsRecordedWhileAWindowPastTheLimitsIsOpen(t *testing.T) {
	for _, tc := range []struct{ verb, args, answer, did string }{
		{"start", `{}`, `{"file":"/v/new.mp4"}`, "start"},
		{"resume", `{}`, `{}`, "resume"},
		{"replay", `{"state":"on"}`, `{"replay":true}`, "arm"},
		{"save-replay", `{}`, `{"file":"/v/replay.mp4"}`, "save"},
	} {
		open := onScreen(wmipc.Window{Output: "DP-1", Minimized: true})
		fake := &fakeShell{windows: open}
		c := denied(tc.verb, tc.args)
		c.Fails = "the fake service: " + refused
		c.Run(t, noun(fake.services()))
		if len(fake.calls) != 0 {
			t.Errorf("%s called %q", tc.verb, fake.calls)
		}
		fake = &fakeShell{windows: open[:1]}
		c.Fails, c.Want = "", tc.answer
		c.Run(t, noun(fake.services()))
		if !slices.Equal(fake.calls, []string{tc.did}) {
			t.Errorf("%s called %q", tc.verb, fake.calls)
		}
	}
	for _, tc := range []struct{ verb, args, answer string }{
		{"stop", `{}`, `{"file":"/v/a.mp4"}`}, {"pause", `{}`, `{}`}, {"replay", `{"state":"off"}`, `{"replay":false}`},
	} {
		c := denied(tc.verb, tc.args)
		c.Want = tc.answer
		c.Run(t, noun((&fakeShell{windows: onScreen(wmipc.Window{})}).services()))
	}
}
