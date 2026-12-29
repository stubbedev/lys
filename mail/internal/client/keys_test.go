package client

import (
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/shell/keymap"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/lib/xkb"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/widget"
)

func TestShortcutsWaitWhileATextFieldHasTheKeys(t *testing.T) {
	hs := newHarness(t, twoAccounts(t))
	hs.start()
	threaded := len(hs.messageSubjects())
	hs.key(hs.c.messages.search, 't', app.ModCtrl)
	if got := hs.messageSubjects(); len(got) != threaded {
		t.Fatalf("Ctrl+T in the search box flipped the list to %q", got)
	}
	hs.key(hs.c.messages.list, 't', app.ModCtrl)
	if got := hs.messageSubjects(); len(got) == threaded {
		t.Fatalf("Ctrl+T in the message list left %q threaded", got)
	}
}

func TestTheViewAndSidebarChoicesOutliveARestartWithoutForgettingEachOther(t *testing.T) {
	memory := remembering(t, Remembered{})
	hs := newHarnessIn(t, twoAccounts(t), memory)
	hs.start()
	hs.key(nil, 't', app.ModCtrl)
	flat := hs.messageSubjects()
	if len(flat) != 4 {
		t.Fatalf("Ctrl+T left %q threaded", flat)
	}
	hs.key(nil, xkb.KeyF9, 0)
	again := newHarnessIn(t, twoAccounts(t), memory)
	again.start()
	if got := again.messageSubjects(); !slices.Equal(got, flat) {
		t.Fatalf("after a restart the list is %q, want the flat %q", got, flat)
	}
	var sidebar bool
	again.run(func() { sidebar = again.c.panes.sidebar == SidebarShown })
	if !sidebar {
		t.Error("after a restart the sidebar shown before is hidden")
	}
}

func loaders(t *testing.T) map[string]*i18n.Loader {
	t.Helper()
	available, err := shelllocale.Assets().Available()
	if err != nil {
		t.Fatal(err)
	}
	out := make(map[string]*i18n.Loader, len(available))
	for _, lang := range available {
		l, err := i18n.Select(shelllocale.Assets(), []i18n.LangID{lang})
		if err != nil {
			t.Fatal(err)
		}
		out[lang.String()] = l
	}
	return out
}

func TestEveryBoundShortcutDrawsAsOneKeycapPerKeyInEveryLanguage(t *testing.T) {
	var bound []keymap.Chord
	for _, s := range keySections {
		for _, a := range s.Actions {
			bound = append(bound, a.Keys...)
		}
	}
	for _, a := range composerActions {
		bound = append(bound, a.keys[0])
	}
	font := treetest.Font(t)
	for lang, l := range loaders(t) {
		for _, k := range bound {
			text := k.LabelIn(l)
			if got, want := treetest.Labels(widget.NewShortcutLabel(font, text)), strings.Split(text, "+"); !slices.Equal(got, want) {
				t.Errorf("%s: %q draws as the keycaps %q, want %q", lang, text, got, want)
			}
		}
	}
}
