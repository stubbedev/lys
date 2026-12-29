package richtext

import "testing"

func TestALinkAloneIsACardAndBack(t *testing.T) {
	const plain, card = "[The plan](https://www.Example.org/a?b=1)\n", "[The plan](https://www.Example.org/a?b=1 \"card\")\n"
	d := ReadMarkdown(plain)
	if _, ok := d.Block(0).Card(); ok {
		t.Error("a link is a card without being asked to")
	}
	c := d.Carded(0)
	if got := c.Markdown(); got != card {
		t.Errorf("a card is written %q", got)
	}
	l, ok := ReadMarkdown(card).Block(0).Card()
	if !ok || l.Site() != "example.org" {
		t.Errorf("it reads as %v, of %q", ok, l.Site())
	}
	if got := c.Carded(0).Markdown(); got != plain {
		t.Errorf("taken back it is %q", got)
	}
	end := c.End()
	typed, _ := c.InsertText(end, end, "!", c.TypingStyle(end))
	if _, ok := typed.Block(0).Card(); !ok {
		t.Error("typing at the end of its title ends the card")
	}
}

func TestWhatIsNoLinkAloneIsNoCard(t *testing.T) {
	for _, src := range []string{"see [x](https://a.example \"card\")\n", "[[Note]]\n", "[x](file.pdf \"card\")\n", "[x](mailto:a@b.example \"card\")\n", "# [x](https://a.example \"card\")\n", "text\n"} {
		d := ReadMarkdown(src)
		if _, ok := d.Block(0).Card(); ok {
			t.Errorf("%q is a card", src)
		}
		if got := d.Carded(0).Markdown(); got != src {
			t.Errorf("%q is made %q", src, got)
		}
	}
}
