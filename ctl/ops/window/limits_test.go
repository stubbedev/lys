package window

import (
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
