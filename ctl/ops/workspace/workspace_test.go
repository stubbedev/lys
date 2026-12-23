package workspace

import (
	"context"
	"strings"
	"testing"

	"github.com/stubbedev/lys/ctl/cli/actiontest"
	"github.com/stubbedev/lys/ctl/cli/clitest"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/lib/wmipc"
)

type fakeWorkspaces struct {
	actiontest.Recorder

	built []wmipc.WorkspaceLayout
}

func (f *fakeWorkspaces) Workspaces(context.Context) ([]wmipc.Workspace, error) {
	return []wmipc.Workspace{
		{ID: 1, Output: "DP-1", Windows: 3, Visible: true, Focused: true},
		{ID: 2, Name: "chat", Output: "DP-1"},
	}, f.Failure
}

func (f *fakeWorkspaces) Windows(context.Context) ([]wmipc.Window, error) {
	return []wmipc.Window{
		{ID: 3, AppID: "foot"}, {ID: 4, AppID: "editor"}, {ID: 5, AppID: "foot"}, {ID: 6, AppID: "chat"},
	}, f.Failure
}

func (f *fakeWorkspaces) Outputs(context.Context) ([]wmipc.Output, error) {
	return []wmipc.Output{{Name: "DP-1", Description: "LG"}}, f.Failure
}

func (f *fakeWorkspaces) Scratchpads(context.Context) ([]wmipc.Scratchpad, error) {
	return []wmipc.Scratchpad{{Name: "sound", Output: "DP-1", Shown: true, Windows: 1}, {Name: "term", Output: "DP-1"}}, f.Failure
}

func (f *fakeWorkspaces) WorkspaceLayouts(context.Context) ([]wmipc.WorkspaceLayout, error) {
	return []wmipc.WorkspaceLayout{
		{Workspace: 1, Output: "DP-1", Tiled: &wmipc.TreeGroup{Layout: "h", Children: []wmipc.TreeChild{{Ratio: 1, Window: 3}, {Ratio: 1, Window: 4}}}, Floating: []wmipc.FloatingWindow{{Window: 5}}},
		{Workspace: 2, Output: "DP-1", Floating: []wmipc.FloatingWindow{{Window: 6, Rect: wmipc.Rect{X: 1, Y: 2, Width: 30, Height: 40}}}},
	}, f.Failure
}

func (f *fakeWorkspaces) SetWorkspaceLayout(_ context.Context, l wmipc.WorkspaceLayout) error {
	f.built = append(f.built, l)
	return f.Failure
}

func start() (op.Noun, *actiontest.Recorder) {
	fake := &fakeWorkspaces{}
	return noun(clitest.Service[workspaces](fake)), &fake.Recorder
}

func run(fake *fakeWorkspaces, console clitest.Console, args ...string) clitest.Outcome {
	return console.Run(noun(clitest.Service[workspaces](fake)), append([]string{"workspace"}, args...)...)
}

func TestReading(t *testing.T) {
	for args, want := range map[string]string{
		"list":           "*\t1\t\tDP-1\t3\tyes\n-\t2\tchat\tDP-1\t0\tno\n",
		"layouts":        "1\tDP-1\th\t2\t1\n2\tDP-1\t\t0\t1\n",
		"scratchpads":    "*\tsound\tDP-1\t1\n-\tterm\tDP-1\t0\n",
		"layouts --json": `[{"workspace":1,"output":"DP-1","tiled":{"layout":"h","children":[{"ratio":1,"fixed":0,"window":3},{"ratio":1,"fixed":0,"window":4}]},"floating":[{"window":5,"rect":{"x":0,"y":0,"width":0,"height":0}}]},{"workspace":2,"output":"DP-1","floating":[{"window":6,"rect":{"x":1,"y":2,"width":30,"height":40}}]}]` + "\n",
	} {
		if got := run(&fakeWorkspaces{}, clitest.Console{}, strings.Fields(args)...); got.Status != 0 || got.Out != want {
			t.Errorf("%s: got %+v, want %q", args, got, want)
		}
	}
}

func TestCommandsRunTheirAction(t *testing.T) {
	actiontest.Check(t, start, []actiontest.Case{
		{Args: []string{"focus", "3"}, Want: "workspace 3"},
		{Args: []string{"focus", "m-1"}, Want: "workspace m-1"},
		{Args: []string{"move-to-output", "left"}, Want: "moveworkspacetooutput left"},
		{Args: []string{"swap", "DP-1", "next"}, Want: "swapworkspaces DP-1 next"},
		{Args: []string{"arrange", "scroll"}, Want: "setlayout scroll"},
		{Args: []string{"scratchpad", "sound"}, Want: "scratchpad toggle sound"},
		{Args: []string{"hide-scratchpad"}, Want: "scratchpad hide"},
	})
}

func TestMisusedCommandsRunNothing(t *testing.T) {
	actiontest.CheckMisused(t, start, [][]string{
		{"focus"},
		{"swap", "DP-1"},
		{"arrange", "tabs"},
		{"scratchpad"},
		{"set-layout"},
		{"set-layout", "tree"},
		{"set-layout", `{"window":1}`},
		{"set-layout", "{}", "{}"},
	})
}

const chat = `{"workspace":2,"output":"DP-1","floating":[{"window":6,"rect":{"x":1,"y":2,"width":30,"height":40}}]}`

func TestALayoutIsBuiltFromAnArgumentOrStandardInput(t *testing.T) {
	for _, tc := range []struct{ argument, input string }{{chat, ""}, {"-", chat + "\n"}} {
		fake := &fakeWorkspaces{}
		if got := run(fake, clitest.Console{Input: tc.input}, "set-layout", tc.argument); (got != clitest.Outcome{}) {
			t.Fatalf("%s: got %+v", tc.argument, got)
		}
		if len(fake.built) != 1 || fake.built[0].Workspace != 2 || len(fake.built[0].Floating) != 1 || fake.built[0].Floating[0].Rect.Width != 30 {
			t.Errorf("%s: built %+v", tc.argument, fake.built)
		}
	}
}

func TestALayoutThatCannotBeBuiltIsMisusedAndAStaleOneFailed(t *testing.T) {
	for _, tc := range []struct {
		failure error
		status  op.Kind
	}{{wmipc.ErrLayoutImpossible, op.Misused}, {wmipc.ErrLayoutStale, op.Failed}} {
		fake := &fakeWorkspaces{Failure: tc.failure}
		if got := run(fake, clitest.Console{}, "set-layout", chat); got.Status != int(tc.status) || !strings.Contains(got.Err, tc.failure.Error()) {
			t.Errorf("%v: got %+v, want status %d", tc.failure, got, tc.status)
		}
	}
}
