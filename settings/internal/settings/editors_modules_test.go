package settings

import (
	"slices"
	"testing"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/ui/widget"
)

func typeNumber(n *number, text string) {
	n.root.SelectAll()
	n.root.Insert(text)
	n.root.KeyAction(widget.KeyEnter, 0)
}

func TestPasswordPresetCards(t *testing.T) {
	k := testKit(t, "")
	path := "modules.bitwarden.generator-passwords"
	c := cardListFor(t, k, k.store, field(path, passwordPresetList))
	if len(c.cards) != 1 {
		t.Fatalf("%d cards for the default preset", len(c.cards))
	}
	c.local = append(c.local, c.spec.blank())
	c.commit()
	c.rebuild()
	layOutCards(c)
	if got, _ := k.store.value(path).([]any); len(got) != 1 {
		t.Fatalf("a nameless preset was stored: %v", got)
	}
	mustPartAt[*liveText](c.cards[1].identity.widget()).root.Insert("PIN")
	got, _ := k.store.value(path).([]any)
	if len(got) != 2 {
		t.Fatalf("named preset stored %v", got)
	}
	added := got[1].(map[string]any)
	if added["name"] != "PIN" || added["length"] != int64(20) || added["avoid-ambiguous"] != false ||
		!slices.Equal(added["charsets"].([]any), []any{"lowercase", "uppercase", "digits", "symbols"}) {
		t.Errorf("a new preset is %v, want the defaults under its name", added)
	}
	typeNumber(mustPartAt[*number](c.cards[1].controls[0].widget()), "12")
	pressChip(mustPartAt[*enumChips](c.cards[1].controls[1].widget()).root.ChoiceChips, 0)
	mustPartAt[*toggle](c.cards[1].controls[2].widget()).root.SetOn(true)
	cfg := k.store.svc.Config()
	if len(cfg.Bitwarden.GeneratorPasswords) != 2 {
		t.Fatalf("config presets %+v", cfg.Bitwarden.GeneratorPasswords)
	}
	rules := cfg.Bitwarden.GeneratorPasswords[1].Rules()
	if rules.Length.Int() != 12 || !rules.AvoidAmbiguous || len(rules.Charsets.List()) != 3 {
		t.Errorf("edited preset rules %+v %v", rules, rules.Charsets.List())
	}
}

func TestPasswordPresetCardsKeepTheLastCharset(t *testing.T) {
	k := testKit(t, "")
	path := "modules.bitwarden.generator-passwords"
	c := cardListFor(t, k, k.store, field(path, passwordPresetList))
	charsets := mustPartAt[*enumChips](c.cards[0].controls[1].widget())
	for i := range charsets.root.Len() {
		if widget.IsEnabled(charsets.root.Chip(i)) {
			pressChip(charsets.root.ChoiceChips, i)
		}
	}
	got := k.store.svc.Config().Bitwarden.GeneratorPasswords
	if len(got) != 1 || !slices.Equal(config.Encode(got[0].Charsets).([]any), []any{"symbols"}) {
		t.Errorf("letting go of every class stored %+v, want the last class held", got)
	}
}

func TestPassphrasePresetCards(t *testing.T) {
	k := testKit(t, "")
	path := "modules.bitwarden.generator-passphrases"
	c := cardListFor(t, k, k.store, field(path, passphrasePresetList))
	typeNumber(mustPartAt[*number](c.cards[0].controls[0].widget()), "4")
	sep := mustPartAt[*liveText](c.cards[0].controls[1].widget())
	sep.root.SetText("")
	sep.root.Insert(".")
	mustPartAt[*toggle](c.cards[0].controls[2].widget()).root.SetOn(false)
	mustPartAt[*toggle](c.cards[0].controls[3].widget()).root.SetOn(false)
	got := k.store.svc.Config().Bitwarden.GeneratorPassphrases
	if len(got) != 1 {
		t.Fatalf("config presets %+v", got)
	}
	if r := got[0].Rules(); r.Words.Int() != 4 || r.Separator != "." || r.Capitalize || r.Number || got[0].Name != config.DefaultsBitwarden().GeneratorPassphrases[0].Name {
		t.Errorf("edited preset %+v rules %+v", got[0], r)
	}
	typeNumber(mustPartAt[*number](c.cards[0].controls[0].widget()), "99")
	if r := k.store.svc.Config().Bitwarden.GeneratorPassphrases[0].Rules(); r.Words.Int() != 20 {
		t.Errorf("the words spin went past its bound: %d", r.Words.Int())
	}
}
