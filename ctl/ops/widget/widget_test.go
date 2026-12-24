package widget

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/stubbedev/lys/ctl/cli/clitest"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/lib/testbuild"
	"github.com/stubbedev/lys/lib/testhome"
	"github.com/stubbedev/lys/shell/service/widgetipc"
)

func TestMain(m *testing.M) { testhome.Run(m) }

func TestTheTestsReachNoHostSession(t *testing.T) { testhome.RequireNoHostSession(t) }

func TestImportingCostsNothing(t *testing.T) { testbuild.RequireNoInit(t) }

type updated struct{ id, text string }

// fakeWidgets keeps what it is told to show.
type fakeWidgets struct {
	ids     []string
	presets []widgetipc.Preset
	failure error
	updates []updated
	toasts  []widgetipc.Toast
}

func (f *fakeWidgets) Widgets(context.Context) ([]string, error) { return f.ids, f.failure }

func (f *fakeWidgets) Presets(context.Context) ([]widgetipc.Preset, error) {
	return f.presets, f.failure
}

func (f *fakeWidgets) Update(_ context.Context, id, text string) error {
	if f.failure == nil {
		f.updates = append(f.updates, updated{id, text})
	}
	return f.failure
}

func (f *fakeWidgets) ShowToast(_ context.Context, t widgetipc.Toast) error {
	if f.failure == nil {
		f.toasts = append(f.toasts, t)
	}
	return f.failure
}

func (f *fakeWidgets) on(console clitest.Console, args ...string) clitest.Outcome {
	return console.Run(noun(clitest.Service[widgets](f)), append([]string{"widget"}, args...)...)
}

func done(out string) clitest.Outcome { return clitest.Outcome{Out: out} }

func failed(status int, verb, why string) clitest.Outcome {
	return clitest.Outcome{Status: status, Err: "lysctl widget " + verb + ": " + why + "\n"}
}

func TestList(t *testing.T) {
	two := &fakeWidgets{ids: []string{"weather", "load"}}
	if got := two.on(clitest.Console{}, "list"); got != done("weather\nload\n") {
		t.Errorf("got %+v", got)
	}
	if got := two.on(clitest.Console{}, "list", "--json"); got != done(`["weather","load"]`+"\n") {
		t.Errorf("as JSON: got %+v", got)
	}
	if got, want := (&fakeWidgets{}).on(clitest.Console{}, "list"), (clitest.Outcome{Err: "The settings have no custom widget.\n"}); got != want {
		t.Errorf("without one: got %+v, want %+v", got, want)
	}
}

// saved is a preset with all it can have, and bare one with nothing.
var (
	saved = widgetipc.Preset{ID: "saved", Label: "Saved", Icon: symbolic.Check}
	bare  = widgetipc.Preset{ID: "bare"}
)

func TestListPresets(t *testing.T) {
	two := &fakeWidgets{presets: []widgetipc.Preset{saved, bare}}
	if got := two.on(clitest.Console{}, "list-presets"); got != done("saved\tSaved\tld-check-symbolic\nbare\t\t\n") {
		t.Errorf("got %+v", got)
	}
	if got := two.on(clitest.Console{}, "list-presets", "--json"); got != done(`[{"id":"saved","label":"Saved","icon":"ld-check-symbolic"},{"id":"bare"}]`+"\n") {
		t.Errorf("as JSON: got %+v", got)
	}
	if got, want := (&fakeWidgets{}).on(clitest.Console{}, "list-presets"), (clitest.Outcome{Err: "The settings have no toast preset.\n"}); got != want {
		t.Errorf("without one: got %+v, want %+v", got, want)
	}
}

func TestUpdateGivesTheTextAsItIs(t *testing.T) {
	for _, tc := range []struct {
		text, input, want string
	}{
		{"21°", "unread", "21°"},
		{"", "unread", ""},
		{"-", "{\"text\": \"21°\"}\n", "{\"text\": \"21°\"}\n"},
		{"-", "", ""},
	} {
		fake := &fakeWidgets{}
		if got := fake.on(clitest.Console{Input: tc.input}, "update", "weather", tc.text); got != done("") {
			t.Errorf("%q: got %+v", tc.text, got)
		}
		if want := []updated{{"weather", tc.want}}; !reflect.DeepEqual(fake.updates, want) {
			t.Errorf("%q: updated %q, want %q", tc.text, fake.updates, want)
		}
	}
}

func TestToast(t *testing.T) {
	for _, tc := range []struct {
		args []string
		want widgetipc.Toast
	}{
		{[]string{"Saved"}, widgetipc.Toast{Label: "Saved"}},
		{[]string{"--preset", "saved"}, widgetipc.Toast{Preset: "saved"}},
		{[]string{"", "--icon", symbolic.Check}, widgetipc.Toast{Icon: symbolic.Check}},
		{[]string{"x", "--percentage", "0"}, widgetipc.Toast{Label: "x", Percentage: new(0.0)}},
		{[]string{"x", "--percentage", "100"}, widgetipc.Toast{Label: "x", Percentage: new(100.0)}},
		{[]string{"x", "--duration", "1ms"}, widgetipc.Toast{Label: "x", DurationMS: 1}},
		{[]string{"x", "--duration", longestToast.String()}, widgetipc.Toast{Label: "x", DurationMS: 1<<32 - 1}},
		{
			[]string{"Stored", "-p", "saved", "-i", "ld-x", "-c", "warm", "--percentage", "12.5", "-d", "2s"},
			widgetipc.Toast{Preset: "saved", Label: "Stored", Icon: "ld-x", Class: "warm", Percentage: new(12.5), DurationMS: 2000},
		},
	} {
		fake := &fakeWidgets{}
		if got := fake.on(clitest.Console{}, append([]string{"toast"}, tc.args...)...); got != done("") {
			t.Errorf("%q: got %+v", tc.args, got)
		}
		if want := []widgetipc.Toast{tc.want}; !reflect.DeepEqual(fake.toasts, want) {
			t.Errorf("%q: showed %+v, want %+v", tc.args, fake.toasts, want)
		}
	}
}

func TestAMalformedCommandShowsNothing(t *testing.T) {
	for _, tc := range []struct{ args, input, why string }{
		{args: "toast", why: "give a label or a preset"},
		{args: "toast --icon ld-x", why: "give a label or a preset"},
		{args: "toast x --percentage -1", why: "the percentage -1 is not from 0 to 100"},
		{args: "toast x --percentage 100.5", why: "the percentage 100.5 is not from 0 to 100"},
		{args: "toast x --percentage half", why: `--percentage: "half" is not a number`},
		{args: "toast x --duration 0s", why: "the duration 0s is not from 1ms to"},
		{args: "toast x --duration 999us", why: "the duration 999µs is not from 1ms to"},
		{args: "toast x --duration 1194h", why: "the duration 1194h0m0s is not from 1ms to"},
		{args: "toast x --duration 2000", why: "is not a duration such as"},
		{args: "toast x y", why: ""},
		{args: "update", why: "WIDGET"},
		{args: "update weather", why: "TEXT"},
		{args: "update weather -", input: "\xff", why: "TEXT: it is not UTF-8 text"},
		{args: "list weather", why: ""},
		{args: "list-presets saved", why: ""},
	} {
		fake := &fakeWidgets{}
		got := fake.on(clitest.Console{Input: tc.input}, strings.Fields(tc.args)...)
		if got.Status != 2 || got.Out != "" || !strings.Contains(got.Err, tc.why) {
			t.Errorf("%s: got %+v, want status 2 and %q", tc.args, got, tc.why)
		}
		if len(fake.updates)+len(fake.toasts) != 0 {
			t.Errorf("%s: updated %q and showed %+v", tc.args, fake.updates, fake.toasts)
		}
	}
}

func TestEveryCommandReportsAFailure(t *testing.T) {
	tried := map[string][]string{"list": {"list"}, "list-presets": {"list-presets"}, "update": {"update", "weather", "x"}, "toast": {"toast", "x"}}
	for _, operation := range noun(clitest.Service[widgets](&fakeWidgets{})).Operations() {
		args, ok := tried[operation.Verb]
		if !ok {
			t.Errorf("%s is not tried", operation.Verb)
			continue
		}
		fake := &fakeWidgets{failure: errors.New("no shell")}
		if got, want := fake.on(clitest.Console{}, args...), failed(1, operation.Verb, "the fake service: no shell"); got != want {
			t.Errorf("%q: got %+v, want %+v", args, got, want)
		}
	}
}

func TestCompletions(t *testing.T) {
	fake := &fakeWidgets{ids: []string{"weather", "load"}, presets: []widgetipc.Preset{saved, bare}}
	for args, want := range map[string]string{
		"update":         "weather\nload\n:4\n",
		"toast --preset": "saved\tSaved\nbare\n:4\n",
	} {
		words := append([]string{"__complete", "widget"}, strings.Fields(args)...)
		if got := clitest.Run(noun(clitest.Service[widgets](fake)), append(words, "")...); got.Out != want {
			t.Errorf("%s: got %q, want %q", args, got.Out, want)
		}
	}
}
