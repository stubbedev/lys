package compositor

import (
	"context"
	"encoding/json/v2"
	"errors"
	"iter"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/ctl/cli/actiontest"
	"github.com/stubbedev/lys/ctl/cli/clitest"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/lib/wmipc"
)

type fakeCompositor struct {
	actiontest.Recorder

	problems wmipc.ConfigProblems
	submap   string
	overview bool
	cast     wmipc.CastTarget
	upgrade  wmipc.UpgradeResult
	asked    wmipc.UpgradeParams
	watched  []wmipc.EventKind
}

func (f *fakeCompositor) Perform(ctx context.Context, actions []string) error {
	return f.Dispatch(ctx, actions...)
}

func (f *fakeCompositor) Windows(context.Context) ([]wmipc.Window, error) {
	return []wmipc.Window{{ID: 3, AppID: "foot"}, {ID: 7, AppID: "editor"}}, f.Failure
}

func (f *fakeCompositor) Version(context.Context) (int, error) { return wmipc.Version, f.Failure }

func (f *fakeCompositor) Binary(context.Context) (string, error) { return "/bin/lys-wm", f.Failure }

func (f *fakeCompositor) ConfigProblems(context.Context) (wmipc.ConfigProblems, error) {
	return f.problems, f.Failure
}

func (f *fakeCompositor) Reload(ctx context.Context) (wmipc.ConfigProblems, error) {
	return f.problems, f.Dispatch(ctx, wmipc.ActionReload)
}

func (f *fakeCompositor) ReducedMotion(context.Context) (bool, error) { return true, f.Failure }

func (f *fakeCompositor) Submap(context.Context) (string, error) { return f.submap, f.Failure }

func (f *fakeCompositor) Overview(context.Context) (bool, error) { return f.overview, f.Failure }

func (f *fakeCompositor) CastTarget(context.Context) (wmipc.CastTarget, error) {
	return f.cast, f.Failure
}

func (f *fakeCompositor) BindDetails(context.Context) ([]wmipc.BindDetails, error) {
	return []wmipc.BindDetails{{Chord: "SUPER + Return", Action: "exec foot", Description: "Open a terminal", Flags: []string{"release", "locked"}}}, f.Failure
}

func (f *fakeCompositor) Layers(context.Context) ([]wmipc.Layer, error) {
	return []wmipc.Layer{{ID: 1, Namespace: "bar", Layer: wmipc.LayerTop, Output: "DP-1", Keyboard: wmipc.KeyboardOnDemand}}, f.Failure
}

func (f *fakeCompositor) Upgrade(_ context.Context, p wmipc.UpgradeParams) (wmipc.UpgradeResult, error) {
	f.asked = p
	return f.upgrade, f.Failure
}

func (f *fakeCompositor) Changes(_ context.Context, kinds []wmipc.EventKind) iter.Seq2[wmipc.Event, error] {
	f.watched = kinds
	return func(yield func(wmipc.Event, error) bool) {
		_ = yield(wmipc.SubmapEvent{Submap: "resize"}, nil) && yield(nil, errors.New("the event stream ended"))
	}
}

func (f *fakeCompositor) State(ctx context.Context, kinds []wmipc.EventKind) iter.Seq2[wmipc.Event, error] {
	changes := f.Changes(ctx, kinds)
	return func(yield func(wmipc.Event, error) bool) {
		if yield(wmipc.SubmapEvent{}, nil) {
			changes(yield)
		}
	}
}

func start() (op.Noun, *actiontest.Recorder) {
	fake := &fakeCompositor{}
	return noun(clitest.Service[compositor](fake)), &fake.Recorder
}

func run(fake *fakeCompositor, args ...string) clitest.Outcome {
	return clitest.Run(noun(clitest.Service[compositor](fake)), append([]string{"compositor"}, args...)...)
}

func TestReading(t *testing.T) {
	partly := wmipc.ConfigProblems{Messages: []string{"c.yaml:3: colour: unknown key"}}
	for _, tc := range []struct {
		args string
		wm   fakeCompositor
		want clitest.Outcome
	}{
		{"status", fakeCompositor{}, clitest.Outcome{Out: "Binary\t/bin/lys-wm\nProtocol\t2\nConfig problems\tnone\nSubmap\t\nOverview\toff\nReduced motion\ton\nDynamic screencast\tnothing\n"}},
		{"status --json", fakeCompositor{problems: partly, submap: "resize", overview: true, cast: wmipc.CastTarget{Kind: wmipc.CastOutput, Output: "DP-1"}}, clitest.Outcome{Out: `{"binary":"/bin/lys-wm","protocol":2,"problems":1,"submap":"resize","overview":true,"reduced_motion":true,"cast":{"kind":"output","window":0,"output":"DP-1"}}` + "\n"}},
		{"binary", fakeCompositor{}, clitest.Outcome{Out: "/bin/lys-wm\n"}},
		{"problems", fakeCompositor{}, clitest.Outcome{Err: "The config is applied in full.\n"}},
		{"problems", fakeCompositor{problems: partly}, clitest.Outcome{Out: "c.yaml:3: colour: unknown key\n"}},
		{"problems", fakeCompositor{problems: wmipc.ConfigProblems{Rejected: true, Messages: partly.Messages}}, clitest.Outcome{Out: "The config was refused, and the one before it stays.\nc.yaml:3: colour: unknown key\n"}},
		{"binds", fakeCompositor{}, clitest.Outcome{Out: "SUPER + Return\t\texec foot\trelease, locked\tOpen a terminal\n"}},
		{"layers", fakeCompositor{}, clitest.Outcome{Out: "bar\ttop\tDP-1\ton demand\n"}},
		{"submap", fakeCompositor{}, clitest.Outcome{Err: "The default binds are in force.\n"}},
		{"submap", fakeCompositor{submap: "resize"}, clitest.Outcome{Out: "resize\n"}},
		{"submap --json", fakeCompositor{}, clitest.Outcome{Out: `{"submap":""}` + "\n"}},
		{"overview", fakeCompositor{overview: true}, clitest.Outcome{Out: "on\n"}},
		{"cast", fakeCompositor{cast: wmipc.CastTarget{Kind: wmipc.CastWindow, Window: 7}}, clitest.Outcome{Out: "window 7\n"}},
	} {
		if got := run(&tc.wm, strings.Fields(tc.args)...); got != tc.want || len(tc.wm.Actions) != 0 {
			t.Errorf("%s: got %+v and ran %q, want %+v", tc.args, got, tc.wm.Actions, tc.want)
		}
	}
}

func TestReloadListsWhatWasNotApplied(t *testing.T) {
	for _, tc := range []struct {
		messages []string
		want     clitest.Outcome
	}{
		{nil, clitest.Outcome{}},
		{[]string{"c.yaml:3: colour: unknown key", "c.yaml:4: gap: unknown key"}, clitest.Outcome{Out: "c.yaml:3: colour: unknown key\nc.yaml:4: gap: unknown key\n"}},
	} {
		fake := &fakeCompositor{problems: wmipc.ConfigProblems{Messages: tc.messages}}
		if got := run(fake, "reload"); got != tc.want || !slices.Equal(fake.Actions, []string{"reload"}) {
			t.Errorf("%q: got %+v and ran %q, want %+v", tc.messages, got, fake.Actions, tc.want)
		}
	}
}

func TestDispatchRunsEachArgumentAsAnAction(t *testing.T) {
	fake := &fakeCompositor{}
	if got := run(fake, "dispatch", "workspace 3", "exec foot -e htop"); (got != clitest.Outcome{}) || !slices.Equal(fake.Actions, []string{"workspace 3", "exec foot -e htop"}) {
		t.Errorf("got %+v and ran %q", got, fake.Actions)
	}
}

func TestTheSubmapAndTheOverviewAreSet(t *testing.T) {
	for _, tc := range []struct {
		args, action string
		open         bool
	}{
		{"submap resize", "submap resize", false},
		{"submap reset", "submap reset", false},
		{"overview on", "overview show workspace", false},
		{"overview toggle --of app", "overview show app", false},
		{"overview toggle", "overview hide", true},
	} {
		fake := &fakeCompositor{overview: tc.open}
		if got := run(fake, strings.Fields(tc.args)...); got.Status != 0 || !slices.Equal(fake.Actions, []string{tc.action}) {
			t.Errorf("%s: got %+v and ran %q, want %q", tc.args, got, fake.Actions, tc.action)
		}
	}
}

func TestCommandsRunTheirAction(t *testing.T) {
	actiontest.Check(t, start, []actiontest.Case{
		{Args: []string{"dismiss-notice"}, Want: "dismissconfignotice"},
		{Args: []string{"show-desktop", "on", "--all"}, Want: "showdesktop on all"},
		{Args: []string{"show-desktop", "toggle"}, Want: "showdesktop toggle"},
		{Args: []string{"stop-cast"}, Want: "casttarget clear"},
		{Args: []string{"exit", "--yes"}, Want: "exit"},
	})
}

func TestMisusedCommandsRunNothing(t *testing.T) {
	actiontest.CheckMisused(t, start, [][]string{
		{"dispatch"},
		{"exit"},
		{"overview", "maybe"},
		{"overview", "on", "--of", "app_id"},
		{"show-desktop"},
		{"reload", "now"},
		{"upgrade"},
		{"watch", "windows"},
	})
}

func TestAnUpgradeThatIsRefusedIsToldFromOneThatFailed(t *testing.T) {
	moved := wmipc.UpgradeResult{PID: 7, Binary: "/new/lys-wm", Clients: 2, Windows: 3}
	for _, tc := range []struct {
		name    string
		upgrade wmipc.UpgradeResult
		failure error
		want    clitest.Outcome
	}{
		{"done", moved, nil, clitest.Outcome{Out: "Binary\t/new/lys-wm\nUpgraded\tyes\nProcess\t7\nClients\t2\nWindows\t3\n"}},
		{"refused", wmipc.UpgradeResult{Refused: "the session is locked"}, nil, clitest.Outcome{Status: 4, Err: "lysctl compositor upgrade: the fake service: the session is locked\n"}},
		{"failed", wmipc.UpgradeResult{}, wmipc.Refusal(errors.New("the new lys-wm did not take over")), clitest.Outcome{Status: 1, Err: "lysctl compositor upgrade: the fake service: the new lys-wm did not take over\n"}},
	} {
		fake := &fakeCompositor{upgrade: tc.upgrade, Failure: tc.failure}
		on := clitest.Service[compositor](fake)
		on.Kind = func(err error) op.Kind {
			if errors.Is(err, wmipc.ErrRefused) {
				return op.Refused
			}
			return op.Failed
		}
		got := clitest.Run(noun(on), "compositor", "upgrade", "--notice", "/new/lys-wm")
		if got != tc.want || fake.asked != (wmipc.UpgradeParams{Binary: "/new/lys-wm", Notice: true}) {
			t.Errorf("%s: got %+v after asking for %+v, want %+v", tc.name, got, fake.asked, tc.want)
		}
	}
}

func TestWatch(t *testing.T) {
	const ended = "lysctl compositor watch: the fake service: the event stream ended\n"
	for _, tc := range []struct {
		args    string
		watched []wmipc.EventKind
		out     string
	}{
		{"watch", nil, "submap\t{\"submap\":\"resize\"}\n"},
		{"watch --json", nil, `{"event":"submap","submap":"resize"}` + "\n"},
		{"watch submap focus --snapshot --json", []wmipc.EventKind{wmipc.EventSubmap, wmipc.EventFocus}, `{"event":"submap","submap":""}` + "\n" + `{"event":"submap","submap":"resize"}` + "\n"},
	} {
		fake := &fakeCompositor{}
		got := run(fake, strings.Fields(tc.args)...)
		if (got != clitest.Outcome{Status: 1, Out: tc.out, Err: ended}) || !slices.Equal(fake.watched, tc.watched) {
			t.Errorf("%s: got %+v of %q, want %q", tc.args, got, fake.watched, tc.out)
		}
	}
}

func TestEveryEventHasAJSONForm(t *testing.T) {
	for _, k := range wmipc.EventKinds() {
		event, known, err := wmipc.DecodeEvent(k, []byte(`{"event":"`+string(k)+`"}`))
		if err != nil || !known {
			t.Fatalf("%s: known %v, %v", k, known, err)
		}
		line, err := json.Marshal(Event{Event: event})
		if err != nil || !strings.HasPrefix(string(line), `{"event":"`+string(k)+`"`) {
			t.Errorf("%s: got %s, %v", k, line, err)
		}
	}
}
