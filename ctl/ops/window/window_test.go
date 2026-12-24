package window

import (
	"context"
	"encoding/json/jsontext"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/ctl/cli/actiontest"
	"github.com/stubbedev/lys/ctl/cli/clitest"
	"github.com/stubbedev/lys/ctl/locale"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/lib/wmipc"
)

// fakeWindows is a terminal with the focus, an editor on workspace 2 and
// a minimized music player.
type fakeWindows struct {
	actiontest.Recorder

	windows []wmipc.WindowDetails
}

func newFake() *fakeWindows {
	return &fakeWindows{windows: []wmipc.WindowDetails{
		{ID: 3, AppID: "foot", Title: "~", PID: 42, Workspace: 1, Output: "DP-1", Rect: wmipc.Rect{X: 10, Y: 20, Width: 300, Height: 200}, Focused: true, Floating: true},
		{ID: 7, AppID: "editor", Title: "notes", Workspace: 2, Output: "DP-1", Urgent: true, Maximized: true},
		{ID: 9, AppID: "music", Title: "Radio", Output: "DP-2", Minimized: true, Scratchpad: "sound"},
	}}
}

func (f *fakeWindows) DispatchOn(ctx context.Context, window *wmipc.WindowID, actions ...string) error {
	if window == nil {
		return f.Dispatch(ctx, actions...)
	}
	if err := f.there(*window); err != nil {
		return err
	}
	aimed := make([]string, len(actions))
	for i, a := range actions {
		aimed[i] = on(*window, a)
	}
	return f.Dispatch(ctx, aimed...)
}

func on(window wmipc.WindowID, action string) string { return fmt.Sprintf("on %d: %s", window, action) }

func (f *fakeWindows) there(window wmipc.WindowID) error {
	if !slices.ContainsFunc(f.windows, func(w wmipc.WindowDetails) bool { return w.ID == window }) {
		return wmipc.NotFound("no window %d", window)
	}
	return nil
}

func (f *fakeWindows) DispatchTo(ctx context.Context, window *wmipc.WindowID, act func(*wmipc.WindowID) string) error {
	if window != nil {
		if err := f.there(*window); err != nil {
			return err
		}
	}
	return f.Dispatch(ctx, act(window))
}

func (f *fakeWindows) DispatchAnywhere(ctx context.Context, action string) error {
	return f.Dispatch(ctx, action)
}

func (f *fakeWindows) WindowDetails(context.Context) ([]wmipc.WindowDetails, error) {
	return slices.Clone(f.windows), f.Failure
}

func (f *fakeWindows) Windows(context.Context) ([]wmipc.Window, error) {
	var windows []wmipc.Window
	for _, w := range f.windows {
		windows = append(windows, w.Window)
	}
	return windows, f.Failure
}

func (f *fakeWindows) ActiveWindowDetails(context.Context) (wmipc.WindowDetails, error) {
	for _, w := range f.windows {
		if w.Focused {
			return w, f.Failure
		}
	}
	return wmipc.WindowDetails{}, wmipc.NotFound("no window has the focus")
}

func (f *fakeWindows) PickWindow(context.Context) (wmipc.WindowID, error) { return 7, f.Failure }

func (f *fakeWindows) Icon(_ context.Context, window wmipc.WindowID, size int) (wmipc.IconImage, error) {
	if window != 3 {
		return wmipc.IconImage{}, wmipc.NotFound("no icon for window %d", window)
	}
	return wmipc.IconImage{Size: size, Scale: 1, PNG: []byte("png")}, f.Failure
}

func (f *fakeWindows) Workspaces(context.Context) ([]wmipc.Workspace, error) {
	return []wmipc.Workspace{{ID: 1, Output: "DP-1"}, {ID: 2, Name: "chat", Output: "DP-1"}}, f.Failure
}

func (f *fakeWindows) Outputs(context.Context) ([]wmipc.Output, error) {
	return []wmipc.Output{{Name: "DP-1", Description: "LG"}}, f.Failure
}

func (f *fakeWindows) Scratchpads(context.Context) ([]wmipc.Scratchpad, error) {
	return []wmipc.Scratchpad{{Name: "sound", Output: "DP-2"}}, f.Failure
}

func start() (op.Noun, *actiontest.Recorder) {
	fake := newFake()
	return noun(clitest.Service[windows](fake)), &fake.Recorder
}

func run(fake *fakeWindows, args ...string) clitest.Outcome {
	return clitest.Run(noun(clitest.Service[windows](fake)), append([]string{"window"}, args...)...)
}

func TestReading(t *testing.T) {
	for _, tc := range []struct {
		args string
		want clitest.Outcome
	}{
		{"list", clitest.Outcome{Out: "*\t3\tfoot\t~\t1\tDP-1\tfloating\n-\t7\teditor\tnotes\t2\tDP-1\turgent, maximized\n-\t9\tmusic\tRadio\tsound\tDP-2\tminimized\n"}},
		{"show", clitest.Outcome{Out: "ID\t3\nApp\tfoot\nTitle\t~\nWorkspace\t1\nOutput\tDP-1\nState\tfloating\nPosition\t10,20\nSize\t300x200\nProcess\t42\n"}},
		{"show 9", clitest.Outcome{Out: "ID\t9\nApp\tmusic\nTitle\tRadio\nWorkspace\tsound\nOutput\tDP-2\nState\tminimized\nPosition\t0,0\nSize\t0x0\nProcess\t0\n"}},
		{"show 4", clitest.Outcome{Status: 1, Err: "lysctl window show: the fake service: no window 4\n"}},
		{"pick", clitest.Outcome{Out: "7\n"}},
		{"pick --json", clitest.Outcome{Out: `{"id":7}` + "\n"}},
		{"icon 3", clitest.Outcome{Out: "png"}},
		{"icon 3 --size 16 --json", clitest.Outcome{Out: `{"size":16,"scale":1,"png":"cG5n"}` + "\n"}},
		{"icon 7", clitest.Outcome{Status: 1, Err: "lysctl window icon: the fake service: no icon for window 7\n"}},
		{"float", clitest.Outcome{Out: "on\n"}},
		{"float --json", clitest.Outcome{Out: `{"on":true}` + "\n"}},
		{"fullscreen", clitest.Outcome{Out: "off\n"}},
		{"maximize", clitest.Outcome{Out: "off\n"}},
		{"pin", clitest.Outcome{Out: "off\n"}},
		{"swallow", clitest.Outcome{Out: "off\n"}},
	} {
		fake := newFake()
		if got := run(fake, strings.Fields(tc.args)...); got != tc.want || len(fake.Actions) != 0 {
			t.Errorf("%s: got %+v and ran %q, want %+v", tc.args, got, fake.Actions, tc.want)
		}
	}
}

func TestTheJSONOfAWindowIsLysWMs(t *testing.T) {
	got := run(newFake(), "show", "--json")
	for _, want := range []string{`"id":3`, `"app_id":"foot"`, `"rect":{"x":10,"y":20,"width":300,"height":200}`, `"focused":true`, `"content_type":"none"`} {
		if !strings.Contains(got.Out, want) {
			t.Errorf("%s is not in %s", want, got.Out)
		}
	}
}

func TestAStateIsSetAndAnswered(t *testing.T) {
	terminal := func(f *fakeWindows) *wmipc.WindowDetails { return &f.windows[0] }
	for _, tc := range []struct {
		args   string
		change func(*fakeWindows)
		out    string
		action string
	}{
		{"float on", nil, "on\n", ""},
		{"float off", nil, "off\n", "togglefloating"},
		{"float toggle", nil, "off\n", "togglefloating"},
		{"float toggle", func(f *fakeWindows) { terminal(f).Floating = false }, "on\n", "togglefloating"},
		{"fullscreen on", nil, "on\n", "fullscreen on"},
		{"fullscreen toggle", func(f *fakeWindows) { terminal(f).Fullscreen = true }, "off\n", "fullscreen off"},
		{"fullscreen toggle --fake", nil, "on\n", "fullscreen on fake"},
		{"fullscreen toggle --fake", func(f *fakeWindows) { terminal(f).ClientFullscreen = true }, "off\n", "fullscreen off fake"},
		{"maximize toggle", nil, "on\n", "maximize on"},
		{"pin off", nil, "off\n", "pin off"},
		{"pin toggle", func(f *fakeWindows) { terminal(f).Pinned = true }, "off\n", "pin off"},
		{"swallow toggle", nil, "on\n", "swallow on"},
		{"swallow toggle", func(f *fakeWindows) { f.windows[2].SwallowedBy = 3 }, "off\n", "swallow off"},
		{"float toggle --window 7", nil, "on\n", on(7, "togglefloating")},
		{"float off -w 7", nil, "off\n", ""},
		{"maximize toggle --window 7", nil, "off\n", on(7, "maximize off")},
		{"pin on --window 7", nil, "on\n", on(7, "pin on")},
		{"fullscreen on --fake --window 7", nil, "on\n", on(7, "fullscreen on fake")},
		{"swallow toggle --window 7", func(f *fakeWindows) { f.windows[2].SwallowedBy = 7 }, "off\n", on(7, "swallow off")},
	} {
		fake := newFake()
		if tc.change != nil {
			tc.change(fake)
		}
		got := run(fake, strings.Fields(tc.args)...)
		if (got != clitest.Outcome{Out: tc.out}) || strings.Join(fake.Actions, ";") != tc.action {
			t.Errorf("%s: got %+v and ran %q, want %q and %q", tc.args, got, fake.Actions, tc.out, tc.action)
		}
	}
}

func TestAStateNeedsAFocusedWindow(t *testing.T) {
	for _, verb := range []string{"float", "fullscreen", "maximize", "pin", "swallow"} {
		fake := newFake()
		fake.windows[0].Focused = false
		got := run(fake, verb, "toggle")
		want := clitest.Outcome{Status: 1, Err: "lysctl window " + verb + ": the fake service: no window has the focus\n"}
		if got != want || len(fake.Actions) != 0 {
			t.Errorf("%s: got %+v and ran %q, want %+v", verb, got, fake.Actions, want)
		}
	}
}

func TestCommandsRunTheirAction(t *testing.T) {
	actiontest.Check(t, start, []actiontest.Case{
		{Args: []string{"focus", "7"}, Want: "focuswindow 7"},
		{Args: []string{"focus", "left"}, Want: "focus left"},
		{Args: []string{"focus", "last"}, Want: "focuslast"},
		{Args: []string{"focus", "tiled"}, Want: "focusfloating off"},
		{Args: []string{"focus", "parent"}, Want: "focusparent"},
		{Args: []string{"close"}, Want: "kill"},
		{Args: []string{"close", "7"}, Want: "closewindow 7"},
		{Args: []string{"minimize"}, Want: "minimize"},
		{Args: []string{"minimize", "7"}, Want: "minimize 7"},
		{Args: []string{"restore"}, Want: "restore"},
		{Args: []string{"restore", "9"}, Want: "restore 9"},
		{Args: []string{"summon", "^foot$", "foot -e htop"}, Want: "summon ^foot$ foot -e htop"},
		{Args: []string{"move", "up"}, Want: "move up"},
		{Args: []string{"move", "out"}, Want: "moveout"},
		{Args: []string{"swap", "down"}, Want: "swap down"},
		{Args: []string{"resize", "40", "-20"}, Want: "resizeactive 40 -20"},
		{Args: []string{"place", "left-two-thirds"}, Want: "place lefttwothirds"},
		{Args: []string{"move-to-workspace", "3"}, Want: "movetoworkspace 3"},
		{Args: []string{"move-to-workspace", "e+1", "--follow"}, Want: "movetoworkspace e+1 follow"},
		{Args: []string{"move-to-output", "next"}, Want: "movetooutput next"},
		{Args: []string{"move-to-scratchpad", "sound"}, Want: "movetoscratchpad sound"},
		{Args: []string{"group", "tabs", "--ephemeral"}, Want: "makegroup tab ephemeral"},
		{Args: []string{"regroup", "horizontal"}, Want: "changegroup h"},
		{Args: []string{"regroup", "vertical"}, Want: "changegroup v"},
		{Args: []string{"regroup", "toggle-tabs"}, Want: "changegroup toggletab"},
		{Args: []string{"regroup", "opposite"}, Want: "changegroup opposite"},
		{Args: []string{"tab", "next", "--wrap"}, Want: "focustab next wrap"},
		{Args: []string{"tab", "2"}, Want: "focustab 2"},
		{Args: []string{"lock-tabs", "on"}, Want: "locktab on"},
		{Args: []string{"equalize"}, Want: "equalize"},
		{Args: []string{"equalize", "--all"}, Want: "equalize all"},
		{Args: []string{"consume", "left"}, Want: "consume left"},
		{Args: []string{"expel"}, Want: "expel"},
		{Args: []string{"center"}, Want: "center"},
		{Args: []string{"column-width", "next"}, Want: "columnwidth preset next"},
		{Args: []string{"column-width", "-10%"}, Want: "columnwidth -10%"},
		{Args: []string{"column-layout", "tabs"}, Want: "columndisplay tab"},
		{Args: []string{"column-layout", "stack"}, Want: "columndisplay stack"},
		{Args: []string{"set", "7", "border", "{active: red}"}, Want: "setprop 7 border {active: red}"},
		{Args: []string{"cast"}, Want: "casttarget window"},
		{Args: []string{"cast", "7"}, Want: "casttarget window 7"},
		{Args: []string{"move", "up", "--window", "7"}, Want: on(7, "move up")},
		{Args: []string{"swap", "left", "-w", "7"}, Want: on(7, "swap left")},
		{Args: []string{"resize", "--window", "7", "--", "40", "-20"}, Want: on(7, "resizeactive 40 -20")},
		{Args: []string{"place", "fill", "--window", "7"}, Want: on(7, "place fill")},
		{Args: []string{"move-to-workspace", "3", "--window", "7"}, Want: on(7, "movetoworkspace 3")},
		{Args: []string{"move-to-output", "next", "--window", "7"}, Want: on(7, "movetooutput next")},
		{Args: []string{"move-to-scratchpad", "sound", "--window", "7"}, Want: on(7, "movetoscratchpad sound")},
		{Args: []string{"group", "tabs", "--window", "7"}, Want: on(7, "makegroup tab")},
		{Args: []string{"regroup", "opposite", "--window", "7"}, Want: on(7, "changegroup opposite")},
		{Args: []string{"lock-tabs", "off", "--window", "7"}, Want: on(7, "locktab off")},
		{Args: []string{"equalize", "--window", "7"}, Want: on(7, "equalize")},
		{Args: []string{"consume", "right", "--window", "7"}, Want: on(7, "consume right")},
		{Args: []string{"expel", "--window", "7"}, Want: on(7, "expel")},
		{Args: []string{"center", "--window", "7"}, Want: on(7, "center")},
		{Args: []string{"column-width", "50%", "--window", "7"}, Want: on(7, "columnwidth 50%")},
		{Args: []string{"column-layout", "tabs", "--window", "7"}, Want: on(7, "columndisplay tab")},
	})
}

func TestAWindowThatIsNotThereIsRefusedAndNothingIsDone(t *testing.T) {
	for _, args := range []string{
		"move up --window 4", "swap left --window 4", "expel --window 4", "center --window 4", "column-width 50% --window 4",
		"float toggle --window 4", "fullscreen on --window 4", "maximize on --window 4", "pin on --window 4", "swallow on --window 4",
		"close 4", "minimize 4", "cast 4", "focus 4", "restore 4", "set 4 opacity 0",
	} {
		fake := newFake()
		got := run(fake, strings.Fields(args)...)
		want := clitest.Outcome{Status: 1, Err: "lysctl window " + strings.Fields(args)[0] + ": the fake service: no window 4\n"}
		if got != want || len(fake.Actions) != 0 {
			t.Errorf("%s: got %+v and ran %q, want %+v and nothing", args, got, fake.Actions, want)
		}
	}
}

func TestMisusedCommandsRunNothing(t *testing.T) {
	actiontest.CheckMisused(t, start, [][]string{
		{"focus"},
		{"focus", "sideways"},
		{"focus", "-7"},
		{"close", "foot"},
		{"move", "sideways"},
		{"place", "topleft"},
		{"resize", "40"},
		{"consume", "up"},
		{"group", "h"},
		{"set", "7", "border"},
		{"icon"},
		{"float", "maybe"},
	})
}

func TestCompletions(t *testing.T) {
	for _, tc := range []struct{ args, want string }{
		{"close", "3\tfoot ~\n7\teditor notes\n9\tmusic Radio\n:4\n"},
		{"restore", "9\tmusic Radio\n:4\n"},
		{"move-to-workspace", "1\tDP-1\n2\tchat DP-1\n:4\n"},
		{"move-to-output", "DP-1\tLG\nleft\nright\nup\ndown\nnext\n:4\n"},
		{"move-to-scratchpad", "sound\tDP-2\n:4\n"},
	} {
		got := clitest.Run(noun(clitest.Service[windows](newFake())), "__complete", "window", tc.args, "")
		if got.Out != tc.want {
			t.Errorf("%s: got %q, want %q", tc.args, got.Out, tc.want)
		}
	}
	got := clitest.Run(noun(clitest.Service[windows](newFake())), "__complete", "window", "focus", "")
	for _, want := range []string{"3\tfoot ~\n", "\nlast\tthe window focused before\n"} {
		if !strings.Contains(got.Out, want) {
			t.Errorf("focus: %q is not in %q", want, got.Out)
		}
	}
}

func TestEveryCommandReportsAFailure(t *testing.T) {
	for _, args := range []string{"list", "show", "show 3", "pick", "icon 3", "focus 7", "float", "float on", "pin on", "swallow", "close"} {
		fake := newFake()
		fake.Failure = wmipc.NotFound("no such thing")
		got := run(fake, strings.Fields(args)...)
		want := clitest.Outcome{Status: 1, Err: "lysctl window " + strings.Fields(args)[0] + ": the fake service: no such thing\n"}
		if got != want {
			t.Errorf("%s: got %+v, want %+v", args, got, want)
		}
	}
}

func TestOnATerminal(t *testing.T) {
	for _, verb := range []string{"list", "show"} {
		got := clitest.Terminal.Run(noun(clitest.Service[windows](newFake())), "window", verb)
		clitest.Golden(t, verb+".golden", got.Out)
	}
}

// needs is what the operation needs besides a window.
func needs(verb string) string {
	return map[string]string{
		"summon": `"app":"foot","command":"foot"`, "set": `"key":"a","value":"b"`,
		"move": `"way":"left"`, "swap": `"direction":"left"`, "resize": `"width":1,"height":1`, "place": `"position":"left"`,
		"move-to-workspace": `"workspace":"3"`, "move-to-output": `"output":"next"`, "move-to-scratchpad": `"scratchpad":"a"`,
		"group": `"layout":"tabs"`, "regroup": `"layout":"tabs"`, "tab": `"tab":"1"`, "lock-tabs": `"state":"on"`,
		"consume": `"side":"left"`, "column-width": `"width":"50%"`, "column-layout": `"layout":"tabs"`,
		"float": `"state":"off"`, "fullscreen": `"state":"on"`, "maximize": `"state":"on"`, "pin": `"state":"on"`, "swallow": `"state":"on"`,
	}[verb]
}

// arguments is what the operation needs, with the window when given.
func arguments(verb string, window *wmipc.WindowID) string {
	members := []string{needs(verb)}
	switch {
	case window == nil:
	case verb == "focus":
		members = append(members, fmt.Sprintf(`"window":"%d"`, *window))
	default:
		members = append(members, fmt.Sprintf(`"window":%d`, *window))
	}
	return "{" + strings.Join(slices.DeleteFunc(members, func(m string) bool { return m == "" }), ",") + "}"
}

func operation(t *testing.T, fake *fakeWindows, verb string) *op.Call {
	t.Helper()
	for _, o := range noun(clitest.Service[windows](fake)).Operations() {
		if o.Verb == verb {
			return o.Call()
		}
	}
	t.Fatalf("there is no window %s", verb)
	return nil
}

// Each operation that acts on a window names it to a person asked about the
// call, and acts on that window even when another has the focus by the time
// it runs.
func TestTheWindowAskedAboutIsTheOneActedOn(t *testing.T) {
	const terminal, editor, music = `window 3 of foot, "~"`, `window 7 of editor, "notes"`, `window 9 of music, "Radio"`
	for _, tc := range []struct {
		verb, args, subject, did string
	}{
		{"move", `{"way":"left"}`, terminal, on(3, "move left")},
		{"move", `{"way":"left","window":7}`, editor, on(7, "move left")},
		{"expel", `{}`, terminal, on(3, "expel")},
		{"float", `{"state":"toggle"}`, terminal, on(3, "togglefloating")},
		{"pin", `{"state":"on","window":7}`, editor, on(7, "pin on")},
		{"close", `{}`, terminal, "closewindow 3"},
		{"close", `{"window":7}`, editor, "closewindow 7"},
		{"minimize", `{}`, terminal, "minimize 3"},
		{"cast", `{}`, terminal, "casttarget window 3"},
		{"set", `{"window":9,"key":"a","value":"b"}`, music, "setprop 9 a b"},
		{"focus", `{"window":"7"}`, editor, "focuswindow 7"},
		{"focus", `{"window":"left"}`, "", "focus left"},
		{"restore", `{"window":9}`, music, "restore 9"},
		{"restore", `{}`, "", "restore"},
	} {
		fake := newFake()
		call := operation(t, fake, tc.verb)
		if err := call.Decode(jsontext.Value(tc.args)); err != nil {
			t.Fatal(err)
		}
		said, err := call.Subject(t.Context())
		subject := locale.In(said, locale.English())
		if err != nil || subject != tc.subject {
			t.Errorf("%s %s names %q, %v; want %q", tc.verb, tc.args, subject, err, tc.subject)
			continue
		}
		fake.windows[0].Focused, fake.windows[1].Focused = false, true
		if _, err := call.Run(t.Context()); err != nil || !slices.Equal(fake.Actions, []string{tc.did}) {
			t.Errorf("%s %s ran %q, %v; want %q", tc.verb, tc.args, fake.Actions, err, tc.did)
		}
	}
}

func TestAWindowAskedAboutThatIsNotThereIsRefused(t *testing.T) {
	for _, tc := range []struct {
		verb, args string
		unfocus    bool
		fails      string
	}{
		{"move", `{"way":"left","window":4}`, false, "no window 4"},
		{"float", `{"state":"on","window":4}`, false, "no window 4"},
		{"close", `{"window":4}`, false, "no window 4"},
		{"focus", `{"window":"4"}`, false, "no window 4"},
		{"set", `{"window":4,"key":"a","value":"b"}`, false, "no window 4"},
		{"move", `{"way":"left"}`, true, "no window has the focus"},
		{"close", `{}`, true, "no window has the focus"},
	} {
		fake := newFake()
		fake.windows[0].Focused = !tc.unfocus
		call := operation(t, fake, tc.verb)
		if err := call.Decode(jsontext.Value(tc.args)); err != nil {
			t.Fatal(err)
		}
		if subject, err := call.Subject(t.Context()); err == nil || !strings.HasSuffix(err.Error(), tc.fails) || subject != nil {
			t.Errorf("%s %s names %q, %v; want %s", tc.verb, tc.args, subject, err, tc.fails)
		}
		if len(fake.Actions) != 0 {
			t.Errorf("%s %s ran %q", tc.verb, tc.args, fake.Actions)
		}
	}
}

// Every operation that is done to a window takes its ID, but those that
// land on a window lys-wm picks.
func TestEveryOperationOnAWindowTakesItsID(t *testing.T) {
	anywhere := []string{"summon", "tab"}
	for _, o := range noun(clitest.Service[windows](newFake())).Operations() {
		if o.Effect == op.Read || slices.Contains(anywhere, o.Verb) {
			continue
		}
		call := o.Call()
		if err := call.Decode(jsontext.Value(arguments(o.Verb, new(wmipc.WindowID(7))))); err != nil {
			t.Errorf("%s takes no window: %v", o.Verb, err)
			continue
		}
		if said, err := call.Subject(t.Context()); err != nil || locale.In(said, locale.English()) != `window 7 of editor, "notes"` {
			t.Errorf("%s names %q, %v", o.Verb, locale.In(said, locale.English()), err)
		}
	}
}
