package search

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/lib/testbuild"
	"github.com/stubbedev/lys/shell/service/dictionary"
	"github.com/stubbedev/lys/shell/service/translate"
)

// fakeSpeller knows words and suggests the corrections given for each.
type fakeSpeller struct {
	name        string
	known       []string
	corrections map[string][]string
}

func (s *fakeSpeller) Name() string           { return s.name }
func (s *fakeSpeller) Check(word string) bool { return slices.Contains(s.known, word) }
func (s *fakeSpeller) Suggest(word string, limit int) []string {
	c := s.corrections[word]
	return c[:min(len(c), limit)]
}

// countedSpellers are spellers, counting how often they are asked for.
func countedSpellers(asked *int, spellers ...Speller) Spellers {
	return func(context.Context) []Speller {
		*asked++
		return spellers
	}
}

// typo is a word misspelled, as spell is asked to correct it.
const typo = "recieve" //nolint:misspell // the misspelling is what is corrected

func TestSpellSuggestsCorrectionsAndEnterCopiesOne(t *testing.T) {
	asked := 0
	en := &fakeSpeller{name: "en_US", known: []string{"receive"}, corrections: map[string][]string{typo: {"receive", "relieve"}}}
	de := &fakeSpeller{name: "de_DE", corrections: map[string][]string{typo: {"receive", "receiver"}}}
	p := NewSpelling(countedSpellers(&asked, en, de))
	rows := queried(p, "spell "+typo)
	if got, want := answerTitles(rows), []string{"receive", "relieve", "receiver"}; !slices.Equal(got, want) {
		t.Fatalf("corrections %q, want %q", got, want)
	}
	if o, ok := p.Actions(rows[0])[0].Run(context.Background()).(Copy); !ok || o.Text != "receive" {
		t.Errorf("Enter gave %#v", o)
	}
	right := queried(p, "spell receive")
	if len(right) != 1 || right[0].Subtitle != shelllocale.T("launcher-spell-right", i18n.Str("dictionary", "en_US")) {
		t.Errorf("a word spelled right showed %+v", right)
	}
	if none := queried(p, "spell qzxv"); len(none) != 1 || none[0].Subtitle != shelllocale.T("launcher-spell-unknown") || p.Actions(none[0]) != nil {
		t.Errorf("a word with no correction showed %+v", none)
	}
}

func TestSpellReadsNoDictionaryUntilAskedAndShowsNothingWithoutOne(t *testing.T) {
	asked := 0
	p := NewSpelling(countedSpellers(&asked))
	for _, q := range []string{"spe", "spell", "spell ", "spellbound", "firefox"} {
		if p.Asks(q) {
			t.Errorf("%q asks", q)
		}
	}
	if !p.Asks("spell " + typo) {
		t.Error("a spelling query does not ask")
	}
	if asked != 0 {
		t.Errorf("the dictionaries were read %d times before a spelling query", asked)
	}
	if rows := queried(p, "spell "+typo); rows != nil {
		t.Errorf("no dictionaries showed %+v", rows)
	}
}

// fakeDefinitions holds definitions by headword, or fails every lookup with
// err.
type fakeDefinitions struct {
	name string
	defs map[string][]dictionary.Definition
	err  error
}

func (b *fakeDefinitions) Name() string { return b.name }
func (b *fakeDefinitions) Lookup(word string, limit int) ([]dictionary.Definition, error) {
	if b.err != nil {
		return nil, b.err
	}
	d := b.defs[word]
	return d[:min(len(d), limit)], nil
}

func TestDefineShowsEachDictionarysDefinitionsInThePreview(t *testing.T) {
	wordnet := &fakeDefinitions{name: "wn", defs: map[string][]dictionary.Definition{"cat": {{Dictionary: "WordNet", Headword: "cat", Text: "feline mammal\nkept as a pet"}}}}
	gone := &fakeDefinitions{name: "gone", err: dictionary.ErrGone}
	broken := &fakeDefinitions{name: "broken", err: errors.New("corrupt")}
	asked := 0
	p := NewDefinitions(func(context.Context) []DefinitionBook { asked++; return []DefinitionBook{gone, broken, wordnet} })
	if p.Asks("defi") || p.Asks("define") || p.Asks("definitely") || asked != 0 {
		t.Fatal("asked without a word to define")
	}
	rows := queried(p, "define cat")
	if len(rows) != 1 || rows[0].Title != "cat" || rows[0].Preview.Text != "feline mammal\nkept as a pet" || rows[0].Subtitle != "WordNet · feline mammal" {
		t.Fatalf("rows %+v", rows)
	}
	if o, ok := p.Actions(rows[0])[0].Run(context.Background()).(Copy); !ok || o.Text != "feline mammal\nkept as a pet" {
		t.Errorf("Enter gave %#v", o)
	}
	if rows := queried(p, "define dog"); rows != nil {
		t.Errorf("a word no dictionary holds showed %+v", rows)
	}
}

// fakeTranslator answers with the text in capitals, or fails with err,
// counting what it was sent.
type fakeTranslator struct {
	sent []string
	err  error
}

func (f *fakeTranslator) Translate(_ context.Context, text string, target translate.Language) (translate.Translation, error) {
	f.sent = append(f.sent, string(target)+":"+text)
	if f.err != nil {
		return translate.Translation{}, f.err
	}
	return translate.Translation{Text: "HALLO", Detected: "en"}, nil
}

func TestTranslateSendsTheTextOnlyOnEnter(t *testing.T) {
	tr := &fakeTranslator{}
	a := NewTranslateAnswer(tr)
	rows := a.Answer("tr de hello")
	if len(rows) != 1 || rows[0].Subtitle != "hello" {
		t.Fatalf("rows %+v", rows)
	}
	if len(tr.sent) != 0 {
		t.Fatalf("typing sent %q", tr.sent)
	}
	push, ok := a.Actions(rows[0])[0].Run(context.Background()).(Push)
	if !ok || !slices.Equal(tr.sent, []string{"de:hello"}) {
		t.Fatalf("Enter gave %#v and sent %q", push, tr.sent)
	}
	got := loaded(t, push.Level.Providers[0].(Loader))
	if len(got) != 1 || got[0].Title != "HALLO" {
		t.Fatalf("the translation level showed %+v", got)
	}
	if o, ok := push.Level.Providers[0].Actions(got[0])[0].Run(context.Background()).(Copy); !ok || o.Text != "HALLO" {
		t.Errorf("Enter on the translation gave %#v", o)
	}
}

func TestTranslateAnswersOnlyALanguageAndText(t *testing.T) {
	a := NewTranslateAnswer(&fakeTranslator{})
	for _, q := range []string{"tr", "tr de", "tr de ", "tr deutsch hello", "trade secrets", "tree", "tr DE hello"} {
		if rows := a.Answer(q); rows != nil {
			t.Errorf("%q answered %q", q, answerTitles(rows))
		}
		if got := testbuild.AllocsPerRun(20, func() { a.Answer(q) }); got != 0 && q != "tr deutsch hello" && q != "tr DE hello" {
			t.Errorf("%q: %v allocations", q, got)
		}
	}
}

func TestATranslationTheServerRefusesIsSaid(t *testing.T) {
	a := NewTranslateAnswer(&fakeTranslator{err: errors.New("429: slow down")})
	if f, ok := a.Actions(a.Answer("tr de hello")[0])[0].Run(context.Background()).(Failed); !ok || f.Err == nil {
		t.Errorf("a refused translation gave %#v", f)
	}
}
