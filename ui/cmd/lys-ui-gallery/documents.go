package main

import (
	"strings"

	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/document"
	"github.com/stubbedev/lys/ui/highlight"
	"github.com/stubbedev/lys/ui/ui"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/richtext"
)

// terminalOutput is what a shell shows after a build and its tests.
var terminalOutput = strings.Join([]string{
	"\x1b[1;32mlys\x1b[0m:\x1b[1;34m~/src/lys\x1b[0m$ go test ./lib/...",
	"\x1b[32mok\x1b[0m    lib/diff     0.41s",
	"\x1b[32mok\x1b[0m    lib/vt       0.77s",
	"\x1b[33mskip\x1b[0m  lib/golden   \x1b[2mno test files\x1b[0m",
	"┌────────┬───────┐",
	"│ passed │   212 │",
	"└────────┴───────┘",
	"\x1b[1;32mlys\x1b[0m:\x1b[1;34m~/src/lys\x1b[0m$ ",
}, "\r\n")

func showTerminal(t *widget.TerminalView) {
	_, _ = t.Write([]byte(terminalOutput))
}

const documentSample = `## Release notes

The build is **green**; see [the run](https://example.com/run). Type / for more.

- [x] Tag the release
- [ ] Tell everyone
  - in the channel

| Part | State |
|---|---|
| shell | done |
| mail | *waiting* |

` + "```go\nfunc main() {\n\tfmt.Println(\"hello\")\n}\n```" + `

> Slow is smooth.
`

func (g *gallery) showDocument(e *widget.BlockEditor) {
	e.SetVariants(app.FontVariantsOf(g.env.Face))
	e.SetMarkdown(true)
	e.SetCode(widget.CodeLook{Lookup: highlight.Lookup, Scheme: highlight.SchemeFor, Languages: highlight.Languages()})
	e.SetCompletions(widget.BlockCompletion{Trigger: "/", Find: e.SlashCommands})
	e.SetDocument(richtext.ReadMarkdown(documentSample))
}

var diffSample = widget.NewDiffText(`package greet

func Hello(name string) {
	fmt.Println("hello", name)
}
`, `package greet

func Hello(name string, loud bool) {
	fmt.Println("hello there", name)
}
`, nil)

// transcript is a conversation whose steps fold under a line each.
type transcript struct{}

// Build implements ui.Node.
func (transcript) Build(s *ui.Scope) widget.Widget {
	v := document.New(widget.TextFace{Font: s.Env().Face, Px: s.Env().Size}, "transcript")
	said := func(name, text string) *document.Section {
		return document.NewSection(document.SectionSpec{Name: name, Kind: "said", Blocks: []document.Block{
			document.Paragraph{Text: document.Inline{{Text: text}}},
		}})
	}
	ran := func(name, command, output string, folded bool) *document.Section {
		return document.NewSection(document.SectionSpec{
			Name: name, Kind: "step", Folded: folded,
			Summary: document.Inline{{Text: "Ran "}, {Text: command, Style: document.CodeSpan}},
			Blocks:  []document.Block{document.Code{Text: output}},
		})
	}
	v.SetDocument(document.Compose([]*document.Section{
		said("question", "Do the tests still pass?"),
		ran("list", "ls", "lib\nui", true),
		ran("test", "go test ./...", "ok  lib/diff\nok  lib/vt", false),
		said("answer", "They do."),
	}))
	return v.Widget()
}
