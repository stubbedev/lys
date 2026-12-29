package keymap

import (
	"testing"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/lib/testhome"
	"github.com/stubbedev/lys/lib/xkb"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/widget"
)

func TestMain(m *testing.M) { testhome.Run(m) }

type door struct{ open, opened, rung int }

func newMap() Map[*door] {
	return Map[*door]{
		{Name: "first", Actions: []Action[*door]{{
			Name: "open", Keys: []Chord{Ctrl('o'), Plain('?')},
			Do:      func(d *door, _ widget.Widget) { d.opened++ },
			Applies: func(d *door, _ widget.Widget) bool { return d.open == 0 },
		}}},
		{Name: "second", Actions: []Action[*door]{{Name: "ring", Keys: []Chord{Ctrl('o'), CtrlShift('r')}, Do: func(d *door, _ widget.Widget) { d.rung++ }}}},
	}
}

func TestAPressRunsTheFirstActionItIsAKeyOf(t *testing.T) {
	for _, c := range []struct {
		name         string
		sym          xkb.Keysym
		mods         app.Mods
		open         int
		opened, rung int
	}{
		{"its chord", 'o', app.ModCtrl, 0, 1, 0},
		{"punctuation is typed with Shift on some layouts", '?', app.ModShift, 0, 1, 0},
		{"another modifier", 'o', app.ModCtrl | app.ModAlt, 0, 0, 0},
		{"no modifier", 'o', 0, 0, 0, 0},
		{"one that does not apply runs nothing else", 'o', app.ModCtrl, 1, 0, 0},
		{"a chord with Shift", 'r', app.ModCtrl | app.ModShift, 0, 0, 1},
	} {
		t.Run(c.name, func(t *testing.T) {
			d := &door{open: c.open}
			newMap().Press(d, nil, c.sym, c.mods)
			if d.opened != c.opened || d.rung != c.rung {
				t.Errorf("opened %d times and rang %d, want %d and %d", d.opened, d.rung, c.opened, c.rung)
			}
		})
	}
}

func TestAnActionInAMenuIsOffWhereItDoesNotApply(t *testing.T) {
	d := &door{open: 1}
	a := newMap()[0].Actions[0]
	b := bound[*door]{c: d, a: a}
	if b.Enabled() {
		t.Error("an action that does not apply is enabled")
	}
	b.Activate()
	d.open = 0
	if !b.Enabled() {
		t.Error("an action that applies is disabled")
	}
	b.Activate()
	if d.opened != 1 {
		t.Errorf("done %d times, want only where it applies", d.opened)
	}
}

func TestAMenuNamesAnActionForWhatItDoesNow(t *testing.T) {
	shell := shelllocale.Desktop()
	a := Action[*door]{Name: "key-ctrl", Now: func(d *door) string {
		if d.open > 0 {
			return "key-shift"
		}
		return "key-alt"
	}}
	for open, want := range map[int]string{0: "key-alt", 1: "key-shift"} {
		if got := Items(shell, &door{open: open}, nil, []Action[*door]{a})[0].Label; got != shell.Get(want) {
			t.Errorf("with %d open it is called %q, want %q", open, got, shell.Get(want))
		}
	}
	a.Now = nil
	if got := a.TitleNow(shell, &door{}); got != a.Title(shell) {
		t.Errorf("one that does one thing is called %q", got)
	}
}

func TestAMenuHasTheFirstKeyOfAnAction(t *testing.T) {
	items := Items(shelllocale.Desktop(), &door{}, nil, []Action[*door]{
		{Name: "key-ctrl", Keys: []Chord{Ctrl('z'), Plain(xkb.KeyDelete)}}, {Name: "key-alt"},
	})
	if items[0].Accel != "Ctrl+Z" || items[1].Accel != "" {
		t.Errorf("the keys are %q and %q, want one for the action that has it", items[0].Accel, items[1].Accel)
	}
}

func TestATipHasTheFirstKey(t *testing.T) {
	if got := Tip("Undo", []Chord{Ctrl('z'), Plain(xkb.KeyDelete)}); got != "Undo (Ctrl+Z)" {
		t.Errorf("tip %q", got)
	}
	if got := Tip("Undo", nil); got != "Undo" {
		t.Errorf("tip without a key %q", got)
	}
}

func TestShortcutKeysReadInTheUsersLanguage(t *testing.T) {
	for _, c := range []struct {
		lang string
		k    Chord
		want string
	}{
		{"de", Ctrl('n'), "Strg+N"},
		{"de", Shift(xkb.KeyDelete), "Umschalt+Entf"},
		{"de", CtrlShift('r'), "Strg+Umschalt+R"},
		{"de", Ctrl(xkb.KeyReturn), "Strg+Eingabe"},
		{"fr", Shift(xkb.KeySpace), "Maj+Espace"},
		{"en-US", Ctrl('n'), "Ctrl+N"},
		{"en-US", Shift(xkb.KeyDelete), "Shift+Delete"},
		{"en-US", Plain('?'), "?"},
		{"en-US", Plain(xkb.KeyF5), "F5"},
	} {
		l, err := i18n.Select(shelllocale.Assets(), []i18n.LangID{i18n.MustLangID(c.lang)})
		if err != nil {
			t.Fatal(err)
		}
		if got := c.k.LabelIn(l); got != c.want {
			t.Errorf("%s: %+v reads %q, want %q", c.lang, c.k, got, c.want)
		}
	}
}

func TestAnActionThatAWidgetDoesIsOnTheSheetAlone(t *testing.T) {
	d := &door{}
	m := append(Map[*door]{{Name: "key-tab", Actions: []Action[*door]{{Name: "key-enter", Keys: []Chord{Ctrl('o')}}}}}, newMap()...)
	m.Press(d, nil, 'o', app.ModCtrl)
	if d.opened != 1 {
		t.Errorf("the action behind it was done %d times", d.opened)
	}
	if got := m[:1].Sheet(shelllocale.Desktop())[0].Items; len(got) != 1 || got[0].Keys != "Ctrl+O" {
		t.Errorf("the sheet has %+v", got)
	}
}
