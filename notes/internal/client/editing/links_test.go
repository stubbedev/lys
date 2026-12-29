package editing

import (
	"slices"
	"testing"

	"github.com/stubbedev/lys/notes/notesapi"
	"github.com/stubbedev/lys/ui/widget"
)

// offered are the notes offered for what was typed after a "[[".
func (n *Note) offered(typed string) (items []widget.CommandItem) {
	n.offerNotes(typed, func(groups []widget.CommandGroup) { items = groups[0].Items })
	return items
}

func labels(items []widget.CommandItem) (out []string) {
	for _, it := range items {
		out = append(out, it.Label)
	}
	return out
}

func TestTheOtherNotesAreOfferedToLinkTo(t *testing.T) {
	h := newHarness(t)
	h.Put("work/plan (a).md", "# The [big] plan\n")
	h.Put("tea.md", "green\n")
	h.Put("work/links.md", "# Links\n")
	n, _ := h.opened("work/links.md")
	if got := labels(n.offered("")); len(got) != 2 || slices.Contains(got, "Links") {
		t.Errorf("before anything is typed it offers %q", got)
	}
	if got := n.offered("nothing"); len(got) != 0 {
		t.Errorf("it offers %q for what no note has", labels(got))
	}
	found := n.offered("pla")
	if got := labels(found); !slices.Equal(got, []string{"The [big] plan"}) || found[0].Trailing == nil {
		t.Fatalf("it offers %q", got)
	}
	n.Text.SetCaret(len(n.Text.Text()))
	n.Text.Insert(" ")
	found[0].OnSelect()
	h.rest()
	h.holds("work/links.md", "# Links [The [big] plan](plan%20%28a%29.md)\n")
	if from, err := h.LinksTo(t.Context(), "work/plan (a).md", 9); err != nil || len(from) != 1 || from[0].ID != "work/links.md" {
		t.Errorf("it is linked from %+v, %v", from, err)
	}
	n.Text.SetCaret(0)
	n.offered("green")[0].OnSelect()
	h.rest()
	if to, err := h.LinksTo(t.Context(), "tea.md", 9); err != nil || len(to) != 1 {
		t.Errorf("a note in another folder is linked from %+v, %v", to, err)
	}
}

func TestANoteShowsWhatLinksToIt(t *testing.T) {
	h := newHarness(t)
	n, w := h.open("# Tea\n")
	if n.links.root.Visible() {
		t.Error("a note that nothing links to says that something does")
	}
	h.Put("a.md", "# Shopping\n\n[[tea]]\n")
	h.Put("b.md", "[this](note.md)\n")
	if !n.links.root.Visible() || len(n.links.from) != 2 {
		t.Fatalf("it is linked from %+v", n.links.from)
	}
	n.linkButton(n.links.from[1]).OnClick()
	if want := []string{"note.md lys:note/" + string(n.links.from[1].ID)}; !slices.Equal(w.followed, want) {
		t.Errorf("a press follows %q, want %q", w.followed, want)
	}
	h.Put("a.md", "# Shopping\n\n[[tea]] and more\n")
	h.Put("a.md", "# Shopping\n")
	h.Put("b.md", "nothing\n")
	if n.links.root.Visible() {
		t.Error("the notes that no longer link to it still show")
	}
	again, _ := h.opened("a.md")
	h.Put("b.md", "[[Shopping]]\n")
	if len(again.links.from) != 1 || n.links.root.Visible() {
		t.Error("a link shows in another note than the one it is to")
	}
}

func TestTheAddressOfANote(t *testing.T) {
	for id, want := range map[notesapi.ID]string{"a.md": "lys:note/a.md", "work/a b.md": "lys:note/work/a%20b.md"} {
		if got := AddressOf(id); got != want {
			t.Errorf("%s has %s, want %s", id, got, want)
		}
	}
}
