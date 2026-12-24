package search

import (
	"context"
	"strings"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/shell/service/launcher"
)

// Speller is a spelling dictionary (*spell.Dictionary).
type Speller interface {
	Name() string
	Check(word string) bool
	Suggest(word string, limit int) []string
}

// Spellers are the configured spelling dictionaries, opened the first
// time they are asked for and kept; none installed is none, said in the
// log.
type Spellers func(ctx context.Context) []Speller

// spellWord leads a spelling query: `spell speling`.
const spellWord = "spell "

// Bounds on what a spelling query checks and shows.
const (
	spellMaxWords       = 8
	spellMaxSuggestions = 5
)

var iconSpell launcher.Icon = launcher.IconName(symbolic.Check)

// Spelling answers `spell speling` with the corrections the dictionaries
// suggest for each word they do not know, and says which words are
// spelled right: Enter copies a correction. The dictionaries are read
// on the first spelling query, never on any other.
type Spelling struct{ spellers Spellers }

// NewSpelling checks against spellers.
func NewSpelling(spellers Spellers) *Spelling { return &Spelling{spellers: spellers} }

// Spec implements Provider.
func (*Spelling) Spec() Spec { return Spec{Section: SectionAnswer, MinQuery: len(spellWord) - 1} }

func (*Spelling) prefixes() []string { return []string{"spell"} }

// Asks implements Selective: a word after `spell`.
func (*Spelling) Asks(query string) bool {
	text, ok := typedArg(query, spellWord)
	return ok && text != ""
}

// Query implements Querier.
func (s *Spelling) Query(ctx context.Context, query string, publish func([]Entry)) {
	text, ok := typedArg(query, spellWord)
	if !ok || text == "" {
		return
	}
	spellers := s.spellers(ctx)
	if len(spellers) == 0 || ctx.Err() != nil {
		return
	}
	words := strings.Fields(text)
	words = words[:min(len(words), spellMaxWords)]
	var rows []Entry
	for _, word := range words {
		rows = append(rows, spellRows(spellers, word)...)
	}
	publish(rows)
}

// spellRows are word's rows: that it is spelled right, or what each
// dictionary suggests for it, each correction once.
func spellRows(spellers []Speller, word string) []Entry {
	for _, sp := range spellers {
		if sp.Check(word) {
			return []Entry{textAnswer("spell-right:"+word, shelllocale.T("launcher-spell-right", i18n.Str("dictionary", sp.Name())), iconSpell, word)}
		}
	}
	var rows []Entry
	seen := map[string]bool{}
	for _, sp := range spellers {
		for _, s := range sp.Suggest(word, spellMaxSuggestions) {
			if seen[s] || len(rows) == spellMaxSuggestions {
				continue
			}
			seen[s] = true
			rows = append(rows, textAnswer("spell:"+word+":"+s, shelllocale.T("launcher-spell-correction", i18n.Str("word", word), i18n.Str("dictionary", sp.Name())), iconSpell, s))
		}
	}
	if len(rows) == 0 {
		rows = append(rows, Entry{ID: "spell-unknown:" + word, Title: word, Subtitle: shelllocale.T("launcher-spell-unknown"), Icon: iconSpell})
	}
	return rows
}

// Actions implements Provider: Copy, then Insert.
func (*Spelling) Actions(e Entry) []Action { return textActions(e) }
