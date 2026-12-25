package htmlview

import (
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/htmlmark"
)

const quotedPage = `<div id=answer>an answer</div><details ` + htmlmark.Quote + ` open><summary></summary><div id=old style="height:300px">what was said</div></details>`

func folding(t *testing.T, html string) *Document {
	t.Helper()
	d, err := Prepare(t.Context(), Source{HTML: []byte(html), Look: darkTheme, Folds: true}, testHost(t), oneToOne)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

// press activates the middle of box and lets what that asks for land.
func press(t *testing.T, d *Document, box Box) {
	t.Helper()
	if href, err := d.Activate(box.X+box.W/2, box.Y+box.H/2); err != nil || href != "" {
		t.Fatalf("a press on the box %+v opens %q, %v", box, href, err)
	}
	settle(t, d, 0, 1)
}

func focused(t *testing.T, d *Document) Box {
	t.Helper()
	if on, err := d.FocusNextLink(); !on || err != nil {
		t.Fatalf("the keyboard finds nothing, %v", err)
	}
	box, ok := d.Focused()
	if !ok {
		t.Fatal("what is focused has no box")
	}
	return box
}

func selectedAll(t *testing.T, d *Document) string {
	t.Helper()
	if err := d.SelectAll(); err != nil {
		t.Fatal(err)
	}
	text, _ := d.SelectedText()
	return strings.Join(strings.Fields(text), " ")
}

func TestAQuoteFoldsWhereItsHostOpensItAndShowsWholeElsewhere(t *testing.T) {
	plain := prepare(t, strings.NewReplacer(`<details `+htmlmark.Quote+` open><summary></summary>`, ``, `</details>`, ``).Replace(quotedPage), nil, oneToOne)
	if d := prepare(t, quotedPage, nil, oneToOne); d.Height() != plain.Height() || !slices.Equal(whole(t, d).Pix, whole(t, plain).Pix) {
		t.Error("in a host that folds nothing the quote's mark shows")
	}
	d := folding(t, quotedPage)
	if d.Height() > 100 {
		t.Errorf("folded the document is %v px tall", d.Height())
	}
	if d.colours.paper != folding(t, "an answer").colours.paper {
		t.Errorf("folded the document lies on %v, want the theme's paper", d.colours.paper)
	}
	if text := selectedAll(t, d); text != "an answer" {
		t.Errorf("folded the text copied is %q", text)
	}
	summary := focused(t, d)
	if summary.W > 60 || summary.H < 10 {
		t.Errorf("what opens the quote is %+v", summary)
	}
	press(t, d, summary)
	if d.Height() < plain.Height() {
		t.Errorf("opened the document is %v px tall, %v without a fold", d.Height(), plain.Height())
	}
	if text := selectedAll(t, d); text != "an answer what was said" {
		t.Errorf("opened the text copied is %q", text)
	}
	if again, ok := d.Focused(); !ok || again != summary {
		t.Errorf("opened the focus is on %+v, %v, want it to stay on %+v", again, ok, summary)
	}
	if _, err := d.ActivateFocused(); err != nil {
		t.Fatal(err)
	}
	settle(t, d, 0, 1)
	if d.Height() > 100 {
		t.Errorf("closed by the keyboard the document is %v px tall", d.Height())
	}
}

func TestADetailsElementOfTheDocumentsOwnOpensAndCloses(t *testing.T) {
	const own = `<style>body{margin:0}summary{height:20px;font:10px sans-serif}</style><details><summary>more, <a href="https://example.com/">a link</a></summary><div style="height:200px">inside</div></details>`
	for name, d := range map[string]*Document{"folding": folding(t, own), "not": prepare(t, own, nil, oneToOne)} {
		closed := d.Height()
		summary := focused(t, d)
		at := Box{X: summary.X, Y: summary.Y, W: 40, H: summary.H}
		press(t, d, at)
		if d.Height() != closed+200 {
			t.Errorf("%s: opened the document is %v px tall, closed %v", name, d.Height(), closed)
		}
		press(t, d, at)
		if d.Height() != closed {
			t.Errorf("%s: closed again the document is %v px tall, want %v", name, d.Height(), closed)
		}
		link := focused(t, d)
		if href, err := d.Activate(link.X+link.W/2, link.Y+link.H/2); err != nil || href != "https://example.com/" || d.reflow != nil {
			t.Errorf("%s: the link in the summary opens %q, %v", name, href, err)
		}
	}
}

func TestASummaryFarDownALongDocumentOpensWithOneHitTest(t *testing.T) {
	d := prepare(t, strings.Repeat(paragraph, 60)+`<details><summary>more</summary><div style="height:200px">inside</div></details>`+strings.Repeat(paragraph, 60), nil, oneToOne)
	closed, summary, tests := d.Height(), focused(t, d), d.page.HitTestCount()
	press(t, d, Box{X: summary.X, Y: summary.Y - 2*summary.H, W: summary.W, H: summary.H})
	if d.Height() != closed {
		t.Errorf("a press above the summary makes the document %v px tall, want %v", d.Height(), closed)
	}
	if n := d.page.HitTestCount() - tests; n != 1 {
		t.Errorf("a press made %d hit tests, want 1", n)
	}
	press(t, d, summary)
	if d.Height() != closed+200 {
		t.Errorf("opened the document is %v px tall, closed %v", d.Height(), closed)
	}
}

// What is opened while a layout is under way, or while the width changes, is
// open in the end, and dropping the document forgets what had not come.
func TestAnElementOpenedDuringALayoutIsOpenInTheEnd(t *testing.T) {
	d := folding(t, quotedPage)
	closed, summary := d.Height(), focused(t, d)
	narrow := Viewport{Width: 200, DPR: 1}
	if err := d.Fit(narrow); err != nil {
		t.Fatal(err)
	}
	press(t, d, summary)
	if d.Height() < 300 || d.at != narrow {
		t.Errorf("the document is %v px tall at %+v", d.Height(), d.at)
	}
	press(t, d, focusedAgain(t, d))
	if d.Height() != closed {
		t.Fatalf("closed it is %v px tall, want %v", d.Height(), closed)
	}
	if _, err := d.ActivateFocused(); err != nil {
		t.Fatal(err)
	}
	if err := d.Drop(); err != nil {
		t.Fatal(err)
	}
	settle(t, d, 0, 1)
	if d.Height() != closed || !d.isAsAsked() {
		t.Errorf("dropped before it was opened the document is %v px tall", d.Height())
	}
}

func focusedAgain(t *testing.T, d *Document) Box {
	t.Helper()
	box, ok := d.Focused()
	if !ok {
		t.Fatal("nothing is focused")
	}
	return box
}

func TestPlainTextIsReadInLettersOfOneWidth(t *testing.T) {
	family := func(d *Document) string {
		v, _ := d.page.ResolvedValue(elementByID(t, d, "text"), "", "font-family")
		return v
	}
	for html, want := range map[string]string{
		`<div ` + htmlmark.Plain + `><div id=text>text</div></div>`: "monospace",
		`<div><div id=text>text</div></div>`:                        "sans-serif",
	} {
		d := prepare(t, html, nil, oneToOne)
		if d.HasPlainText() != (want == "monospace") || family(d) != "sans-serif" {
			t.Errorf("%s has plain text: %v, in %s", html, d.HasPlainText(), family(d))
		}
		for r, set := range map[Reading]string{{FixedWidth: true}: want, {}: "sans-serif"} {
			d.ReadAs(r)
			settle(t, d, 0, 1)
			if family(d) != set {
				t.Errorf("%s read as %+v is in %s, want %s", html, r, family(d), set)
			}
		}
	}
}
