package workspace

import (
	"testing"

	"github.com/stubbedev/lys/ctl/cli/clitest"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/ctl/ops/opstest"
)

func TestALayoutWithAWindowPastTheLimitsIsNeitherToldNorBuilt(t *testing.T) {
	const (
		chat     = `{"workspace":2,"output":"DP-1","floating":[{"window":6,"rect":{"x":1,"y":2,"width":30,"height":40}}]}`
		building = `{"layout":"{\"workspace\":2,\"output\":\"DP-1\",\"floating\":[{\"window\":6,\"rect\":{\"x\":1,\"y\":2,\"width\":30,\"height\":40}}]}"}`
	)
	for _, tc := range []struct {
		opstest.Case
		built int
	}{
		{Verb: "layouts", Denied: opstest.Denied{op.App: {"editor"}}, Want: "[" + chat + "]"},
		{Verb: "layouts", Denied: opstest.Denied{op.App: {"foot", "chat"}}, Want: "[]"},
		{Verb: "set-layout", Args: building, Denied: opstest.Denied{op.App: {"editor"}}, Want: "{}", built: 1},
		{Verb: "set-layout", Args: building, Denied: opstest.Denied{op.App: {"chat"}}, Fails: "the fake service: no window 6"},
	} {
		fake := &fakeWorkspaces{}
		tc.Run(t, noun(clitest.Service[workspaces](fake)))
		if len(fake.built) != tc.built {
			t.Errorf("%s without %v built %+v, want %d", tc.Verb, tc.Denied, fake.built, tc.built)
		}
	}
}
