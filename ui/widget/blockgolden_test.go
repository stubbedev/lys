package widget

import (
	"image"
	"image/color"
	"testing"

	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/internal/uifont"
	"github.com/stubbedev/lys/ui/widget/richtext"
)

const blocksSample = `# Trip to Aarhus

Pack **light**, take the *early* train and read [the plan](plan.md). The ticket is ` + "`A-1042`" + `, and thw hotel is ~~booked~~ paid.

## Before we leave

- [x] Book the train
- [ ] Water the plants
  - [ ] Ask [[Ada]] about the key
- Bags
  - One each
    - No wheels

1. Breakfast
2. The museum

> We leave at eight, whatever the weather.
>
> > At seven, then.

| Day | Plan | Cost |
|---|:-:|--:|
| Friday | Travel | 420 |
| Saturday | The museum, then dinner by the harbour | 1,150 |

` + "```go\nfunc leave(at int) error {\n\treturn wait(at)\n}\n```" + `

---

![The harbour](harbour.png)
`

// keywords colours the words of Go the sample holds.
type keywords struct{}

func (keywords) Highlight(line []rune, state int) ([]TextSpan, int) {
	var out []TextSpan
	for _, w := range []string{"func", "return"} {
		for i := range line {
			if i+len(w) <= len(line) && string(line[i:i+len(w)]) == w {
				out = append(out, TextSpan{Start: i, End: i + len(w), Class: "def:keyword"})
			}
		}
	}
	return out, state
}

func sampleEditor(t *testing.T, src string) *BlockEditor {
	t.Helper()
	face, err := render.LoadFont(uifont.Sans)
	if err != nil {
		t.Fatal(err)
	}
	monoTestFace(t)
	chain := render.NewChain(face, entryFace(t))
	bold, italic := face.WithVariations(render.Variation{Tag: "wght", Value: weightBold}), face.Oblique()
	e := NewBlockEditor(TextFace{Font: chain, Px: 14}, 0)
	e.SetVariants(func(b, i bool) *render.Typeface {
		switch {
		case b && i:
			return bold.Oblique()
		case b:
			return bold
		case i:
			return italic
		}
		return face
	})
	e.SetMarkdown(true)
	e.SetSpelling(fakeSpelling{})
	e.SetCode(CodeLook{
		Lookup: func(name string) (Highlighter, bool) { return keywords{}, name == "go" },
		Scheme: func(th *Theme) TextScheme { return TextScheme{"def:keyword": {Color: th.Destructive}} },
	})
	e.SetDocument(richtext.ReadMarkdown(src))
	for _, p := range e.Document().Pictures() {
		harbour := image.NewRGBA(image.Rect(0, 0, 160, 60))
		for y := range 60 {
			for x := range 160 {
				harbour.Set(x, y, color.RGBA{R: 0x3b, G: uint8(0x60 + y), B: 0xb0, A: 0xff})
			}
		}
		e.SetPictureImage(p, harbour)
	}
	return e
}

func TestGoldenBlockEditor(t *testing.T) {
	goldenEverywhere(t, "blocks", 520, 760, func() (Widget, []goldenOption) {
		return sampleEditor(t, blocksSample), nil
	})
}

func TestGoldenBlockEditorSelection(t *testing.T) {
	goldenEverywhere(t, "blocks-selected", 420, 230, func() (Widget, []goldenOption) {
		e := sampleEditor(t, "Some text\n\n- an item\n\n| a | b |\n|---|---|\n| c | d |\n\n---\n\nThe end\n")
		return e, []goldenOption{goldenAfterArrange(func() { e.Select(5, e.doc.Offset(e.doc.End())-4) })}
	})
}

func TestGoldenBlockBar(t *testing.T) {
	goldenEverywhere(t, "blocks-bar", 420, 40, func() (Widget, []goldenOption) {
		e := sampleEditor(t, "**bold** text\n")
		e.OnAskLink = func() {}
		e.Select(0, 4)
		return NewBox(Row, 0, 0).AppendAligned(e.newBar(), false, AlignCenter), nil
	})
}

func TestGoldenSlashCommands(t *testing.T) {
	goldenEverywhere(t, "blocks-slash", 320, 640, func() (Widget, []goldenOption) {
		e := sampleEditor(t, "")
		return NewCommandList(e.face, e.SlashCommands("")...), nil
	})
}

const thingsSample = "<details open>\n<summary>A section that folds</summary>\n\nInside it\n\n</details>\n\n<details>\n<summary>A closed one</summary>\n\nHidden\n\n</details>\n\n> [!NOTE]\n> Something to know.\n>\n> - and more of it\n\n> [!WARNING]\n> Mind the gap.\n\n[TOC]\n\n## First\n\n### Under it\n\n[A page of the web](https://www.example.org/page \"card\")\n"

func TestGoldenBlockThings(t *testing.T) {
	goldenEverywhere(t, "blocks-things", 520, 640, func() (Widget, []goldenOption) {
		return sampleEditor(t, thingsSample), nil
	})
}
