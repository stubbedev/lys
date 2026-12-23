package window

import (
	"encoding/json/jsontext"
	"slices"
	"testing"

	"github.com/stubbedev/lys/ctl/cli/clitest"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/ctl/ops/opstest"
	"github.com/stubbedev/lys/lib/wmipc"
)

func TestAWindowOfAnAppPastTheLimitsIsNotThere(t *testing.T) {
	fake := newFake()
	music, err := op.JSON(fake.windows[2])
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []opstest.Case{
		{Verb: "list", Want: "[" + string(music) + "]"},
		{Verb: "show", Fails: "the fake service: unknown app: foot"},
		{Verb: "show", Args: `{"window":7}`, Fails: "the fake service: no window 7"},
		{Verb: "show", Args: `{"window":9}`, Want: string(music)},
		{Verb: "icon", Args: `{"window":3}`, Fails: "the fake service: no window 3"},
		{Verb: "pick", Fails: "the fake service: no window 7"},
		{Verb: "pin", Fails: "the fake service: unknown app: foot"},
	} {
		c.Denied = opstest.Denied{op.App: {"foot", "editor"}}
		c.Run(t, noun(clitest.Service[windows](newFake())))
	}
	limits := limited{windows: fake, limits: func(_ op.Scope, name string) bool { return name == "music" }}
	if all, err := limits.Windows(t.Context()); err != nil || len(all) != 1 || all[0].ID != wmipc.WindowID(9) {
		t.Errorf("the windows are %+v, %v", all, err)
	}
}

func TestNothingIsDoneToAWindowPastTheLimits(t *testing.T) {
	const (
		focused  = "the fake service: unknown app: foot"
		anywhere = "the fake service: this can land on any window, and one that is not to be reached is open"
	)
	foot, editor := opstest.Denied{op.App: {"foot"}}, opstest.Denied{op.App: {"editor"}}
	for _, tc := range []struct {
		opstest.Case
		did []string
	}{
		{Verb: "focus", Args: `{"window":"3"}`, Denied: foot, Fails: "the fake service: no window 3"},
		{Verb: "focus", Args: `{"window":"7"}`, Denied: foot, Want: "{}", did: []string{"focuswindow 7"}},
		{Verb: "focus", Args: `{"window":"left"}`, Denied: editor, Fails: anywhere},
		{Verb: "focus", Args: `{"window":"left"}`, Denied: opstest.Denied{op.App: {"absent"}}, Want: "{}", did: []string{"focus left"}},
		{Verb: "restore", Denied: editor, Fails: anywhere},
		{Verb: "restore", Args: `{"window":9}`, Denied: editor, Want: "{}", did: []string{"restore 9"}},
		{Verb: "summon", Args: `{"app":"editor","command":"editor"}`, Denied: editor, Fails: anywhere},
		{Verb: "tab", Args: `{"tab":"next"}`, Denied: editor, Fails: anywhere},
		{Verb: "close", Args: `{"window":7}`, Denied: editor, Fails: "the fake service: no window 7"},
		{Verb: "close", Args: `{"window":7}`, Denied: foot, Want: "{}", did: []string{"closewindow 7"}},
		{Verb: "minimize", Args: `{"window":7}`, Denied: editor, Fails: "the fake service: no window 7"},
		{Verb: "cast", Args: `{"window":7}`, Denied: editor, Fails: "the fake service: no window 7"},
		{Verb: "set", Args: `{"window":7,"key":"opacity","value":"0"}`, Denied: editor, Fails: "the fake service: no window 7"},
		{Verb: "set", Args: `{"window":7,"key":"opacity","value":"0"}`, Denied: foot, Want: "{}", did: []string{"setprop 7 opacity 0"}},
		{Verb: "close", Denied: foot, Fails: focused},
		{Verb: "close", Denied: editor, Want: "{}", did: []string{"closewindow 3"}},
		{Verb: "minimize", Denied: editor, Want: "{}", did: []string{"minimize 3"}},
		{Verb: "cast", Denied: editor, Want: "{}", did: []string{"casttarget window 3"}},
		{Verb: "minimize", Denied: foot, Fails: focused},
		{Verb: "cast", Denied: foot, Fails: focused},
		{Verb: "move", Args: `{"way":"left"}`, Denied: foot, Fails: focused},
		{Verb: "move", Args: `{"way":"left"}`, Denied: editor, Want: "{}", did: []string{"move left"}},
		{Verb: "fullscreen", Args: `{"state":"on"}`, Denied: foot, Fails: focused},
		{Verb: "maximize", Args: `{"state":"on"}`, Denied: editor, Want: `{"on":true}`, did: []string{"maximize on"}},
	} {
		fake := newFake()
		tc.Run(t, noun(clitest.Service[windows](fake)))
		if !slices.Equal(fake.Actions, tc.did) {
			t.Errorf("%s %s without %v ran %q, want %q", tc.Verb, tc.Args, tc.Denied, fake.Actions, tc.did)
		}
	}
}

// Every operation that takes nothing but the focused window is refused while
// that is past the limits, with none of them named here.
func TestNoOperationActsWhileAWindowPastTheLimitsHasTheFocus(t *testing.T) {
	arguments := map[string]string{
		"focus": `{"window":"3"}`, "summon": `{"app":"foot","command":"foot"}`, "set": `{"window":3,"key":"a","value":"b"}`,
		"move": `{"way":"left"}`, "swap": `{"direction":"left"}`, "resize": `{"width":1,"height":1}`, "place": `{"position":"left"}`,
		"move-to-workspace": `{"workspace":"3"}`, "move-to-output": `{"output":"next"}`, "move-to-scratchpad": `{"scratchpad":"a"}`,
		"group": `{"layout":"tabs"}`, "regroup": `{"layout":"tabs"}`, "tab": `{"tab":"1"}`, "lock-tabs": `{"state":"on"}`,
		"consume": `{"side":"left"}`, "column-width": `{"width":"50%"}`, "column-layout": `{"layout":"tabs"}`,
		"float": `{"state":"off"}`, "fullscreen": `{"state":"on"}`, "maximize": `{"state":"on"}`, "pin": `{"state":"on"}`, "swallow": `{"state":"on"}`,
	}
	denied := func(_ op.Scope, name string) bool { return name != "foot" }
	fake := newFake()
	for _, o := range noun(clitest.Service[windows](fake)).Operations() {
		if o.Effect == op.Read {
			continue
		}
		call := o.Call()
		if err := call.Decode(jsontext.Value(arguments[o.Verb])); err != nil {
			t.Errorf("%s: %v", o.Verb, err)
			continue
		}
		if _, err := call.Run(op.WithLimits(t.Context(), denied)); err == nil {
			t.Errorf("%s ran %q", o.Verb, fake.Actions)
		}
	}
	if len(fake.Actions) != 0 {
		t.Errorf("ran %q", fake.Actions)
	}
}
