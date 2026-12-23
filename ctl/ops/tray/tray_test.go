package tray

import (
	"context"
	"errors"
	"fmt"
	"iter"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/ctl/cli/clitest"
	"github.com/stubbedev/lys/lib/testbuild"
	"github.com/stubbedev/lys/lib/testhome"
	"github.com/stubbedev/lys/shell/service/trayipc"
)

func TestMain(m *testing.M) { testhome.Run(m) }

func TestTheTestsReachNoHostSession(t *testing.T) { testhome.RequireNoHostSession(t) }

func TestImportingCostsNothing(t *testing.T) { testbuild.RequireNoInit(t) }

var (
	network = trayipc.Item{ID: "nm-applet", Title: "Network", Icon: "nm-signal-75", Status: trayipc.Active, Menu: true}
	steam   = trayipc.Item{ID: "steam", Title: "Games", Status: trayipc.Passive}
	chat    = trayipc.Item{ID: "chat", Title: "Chat", Status: trayipc.Attention, Menu: true}
	// other shares chat's title.
	other = trayipc.Item{ID: "chat-2", Title: "chat", Status: trayipc.Active}
)

// networkMenu has a submenu in a submenu, an entry labelled as another's ID
// and two that share a label.
func networkMenu() []trayipc.Entry {
	return []trayipc.Entry{
		{ID: 1, Label: "Enable Wi-Fi", Enabled: true},
		{ID: 2, Separator: true},
		{ID: 3, Label: "VPN", Enabled: true},
		{ID: 4, Parent: 3, Label: "Office", Enabled: true},
		{ID: 5, Parent: 3, Label: "Home", Enabled: true},
		{ID: 6, Parent: 5, Label: "Edit", Enabled: true},
		{ID: 7, Label: "Edit"},
		{ID: 8, Label: "1", Enabled: true},
	}
}

// fakeTray keeps the calls that change something.
type fakeTray struct {
	items   []trayipc.Item
	lists   [][]trayipc.Item
	failure error
	calls   []string
}

func newFakeTray() *fakeTray {
	quiet := chat
	quiet.Status = trayipc.Passive
	return &fakeTray{
		items: []trayipc.Item{network, steam, chat, other},
		lists: [][]trayipc.Item{{network, chat}, {network, chat}, {network, quiet}, {quiet, steam}},
	}
}

func (f *fakeTray) call(does string) error {
	if f.failure == nil {
		f.calls = append(f.calls, does)
	}
	return f.failure
}

func (f *fakeTray) Items(context.Context) ([]trayipc.Item, error) {
	return slices.Clone(f.items), f.failure
}

func (f *fakeTray) Activate(_ context.Context, id string) error { return f.call("activate " + id) }

func (f *fakeTray) Menu(_ context.Context, id string) ([]trayipc.Entry, error) {
	if id != network.ID {
		return nil, f.failure
	}
	return networkMenu(), f.failure
}

func (f *fakeTray) Invoke(_ context.Context, id string, entry int32) error {
	return f.call(fmt.Sprintf("invoke %s %d", id, entry))
}

func (f *fakeTray) Follow(context.Context) iter.Seq2[[]trayipc.Item, error] {
	return func(yield func([]trayipc.Item, error) bool) {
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

func (f *fakeTray) on(console clitest.Console, args ...string) clitest.Outcome {
	return console.Run(noun(clitest.Service[tray](f)), append([]string{"tray"}, args...)...)
}

func done(out string) clitest.Outcome { return clitest.Outcome{Out: out} }

func failed(status int, verb, why string) clitest.Outcome {
	return clitest.Outcome{Status: status, Err: "lysctl tray " + verb + ": " + why + "\n"}
}

func TestCommands(t *testing.T) {
	const fake = "the fake service: "
	for _, tc := range []struct {
		args  []string
		want  clitest.Outcome
		calls []string
	}{
		{args: []string{"list"}, want: done("nm-applet\tNetwork\tactive\tyes\tnm-signal-75\nsteam\tGames\tpassive\tno\t\nchat\tChat\tattention\tyes\t\nchat-2\tchat\tactive\tno\t\n")},

		{args: []string{"activate", "steam"}, want: done(""), calls: []string{"activate steam"}},
		{args: []string{"activate", "network"}, want: done(""), calls: []string{"activate nm-applet"}},
		{args: []string{"activate", "chat"}, want: done(""), calls: []string{"activate chat"}},
		{args: []string{"activate", "CHAT"}, want: failed(1, "activate", fake+`2 tray items are called "CHAT"; name one of them by its ID`)},
		{args: []string{"activate", "ghost"}, want: failed(1, "activate", fake+`no tray item is called "ghost"`)},

		{args: []string{"menu", "Network"}, want: done("1\tEnable Wi-Fi\tyes\n4\tVPN > Office\tyes\n6\tVPN > Home > Edit\tyes\n7\tEdit\tno\n8\t1\tyes\n")},
		{args: []string{"menu", "chat"}, want: clitest.Outcome{Err: "The menu is empty.\n"}},
		{args: []string{"menu", "chat", "--json"}, want: done("[]\n")},
		{args: []string{"menu", "ghost"}, want: failed(1, "menu", fake+`no tray item is called "ghost"`)},

		{args: []string{"choose", "nm-applet", "enable wi-fi"}, want: done(""), calls: []string{"invoke nm-applet 1"}},
		{args: []string{"choose", "Network", "4"}, want: done(""), calls: []string{"invoke nm-applet 4"}},
		{args: []string{"choose", "nm-applet", "1"}, want: done(""), calls: []string{"invoke nm-applet 1"}},
		{args: []string{"choose", "nm-applet", "Edit"}, want: failed(1, "choose", fake+`2 choices are called "Edit"; name one of them by its ID`)},
		{args: []string{"choose", "nm-applet", "VPN"}, want: failed(1, "choose", fake+`no choice is called "VPN"`)},
		{args: []string{"choose", "nm-applet", "2"}, want: failed(1, "choose", fake+`no choice is called "2"`)},
		{args: []string{"choose", "ghost", "1"}, want: failed(1, "choose", fake+`no tray item is called "ghost"`)},

		{args: []string{"watch"}, want: done("nm-applet\tactive\tNetwork\nchat\tattention\tChat\nchat\tpassive\tChat\nnm-applet\tgone\tNetwork\nsteam\tpassive\tGames\n")},
	} {
		t.Run(strings.Join(tc.args, " "), func(t *testing.T) {
			fake := newFakeTray()
			if got := fake.on(clitest.Console{}, tc.args...); got != tc.want {
				t.Errorf("got %+v, want %+v", got, tc.want)
			}
			if !slices.Equal(fake.calls, tc.calls) {
				t.Errorf("called %q, want %q", fake.calls, tc.calls)
			}
		})
	}
}

func TestInJSON(t *testing.T) {
	fake := newFakeTray()
	fake.items = fake.items[:1]
	fake.lists = [][]trayipc.Item{{steam}, {}}
	for verb, want := range map[string]string{
		"list":           `[{"id":"nm-applet","title":"Network","icon":"nm-signal-75","status":"active","menu":true}]` + "\n",
		"menu nm-applet": `[{"id":1,"label":"Enable Wi-Fi","submenu":[],"enabled":true},{"id":4,"label":"Office","submenu":["VPN"],"enabled":true},{"id":6,"label":"Edit","submenu":["VPN","Home"],"enabled":true},{"id":7,"label":"Edit","submenu":[],"enabled":false},{"id":8,"label":"1","submenu":[],"enabled":true}]` + "\n",
		"watch":          `{"id":"steam","title":"Games","status":"passive","menu":false,"gone":false}` + "\n" + `{"id":"steam","title":"Games","status":"passive","menu":false,"gone":true}` + "\n",
	} {
		if got := fake.on(clitest.Console{}, append(strings.Fields(verb), "--json")...); got != done(want) {
			t.Errorf("%s: got %+v, want %s", verb, got, want)
		}
	}
}

func TestAMalformedCommandReachesNoTray(t *testing.T) {
	for _, args := range [][]string{{"activate"}, {"menu"}, {"choose"}, {"choose", "steam"}, {"list", "steam"}} {
		fake := newFakeTray()
		if got := fake.on(clitest.Console{}, args...); got.Status != 2 || got.Out != "" || len(fake.calls) != 0 {
			t.Errorf("%q: %+v and called %q, want status 2 and no call", args, got, fake.calls)
		}
	}
}

func TestEveryCommandReportsAFailure(t *testing.T) {
	tried := map[string][]string{
		"list": {"list"}, "activate": {"activate", "steam"}, "menu": {"menu", "chat"}, "choose": {"choose", "chat", "1"}, "watch": {"watch"},
	}
	for _, operation := range noun(clitest.Service[tray](newFakeTray())).Operations() {
		args, ok := tried[operation.Verb]
		if !ok {
			t.Errorf("%s is not tried", operation.Verb)
			continue
		}
		fake := newFakeTray()
		fake.failure = errors.New("no tray")
		if got, want := fake.on(clitest.Console{}, args...), failed(1, operation.Verb, "the fake service: no tray"); got != want {
			t.Errorf("%q: got %+v, want %+v", args, got, want)
		}
	}
}

func TestCompletions(t *testing.T) {
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"activate", ""}, "nm-applet\tNetwork\nsteam\tGames\nchat\tChat\nchat-2\tchat\n:4\n"},
		{[]string{"menu", ""}, "nm-applet\tNetwork\nchat\tChat\n:4\n"},
		{[]string{"choose", ""}, "nm-applet\tNetwork\nchat\tChat\n:4\n"},
		{[]string{"choose", "Network", ""}, "1\tEnable Wi-Fi\n4\tVPN > Office\n6\tVPN > Home > Edit\n8\t1\n:4\n"},
	} {
		got := clitest.Run(noun(clitest.Service[tray](newFakeTray())), append([]string{"__complete", "tray"}, tc.args...)...)
		if got.Out != tc.want {
			t.Errorf("%q: got %q, want %q", tc.args, got.Out, tc.want)
		}
	}
}

func TestOnATerminal(t *testing.T) {
	for _, args := range [][]string{{"list"}, {"menu", "nm-applet"}, {"watch"}} {
		got := newFakeTray().on(clitest.Terminal, args...)
		clitest.Golden(t, args[0]+".golden", got.Out)
	}
}
