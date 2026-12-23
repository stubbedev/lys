package cli_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"iter"
	"testing"

	"github.com/stubbedev/lys/ctl/cli/clitest"
	"github.com/stubbedev/lys/ctl/op"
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
	{Label: "Name", Value: func(f fruit) op.Value { return op.Text(f.Name) }},
	{Label: "Count", Value: func(f fruit) op.Value { return op.Count(f.Count) }},
	{Label: "Origin", Value: func(f fruit) op.Value { return op.Text(f.Origin).In(op.Muted) }},
	{Label: "State", Value: func(f fruit) op.Value {
		if f.Ripe {
			return op.Text("ripe").In(op.Good)
		}
		return op.Text("green").In(op.Bad)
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
	Help:    "It takes the options of juicer too, each with one dash.",
	Run: func(_ context.Context, called op.Invocation) int {
		drunk, _ := io.ReadAll(called.In)
		fmt.Fprintf(called.Out, "%s %q %s", called.Name, called.Args, drunk)
		fmt.Fprint(called.Err, "squeezed")
		return 17
	},
}

func demo(b *basket) op.Noun { return demoOn(clitest.Service(b)) }

func demoOn(on op.Service[*basket]) op.Noun {
	return op.Noun{Name: "fruit", Summary: "A noun with every kind of operation", Area: op.Apps, Compat: squeezer, Declare: func() []op.Operation {
		return []op.Operation{
			op.New(on, op.Spec[*basket, op.None, []fruit]{
				Verb: "list", Summary: "List the fruit", Effect: op.Read,
				Run:  func(_ context.Context, b *basket, _ op.None) ([]fruit, error) { return b.fruits, b.failure },
				View: fruitFields.Table("The basket is empty.", func(f fruit) bool { return f.Name == "apple" }),
			}),
			op.New(on, op.Spec[*basket, op.None, fruit]{
				Verb: "show", Summary: "Show the first fruit", Effect: op.Read,
				Run:  func(_ context.Context, b *basket, _ op.None) (fruit, error) { return b.fruits[0], b.failure },
				View: fruitFields.Record,
			}),
			op.New(on, op.Spec[*basket, addParams, int]{
				Verb: "add", Summary: "Add fruit", Effect: op.Write,
				Help:     "The basket takes any fruit. It holds as many as fit, and a longer explanation is wrapped where the terminal ends rather than in the middle of a word.",
				Examples: []op.Example{{Args: "- --count 2", Does: "add two, with a note from standard input"}},
				Params: func(p *addParams) []op.Param {
					p.Count = 1
					return []op.Param{
						op.Arg("note", &p.Note, "What to remember").OrStdin(),
						op.Flag("count", &p.Count, "How many").Short('c'),
						op.Flag("fruit-kind", &p.Kinds, "A kind of fruit, as often as needed"),
					}
				},
				Run: func(_ context.Context, b *basket, p addParams) (int, error) {
					b.added = p.Note
					return int(p.Count) * max(len(p.Kinds), 1), b.failure
				},
				View: func(n int) op.Document { return op.Answer(op.Count(n), op.If(n > 1, op.Text("many").In(op.Warn))) },
			}),
			op.New(on, op.Spec[*basket, removeParams, []string]{
				Verb: "remove", Summary: "Throw fruit away", Effect: op.Destructive,
				Params: func(p *removeParams) []op.Param {
					return []op.Param{op.OptionalArg("names", &p.Names, "The fruit").
						Completing(op.CompletingFrom(on, func(_ context.Context, b *basket) ([]op.Candidate, error) {
							return []op.Candidate{{Value: b.fruits[0].Name, Help: b.fruits[0].Origin}}, b.failure
						}))}
				},
				Confirm: func(p removeParams) string {
					if len(p.Names) == 0 {
						return ""
					}
					return "Throw " + p.Names[0] + " away?"
				},
				Run: func(_ context.Context, b *basket, p removeParams) ([]string, error) {
					b.removed = p.Names
					return p.Names, b.failure
				},
				View: func([]string) op.Document { return nil },
			}),
			op.New(on, op.Spec[*basket, paintParams, []byte]{
				Verb: "paint", Summary: "Paint a picture", Effect: op.Read,
				Params: func(p *paintParams) []op.Param {
					shades := func(context.Context) ([]op.Candidate, error) {
						return []op.Candidate{{Value: "dark " + string(p.Colour)}}, nil
					}
					return []op.Param{
						op.Arg("colour", &p.Colour, "The colour"), op.OptionalArg("file", &p.File, "Where to"),
						op.Flag("shade", &p.Shade, "How dark").Completing(shades),
					}
				},
				Run: func(_ context.Context, b *basket, p paintParams) ([]byte, error) {
					return []byte("\x00" + p.Colour), b.failure
				},
				View: func(content []byte) op.Document { return op.Document{op.Raw(content)} },
			}),
			op.New(on, op.Spec[*basket, sealParams, op.Secret]{
				Verb: "seal", Summary: "Seal the basket", Effect: op.Write,
				Params: func(p *sealParams) []op.Param {
					return []op.Param{op.Flag("passphrase", &p.Passphrase, "What opens it again")}
				},
				Confirm: func(p sealParams) string {
					if p.Passphrase == "" {
						return "Seal it without a passphrase?"
					}
					return ""
				},
				Run: func(_ context.Context, b *basket, p sealParams) (op.Secret, error) {
					b.sealed = string(p.Passphrase)
					return p.Passphrase, b.failure
				},
				View: func(s op.Secret) op.Document { return op.Answer(op.Text("sealed"), op.Text(s.String())) },
			}),
			op.Watch(on, op.WatchSpec[*basket, op.None, fruit]{
				Verb: "watch", Summary: "Follow the fruit",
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

var errRotten = errors.New("the fruit is rotten")
