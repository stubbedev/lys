package cli_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"iter"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/stubbedev/lys/ctl/cli/clitest"
	"github.com/stubbedev/lys/ctl/locale"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/lib/testhome"
)

func TestMain(m *testing.M) { testhome.Run(m) }

func TestTheTestsReachNoHostSession(t *testing.T) { testhome.RequireNoHostSession(t) }

type fruit struct {
	Name   string `json:"name"`
	Origin string `json:"origin"`
	Count  int    `json:"count"`
	Ripe   bool   `json:"ripe"`
}

var fruitFields = op.Fields[fruit]{
	{Label: "ctl-label-name", Value: func(f fruit) op.Value { return op.Text(f.Name) }},
	{Label: "fruit-label-count", Value: func(f fruit) op.Value { return op.Count(f.Count) }},
	{Label: "fruit-label-origin", Value: func(f fruit) op.Value { return op.Text(f.Origin).In(op.Muted) }},
	{Label: "ctl-label-state", Value: func(f fruit) op.Value {
		if f.Ripe {
			return op.Message(locale.Key("fruit-ripe")).In(op.Good)
		}
		return op.Message(locale.Key("fruit-green")).In(op.Bad)
	}},
}

type basket struct {
	fruits  []fruit
	failure error
	removed []string
	added   string
	sealed  string
}

func fullBasket() *basket {
	return &basket{fruits: []fruit{
		{Name: "apple", Origin: "Denmark", Count: 3, Ripe: true},
		{Name: "dragon fruit \x1b[31mred\u202e", Origin: "a hillside above the valley where the long river bends to the south", Count: 120},
		{Name: "梨", Origin: "日本", Count: 12, Ripe: true},
	}}
}

type addParams struct {
	Note  string
	Kinds []string
	Count uint8
}

type removeParams struct{ Names []string }

type colour string

func (colour) Values() []string { return []string{"red", "green"} }

type sealParams struct{ Passphrase op.Secret }

type paintParams struct {
	Colour colour
	File   op.File
	Shade  string
}

// squeezer tells what it was called with, and drinks its input.
var squeezer = &op.Compat{
	Program: "juicer",
	Help:    locale.Key("fruit-compat-help"),
	Run: func(_ context.Context, called op.Invocation) int {
		drunk, _ := io.ReadAll(called.In)
		fmt.Fprintf(called.Out, "%s %q %s", called.Name, called.Args, drunk)
		fmt.Fprint(called.Err, "squeezed")
		return 17
	},
}

func demo(b *basket) op.Noun { return demoOn(clitest.Service(b)) }

func demoOn(on op.Service[*basket]) op.Noun {
	return op.Noun{Name: "fruit", Summary: locale.Key("fruit-summary"), Area: op.Apps, Compat: squeezer, Declare: func() []op.Operation {
		return []op.Operation{
			op.New(on, op.Spec[*basket, op.None, []fruit]{
				Verb: "list", Summary: locale.Key("fruit-list"), Effect: op.Read,
				Run:  func(_ context.Context, b *basket, _ op.None) ([]fruit, error) { return b.fruits, b.failure },
				View: fruitFields.Table(locale.Key("fruit-list-empty"), func(f fruit) bool { return f.Name == "apple" }),
			}),
			op.New(on, op.Spec[*basket, op.None, fruit]{
				Verb: "show", Summary: locale.Key("fruit-show"), Effect: op.Read,
				Run:  func(_ context.Context, b *basket, _ op.None) (fruit, error) { return b.fruits[0], b.failure },
				View: fruitFields.Record,
			}),
			op.New(on, op.Spec[*basket, addParams, int]{
				Verb: "add", Summary: locale.Key("fruit-add"), Effect: op.Write,
				Help:     locale.Key("fruit-add-help"),
				Examples: []op.Example{{Args: "- --count 2", Does: locale.Key("fruit-add-example-1")}},
				Params: func(p *addParams) []op.Param {
					p.Count = 1
					return []op.Param{
						op.Arg("note", &p.Note, locale.Key("fruit-add-note")).OrStdin(),
						op.Flag("count", &p.Count, locale.Key("fruit-add-count")).Short('c'),
						op.Flag("fruit-kind", &p.Kinds, locale.Key("fruit-add-fruit-kind")),
					}
				},
				Run: func(_ context.Context, b *basket, p addParams) (int, error) {
					b.added = p.Note
					return int(p.Count) * max(len(p.Kinds), 1), b.failure
				},
				View: func(n int) op.Document {
					return op.Answer(op.Count(n), op.If(n > 1, op.Message(locale.Key("fruit-many")).In(op.Warn)))
				},
			}),
			op.New(on, op.Spec[*basket, removeParams, []string]{
				Verb: "remove", Summary: locale.Key("fruit-remove"), Effect: op.Destructive,
				Params: func(p *removeParams) []op.Param {
					return []op.Param{op.OptionalArg("names", &p.Names, locale.Key("fruit-remove-names")).
						Completing(op.CompletingFrom(on, func(_ context.Context, b *basket) ([]op.Candidate, error) {
							return []op.Candidate{{Value: b.fruits[0].Name, Help: locale.Verbatim(b.fruits[0].Origin)}}, b.failure
						}))}
				},
				Confirm: func(p removeParams) locale.Text {
					if len(p.Names) == 0 {
						return nil
					}
					return locale.Say("fruit-remove-confirm", locale.Str("name", p.Names[0]))
				},
				Run: func(_ context.Context, b *basket, p removeParams) ([]string, error) {
					b.removed = p.Names
					return p.Names, b.failure
				},
				View: func([]string) op.Document { return nil },
			}),
			op.New(on, op.Spec[*basket, paintParams, []byte]{
				Verb: "paint", Summary: locale.Key("fruit-paint"), Effect: op.Read,
				Params: func(p *paintParams) []op.Param {
					shades := func(context.Context) ([]op.Candidate, error) {
						return []op.Candidate{{Value: "dark " + string(p.Colour)}}, nil
					}
					return []op.Param{
						op.Arg("colour", &p.Colour, locale.Key("fruit-paint-colour")), op.OptionalArg("file", &p.File, locale.Key("fruit-paint-file")),
						op.Flag("shade", &p.Shade, locale.Key("fruit-paint-shade")).Completing(shades),
					}
				},
				Run: func(_ context.Context, b *basket, p paintParams) ([]byte, error) {
					return []byte("\x00" + p.Colour), b.failure
				},
				View: func(content []byte) op.Document { return op.Document{op.Raw(content)} },
			}),
			op.New(on, op.Spec[*basket, sealParams, op.Secret]{
				Verb: "seal", Summary: locale.Key("fruit-seal"), Effect: op.Write,
				Params: func(p *sealParams) []op.Param {
					return []op.Param{op.Flag("passphrase", &p.Passphrase, locale.Key("fruit-seal-passphrase"))}
				},
				Confirm: func(p sealParams) locale.Text {
					if p.Passphrase == "" {
						return locale.Key("fruit-seal-confirm")
					}
					return nil
				},
				Run: func(_ context.Context, b *basket, p sealParams) (op.Secret, error) {
					b.sealed = string(p.Passphrase)
					return p.Passphrase, b.failure
				},
				View: func(s op.Secret) op.Document {
					return op.Answer(op.Message(locale.Key("fruit-sealed")), op.Text(s.String()))
				},
			}),
			op.Watch(on, op.WatchSpec[*basket, op.None, fruit]{
				Verb: "watch", Summary: locale.Key("fruit-watch"),
				Run: func(_ context.Context, b *basket, _ op.None) iter.Seq2[fruit, error] {
					return func(yield func(fruit, error) bool) {
						for _, f := range b.fruits {
							if !yield(f, nil) {
								return
							}
						}
						if b.failure != nil {
							yield(fruit{}, b.failure)
						}
					}
				},
				View: func(f fruit) op.Document { return op.Answer(op.Text(f.Name), op.Count(f.Count)) },
			}),
		}
	}}
}

// fruitWords is the catalogue with the fruit's messages, in English.
var fruitWords = sync.OnceValue(func() *i18n.Loader {
	l, err := i18n.Select(locale.Assets().With(os.DirFS(filepath.Join("testdata", "locales"))), []i18n.LangID{i18n.Fallback})
	if err != nil {
		panic(err)
	}
	return l
})

// script is a script's console, person a person's, speaking the fruit's
// messages.
func script() clitest.Console { return clitest.Console{Words: fruitWords()} }

func person() clitest.Console {
	c := clitest.Terminal
	c.Words = fruitWords()
	return c
}

var errRotten = errors.New("the fruit is rotten")
