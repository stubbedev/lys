package client

import (
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/lib/xkb"
	"github.com/stubbedev/lys/mail/internal/client/locale"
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
	memory := StateIn(t.TempDir())
	hs := newHarnessRemembering(t, twoAccounts(t), func(*config.StylingConfig) {}, memory)
	hs.start()
	hs.key(nil, 't', app.ModCtrl)
	flat := hs.messageSubjects()
	if len(flat) != 4 {
		t.Fatalf("Ctrl+T left %q threaded", flat)
	}
	hs.key(nil, xkb.KeyF9, 0)
	again := newHarnessRemembering(t, twoAccounts(t), func(*config.StylingConfig) {}, memory)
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
	available, err := locale.Assets().Available()
	if err != nil {
		t.Fatal(err)
	}
	out := make(map[string]*i18n.Loader, len(available))
	for _, lang := range available {
		l, err := i18n.Select(locale.Assets(), []i18n.LangID{lang})
		if err != nil {
			t.Fatal(err)
		}
		out[lang.String()] = l
	}
	return out
}

func TestShortcutKeysReadInTheUsersLanguage(t *testing.T) {
	ls := loaders(t)
	for _, c := range []struct {
		lang string
		k    chord
		want string
	}{
		{"de", ctrl('n'), "Strg+N"},
		{"de", shift(xkb.KeyDelete), "Umschalt+Entf"},
		{"de", ctrlShift('r'), "Strg+Umschalt+R"},
		{"de", ctrl(xkb.KeyReturn), "Strg+Eingabe"},
		{"fr", shift(xkb.KeySpace), "Maj+Espace"},
		{"en-US", ctrl('n'), "Ctrl+N"},
		{"en-US", shift(xkb.KeyDelete), "Shift+Delete"},
		{"en-US", plain('?'), "?"},
		{"en-US", plain(xkb.KeyF5), "F5"},
	} {
		l, ok := ls[c.lang]
		if !ok {
			t.Fatalf("no %s catalogue among %v", c.lang, ls)
		}
		if got := c.k.label(l); got != c.want {
			t.Errorf("%s: %+v reads %q, want %q", c.lang, c.k, got, c.want)
		}
	}
}

func TestEveryBoundShortcutDrawsAsOneKeycapPerKeyInEveryLanguage(t *testing.T) {
	var bound []chord
	for _, s := range keySections {
		for _, a := range s.actions {
			bound = append(bound, a.keys...)
		}
	}
	for _, a := range composerActions {
		bound = append(bound, a.keys[0])
	}
	font := treetest.Font(t)
	for lang, l := range loaders(t) {
		for _, k := range bound {
			text := k.label(l)
			if got, want := treetest.Labels(widget.NewShortcutLabel(font, text)), strings.Split(text, "+"); !slices.Equal(got, want) {
				t.Errorf("%s: %q draws as the keycaps %q, want %q", lang, text, got, want)
			}
		}
	}
}
