package op_test

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"iter"
	"math"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/ctl/locale"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/lib/testbuild"
)

func TestImportingCostsNothing(t *testing.T) { testbuild.RequireNoInit(t) }

type params struct {
	Text     string
	Optional *string
	Switch   *op.Switch
	Level    op.Level
	File     op.File
	On       bool
	Small    int8
	Port     uint16
	Ratio    float64
	Wait     time.Duration
	Numbers  []int
}

func bind(p *params) []op.Param {
	p.Port, p.Wait, p.On = 80, time.Minute, true
	return []op.Param{
		op.Arg("text", &p.Text, locale.Verbatim("A text")),
		op.OptionalArg("optional", &p.Optional, locale.Verbatim("A text that may be missing")),
		op.Flag("switch", &p.Switch, locale.Verbatim("On or off")).Short('s'),
		op.Flag("level", &p.Level, locale.Verbatim("A level")),
		op.Flag("file", &p.File, locale.Verbatim("A file")),
		op.Flag("on", &p.On, locale.Verbatim("Whether")),
		op.Flag("small", &p.Small, locale.Verbatim("A small number")),
		op.Flag("port", &p.Port, locale.Verbatim("A port")),
		op.Flag("ratio", &p.Ratio, locale.Verbatim("A ratio")),
		op.Flag("long-wait", &p.Wait, locale.Verbatim("How long")),
		op.Flag("numbers", &p.Numbers, locale.Verbatim("Numbers")),
	}
}

var defaults = params{Port: 80, Wait: time.Minute, On: true}

func service(dial func(context.Context) (string, error)) op.Service[string] {
	return op.Service[string]{Name: locale.Verbatim("the service"), Provider: "a program", Dial: dial}
}

func reached(context.Context) (string, error) { return "client", nil }

func onlyOperation(o op.Operation) op.Operation {
	return op.Noun{Name: "noun", Declare: func() []op.Operation { return []op.Operation{o} }}.Operations()[0]
}

func echo() op.Operation {
	return onlyOperation(op.New(service(reached), op.Spec[string, params, params]{
		Verb: "echo", Effect: op.Write, Params: bind,
		Run:  func(_ context.Context, _ string, p params) (params, error) { return p, nil },
		View: func(p params) op.Document { return op.Answer(op.Text(p.Text)) },
	}))
}

func TestParametersTakeTheirValuesFromJSON(t *testing.T) {
	relative, err := filepath.Abs("notes.txt")
	if err != nil {
		t.Fatal(err)
	}
	text, toggle := "b", op.Toggle
	for _, tc := range []struct {
		name string
		in   string
		want func(*params)
	}{
		{"the defaults", `{"text": "a"}`, func(*params) {}},
		{"everything", `{"text":"a","optional":"b","switch":"toggle","level":"-5%","file":"notes.txt","on":false,"small":-128,"port":65535,"ratio":0.5,"long_wait":"90s","numbers":[1,-2]}`, func(p *params) {
			*p = params{
				Text: "a", Optional: &text, Switch: &toggle, Level: op.Level{Percent: -5, Relative: true}, File: op.File(relative),
				Small: -128, Port: 65535, Ratio: 0.5, Wait: 90 * time.Second, Numbers: []int{1, -2},
			}
		}},
		{"an absolute path", `{"text":"a","file":"/a/../b"}`, func(p *params) { p.File = "/b" }},
		{"a text that looks like another type", `{"text":"true"}`, func(p *params) { p.Text = "true" }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			want := defaults
			want.Text = "a"
			tc.want(&want)
			call := echo().Call()
			if err := call.Decode(jsontext.Value(tc.in)); err != nil {
				t.Fatal(err)
			}
			got, err := call.Run(t.Context())
			if err != nil || !reflect.DeepEqual(got.Data, want) {
				t.Errorf("got %+v, %v; want %+v", got.Data, err, want)
			}
		})
	}
}

func TestArgumentsThatAreNotTheParametersAreMisuse(t *testing.T) {
	for in, want := range map[string]string{
		`{}`:                                 `noun echo: text is missing`,
		``:                                   `noun echo: text is missing`,
		`{"text":"a\u0000b"}`:                `noun echo: text: it is not UTF-8 text`,
		`{"text":1}`:                         `noun echo: text: 1 is not a JSON string`,
		`{"text":null}`:                      `noun echo: text: null is not a JSON string`,
		`{"text":"a","on":"true"}`:           `noun echo: on: "true" is not a JSON boolean`,
		`{"text":"a","small":true}`:          `noun echo: small: true is not a JSON integer`,
		`{"text":"a","small":128}`:           `noun echo: small: "128" is not a whole number`,
		`{"text":"a","small":1.5}`:           `noun echo: small: "1.5" is not a whole number`,
		`{"text":"a","port":-1}`:             `noun echo: port: "-1" is not a whole number from 0 to 65535`,
		`{"text":"a","ratio":1e999}`:         `noun echo: ratio: "1e999" is not a number`,
		`{"text":"a","switch":"maybe"}`:      `noun echo: switch: "maybe" is not one of on, off, toggle`,
		`{"text":"a","level":"101"}`:         `noun echo: level: "101" is neither a level from 0 to 100 nor a step such as +5 or -10`,
		`{"text":"a","file":""}`:             `noun echo: file: "" is no path`,
		`{"text":"a","long_wait":"soon"}`:    `noun echo: long_wait: "soon" is not a duration such as 30s or 5m`,
		`{"text":"a","numbers":1}`:           `noun echo: numbers: 1 is not an array`,
		`{"text":"a","numbers":[1,"2"]}`:     `noun echo: numbers: "2" is not a JSON integer`,
		`{"text":"a","zoo":1,"long-wait":2}`: `noun echo: there is no parameter "long-wait"`,
	} {
		call := echo().Call()
		err := call.Decode(jsontext.Value(in))
		if err == nil {
			_, err = call.Run(t.Context())
		}
		if err == nil || err.Error() != want || op.KindOf(err) != op.Misused {
			t.Errorf("%s: got %v of kind %d, want %q of kind %d", in, err, op.KindOf(err), want, op.Misused)
		}
	}
}

func TestLevels(t *testing.T) {
	for in, want := range map[string]op.Level{
		"0": {}, "50": {Percent: 50}, "50%": {Percent: 50}, "12.5": {Percent: 12.5},
		"+5": {Percent: 5, Relative: true}, "-10%": {Percent: -10, Relative: true}, "+0": {Relative: true},
	} {
		var got op.Level
		if err := got.UnmarshalText([]byte(in)); err != nil || got != want {
			t.Errorf("%q: got %+v, %v; want %+v", in, got, err, want)
		}
	}
	for _, in := range []string{"", "%", "loud", "+", "101", "-101", "NaN", "+Inf", "5 5"} {
		got := op.Level{Percent: 1}
		if err := got.UnmarshalText([]byte(in)); err == nil || got != (op.Level{Percent: 1}) {
			t.Errorf("%q: got %+v, %v; want an error", in, got, err)
		}
	}
}

func TestTheSchemaDescribesTheParameters(t *testing.T) {
	got, err := json.Marshal(echo().Call().Schema(), json.Deterministic(true))
	if err != nil {
		t.Fatal(err)
	}
	const want = `{"additionalProperties":false,"properties":{` +
		`"file":{"description":"A file","type":"string"},` +
		`"level":{"description":"A level","type":"string"},` +
		`"long_wait":{"default":"1m0s","description":"How long","type":"string"},` +
		`"numbers":{"description":"Numbers","items":{"type":"integer"},"type":"array"},` +
		`"on":{"default":true,"description":"Whether","type":"boolean"},` +
		`"optional":{"description":"A text that may be missing","type":"string"},` +
		`"port":{"default":80,"description":"A port","type":"integer"},` +
		`"ratio":{"description":"A ratio","type":"number"},` +
		`"small":{"description":"A small number","type":"integer"},` +
		`"switch":{"description":"On or off","enum":["on","off","toggle"],"type":"string"},` +
		`"text":{"description":"A text","type":"string"}},` +
		`"required":["text"],"type":"object"}`
	if string(got) != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}

func TestCallsOfAnOperationShareNoValues(t *testing.T) {
	operation := echo()
	first, second := operation.Call(), operation.Call()
	if err := first.Decode(jsontext.Value(`{"text":"a","numbers":[1]}`)); err != nil {
		t.Fatal(err)
	}
	if _, err := second.Run(t.Context()); op.KindOf(err) != op.Misused {
		t.Errorf("the second call ran with the first one's text: %v", err)
	}
}

func TestAParameterOfNoTextFormIsRefusedWhenDeclared(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error("a map was taken for a parameter")
		}
	}()
	var m map[string]string
	op.Flag("map", &m, locale.Verbatim("A map"))
}

func TestOnlyAPersonIsWaitedForWithoutAnEnd(t *testing.T) {
	for _, waits := range []bool{false, true} {
		operation := onlyOperation(op.New(service(reached), op.Spec[string, op.None, bool]{
			Verb: "wait", WaitsForUser: waits,
			Run: func(ctx context.Context, _ string, _ op.None) (bool, error) {
				_, bounded := ctx.Deadline()
				return bounded, nil
			},
			View: func(bool) op.Document { return nil },
		}))
		if got, err := operation.Call().Run(t.Context()); err != nil || got.Data != !waits {
			t.Errorf("WaitsForUser %v: bounded %v, %v", waits, got.Data, err)
		}
	}
}

func TestAnOperationMayTakeLongerThanTheOthers(t *testing.T) {
	left := func(timeout time.Duration) time.Duration {
		operation := onlyOperation(op.New(service(reached), op.Spec[string, op.None, time.Duration]{
			Verb: "work", Timeout: timeout,
			Run: func(ctx context.Context, _ string, _ op.None) (time.Duration, error) {
				deadline, _ := ctx.Deadline()
				return time.Until(deadline), nil
			},
			View: func(time.Duration) op.Document { return nil },
		}))
		got, err := operation.Call().Run(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		return got.Data.(time.Duration) //nolint:forcetypeassert // the result of the operation above
	}
	if got := left(time.Hour); got < 30*time.Minute || got > time.Hour {
		t.Errorf("an operation given an hour had %v", got)
	}
	if got := left(0); got > time.Minute {
		t.Errorf("an operation given no time had %v", got)
	}
}

func TestErrorsNameTheOperationAndTheService(t *testing.T) {
	errBroken := errors.New("it broke")
	gone := errors.New("nobody owns the name")
	kinds := func(err error) op.Kind {
		if errors.Is(err, gone) {
			return op.NotRunning
		}
		return op.Failed
	}
	for _, tc := range []struct {
		name string
		dial error
		run  error
		kind op.Kind
		want string
	}{
		{"the service failed", nil, errBroken, op.Failed, "noun do: the service: it broke"},
		{"the service is slow", nil, context.DeadlineExceeded, op.Failed, "noun do: the service did not answer in time: context deadline exceeded"},
		{"the service is gone", nil, gone, op.NotRunning, "noun do: the service is not running (a program provides it)"},
		{"the bus is gone", errBroken, nil, op.NotRunning, "noun do: the service is not running (a program provides it): it broke"},
		{"what is there is not the service", op.Kinded(op.Failed, errors.New("two of them")), nil, op.Failed, "noun do: the service: two of them"},
		{"the operation refused", nil, op.Kinded(op.Refused, fmt.Errorf("not today: %w", errBroken)), op.Refused, "noun do: the service: not today: it broke"},
		{"the operation was misused", nil, op.Kinded(op.Misused, fmt.Errorf("no: %w", errBroken)), op.Misused, "noun do: no: it broke"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			on := service(func(context.Context) (string, error) { return "", tc.dial })
			on.Kind = kinds
			once := onlyOperation(op.New(on, op.Spec[string, op.None, int]{
				Verb: "do",
				Run:  func(context.Context, string, op.None) (int, error) { return 0, tc.run },
			}))
			stream := onlyOperation(op.Watch(on, op.WatchSpec[string, op.None, int]{
				Verb: "do",
				Run: func(context.Context, string, op.None) iter.Seq2[int, error] {
					return func(yield func(int, error) bool) { yield(0, tc.run) }
				},
			}))
			_, failed := once.Call().Run(t.Context())
			var broke error
			for _, broke = range stream.Call().Watch(t.Context()) {
			}
			cause := tc.dial
			if cause == nil {
				cause = tc.run
			}
			for _, err := range []error{failed, broke} {
				if err == nil || err.Error() != tc.want || op.KindOf(err) != tc.kind || !errors.Is(err, errors.Unwrap(cause)) && !errors.Is(err, cause) {
					t.Errorf("got %v of kind %d, want %q of kind %d", err, op.KindOf(err), tc.want, tc.kind)
				}
			}
		})
	}
}

func TestAWatchStopsWhenItsReaderDoes(t *testing.T) {
	stopped := false
	watch := onlyOperation(op.Watch(service(reached), op.WatchSpec[string, op.None, int]{
		Verb: "watch",
		Run: func(context.Context, string, op.None) iter.Seq2[int, error] {
			return func(yield func(int, error) bool) {
				defer func() { stopped = true }()
				for i := 0; yield(i, nil); i++ {
				}
			}
		},
		View: func(int) op.Document { return nil },
	}))
	for result, err := range watch.Call().Watch(t.Context()) {
		if err != nil || result.Data == 2 {
			break
		}
	}
	if !stopped {
		t.Error("the watch goes on without a reader")
	}
}

func TestValues(t *testing.T) {
	for want, got := range map[string]op.Value{
		"0":                op.Count(0),
		"-7":               op.Count(-7),
		"55%":              op.Percent(54.998),
		"0 B":              op.Bytes(0),
		"1023 B":           op.Bytes(1023),
		"1.0 KiB":          op.Bytes(1024),
		"1.5 MiB":          op.Bytes(3 << 19),
		"16.0 EiB":         op.Bytes(math.MaxUint64),
		"1m30s":            op.Duration(90*time.Second + time.Millisecond),
		"2026-12-23 14:05": op.Time(time.Date(2026, 12, 23, 14, 5, 59, 0, time.UTC)),
		"yes":              op.YesNo(true),
		"no":               op.YesNo(false),
		"":                 op.If(false, op.Text("a")),
	} {
		if text := got.Words(locale.English()); text != want {
			t.Errorf("got %q, want %q", text, want)
		}
	}
}

func TestASecretIsRepeatedNowhere(t *testing.T) {
	type unlock struct{ Pass op.Secret }
	operation := onlyOperation(op.New(service(reached), op.Spec[string, unlock, unlock]{
		Verb: "unlock",
		Params: func(p *unlock) []op.Param {
			p.Pass = "default"
			return []op.Param{op.Arg("pass", &p.Pass, locale.Verbatim("The passphrase"))}
		},
		Run: func(_ context.Context, _ string, p unlock) (unlock, error) { return p, nil },
	}))
	call := operation.Call()
	if err := call.Decode(jsontext.Value(`{"pass":"hunter2\n"}`)); err != nil {
		t.Fatal(err)
	}
	got, err := call.Run(t.Context())
	if err != nil || string(got.Data.(unlock).Pass) != "hunter2\n" {
		t.Fatalf("got %+v, %v", got.Data, err)
	}
	written, err := json.Marshal(got.Data)
	if err != nil {
		t.Fatal(err)
	}
	schema, err := json.Marshal(call.Schema(), json.Deterministic(true))
	if err != nil {
		t.Fatal(err)
	}
	const property = `"pass":{"description":"The passphrase","type":"string","writeOnly":true}`
	if !strings.Contains(string(schema), property) {
		t.Errorf("the schema is %s, want %s in it", schema, property)
	}
	shown := []string{string(written), fmt.Sprintf("%v %+v %#v %s %q %x", got.Data, got.Data, got.Data, got.Data, got.Data, got.Data)}
	for _, in := range []string{`{"pass":7707}`, `{"pass":["7707"]}`, `{"pass":""}`} {
		err := operation.Call().Decode(jsontext.Value(in))
		if op.KindOf(err) != op.Misused {
			t.Errorf("%s: got %v, want a misuse", in, err)
			continue
		}
		shown = append(shown, err.Error())
	}
	for _, text := range shown {
		if strings.Contains(text, "hunter2") || strings.Contains(text, "7707") || strings.Contains(text, "68756e74657232") {
			t.Errorf("%q repeats the secret", text)
		}
	}
}

func TestAnOperationTellsWhatItReturnsAndWhetherItIsPublic(t *testing.T) {
	type answer struct{ Text string }
	run := func(context.Context, string, op.None) (answer, error) { return answer{}, nil }
	for _, public := range []bool{true, false} {
		once := onlyOperation(op.New(service(reached), op.Spec[string, op.None, answer]{Verb: "show", Effect: op.Read, Public: public, Run: run}))
		if once.Public != public || once.Returns != reflect.TypeFor[answer]() {
			t.Errorf("public %t returning %v, want %t returning an answer", once.Public, once.Returns, public)
		}
	}
	if (op.Operation{}).Public {
		t.Error("an operation that says nothing is public")
	}
}

func TestWhatAProgramReadsActsOnNobody(t *testing.T) {
	for _, tc := range []struct {
		data any
		want string
	}{
		{map[string]string{"b": "<a&b>", "a": "\u202e\u001b\u0085é"}, `{"a":"\u202e\u001b\u0085é","b":"<a&b>"}`},
		{[]string(nil), `[]`},
		{"\xff", `"` + "\ufffd" + `"`},
	} {
		if got, err := op.JSON(tc.data); err != nil || string(got) != tc.want {
			t.Errorf("%q: got %s, %v, want %s", tc.data, got, err, tc.want)
		}
	}
	if _, err := op.JSON(func() {}); err == nil {
		t.Error("a function was written as JSON")
	}
}

func TestACallTellsWhichFilesItTouches(t *testing.T) {
	touching := func(on op.Service[string], failure error) *op.Call {
		return onlyOperation(op.New(on, op.Spec[string, op.File, op.None]{
			Verb: "touch", Effect: op.Write, View: op.Done,
			Params: func(file *op.File) []op.Param { return []op.Param{op.Arg("file", file, locale.Verbatim("A file"))} },
			Files: func(_ context.Context, client string, file *op.File) (op.Files, error) {
				return op.Files{Reads: []string{client}, Changes: []string{string(*file)}}, failure
			},
			Run: func(context.Context, string, op.File) (op.None, error) { panic("it ran") },
		})).Call()
	}
	unreached := func(context.Context) (string, error) { return "", errors.New("gone") }
	for name, tc := range map[string]struct {
		call *op.Call
		want string
		err  string
	}{
		"told":            {touching(service(reached), nil), "{[client] [/a/c]}", ""},
		"failed":          {touching(service(reached), errors.New("no such mail")), "", "no such mail"},
		"no service":      {touching(service(unreached), nil), "", "gone"},
		"touches no file": {echo().Call(), "{[] []}", ""},
	} {
		if name != "touches no file" {
			if err := tc.call.Decode([]byte(`{"file":"/a/b/../c"}`)); err != nil {
				t.Fatal(err)
			}
		}
		files, err := tc.call.Files(t.Context())
		if tc.err != "" {
			if err == nil || !strings.Contains(err.Error(), tc.err) {
				t.Errorf("%s: %v, want %s", name, err, tc.err)
			}
			continue
		}
		if got := fmt.Sprint(files); err != nil || got != tc.want {
			t.Errorf("%s: %s, %v, want %s", name, got, err, tc.want)
		}
	}
}

func TestACallAsksAsThingsAreAndDoesWhatWasAskedAbout(t *testing.T) {
	type ask = func(context.Context, string, *string) (locale.Text, error)
	for hook, h := range map[string]struct {
		set  func(*op.Spec[string, string, op.None], ask)
		asks func(*op.Call, context.Context) (locale.Text, error)
	}{
		"consent": {func(s *op.Spec[string, string, op.None], a ask) { s.Consent = a }, (*op.Call).Consent},
		"subject": {func(s *op.Spec[string, string, op.None], a ask) { s.Subject = a }, (*op.Call).Subject},
	} {
		var opened string
		opening := func(on op.Service[string], failure error) *op.Call {
			spec := op.Spec[string, string, op.None]{
				Verb: "open", Effect: op.Write, View: op.Done,
				Params: func(name *string) []op.Param { return []op.Param{op.Arg("name", name, locale.Verbatim("A door"))} },
				Run:    func(_ context.Context, _ string, name string) (op.None, error) { opened = name; return op.None{}, nil },
			}
			h.set(&spec, func(_ context.Context, client string, name *string) (locale.Text, error) {
				*name = client + " " + *name
				return locale.Verbatim("Open " + *name + "?"), failure
			})
			return onlyOperation(op.New(on, spec)).Call()
		}
		unreached := func(context.Context) (string, error) { return "", errors.New("gone") }
		for name, tc := range map[string]struct {
			call      *op.Call
			want, err string
		}{
			"asked":      {opening(service(reached), nil), "Open client door?", ""},
			"failed":     {opening(service(reached), errors.New("no such door")), "", "no such door"},
			"no service": {opening(service(unreached), nil), "", "gone"},
		} {
			if err := tc.call.Decode([]byte(`{"name":"door"}`)); err != nil {
				t.Fatal(err)
			}
			asked, err := h.asks(tc.call, t.Context())
			said := locale.In(asked, locale.English())
			if said != tc.want || (err != nil) != (tc.err != "") || (err != nil && !strings.Contains(err.Error(), tc.err)) {
				t.Errorf("%s, %s: %q, %v, want %q and %q", hook, name, said, err, tc.want, tc.err)
			}
			if err != nil {
				continue
			}
			if _, err := tc.call.Run(t.Context()); err != nil || opened != "client door" {
				t.Errorf("%s, %s: opened %q, %v", hook, name, opened, err)
			}
		}
		if said, err := h.asks(echo().Call(), t.Context()); said != nil || err != nil {
			t.Errorf("%s of an operation that needs none: %q, %v", hook, said, err)
		}
	}
}

func TestContentIsTextWhenItCanBe(t *testing.T) {
	for data, want := range map[string]string{
		"":         `{}`,
		"Grüße\n":  `{"text":"Grüße\n"}`,
		"\xff\x00": `{"data":"/wA="}`,
	} {
		content := op.ContentOf([]byte(data))
		got, err := json.Marshal(content)
		if err != nil || string(got) != want {
			t.Errorf("%q is %s, %v, want %s", data, got, err, want)
		}
		if raw, ok := content.Raw()[0].(op.Raw); !ok || string(raw) != data {
			t.Errorf("%q is printed as %q", data, raw)
		}
	}
}
