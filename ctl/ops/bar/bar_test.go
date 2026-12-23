package bar

import (
	"context"
	"errors"
	"iter"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/ctl/cli/clitest"
	"github.com/stubbedev/lys/lib/testbuild"
	"github.com/stubbedev/lys/lib/testhome"
	"github.com/stubbedev/lys/shell/service/baripc"
)

func TestMain(m *testing.M) { testhome.Run(m) }

func TestTheTestsReachNoHostSession(t *testing.T) { testhome.RequireNoHostSession(t) }

func TestImportingCostsNothing(t *testing.T) { testbuild.RequireNoInit(t) }

var (
	desk   = baripc.Output{Name: "DP-1"}
	laptop = baripc.Output{Name: "eDP-1", Hidden: true}
)

// fakeBars keeps the calls that change something.
type fakeBars struct {
	outputs []baripc.Output
	lists   [][]baripc.Output
	failure error
	calls   []string
}

func newFakeBars() *fakeBars {
	hidden := desk
	hidden.Hidden = true
	return &fakeBars{
		outputs: []baripc.Output{desk, laptop},
		lists:   [][]baripc.Output{{desk, laptop}, {desk, laptop}, {hidden, laptop}, {hidden}},
	}
}

func (f *fakeBars) call(does, output string) error {
	if f.failure == nil {
		f.calls = append(f.calls, does+" "+output)
	}
	return f.failure
}

func (f *fakeBars) Outputs(context.Context) ([]baripc.Output, error) { return f.outputs, f.failure }

func (f *fakeBars) Show(_ context.Context, output string) error   { return f.call("show", output) }
func (f *fakeBars) Hide(_ context.Context, output string) error   { return f.call("hide", output) }
func (f *fakeBars) Toggle(_ context.Context, output string) error { return f.call("toggle", output) }

func (f *fakeBars) Reveal(_ context.Context, output string) error { return f.call("reveal", output) }
func (f *fakeBars) Focus(_ context.Context, output string) error  { return f.call("focus", output) }

func (f *fakeBars) ToggleDashboard(_ context.Context, output string) error {
	return f.call("dashboard", output)
}

func (f *fakeBars) Follow(context.Context) iter.Seq2[[]baripc.Output, error] {
	return func(yield func([]baripc.Output, error) bool) {
		if f.failure != nil {
			yield(nil, f.failure)
			return
		}
		for _, list := range f.lists {
			if !yield(list, nil) {
				return
			}
		}
	}
}

func (f *fakeBars) on(console clitest.Console, args ...string) clitest.Outcome {
	return console.Run(noun(clitest.Service[bars](f)), append([]string{"bar"}, args...)...)
}

func done(out string) clitest.Outcome { return clitest.Outcome{Out: out} }

func failed(status int, verb, why string) clitest.Outcome {
	return clitest.Outcome{Status: status, Err: "lysctl bar " + verb + ": " + why + "\n"}
}

// onAnOutput is every verb that does something to the bar of an output.
var onAnOutput = []string{"show", "hide", "toggle", "reveal", "focus", "dashboard"}

func TestEachChangeIsOneCallForTheOutputOrForNone(t *testing.T) {
	for _, verb := range onAnOutput {
		fake := newFakeBars()
		for _, args := range [][]string{{verb, "DP-1"}, {verb}} {
			if got := fake.on(clitest.Console{}, args...); got != done("") {
				t.Errorf("%q: got %+v", args, got)
			}
		}
		if want := []string{verb + " DP-1", verb + " "}; !slices.Equal(fake.calls, want) {
			t.Errorf("%s called %q, want %q", verb, fake.calls, want)
		}
	}
}

func TestReading(t *testing.T) {
	for _, tc := range []struct{ args, want string }{
		{"list", "DP-1\tshown\neDP-1\thidden\n"},
		{"list --json", `[{"name":"DP-1","hidden":false},{"name":"eDP-1","hidden":true}]` + "\n"},
		{"watch", "DP-1\tshown\neDP-1\thidden\nDP-1\thidden\neDP-1\tgone\n"},
	} {
		if got := newFakeBars().on(clitest.Console{}, strings.Fields(tc.args)...); got != done(tc.want) {
			t.Errorf("%s: got %+v, want %q", tc.args, got, tc.want)
		}
	}
	fake := &fakeBars{lists: [][]baripc.Output{{desk}, {}}}
	if got, want := fake.on(clitest.Console{}, "list"), (clitest.Outcome{Err: "No output has a bar.\n"}); got != want {
		t.Errorf("without a bar: got %+v, want %+v", got, want)
	}
	if got, want := fake.on(clitest.Console{}, "watch", "--json"), done(`{"name":"DP-1","hidden":false,"gone":false}`+"\n"+`{"name":"DP-1","hidden":false,"gone":true}`+"\n"); got != want {
		t.Errorf("watch --json: got %+v, want %+v", got, want)
	}
}

func TestAMalformedCommandReachesNoBar(t *testing.T) {
	malformed := [][]string{{"list", "DP-1"}, {"watch", "DP-1"}}
	for _, verb := range onAnOutput {
		malformed = append(malformed, []string{verb, "DP-1", "eDP-1"})
	}
	for _, args := range malformed {
		fake := newFakeBars()
		if got := fake.on(clitest.Console{}, args...); got.Status != 2 || got.Out != "" || len(fake.calls) != 0 {
			t.Errorf("%q: %+v and called %q, want status 2 and no call", args, got, fake.calls)
		}
	}
}

func TestEveryCommandReportsAFailure(t *testing.T) {
	operations := noun(clitest.Service[bars](newFakeBars())).Operations()
	if want := len(onAnOutput) + 2; len(operations) != want {
		t.Errorf("%d operations, want the %d these tests know", len(operations), want)
	}
	for _, operation := range operations {
		fake := newFakeBars()
		fake.failure = errors.New("no bar")
		if got, want := fake.on(clitest.Console{}, operation.Verb), failed(1, operation.Verb, "the fake service: no bar"); got != want {
			t.Errorf("%s: got %+v, want %+v", operation.Verb, got, want)
		}
	}
}

func TestAnOutputIsCompleted(t *testing.T) {
	for _, verb := range onAnOutput {
		got := clitest.Run(noun(clitest.Service[bars](newFakeBars())), "__complete", "bar", verb, "")
		if want := "DP-1\tshown\neDP-1\thidden\n:4\n"; got.Out != want {
			t.Errorf("%s: got %q, want %q", verb, got.Out, want)
		}
	}
}

func TestOnATerminal(t *testing.T) {
	for _, verb := range []string{"list", "watch"} {
		clitest.Golden(t, verb+".golden", newFakeBars().on(clitest.Terminal, verb).Out)
	}
}
