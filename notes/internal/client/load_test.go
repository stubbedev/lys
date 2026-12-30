package client

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/desktop/shell/windowtest"
	"github.com/stubbedev/lys/notes/notesapi"
	"github.com/stubbedev/lys/ui/widget"
)

const (
	manyNotes      = 600
	manyParagraphs = 600
	longNote       = "long.md"
)

// longText is a note of every kind of block a page is written in.
func longText() string {
	var b strings.Builder
	b.WriteString("# Long\n\n")
	for i := range manyParagraphs / 6 {
		fmt.Fprintf(&b, "## Part %d\n\n- [ ] one thing\n- [x] another *thing*\n\n", i)
		for range 3 {
			fmt.Fprintf(&b, "A paragraph with **some** words of `code` and a [link](https://example.org/%d) that goes on for longer than the page is wide, so that it wraps.\n\n", i)
		}
	}
	return b.String()
}

func TestTheLoadOfAWindowWithManyNotes(t *testing.T) {
	treetest.BundledIcons(t)
	hs := newHarness(t, func(s *served) {
		write := func(name, text string) {
			path := filepath.Join(s.Dir, name)
			if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		for i := range manyNotes {
			write(fmt.Sprintf("folder%d/n%d.md", i%2, i), fmt.Sprintf("# Note %d\n\nabout something #tag%d and more words\n", i, i%50))
		}
		write(longNote, longText())
		if err := s.Refresh(t.Context()); err != nil {
			t.Fatal(err)
		}
	}, setup{})
	m := hs.Meter(hs.c.Root(), windowWidth, windowHeight)
	m.HoldOpening(t, windowWidth, windowHeight, func() (widget.Widget, func()) {
		c := New(hs.c.cfg)
		c.Start()
		return c.Root(), c.Close
	}, windowtest.Load{Allocs: 40000, Bytes: 14100000, Painted: 880000, Asked: 4})
	c := hs.c
	m.Hold(t,
		windowtest.Step{
			Name: "opening a long note", Do: func(i int) { c.page.open([]notesapi.ID{"folder1/n1.md", longNote}[i%2]) },
			Within: windowtest.Load{Allocs: 32000, Bytes: 7600000, Painted: 460000, Asked: 2},
		},
		windowtest.Step{
			Name: "scrolling a long note", Do: func(int) { treetest.All[*widget.Scroll](c.page.root)[0].ScrollBy(0, 1) },
			Within: windowtest.Load{Allocs: 3300, Bytes: 120000, Painted: 450000},
		},
		windowtest.Step{
			Name: "typing in a long note", Do: func(int) { c.page.note.Text.Insert("a") },
			Within: windowtest.Load{Allocs: 27000, Bytes: 7900000, Painted: 670000, Asked: 5},
		},
		windowtest.Step{
			Name: "scrolling the list", Do: func(int) { c.list.list.ScrollBy(0, 1) },
			Within: windowtest.Load{Allocs: 480, Bytes: 36000, Painted: 210000},
		},
		windowtest.Step{
			Name: "the next note", Do: func(i int) { c.list.list.Select(i + 3) },
			Within: windowtest.Load{Allocs: 1400, Bytes: 200000, Painted: 700000, Asked: 2},
		},
		windowtest.Step{
			Name: "typing in the search", Do: func(i int) { c.list.search.OnSearchChanged(windowtest.Typed("note", i)) },
			Within: windowtest.Load{Allocs: 8000, Bytes: 630000, Painted: 210000, Asked: 1},
		},
		windowtest.Step{
			Name: "another folder", Do: func(i int) { c.show(Place{Kind: PlaceFolder, Name: fmt.Sprintf("folder%d", i%2)}) },
			Within: windowtest.Load{Allocs: 2900, Bytes: 300000, Painted: 660000, Asked: 1},
		},
	)
}
