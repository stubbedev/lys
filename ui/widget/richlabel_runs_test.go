package widget

import (
	"testing"

	"github.com/stubbedev/lys/lib/render"
)

// Runs set directly show as the same markup parsed does: text read as
// written, with nothing escaped or parsed, so a run holding "<b>" shows
// those three characters; a run with an Href is a link; markup set after
// replaces the runs.
func TestRichLabelShowsRunsAsGiven(t *testing.T) {
	face := testFace(t)
	con := Size{W: 500, H: 100}
	white := render.RGB(255, 255, 255)
	parsed := NewRichLabel(TextFace{Font: face, Px: richPx}, `see <a href="https://example.com">here</a>`, white)
	given := NewRichLabel(TextFace{Font: face, Px: richPx}, "", white)
	runs, _ := ParseMarkup(`see <a href="https://example.com">here</a>`)
	given.SetRuns(runs)
	if given.Text() != parsed.Text() || given.Markup() != "" || SizeWithin(given, con) != SizeWithin(parsed, con) {
		t.Errorf("runs show %q at %v, want %q at %v as the markup parsed", given.Text(), SizeWithin(given, con), parsed.Text(), SizeWithin(parsed, con))
	}
	if href := given.shaped[1].style.Href; href != "https://example.com" {
		t.Errorf("the link run's target is %q", href)
	}

	given.SetRuns([]MarkupRun{{Text: "a <b> & c"}})
	if got := given.Text(); got != "a <b> & c" {
		t.Errorf("a run's text shows as %q, want it as written", got)
	}
	given.SetRuns(nil)
	if got, h := given.Text(), SizeWithin(given, con).H; got != "" || h != SizeWithin(parsed, con).H {
		t.Errorf("no runs show %q %d px tall, want nothing on one line's height", got, h)
	}
	given.SetMarkup("")
	given.SetMarkup("<b>x</b>")
	if got := given.Text(); got != "x" {
		t.Errorf("markup after runs shows %q, want its text", got)
	}
}
