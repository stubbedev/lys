package cli_test

import (
	"context"
	"encoding/json/jsontext"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/ctl/cli"
	"github.com/stubbedev/lys/ctl/cli/clitest"
	"github.com/stubbedev/lys/ctl/identity"
	"github.com/stubbedev/lys/ctl/locale"
	"github.com/stubbedev/lys/ctl/op"
)

func TestTheReferenceOfAProgram(t *testing.T) {
	pages := cli.Reference(cli.Program{Name: identity.Name, Summary: identity.Summary, Nouns: []op.Noun{demo(fullBasket())}, Words: fruitWords()}, "/ctl/reference/")
	if got := slices.Sorted(maps.Keys(pages)); !slices.Equal(got, []string{"fruit.md", "index.md"}) {
		t.Fatalf("the pages are %q", got)
	}
	for name, page := range pages {
		clitest.Golden(t, "reference/"+name, string(page))
	}
}

type (
	undone  struct{}
	perhaps struct{}
)

func (undone) Undoes() op.Undoes  { return op.Always }
func (perhaps) Undoes() op.Undoes { return op.Sometimes }

func answering[R any](verb string, effect op.Effect) op.Operation {
	return op.New(clitest.Service(0), op.Spec[int, op.None, R]{
		Verb: verb, Summary: locale.Verbatim("Do " + verb), Effect: effect,
		Run:  func(context.Context, int, op.None) (r R, err error) { return r, nil },
		View: func(R) op.Document { return nil },
	})
}

func TestTheReferenceSaysWhatCanBeUndone(t *testing.T) {
	noun := op.Noun{Name: "deed", Summary: locale.Verbatim("Deeds"), Area: op.Apps, Declare: func() []op.Operation {
		return []op.Operation{
			answering[leaf]("lose", op.Destructive), answering[undone]("delete", op.Destructive),
			answering[perhaps]("settle", op.Destructive), answering[undone]("change", op.Write),
		}
	}}
	page := string(cli.Reference(cli.Program{Name: identity.Name, Summary: identity.Summary, Nouns: []op.Noun{noun}, Words: fruitWords()}, "/")["deed.md"])
	for _, want := range []string{
		"\nDo lose. What it does cannot be undone.\n",
		"\nDo delete. The command it prints takes it back.\n",
		"\nDo settle. What it does cannot be undone, unless it prints the command that takes it back.\n",
		"\nDo change. It changes what can be changed back.\n",
	} {
		if !strings.Contains(page, want) {
			t.Errorf("the page lacks %q:\n%s", want, page)
		}
	}
}

type branch struct {
	Leaves   map[string][]leaf `json:"leaves"`
	Branches []branch          `json:"branches"`
	Trunk    *branch           `json:"trunk,omitempty"`
	Raw      []jsontext.Value  `json:"raw"`
}

type leaf struct {
	Colour colour `json:"colour"`
}

func TestTheReferenceShowsTextAsItIsAndEveryMember(t *testing.T) {
	noun := op.Noun{Name: "tree", Summary: locale.Verbatim("A <tree> | *old* [sic] `x` \\"), Area: op.Apps, Declare: func() []op.Operation {
		return []op.Operation{op.New(clitest.Service(0), op.Spec[int, op.None, branch]{
			Verb: "show", Summary: locale.Verbatim("Show it"), Effect: op.Destructive,
			Run:  func(context.Context, int, op.None) (branch, error) { return branch{}, nil },
			View: func(branch) op.Document { return nil },
		})}
	}}
	page := string(cli.Reference(cli.Program{Name: identity.Name, Summary: identity.Summary, Nouns: []op.Noun{noun}, Words: fruitWords()}, "/")["tree.md"])
	for _, want := range []string{
		"\nA \\<tree> \\| \\*old\\* \\[sic] \\`x\\` \\\\.\n",
		"\nShow it. What it does cannot be undone.\n",
		"\nWith `--json` it prints an object:\n\n| JSON | Holds |\n| --- | --- |\n" +
			"| `leaves` | object from names to arrays of objects |\n" +
			"| `leaves.*[].colour` | string (red, green) |\n" +
			"| `branches` | array of objects |\n" +
			"| `trunk` | object or null, left out when empty |\n" +
			"| `trunk.leaves` | object from names to arrays of objects |\n" +
			"| `trunk.leaves.*[].colour` | string (red, green) |\n" +
			"| `trunk.branches` | array of objects |\n" +
			"| `trunk.trunk` | object or null, left out when empty |\n" +
			"| `trunk.raw` | array of any JSON |\n" +
			"| `raw` | array of any JSON |\n",
	} {
		if !strings.Contains(page, want) {
			t.Errorf("the page lacks %q:\n%s", want, page)
		}
	}
}
