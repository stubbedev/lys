package search

import (
	"context"
	"errors"
	"log"
	"strconv"
	"strings"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/shell/service/dictionary"
	"github.com/stubbedev/lys/shell/service/launcher"
)

// DefinitionBook is an installed offline dictionary (*dictionary.Book).
type DefinitionBook interface {
	Name() string
	Lookup(word string, limit int) ([]dictionary.Definition, error)
}

// DefinitionBooks are the installed offline dictionaries, opened the
// first time they are asked for and kept; none installed is none.
type DefinitionBooks func(ctx context.Context) []DefinitionBook

// defineWord leads a definition query: `define serendipity`.
const defineWord = "define "

// definitionsPerBook bounds what one dictionary shows for a word.
const definitionsPerBook = 3

var iconDefine launcher.Icon = launcher.IconName(symbolic.ScanText)

// Definitions answers `define word` with the word's definitions in the
// installed dictd and StarDict dictionaries, each laid out in the
// preview: Enter copies one. Nothing is fetched; the dictionaries are
// read on the first definition query, never on any other.
type Definitions struct{ books DefinitionBooks }

// NewDefinitions looks words up in books.
func NewDefinitions(books DefinitionBooks) *Definitions { return &Definitions{books: books} }

// Spec implements Provider.
func (*Definitions) Spec() Spec { return Spec{Section: SectionAnswer, MinQuery: len(defineWord) - 1} }

func (*Definitions) prefixes() []string { return []string{"define"} }

// Asks implements Selective: a word after `define`.
func (*Definitions) Asks(query string) bool {
	word, ok := typedArg(query, defineWord)
	return ok && word != ""
}

// Query implements Querier.
func (d *Definitions) Query(ctx context.Context, query string, publish func([]Entry)) {
	word, ok := typedArg(query, defineWord)
	if !ok || word == "" {
		return
	}
	rows := definitionRows(d.books(ctx), word)
	if ctx.Err() == nil && len(rows) > 0 {
		publish(rows)
	}
}

// definitionRows are word's definitions in books; a dictionary that
// cannot be read is said in the log and left out.
func definitionRows(books []DefinitionBook, word string) []Entry {
	var rows []Entry
	for _, b := range books {
		defs, err := b.Lookup(word, definitionsPerBook)
		if err != nil {
			if !errors.Is(err, dictionary.ErrGone) {
				log.Printf("launcher: look %q up in %s: %v", word, b.Name(), err)
			}
			continue
		}
		for i, def := range defs {
			first, _, _ := strings.Cut(def.Text, "\n")
			rows = append(rows, Entry{
				ID: "define:" + b.Name() + ":" + def.Headword + ":" + strconv.Itoa(i), Title: def.Headword,
				Subtitle: i18n.Detail(def.Dictionary, first), Icon: iconDefine, Preview: launcher.Preview{Text: def.Text},
				LargeType: largeType(def.Text), Data: textResult{text: def.Text},
			})
		}
	}
	return rows
}

// Actions implements Provider: Copy, then Insert.
func (*Definitions) Actions(e Entry) []Action { return textActions(e) }

// definitionsLevel is a level of word's definitions in books, said empty
// when they hold none.
func definitionsLevel(books []DefinitionBook, word string) *Level {
	rows := definitionRows(books, word)
	level := textLevel(shelllocale.T("launcher-define-title", i18n.Str("word", word)), rows)
	if len(rows) == 0 {
		level.Message = shelllocale.T("launcher-define-none", i18n.Str("word", word))
	}
	return level
}
