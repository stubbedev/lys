package launcher

import (
	"slices"
	"testing"

	"github.com/stubbedev/lys/ctl/cli/clitest"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/ctl/ops/opstest"
	"github.com/stubbedev/lys/shell/service/launcherbus"
)

func TestARowPastTheLimitsIsNotThere(t *testing.T) {
	const foot = `{"id":"apps/app:foot.desktop","title":"Foot","section":"Apps"}`
	const lys = `{"id":"links/quicklink:Lys","title":"Lys","section":"Links"}`
	for _, tc := range []struct {
		verb, args, want, fails string
		calls                   []string
	}{
		{"search", `{"text":"f"}`, "[" + foot + "," + lys + "]", "", []string{`search "f" 4294967295`}},
		{"search", `{"text":"f","limit":1}`, "[" + foot + "]", "", []string{`search "f" 4294967295`}},
		{"search", `{"text":"f","limit":0}`, "[]", "", []string{`search "f" 4294967295`}},
		{"run", `{"row":"apps/app:foot.desktop"}`, "{}", "", []string{"run apps/app:foot.desktop"}},
		{"run", `{"row":"lys-launcher://run/apps/app:firefox.desktop"}`, "", "the fake service: unknown launcher row: apps/app:firefox.desktop", nil},
		{"history", `{}`, `["foot.desktop"]`, "", []string{"history drun"}},
	} {
		fake := newFakeLauncher()
		fake.rows = append(fake.rows, launcherbus.Row{ID: "apps/app:foot.desktop", Title: "Foot", Section: "Apps"}, launcherbus.Row{ID: "links/quicklink:Lys", Title: "Lys", Section: "Links"})
		opstest.Case{
			Denied: opstest.Denied{op.LauncherRow: {"apps/app:firefox.desktop", ""}, op.App: {"firefox"}},
			Verb:   tc.verb, Args: tc.args, Want: tc.want, Fails: tc.fails,
		}.Run(t, noun(clitest.Service[launcher](fake)))
		if !slices.Equal(fake.calls, tc.calls) {
			t.Errorf("%s %s called %q, want %q", tc.verb, tc.args, fake.calls, tc.calls)
		}
	}
}
