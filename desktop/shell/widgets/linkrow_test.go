package widgets

import (
	"testing"

	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/desktop/styling"
	"github.com/stubbedev/lys/ui/widget"
)

func TestTheLinkRowLinksTheSelectionToAnAddressThatReads(t *testing.T) {
	m := Metrics{Font: treetest.Font(t), Scale: 1}
	text := widget.NewBlockEditor(m.Face(styling.Body), 0)
	text.SetText("See the docs")
	var focused widget.Widget
	r := NewLinkRow(m, text, func(w widget.Widget) { focused = w })
	if r.Visible() {
		t.Fatal("the row shows before it is asked for")
	}
	enter := func(address string) {
		t.Helper()
		r.Entry.SetText(address)
		if !r.InterceptKey(r.Entry, widget.KeyEnter, 0) {
			t.Fatal("Enter goes on to the window")
		}
	}
	for _, step := range []struct{ typed, link, problem string }{
		{"not an address", "", shelllocale.T("blocks-link-invalid")},
		{"example.org/docs", "https://example.org/docs", ""},
		{"", "", ""},
	} {
		text.Select(8, 12)
		r.Ask()
		if !r.Visible() || focused != widget.Widget(r.Entry) {
			t.Fatalf("asked, it shows %t with the keyboard on %T", r.Visible(), focused)
		}
		enter(step.typed)
		l, _ := text.Link()
		if l.String() != step.link || r.Problem.Text() != step.problem || r.Visible() != (step.problem != "") {
			t.Errorf("%q links to %q and says %q, shown %t", step.typed, l.String(), r.Problem.Text(), r.Visible())
		}
	}
	r.Ask()
	r.Entry.SetText("example.org")
	if !r.InterceptKey(r.Entry, widget.KeyDismiss, 0) || r.Visible() || focused != widget.Widget(text) {
		t.Error("Esc does not go back to the text")
	}
	if _, linked := text.Link(); linked || !r.TookEscape() || r.TookEscape() {
		t.Error("Esc links, or is not told of once")
	}
}
