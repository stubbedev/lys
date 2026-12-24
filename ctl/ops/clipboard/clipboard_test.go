package clipboard

import (
	"context"
	"errors"
	"fmt"
	"iter"
	"reflect"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/stubbedev/lys/ctl/cli/clitest"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/mediatype"
	"github.com/stubbedev/lys/lib/testbuild"
	"github.com/stubbedev/lys/lib/testhome"
	"github.com/stubbedev/lys/shell/service/clipboardipc"
)

func TestMain(m *testing.M) { testhome.Run(m) }

func TestTheTestsReachNoHostSession(t *testing.T) { testhome.RequireNoHostSession(t) }

func TestImportingCostsNothing(t *testing.T) { testbuild.RequireNoInit(t) }

// private is in what every entry holds.
const private = "hunter2"

// fakeClipboard remembers a text, an image, a pinned list of files and an
// older text. It keeps the calls that change something.
type fakeClipboard struct {
	entries  []clipboardipc.Entry
	contents map[string]string
	// counts is what Follow yields.
	counts  []uint32
	failure error
	calls   []string
}

func newFakeClipboard() *fakeClipboard {
	return &fakeClipboard{
		entries: []clipboardipc.Entry{
			{ID: "12", Mime: mediatype.UTF8Text, Kind: clipboardipc.Text, Size: 7, Preview: private},
			{ID: "9", Mime: mediatype.PNG, Kind: clipboardipc.Image, Size: 1536},
			{ID: "3", Mime: mediatype.URIList, Kind: clipboardipc.Files, Pinned: true, Size: 19, Preview: "/home/" + private},
			{ID: "2", Mime: mediatype.Text, Kind: clipboardipc.Text, Size: 11, Preview: "old " + private},
		},
		contents: map[string]string{"12": private, "9": "\x89PNG " + private, "3": "file:///home/" + private + "\n", "2": "old " + private},
		counts:   []uint32{4, 5, 5, 0},
	}
}

func (f *fakeClipboard) call(does string) error {
	f.calls = append(f.calls, does)
	return f.failure
}

func (f *fakeClipboard) entry(name, id string) error {
	if f.failure == nil && f.contents[id] == "" {
		return dbusx.ErrNotFound.Errorf("no clipboard entry is called %q", id)
	}
	return f.call(name + " " + id)
}

func (f *fakeClipboard) Copy(_ context.Context, text string) error { return f.call("copy " + text) }

func (f *fakeClipboard) List(_ context.Context, limit uint32) ([]clipboardipc.Entry, error) {
	if f.failure != nil {
		return nil, f.failure
	}
	return slices.Clone(f.entries[:min(len(f.entries), int(limit))]), nil
}

func (f *fakeClipboard) Read(_ context.Context, id string) ([]byte, error) {
	if err := f.entry("read", id); err != nil {
		return nil, err
	}
	return []byte(f.contents[id]), nil
}

func (f *fakeClipboard) CopyEntry(_ context.Context, id string) error { return f.entry("restore", id) }
func (f *fakeClipboard) Pin(_ context.Context, id string) error       { return f.entry("pin", id) }
func (f *fakeClipboard) Unpin(_ context.Context, id string) error     { return f.entry("unpin", id) }

func (f *fakeClipboard) Remove(_ context.Context, id string) error { return f.entry("remove", id) }
func (f *fakeClipboard) Clear(context.Context) error               { return f.call("clear") }

func (f *fakeClipboard) Count(context.Context) (uint32, error) {
	return f.counts[0], f.failure
}

func (f *fakeClipboard) Follow(context.Context) iter.Seq2[uint32, error] {
	return func(yield func(uint32, error) bool) {
		for _, n := range f.counts {
			if f.failure == nil && !yield(n, nil) {
				return
			}
		}
		if f.failure != nil {
			yield(0, f.failure)
		}
	}
}

func (f *fakeClipboard) on(console clitest.Console, args ...string) clitest.Outcome {
	return console.Run(noun(clitest.Service[clipboard](f)), append([]string{"clipboard"}, args...)...)
}

func done(out string) clitest.Outcome { return clitest.Outcome{Out: out} }

func failed(status int, verb, why string) clitest.Outcome {
	return clitest.Outcome{Status: status, Err: "lysctl clipboard " + verb + ": " + why + "\n"}
}

func TestCommands(t *testing.T) {
	const (
		text  = "12\ttext\t7 B\tno\ttext/plain;charset=utf-8\t" + private + "\n"
		image = "9\timage\t1.5 KiB\tno\timage/png\t\n"
		files = "3\tfiles\t19 B\tyes\ttext/uri-list\t/home/" + private + "\n"
		old   = "2\ttext\t11 B\tno\ttext/plain\told " + private + "\n"
	)
	for _, tc := range []struct {
		args  []string
		input string
		want  clitest.Outcome
		calls []string
	}{
		{args: []string{"list"}, want: done(text + image + files + old)},
		{args: []string{"list", "-n", "2"}, want: done(text + image)},
		{args: []string{"list", "--kind", "text"}, want: done(text + old)},
		{args: []string{"list", "--kind", "text", "--limit", "1"}, want: done(text)},
		{args: []string{"list", "-k", "other", "--json"}, want: done("[]\n")},
		{args: []string{"list", "-n", "1", "--json"}, want: done(`[{"id":"12","mime":"text/plain;charset=utf-8","kind":"text","pinned":false,"size":7,"preview":"hunter2"}]` + "\n")},
		{args: []string{"status"}, want: done("4\n")},
		{args: []string{"status", "--json"}, want: done(`{"entries":4}` + "\n")},
		{args: []string{"watch"}, want: done("4\n5\n0\n")},

		{args: []string{"get", "12"}, want: done(private), calls: []string{"read 12"}},
		{args: []string{"get", "9"}, want: done("\x89PNG " + private), calls: []string{"read 9"}},
		{args: []string{"get", "12", "--json"}, want: done(`{"id":"12","text":"hunter2"}` + "\n"), calls: []string{"read 12"}},
		{args: []string{"get", "9", "--json"}, want: done(`{"id":"9","data":"iVBORyBodW50ZXIy"}` + "\n"), calls: []string{"read 9"}},
		{args: []string{"get", "7"}, want: failed(1, "get", `the fake service: no clipboard entry is called "7"`)},

		{args: []string{"copy", "See you"}, want: done(""), calls: []string{"copy See you"}},
		{args: []string{"copy", "-"}, input: "two\nlines\n", want: done(""), calls: []string{"copy two\nlines\n"}},
		{args: []string{"restore", "9"}, want: done(""), calls: []string{"restore 9"}},
		{args: []string{"pin", "12"}, want: done(""), calls: []string{"pin 12"}},
		{args: []string{"unpin", "3"}, want: done(""), calls: []string{"unpin 3"}},
		{args: []string{"unpin", "7"}, want: failed(1, "unpin", `the fake service: no clipboard entry is called "7"`)},
		{args: []string{"remove", "2", "--yes"}, want: done(""), calls: []string{"remove 2"}},
		{args: []string{"clear", "--yes"}, want: done(""), calls: []string{"clear"}},
	} {
		t.Run(fmt.Sprint(tc.args), func(t *testing.T) {
			fake := newFakeClipboard()
			if got := fake.on(clitest.Console{Input: tc.input}, tc.args...); got != tc.want {
				t.Errorf("got %+v, want %+v", got, tc.want)
			}
			if !slices.Equal(fake.calls, tc.calls) {
				t.Errorf("called %q, want %q", fake.calls, tc.calls)
			}
		})
	}
}

func TestForgettingAsksFirst(t *testing.T) {
	for _, tc := range []struct {
		args  []string
		asks  string
		calls []string
	}{
		{[]string{"clear"}, "Forget every clipboard entry that is not pinned for good?", []string{"clear"}},
		{[]string{"remove", "2"}, `Forget the clipboard entry "2" for good?`, []string{"remove 2"}},
	} {
		for _, answer := range []struct {
			console clitest.Console
			status  int
			calls   []string
		}{
			{clitest.Console{}, 2, nil},
			{clitest.Console{Input: "n\n", Interactive: true}, 4, nil},
			{clitest.Console{Input: "y\n", Interactive: true}, 0, tc.calls},
		} {
			fake := newFakeClipboard()
			got := fake.on(answer.console, tc.args...)
			if got.Status != answer.status || !strings.Contains(got.Err, tc.asks) || !slices.Equal(fake.calls, answer.calls) {
				t.Errorf("%q answered %q: %+v and called %q, want status %d and %q", tc.args, answer.console.Input, got, fake.calls, answer.status, answer.calls)
			}
		}
	}
}

func TestAMalformedArgumentReachesNoClipboard(t *testing.T) {
	for _, tc := range []struct {
		input string
		args  []string
	}{
		{"", []string{"list", "--kind", "sound"}},
		{"", []string{"list", "-n", "-1"}},
		{"", []string{"get"}},
		{"", []string{"copy"}},
		{"\xff" + private, []string{"copy", "-"}},
		{private + "\x00", []string{"copy", "-"}},
	} {
		fake := newFakeClipboard()
		got := fake.on(clitest.Console{Input: tc.input}, tc.args...)
		if got.Status != 2 || got.Out != "" || len(fake.calls) != 0 || strings.Contains(got.Err, private) {
			t.Errorf("%q: %+v and called %q, want status 2 and no call", tc.args, got, fake.calls)
		}
	}
}

var everyCommand = [][]string{
	{"list"},
	{"list", "-k", "files"},
	{"status"},
	{"get", "12"},
	{"copy", private},
	{"restore", "12"},
	{"pin", "12"},
	{"unpin", "3"},
	{"remove", "12", "--yes"},
	{"clear", "--yes"},
	{"watch"},
}

func TestEveryCommandIsTried(t *testing.T) {
	var tried []string
	for _, args := range everyCommand {
		tried = append(tried, args[0])
	}
	for _, operation := range noun(clitest.Service[clipboard](newFakeClipboard())).Operations() {
		if !slices.Contains(tried, operation.Verb) {
			t.Errorf("%s is not among everyCommand", operation.Verb)
		}
	}
}

func TestEveryCommandReportsAFailure(t *testing.T) {
	for _, args := range everyCommand {
		fake := newFakeClipboard()
		fake.failure = errors.New("no clipboard")
		if got, want := fake.on(clitest.Console{}, args...), failed(1, args[0], "the fake service: no clipboard"); got != want {
			t.Errorf("%q: got %+v, want %+v", args, got, want)
		}
	}
}

func TestOnlyGetAndListTellWhatAnEntryHolds(t *testing.T) {
	telling := []string{"get", "list"}
	for _, args := range everyCommand {
		for _, console := range []clitest.Console{{}, clitest.Terminal} {
			for _, form := range [][]string{args, append(slices.Clip(args), "--json")} {
				got := newFakeClipboard().on(console, form...)
				if got.Status != 0 || strings.Contains(got.Out+got.Err, private) != slices.Contains(telling, args[0]) {
					t.Errorf("%q: %+v", form, got)
				}
			}
		}
	}
}

func TestAnEntryIsCompletedWithoutItsContent(t *testing.T) {
	const want = "12\ttext/plain;charset=utf-8, 7 B\n9\timage/png, 1.5 KiB\n3\ttext/uri-list, 19 B\n2\ttext/plain, 11 B\n:4\n"
	for _, verb := range []string{"get", "restore", "pin", "unpin", "remove"} {
		if got := clitest.Run(noun(clitest.Service[clipboard](newFakeClipboard())), "__complete", "clipboard", verb, ""); got.Out != want {
			t.Errorf("%s: got %q, want %q", verb, got.Out, want)
		}
	}
}

func TestALongPreviewIsCutToTheTerminal(t *testing.T) {
	fake := newFakeClipboard()
	fake.entries[0].Preview = strings.Repeat("a", clipboardipc.PreviewMax)
	got := fake.on(clitest.Console{Width: 80}, "list")
	for line := range strings.Lines(got.Out) {
		if n := utf8.RuneCountInString(strings.TrimSuffix(line, "\n")); n > 80 {
			t.Errorf("%q takes %d cells, want at most 80", line, n)
		}
	}
	if !strings.Contains(got.Out, mediatype.PNG) || !strings.Contains(got.Out, "aaaaaaaa") {
		t.Errorf("got %q", got.Out)
	}
}

func TestOnATerminal(t *testing.T) {
	for _, args := range [][]string{{"list"}, {"status"}, {"get", "12"}} {
		got := newFakeClipboard().on(clitest.Terminal, args...)
		clitest.Golden(t, args[0]+".golden", got.Out)
	}
}

func TestOnlyDataIsAPicture(t *testing.T) {
	for _, tc := range []struct {
		held   Held
		image  string
		beside any
	}{
		{Held{ID: "9", Data: []byte("\x89PNG")}, "\x89PNG", Held{ID: "9"}},
		{Held{ID: "12", Text: private}, "", Held{ID: "12"}},
	} {
		if image, beside, err := tc.held.Picture(); err != nil || string(image) != tc.image || !reflect.DeepEqual(beside, tc.beside) {
			t.Errorf("%s: %q beside %+v, %v", tc.held.ID, image, beside, err)
		}
	}
}
