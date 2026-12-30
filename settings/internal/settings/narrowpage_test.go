package settings

import (
	"fmt"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/widget"
)

var languages = []string{"en-US", "de", "es", "fr", "it", "nl", "pt"}

// fullKit is a kit whose apps have something to show.
func fullKit(t *testing.T) *kit {
	t.Helper()
	k := testKit(t, geometryYAML(t))
	withModels(t, k)
	(&accountsRig{k: k, pickers: &fakePickers{}}).on(homeAndWork(k))
	k.calendar = func() (calendarControl, error) { return someCalendars(), nil }
	k.contacts = func() (contactsControl, error) { return someBooks(), nil }
	k.notes = func() (notesControl, error) { return someNotes(), nil }
	k.agents = func() (agentsControl, error) { return someProjects(), nil }
	k.host.env = atHome
	return k
}

// showAll shows every row and section of the page, those that follow another
// setting and those folded away too.
func (p *settingsPage) showAll() {
	for _, d := range p.advanced {
		d.setOpen(true)
	}
	for _, s := range p.sections {
		s.box.SetVisible(true)
	}
	for _, r := range p.rows {
		r.root.SetVisible(true)
	}
}

// past are the innermost widgets shown below w that reach over the right edge,
// each with the title of the row it is in.
func past(w widget.Widget, edge int, row string) []string {
	if !shown(w) {
		return nil
	}
	if r, ok := behind(w).(rowPart); ok {
		row = r.asRow().Title()
	}
	if f, ok := w.(*fitWidth); ok {
		if b := f.Bounds(); float64(b.X)+float64(b.W)*f.scale > float64(edge)+1 {
			return []string{fmt.Sprintf("%T of %q at %v, scaled by %.2f", w, row, b, f.scale)}
		}
		return nil
	}
	var out []string
	if c, ok := w.(interface{ Children() []widget.Widget }); ok {
		for _, child := range c.Children() {
			out = append(out, past(child, edge, row)...)
		}
	}
	if b := w.(widget.Boundser).Bounds(); len(out) == 0 && b.X+b.W > edge {
		out = append(out, fmt.Sprintf("%T of %q at %v", w, row, b))
	}
	return out
}

// neediest is the way down from w to what takes the most room.
func neediest(w widget.Widget) string {
	var way []string
	for w != nil {
		name := fmt.Sprintf("%T", w)
		if r, ok := behind(w).(rowPart); ok {
			name += fmt.Sprintf(" %q", r.asRow().Title())
		}
		way = append(way, fmt.Sprintf("%s %dpx", name, w.Measure(widget.Row, widget.Unknown).Min))
		c, ok := w.(interface{ Children() []widget.Widget })
		w = nil
		if !ok {
			break
		}
		most := 0
		for _, child := range c.Children() {
			if !shown(child) {
				continue
			}
			if need := child.Measure(widget.Row, widget.Unknown).Min; need > most {
				w, most = child, need
			}
		}
	}
	return strings.Join(way, " > ")
}

func TestEveryPageFitsTheNarrowestWindowInEveryLanguage(t *testing.T) {
	registerAppShortcuts(t, recorderShortcuts)
	for _, lang := range languages {
		t.Run(lang, func(t *testing.T) {
			inLanguage(t, lang)
			win := styledWindowOf(fullKit(t))
			pages := 0
			for _, sec := range win.sections {
				for _, p := range sec.pages {
					pages++
					win.show(p.id)
					win.page.showAll()
					for range 2 {
						win.root.Arrange(render.Rect{W: narrowWindowWidth, H: sweepH})
					}
					if need, room := win.page.Measure(widget.Row, widget.Unknown).Min, narrowWindowWidth-win.stack.Bounds().X; need > room {
						t.Errorf("%s needs %dpx of the %dpx there are, for %s", p.id, need, room, neediest(win.page))
						continue
					}
					for _, w := range past(win.page, narrowWindowWidth, "") {
						t.Errorf("%s: past the edge: %s", p.id, w)
					}
				}
			}
			if pages == 0 {
				t.Fatal("the window has no page")
			}
		})
	}
}

func TestWhatReachesPastTheEdgeIsFound(t *testing.T) {
	k := testKit(t, "")
	row := k.row("Too wide", "").withControl(k.label("a"))
	box := gapBox(widget.Column)
	box.Append(row, false)
	themed(k, box)
	box.Arrange(render.Rect{W: narrowWindowWidth, H: windowHeight})
	if got := past(box, narrowWindowWidth, ""); got != nil {
		t.Errorf("a page that fits is past the edge: %q", got)
	}
	if got := past(box, narrowWindowWidth-1, ""); len(got) == 0 {
		t.Error("what is past the edge is not found")
	}
	box.SetVisible(false)
	if got := past(box, 0, ""); got != nil {
		t.Errorf("what is hidden is past the edge: %q", got)
	}
}
