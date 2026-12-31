package iconpicker

import (
	"log"
	"slices"
	"testing"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/emoji"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/shell/apptheme"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/desktop/shell/widgets"
	"github.com/stubbedev/lys/desktop/shell/windowtest"
	"github.com/stubbedev/lys/lib/logtest"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/testhome"
	"github.com/stubbedev/lys/ui/widget"
)

func TestMain(m *testing.M) { testhome.Run(m) }

func TestTheTestsReachNoHostSession(t *testing.T) { testhome.RequireNoHostSession(t) }

func TestOnlyEmojiAndIconsToChooseFromShow(t *testing.T) {
	m := widgets.Metrics{Font: treetest.Font(t), Scale: 1}
	for icon, want := range map[string]bool{
		"🚀": true, "👩‍🚀": true, "❤️": true, nameOf(symbolic.Rocket): true, nameOf(symbolic.Gamepad2): true,
		"": false, "a": false, "7": false, "🚀🚀": false, "no-such-icon": false, symbolic.Rocket: false, "../rocket": false,
	} {
		if got := Show(m, icon, 16) != nil; got != want {
			t.Errorf("%q shows: %t", icon, got)
		}
	}
}

func TestEveryIconIsKeptByANameOfItsOwn(t *testing.T) {
	if len(named) != len(symbols) {
		t.Errorf("%d names for %d icons", len(named), len(symbols))
	}
}

// picker is a picker that is open.
type picker struct {
	*windowtest.Host
	t      *testing.T
	chosen []string
}

func opened(t *testing.T, now string) *picker {
	t.Helper()
	logged := &logtest.Log{}
	p := &picker{Host: windowtest.New(t, apptheme.New(config.Defaults()).Sheet, func() {}), t: t}
	p.Open()
	p.Use()
	p.Do(func() {
		Picker{
			Font: treetest.Font(t), Scale: 1, Host: p, Log: log.New(logged, "", 0),
			Emoji: func() []emoji.Emoji {
				return []emoji.Emoji{{Glyph: "😀", Name: "grinning face", Keywords: []string{"happy"}}, {Glyph: "🚀", Name: "rocket", Keywords: []string{"launch"}}}
			},
			Words: Words{Name: "Icon", Search: "Search", Nothing: "Nothing", Emoji: "Emoji", Symbols: "Icons", Remove: "Remove"},
		}.Open(widget.NewSpacer(1, 1), now, func(icon string) { p.chosen = append(p.chosen, icon) })
	})
	return p
}

func (p *picker) card() *pickerCard { return p.Popovers[0].Content.(*pickerCard) }

func (p *picker) search(words string) {
	p.card().o.search.SetText(words)
	p.card().o.find()
}

func TestAnIconIsFoundAndChosenByKeyboard(t *testing.T) {
	for _, c := range []struct {
		name  string
		kind  int
		words string
		keys  []widget.KeyAction
		want  string
	}{
		{"the first", 0, "", []widget.KeyAction{widget.KeyEnter}, "😀"},
		{"the next", 0, "", []widget.KeyAction{widget.KeyRight, widget.KeyEnter}, "🚀"},
		{"by another word", 0, "launch", []widget.KeyAction{widget.KeyEnter}, "🚀"},
		{"a symbolic one", 1, "rocket", []widget.KeyAction{widget.KeyEnter}, "rocket"},
	} {
		t.Run(c.name, func(t *testing.T) {
			p := opened(t, "")
			p.Do(func() {
				card := p.card()
				card.o.kinds.SetActive(c.kind)
				p.search(c.words)
				for _, k := range c.keys {
					if !card.InterceptKey(card.o.search, k, 0) {
						t.Errorf("key %v is not for the icons", k)
					}
				}
			})
			if len(p.chosen) != 1 || p.chosen[0] != c.want {
				t.Errorf("chosen is %q, want %q", p.chosen, c.want)
			}
		})
	}
}

func TestASearchThatFindsNothingSaysSo(t *testing.T) {
	p := opened(t, "")
	p.Do(func() {
		p.search("zebra")
		card := p.card()
		if !card.o.nothing.Visible() || !card.InterceptKey(card.o.search, widget.KeyEnter, 0) {
			t.Error("it does not say that there is none")
		}
	})
	if len(p.chosen) != 0 {
		t.Errorf("chosen is %q", p.chosen)
	}
}

func TestTheIconThatIsThereIsTakenAway(t *testing.T) {
	p := opened(t, "🚀")
	p.Do(func() { p.card().o.pick("🚀") })
	if len(p.chosen) != 0 {
		t.Errorf("the one that was there is chosen again: %q", p.chosen)
	}
	p = opened(t, "🚀")
	p.Do(treetest.Button(t, p.card(), "Remove").OnClick)
	if len(p.chosen) != 1 || p.chosen[0] != "" {
		t.Errorf("chosen is %q", p.chosen)
	}
}

func TestASearchKeepsTheIconsItStillFinds(t *testing.T) {
	p := opened(t, "")
	p.Do(func() {
		o := p.card().o
		o.kinds.SetActive(1)
		cells := func() []widget.Widget {
			widget.ArrangeOwn(o.grid, render.Rect{W: columns * cellSide, H: len(symbols) * cellSide})
			return o.grid.Children()
		}
		cells()
		o.grid.Select(1)
		was := cells()
		p.search(" ")
		if !slices.Equal(cells(), was) || o.grid.Selected() != 1 {
			t.Errorf("a search that finds the same makes the icons again, with %d selected", o.grid.Selected())
		}
		p.search("rocket")
		now := cells()
		if len(now) != 1 || !slices.Contains(was, now[0]) || o.grid.Selected() != 0 {
			t.Errorf("a search shows %d icons with %d selected, want the rocket there was, selected", len(now), o.grid.Selected())
		}
	})
}
