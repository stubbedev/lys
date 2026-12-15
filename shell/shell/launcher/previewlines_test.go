package launcher

import (
	"strings"
	"testing"

	engine "github.com/stubbedev/lys/shell/service/launcher"
	"github.com/stubbedev/lys/shell/service/launcher/search"
)

func TestMatchedLinesMarkWhatMatchedAndEscapeTheRest(t *testing.T) {
	line := engine.PreviewLine{Number: 4, Text: "a <b> invoice & invoice", Marks: []engine.PreviewMark{{From: 6, To: 13}, {From: 16, To: 23}}}
	got := string(appendMarkedMarkup(nil, line, "<M>"))
	if want := "a &lt;b&gt; <M>invoice</span> &amp; <M>invoice</span>"; got != want {
		t.Errorf("markup %q, want %q", got, want)
	}
	for _, bad := range [][]engine.PreviewMark{{{From: 3, To: 99}}, {{From: 5, To: 5}}, {{From: 6, To: 13}, {From: 8, To: 10}}} {
		got := string(appendMarkedMarkup(nil, engine.PreviewLine{Text: line.Text, Marks: bad}, "<M>"))
		if strings.Count(got, "<M>") > 1 || !strings.Contains(got, "&amp;") || strings.Contains(got, "<b>") {
			t.Errorf("marks %v: markup %q, want the bad marks left unmarked and the text escaped", bad, got)
		}
	}
}

// A row whose preview is matched lines shows them, numbered, and a row
// after it with none hides them.
func TestTheMatchedLinesShowAndHide(t *testing.T) {
	h := newPanelHarness(t)
	p, _ := h.openPanel()
	entry := &search.Entry{Title: "report.pdf"}
	lines := []engine.PreviewLine{{Number: 2, Text: "the invoice", Marks: []engine.PreviewMark{{From: 4, To: 11}}}, {Number: 9, Text: "invoice due"}}
	p.v.showPreview(engine.PreviewContent{Lines: lines}, nil, entry)
	m := p.v.pane.lines
	if !m.box.Visible() || !m.rows[1].box.Visible() || m.rows[0].num.Text() != "2" || m.rows[1].num.Text() != "9" {
		t.Fatalf("shown %v with numbers %q %q, want both lines numbered", m.box.Visible(), m.rows[0].num.Text(), m.rows[1].num.Text())
	}
	if p.v.pane.summary.box.Visible() {
		t.Error("a row with matched lines fell back to its summary")
	}
	p.v.showPreview(engine.PreviewContent{Lines: lines[:1]}, nil, entry)
	if m.rows[1].box.Visible() || len(m.rows) != 2 {
		t.Errorf("one line shows %d rows, the second visible %v", len(m.rows), m.rows[1].box.Visible())
	}
	p.v.showPreview(engine.PreviewContent{Text: "plain"}, nil, entry)
	if m.box.Visible() {
		t.Error("text alone still shows the lines of the row before")
	}
}
