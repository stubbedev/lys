package input

import (
	"context"
	"strings"
	"testing"

	"github.com/stubbedev/lys/ctl/cli/actiontest"
	"github.com/stubbedev/lys/ctl/cli/clitest"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/lib/wmipc"
)

type fakeInputs struct {
	actiontest.Recorder

	keyboard wmipc.KeyboardLayouts
}

func newFake() *fakeInputs {
	return &fakeInputs{keyboard: wmipc.KeyboardLayouts{Names: []string{"English (US)", "Danish", "Danish"}, Active: 0}}
}

func (f *fakeInputs) DeviceDetails(context.Context) ([]wmipc.DeviceDetails, error) {
	return []wmipc.DeviceDetails{
		{Name: "AT Keyboard", Capabilities: []wmipc.Capability{wmipc.CapKeyboard}, Class: wmipc.ClassNone, Layout: &wmipc.Layout{Name: "English (US)"}},
		{Name: "Pad", Capabilities: []wmipc.Capability{wmipc.CapPointer}, Class: wmipc.ClassTouchpad},
		{Name: "Pen", Capabilities: []wmipc.Capability{wmipc.CapTablet, wmipc.CapTabletPad}, Class: wmipc.ClassNone},
	}, f.Failure
}

func (f *fakeInputs) KeyboardLayouts(context.Context) (wmipc.KeyboardLayouts, error) {
	return f.keyboard, f.Failure
}

func (f *fakeInputs) Locks(context.Context) (wmipc.Locks, error) {
	return wmipc.Locks{Num: true}, f.Failure
}

func start() (op.Noun, *actiontest.Recorder) {
	fake := newFake()
	return noun(clitest.Service[inputs](fake)), &fake.Recorder
}

func TestReadingAndChoosingALayout(t *testing.T) {
	for _, tc := range []struct {
		args   []string
		want   clitest.Outcome
		action string
	}{
		{[]string{"list"}, clitest.Outcome{Out: "AT Keyboard\tkeyboard\tEnglish (US)\nPad\ttouchpad\t\nPen\ttablet, tablet pad\t\n"}, ""},
		{[]string{"locks"}, clitest.Outcome{Out: "Caps Lock\toff\nNum Lock\ton\nScroll Lock\toff\n"}, ""},
		{[]string{"locks", "--json"}, clitest.Outcome{Out: `{"caps":false,"num":true,"scroll":false}` + "\n"}, ""},
		{[]string{"layouts"}, clitest.Outcome{Out: "*\t0\tEnglish (US)\n-\t1\tDanish\n-\t2\tDanish\n"}, ""},
		{[]string{"layout"}, clitest.Outcome{Out: "English (US)\n"}, ""},
		{[]string{"layout", "next"}, clitest.Outcome{Out: "English (US)\n"}, "nextlayout"},
		{[]string{"layout", "1", "--json"}, clitest.Outcome{Out: `{"index":1,"name":"Danish","active":true}` + "\n"}, "switchlayout 1"},
		{[]string{"layout", "english (us)"}, clitest.Outcome{Out: "English (US)\n"}, "switchlayout 0"},
		{[]string{"layout", "danish"}, clitest.Outcome{Status: 1, Err: "lysctl input layout: the fake service: 2 layouts are called \"danish\"; name one of them by its number\n"}, ""},
		{[]string{"layout", "German"}, clitest.Outcome{Status: 1, Err: "lysctl input layout: the fake service: no layout is called \"German\"\n"}, ""},
	} {
		fake := newFake()
		got := clitest.Run(noun(clitest.Service[inputs](fake)), append([]string{"input"}, tc.args...)...)
		if got != tc.want || strings.Join(fake.Actions, ";") != tc.action {
			t.Errorf("%q: got %+v and ran %q, want %+v and %q", tc.args, got, fake.Actions, tc.want, tc.action)
		}
	}
}

func TestCommandsRunTheirAction(t *testing.T) {
	actiontest.Check(t, start, []actiontest.Case{
		{Args: []string{"sticky-keys", "on"}, Want: "stickykeys on"},
		{Args: []string{"slow-keys", "300ms"}, Want: "slowkeys 300"},
		{Args: []string{"slow-keys", "1.5s"}, Want: "slowkeys 1500"},
		{Args: []string{"slow-keys", "off"}, Want: "slowkeys 0"},
	})
}

func TestMisusedCommandsRunNothing(t *testing.T) {
	actiontest.CheckMisused(t, start, [][]string{
		{"sticky-keys", "toggle"},
		{"slow-keys"},
		{"slow-keys", "300"},
		{"slow-keys", "-1ms"},
		{"slow-keys", "10us"},
		{"slow-keys", "2m"},
	})
}
