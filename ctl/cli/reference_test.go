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
