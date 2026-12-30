package cli_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/stubbedev/lys/ctl/cli"
	"github.com/stubbedev/lys/ctl/cli/clitest"
	"github.com/stubbedev/lys/ctl/identity"
	"github.com/stubbedev/lys/ctl/locale"
	"github.com/stubbedev/lys/ctl/op"
)

func TestOutputMatchesItsGoldens(t *testing.T) {
	narrow := clitest.Console{Words: fruitWords(), Width: 48}
	for _, tc := range []struct {
		name    string
		console clitest.Console
		args    string
	}{
		{"list/terminal", person(), "fruit list"},
		{"list/narrow", narrow, "fruit list"},
		{"list/plain", script(), "fruit list"},
		{"list/json", script(), "fruit list --json"},
		{"show/terminal", person(), "fruit show"},
		{"show/plain", script(), "fruit show"},
		{"show/json", person(), "fruit show --json"},
		{"watch/terminal", person(), "fruit watch"},
		{"watch/plain", script(), "fruit watch"},
		{"watch/json", person(), "fruit watch --json"},
		{"help/root", clitest.Console{Words: fruitWords(), Width: 80}, "--help"},
		{"help/noun", script(), "fruit"},
		{"help/operation", person(), "fruit add --help"},
		{"help/narrow", narrow, "help fruit add"},
		{"help/secret", script(), "fruit seal --help"},
		{"help/confirmed", script(), "fruit remove -h"},
		{"help/completion", script(), "completion --help"},
		{"man", script(), "man"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := tc.console.Run(demo(fullBasket()), strings.Fields(tc.args)...)
			if got.Status != 0 || got.Err != "" {
				t.Fatalf("status %d, stderr %q", got.Status, got.Err)
			}
			clitest.Golden(t, tc.name+".golden", got.Out)
		})
	}
}

func TestCommandLines(t *testing.T) {
	hint := func(command string) string { return "Run 'lysctl" + command + " --help' for how to use it.\n" }
	for _, tc := range []struct {
		args  string
		input string
		want  clitest.Outcome
	}{
		{args: "fruit add note", want: clitest.Outcome{Out: "1\n"}},
		{args: "fruit add note --count 3", want: clitest.Outcome{Out: "3\tmany\n"}},
		{args: "--json fruit add note -c3", want: clitest.Outcome{Out: "3\n"}},
		{args: "fruit add note --fruit-kind a --fruit-kind=b", want: clitest.Outcome{Out: "2\tmany\n"}},
		{args: "fruit add -5", want: clitest.Outcome{Out: "1\n"}},
		{args: "fruit add -- --count", want: clitest.Outcome{Out: "1\n"}},
		{args: "fruit paint red", want: clitest.Outcome{Out: "\x00red"}},
		{args: "--version", want: clitest.Outcome{Out: "lysctl version 1.2.3\n"}},
		{args: "nut", want: clitest.Outcome{Status: 2, Err: "lysctl: there is no command \"nut\"\n" + hint("")}},
		{args: "friut list", want: clitest.Outcome{Status: 2, Err: "lysctl: there is no command \"friut\"; did you mean fruit?\n" + hint("")}},
		{args: "wm reload", want: clitest.Outcome{Status: 2, Err: "lysctl: there is no command \"wm\"; did you mean lysctl compositor?\n" + hint("")}},
		{args: "wm reload --now", want: clitest.Outcome{Status: 2, Err: "lysctl: there is no command \"wm\"; did you mean lysctl compositor?\n" + hint("")}},
		{args: "fruit --size", want: clitest.Outcome{Status: 2, Err: "lysctl fruit: unknown flag: --size\n" + hint(" fruit")}},
		{args: "fruit lost", want: clitest.Outcome{Status: 2, Err: "lysctl fruit: there is no command \"lost\"; did you mean list?\n" + hint(" fruit")}},
		{args: "help fruit nut", want: clitest.Outcome{Status: 2, Err: "lysctl fruit: there is no command \"nut\"\n" + hint(" fruit")}},
		{args: "-7", want: clitest.Outcome{Status: 2, Err: "lysctl: there is no command \"-7\"\n" + hint("")}},
		{args: "fruit add", want: clitest.Outcome{Status: 2, Err: "lysctl fruit add: NOTE is missing\n" + hint(" fruit add")}},
		{args: "fruit add a -8", want: clitest.Outcome{Status: 2, Err: "lysctl fruit add: \"-8\" is one argument too many\n" + hint(" fruit add")}},
		{args: "fruit add a --count -1", want: clitest.Outcome{Status: 2, Err: "lysctl fruit add: --count: \"-1\" is not a whole number from 0 to 255\n" + hint(" fruit add")}},
		{args: "fruit add a --size 1", want: clitest.Outcome{Status: 2, Err: "lysctl fruit add: unknown flag: --size\n" + hint(" fruit add")}},
		{args: "fruit paint blue", want: clitest.Outcome{Status: 2, Err: "lysctl fruit paint: COLOUR: \"blue\" is not one of red, green\n" + hint(" fruit paint")}},
		{args: "completion csh", want: clitest.Outcome{Status: 2, Err: "lysctl completion: SHELL is one of bash, fish, zsh\n" + hint(" completion")}},
	} {
		t.Run(tc.args, func(t *testing.T) {
			if got := (clitest.Console{Words: fruitWords(), Input: tc.input}).Run(demo(fullBasket()), strings.Fields(tc.args)...); got != tc.want {
				t.Errorf("got %+v, want %+v", got, tc.want)
			}
		})
	}
}

func TestAnErrorSetsTheExitStatus(t *testing.T) {
	kinds := func(err error) op.Kind {
		switch {
		case errors.Is(err, context.Canceled):
			return op.Refused
		case errors.Is(err, context.DeadlineExceeded):
			return op.NotRunning
		default:
			return op.Failed
		}
	}
	for _, tc := range []struct {
		name    string
		failure error
		want    clitest.Outcome
	}{
		{"failed", errRotten, clitest.Outcome{Status: 1, Err: "lysctl fruit list: the fake service: the fruit is rotten\n"}},
		{"misused", op.Kinded(op.Misused, errors.New("no such fruit")), clitest.Outcome{Status: 2, Err: "lysctl fruit list: no such fruit\nRun 'lysctl fruit list --help' for how to use it.\n"}},
		{"not running", context.DeadlineExceeded, clitest.Outcome{Status: 3, Err: "lysctl fruit list: the fake service is not running (a test provides it)\n"}},
		{"refused", context.Canceled, clitest.Outcome{Status: 4, Err: "lysctl fruit list: the fake service: context canceled\n"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			service := clitest.Service(&basket{failure: tc.failure})
			service.Kind = kinds
			if got := script().Run(demoOn(service), "fruit", "list"); got != tc.want {
				t.Errorf("got %+v, want %+v", got, tc.want)
			}
		})
	}
}

func TestAServiceThatCannotBeReachedIsNotRunning(t *testing.T) {
	service := clitest.Service(fullBasket())
	service.Dial = func(context.Context) (*basket, error) { return nil, errors.New("there is no bus") }
	want := clitest.Outcome{Status: 3, Err: "lysctl fruit watch: the fake service is not running (a test provides it): there is no bus\n"}
	if got := script().Run(demoOn(service), "fruit", "watch"); got != want {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

func TestNothingIsDialledUnlessAnOperationRuns(t *testing.T) {
	service := clitest.Service(fullBasket())
	service.Dial = func(context.Context) (*basket, error) {
		t.Error("the service was dialled")
		return nil, errRotten
	}
	for _, args := range []string{"", "fruit", "fruit list --help", "fruit add", "completion bash", "man", "__complete fruit paint ", "__complete fruit li"} {
		script().Run(demoOn(service), strings.Split(args, " ")...)
	}
}

func TestOnlyTheOperationThatIsUsedDeclaresItsParameters(t *testing.T) {
	const operations = 3
	for line, want := range map[string]int{
		"door open":             1,
		"door open --wide":      1,
		"door --json open":      1,
		"door open shut":        2,
		"door":                  operations,
		"help door":             operations,
		"help door shut":        1,
		"door opne":             operations,
		"__complete door o":     operations,
		"__complete door open ": 1,
		"list":                  0,
	} {
		declared := 0
		door := op.Noun{Name: "door", Summary: locale.Verbatim("A door"), Declare: func() []op.Operation {
			swing := func(verb string) op.Operation {
				return op.New(clitest.Service(fullBasket()), op.Spec[*basket, struct{ Wide bool }, op.None]{
					Verb: verb, Summary: locale.Verbatim("Move it"), Effect: op.Write,
					Params: func(p *struct{ Wide bool }) []op.Param {
						declared++
						return []op.Param{op.Flag("wide", &p.Wide, locale.Verbatim("All the way"))}
					},
					Run:  func(context.Context, *basket, struct{ Wide bool }) (op.None, error) { return op.None{}, nil },
					View: op.Done,
				})
			}
			return []op.Operation{swing("open"), swing("shut"), swing("lock")}
		}}
		script().Run(door, strings.Split(line, " ")...)
		if declared != want {
			t.Errorf("%q declared the parameters of %d operations, want %d", line, declared, want)
		}
	}
	if got := script().Run(demo(fullBasket()), "fruit", "lst", "add"); !strings.Contains(got.Err, "did you mean list?") {
		t.Errorf("an operation that is not mentioned is not suggested: %+v", got)
	}
}

func TestAWatchThatFailsHasShownWhatCameBefore(t *testing.T) {
	b := &basket{fruits: []fruit{{Name: "fig", Count: 1}}, failure: errRotten}
	want := clitest.Outcome{Status: 1, Out: "fig\t1\n", Err: "lysctl fruit watch: the fake service: the fruit is rotten\n"}
	if got := script().Run(demo(b), "fruit", "watch"); got != want {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

func TestTextFromElsewhereCannotActOnTheTerminal(t *testing.T) {
	b := &basket{fruits: []fruit{{Name: "a\x1b]0;b\a\u009b31m\u202e\tc\nd\xff"}}}
	for args, want := range map[string]string{
		"fruit watch":        "a]0;b31m c d\ufffd  0\n",
		"fruit watch --json": `{"name":"a\u001b]0;b\u0007\u009b31m\u202e\tc\nd` + "\ufffd" + `","origin":"","count":0,"ripe":false}` + "\n",
	} {
		if got := person().Run(demo(b), strings.Fields(args)...); got.Out != want {
			t.Errorf("%s: got %q, want %q", args, got.Out, want)
		}
	}
}

func TestAnEmptyListSaysSoBesideItsOutput(t *testing.T) {
	if got, want := script().Run(demo(&basket{}), "fruit", "list"), (clitest.Outcome{Err: "The basket is empty.\n"}); got != want {
		t.Errorf("got %+v, want %+v", got, want)
	}
	if got, want := script().Run(demo(&basket{}), "fruit", "list", "--json"), (clitest.Outcome{Out: "[]\n"}); got != want {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

func TestAQuestionGuardsWhatItAsksAbout(t *testing.T) {
	const asked = "Throw fig away? [y/N] "
	person := func(answer string) clitest.Console {
		return clitest.Console{Words: fruitWords(), Input: answer, Interactive: true, Width: 80}
	}
	for _, tc := range []struct {
		name    string
		console clitest.Console
		args    string
		want    clitest.Outcome
		removed string
	}{
		{"yes", person("y\n"), "fig", clitest.Outcome{Err: asked}, "fig"},
		{"yes in full", person("Yes\n"), "fig", clitest.Outcome{Err: asked}, "fig"},
		{"no", person("n\n"), "fig", clitest.Outcome{Status: 4, Err: asked + "lysctl fruit remove: cancelled\n"}, ""},
		{"nothing", person("\n"), "fig", clitest.Outcome{Status: 4, Err: asked + "lysctl fruit remove: cancelled\n"}, ""},
		{"end of input", person(""), "fig", clitest.Outcome{Status: 4, Err: asked + "lysctl fruit remove: cancelled\n"}, ""},
		{"told yes", person(""), "fig --yes", clitest.Outcome{}, "fig"},
		{"a script told yes", script(), "-y fig", clitest.Outcome{}, "fig"},
		{"a script", clitest.Console{Words: fruitWords(), Input: "y\n"}, "fig", clitest.Outcome{Status: 2, Err: "lysctl fruit remove: Throw fig away? There is nobody to ask; --yes says yes\nRun 'lysctl fruit remove --help' for how to use it.\n"}, ""},
		{"no question", script(), "", clitest.Outcome{}, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b := fullBasket()
			got := tc.console.Run(demo(b), append([]string{"fruit", "remove"}, strings.Fields(tc.args)...)...)
			if got != tc.want || strings.Join(b.removed, " ") != tc.removed {
				t.Errorf("got %+v and removed %v, want %+v and %q", got, b.removed, tc.want, tc.removed)
			}
		})
	}
}

func TestADashReadsStandardInputWhereItMay(t *testing.T) {
	for args, want := range map[string]string{"fruit add -": "from a pipe\n", "fruit add dash": "dash"} {
		b := fullBasket()
		if got := (clitest.Console{Words: fruitWords(), Input: "from a pipe\n"}).Run(demo(b), strings.Fields(args)...); got.Status != 0 || b.added != want {
			t.Errorf("%s added %q with %+v, want %q", args, b.added, got, want)
		}
	}
}

func TestCompletions(t *testing.T) {
	const files, noFiles, failed = ":0\n", ":4\n", ":1\n"
	for _, tc := range []struct{ args, want string }{
		{"fr", "fruit\tA noun with every kind of operation\n" + noFiles},
		{"fruit li", "list\tList the fruit\n" + noFiles},
		{"fruit paint ", "red\ngreen\n" + noFiles},
		{"fruit paint red ", files},
		{"fruit paint red x ", noFiles},
		{"fruit paint blue ", failed},
		{"fruit paint red --shade ", "dark red\n" + noFiles},
		{"fruit paint blue --shade ", failed},
		{"fruit remove ", "apple\tDenmark\n" + noFiles},
		{"fruit remove apple ", "apple\tDenmark\n" + noFiles},
		{"fruit add - ", noFiles},
		{"fruit add --cou", "--count\tHow many\n" + noFiles},
		{"completion ", "bash\nfish\nzsh\n" + noFiles},
		{"completion bash ", noFiles},
	} {
		if got := script().Run(demo(fullBasket()), strings.Split("__complete "+tc.args, " ")...); got.Out != tc.want {
			t.Errorf("complete %q: got %q, want %q", tc.args, got.Out, tc.want)
		}
	}
	if got := script().Run(demo(&basket{fruits: fullBasket().fruits, failure: errRotten}), "__complete", "fruit", "remove", ""); got.Out != failed {
		t.Errorf("completing from a service that fails: got %q, want %q", got.Out, failed)
	}
}

func TestProseKeepsItsLinesAndNothingThatActsOnATerminal(t *testing.T) {
	letter := op.Noun{Name: "letter", Summary: locale.Verbatim("A letter"), Declare: func() []op.Operation {
		return []op.Operation{op.New(clitest.Service(0), op.Spec[int, op.None, string]{
			Verb: "read", Summary: locale.Verbatim("Read it"), Effect: op.Read,
			Run: func(context.Context, int, op.None) (string, error) {
				return "Dear\tyou,\r\n\r\n\x1b]0;owned\aBye", nil
			},
			View: func(text string) op.Document { return op.Document{op.Line{op.Text("To you")}, op.Prose(text)} },
		})}
	}}
	for _, tc := range []struct {
		console clitest.Console
		want    string
	}{
		{person(), "To you\n\nDear\tyou,\n\n]0;ownedBye\n"},
		{script(), "To you\nDear\tyou,\n\n]0;ownedBye\n"},
	} {
		if got := tc.console.Run(letter, "letter", "read"); got.Out != tc.want || got.Err != "" {
			t.Errorf("got %+v, want %q", got, tc.want)
		}
	}
}

func TestATerminalGetsItsPromptOnALineOfItsOwn(t *testing.T) {
	for _, tc := range []struct {
		console clitest.Console
		want    string
	}{
		{person(), "\x00red\n"},
		{script(), "\x00red"},
	} {
		if got := tc.console.Run(demo(fullBasket()), "fruit", "paint", "red"); got.Out != tc.want {
			t.Errorf("got %q, want %q", got.Out, tc.want)
		}
	}
}

func TestTheCompletionScriptsAskTheProgram(t *testing.T) {
	for _, shell := range []string{"bash", "fish", "zsh"} {
		got := script().Run(demo(fullBasket()), "completion", shell)
		if got.Status != 0 || !strings.Contains(got.Out, identity.Name) || !strings.Contains(got.Out, "__complete") {
			t.Errorf("%s: status %d, script %.200q", shell, got.Status, got.Out)
		}
	}
}

func TestASecretComesFromAPersonOrAPipeAndIsShownNowhere(t *testing.T) {
	const asked = "What opens it again: "
	const place = "lysctl fruit seal: --passphrase: a command line is no place for a secret; give - to be asked for it, or to read it from standard input\nRun 'lysctl fruit seal --help' for how to use it.\n"
	person := func(input string) clitest.Console {
		return clitest.Console{Words: fruitWords(), Input: input, Interactive: true, Width: 80}
	}
	for _, tc := range []struct {
		name    string
		console clitest.Console
		args    string
		want    clitest.Outcome
		sealed  string
	}{
		{"piped", clitest.Console{Words: fruitWords(), Input: "a b\n"}, "--passphrase -", clitest.Outcome{Out: "sealed\n"}, "a b"},
		{"piped without a line's end", clitest.Console{Words: fruitWords(), Input: "a b "}, "--passphrase -", clitest.Outcome{Out: "sealed\n"}, "a b "},
		{"piped with lines", clitest.Console{Words: fruitWords(), Input: "a\nb\r\n"}, "--passphrase=-", clitest.Outcome{Out: "sealed\n"}, "a\nb\r\n"},
		{"piped from Windows", clitest.Console{Words: fruitWords(), Input: "a b\r\n"}, "--passphrase -", clitest.Outcome{Out: "sealed\n"}, "a b"},
		{"typed", person("a b\nleft\n"), "--passphrase -", clitest.Outcome{Out: "sealed\n", Err: asked}, "a b"},
		{"typed on a terminal that stays hidden", clitest.Console{Words: fruitWords(), Input: "a b\n", Interactive: true, StaysHidden: errRotten, Width: 80}, "--passphrase -", clitest.Outcome{Status: 2, Err: asked + "lysctl fruit seal: --passphrase: the fruit is rotten\nRun 'lysctl fruit seal --help' for how to use it.\n"}, ""},
		{"as JSON", clitest.Console{Words: fruitWords(), Input: "a b\n"}, "--passphrase - --json", clitest.Outcome{Out: "\"\"\n"}, "a b"},
		{"an answer after none", person("y\n"), "", clitest.Outcome{Out: "sealed\n", Err: "Seal it without a passphrase? [y/N] "}, ""},
		{"on the command line", script(), "--passphrase hunter2", clitest.Outcome{Status: 2, Err: place}, ""},
		{"nothing piped", clitest.Console{Words: fruitWords(), Input: "\n"}, "--passphrase -", clitest.Outcome{Status: 2, Err: "lysctl fruit seal: --passphrase: it is empty\nRun 'lysctl fruit seal --help' for how to use it.\n"}, ""},
		{"nothing typed", person(""), "--passphrase -", clitest.Outcome{Status: 2, Err: asked + "lysctl fruit seal: --passphrase: it is empty\nRun 'lysctl fruit seal --help' for how to use it.\n"}, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b := fullBasket()
			got := tc.console.Run(demo(b), append([]string{"fruit", "seal"}, strings.Fields(tc.args)...)...)
			if got != tc.want || b.sealed != tc.sealed {
				t.Errorf("got %+v and sealed with %q, want %+v and %q", got, b.sealed, tc.want, tc.sealed)
			}
		})
	}
}

func TestACheckRunsNothing(t *testing.T) {
	service := clitest.Service(fullBasket())
	service.Dial = func(context.Context) (*basket, error) {
		t.Error("the service was dialled")
		return nil, errRotten
	}
	program := cli.Program{Name: identity.Name, Summary: identity.Summary, Nouns: []op.Noun{demoOn(service)}, Words: fruitWords()}
	for args, want := range map[string]string{
		"fruit list":                "",
		"fruit add fig --count 3":   "",
		"fruit remove fig":          "",
		"fruit seal --passphrase -": "",
		"fruit add -":               "",
		"fruit seal --passphrase x": "no place for a secret",
		"fruit -press hard":         "",
		"fruit add":                 "NOTE is missing",
		"fruit add fig --count x":   "--count",
		"fruit peel":                "peel",
		"nut list":                  "nut",
	} {
		err := cli.Check(program, strings.Fields(args))
		if (want == "") != (err == nil) || err != nil && !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v, want an error that says %q", args, err, want)
		}
	}
}

func TestAnEmptyTableTellsWhatItSaysOfNothing(t *testing.T) {
	silent := op.Noun{Name: "fruit", Summary: locale.Key("fruit-summary"), Declare: func() []op.Operation {
		return []op.Operation{op.New(clitest.Service(&basket{}), op.Spec[*basket, op.None, []fruit]{
			Verb: "list", Summary: locale.Key("fruit-list"), Effect: op.Read,
			Run:  func(_ context.Context, b *basket, _ op.None) ([]fruit, error) { return b.fruits, nil },
			View: fruitFields.Table(nil, nil),
		})}
	}}
	for name, tc := range map[string]struct {
		noun op.Noun
		want clitest.Outcome
	}{
		"with a notice":    {demo(&basket{}), clitest.Outcome{Err: "The basket is empty.\n"}},
		"without a notice": {silent, clitest.Outcome{}},
	} {
		if got := script().Run(tc.noun, "fruit", "list"); got != tc.want {
			t.Errorf("%s: got %+v, want %+v", name, got, tc.want)
		}
	}
}
