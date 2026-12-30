package tui

import (
	"slices"
	"strings"
	"unicode"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/stubbedev/lys/agents/internal/client/locale"
	"github.com/stubbedev/lys/desktop/i18n"
)

// finder looks for text in what was said, from the latest on.
type finder struct {
	query string
	// found are the names of the items that hold it, the first first, and at the
	// one that is shown.
	found []string
	at    int
	// opened are the items that were opened to show it.
	opened []string
}

// folded is text as it is compared, rune for rune.
func folded(text string) string { return strings.Map(unicode.ToLower, text) }

// shows reports that the lines of the item have the folded query.
func (it item) shows(query string) bool {
	return slices.ContainsFunc(it.lines, func(line string) bool { return strings.Contains(folded(ansi.Strip(line)), query) })
}

// holds reports that the item shows the folded query, or has it in what it
// folds.
func (it item) holds(query string) bool {
	return it.shows(query) || strings.Contains(folded(it.text), query) || it.hides != nil && strings.Contains(folded(it.hides()), query)
}

// find opens the finder.
func (c *Client) find() tea.Cmd {
	c.finder = &finder{}
	c.focus = onList
	c.talk.chooseLast()
	return nil
}

// look looks for the query anew. The item that was shown stays it while it
// holds it, and otherwise the latest is.
func (f *finder) look(t *talk) {
	was := ""
	if f.at < len(f.found) {
		was = f.found[f.at]
	}
	f.shut(t)
	f.found = nil
	query := folded(f.query)
	for _, it := range t.items {
		if query != "" && it.name != earlierName && it.holds(query) {
			f.found = append(f.found, it.name)
		}
	}
	if f.at = slices.Index(f.found, was); f.at < 0 {
		f.at = max(0, len(f.found)-1)
	}
	f.reveal(t)
}

// shut closes what was opened to show the last one.
func (f *finder) shut(t *talk) {
	if len(f.opened) == 0 {
		return
	}
	for _, name := range f.opened {
		delete(t.opened, name)
	}
	f.opened = nil
	t.lay()
}

// reveal shows the item that is marked, and opens what hides the query in it.
func (f *finder) reveal(t *talk) {
	if len(f.found) == 0 {
		return
	}
	query := folded(f.query)
	i := slices.IndexFunc(t.items, func(it item) bool { return it.name == f.found[f.at] })
	for it := t.items[i]; it.folds && !t.opened[it.name] && !it.shows(query); it = t.items[i] {
		t.opened[it.name] = true
		f.opened = append(f.opened, it.name)
		t.lay()
		if t.items[i].shows(query) {
			break
		}
		if inside := slices.IndexFunc(t.items[i+1:], func(it item) bool { return it.holds(query) }) + i + 1; inside > i && !slices.Contains(f.found, t.items[inside].name) {
			i = inside
		}
	}
	t.choose(i)
	if line := slices.IndexFunc(t.items[i].lines, func(line string) bool { return strings.Contains(folded(ansi.Strip(line)), query) }); line > 0 {
		t.showLine(t.at[i] + line)
	}
}

// step goes to the next one that holds the query, by -1 to the one before.
func (f *finder) step(t *talk, by int) tea.Cmd {
	to := f.at + by
	switch {
	case to < 0 && t.c.seen.Earlier:
		return t.readEarlier()
	case to < 0 || to >= len(f.found):
		return nil
	}
	f.at = to
	f.look(t)
	return nil
}

func (f *finder) write(t *talk, query string) {
	f.query = query
	f.look(t)
}

func (f *finder) pressed(c *Client, k tea.KeyPressMsg) tea.Cmd {
	switch k.String() {
	case "esc", findKey:
		c.finder = nil
		if len(f.found) == 0 {
			c.focus, c.talk.up = onField, 0
		}
	case "up", "enter":
		return f.step(&c.talk, -1)
	case "down":
		return f.step(&c.talk, 1)
	case "pgup":
		c.scroll(1)
	case "pgdown":
		c.scroll(-1)
	case "backspace":
		if typed := []rune(f.query); len(typed) > 0 {
			f.write(&c.talk, string(typed[:len(typed)-1]))
		}
	default:
		if k.Text != "" {
			f.write(&c.talk, f.query+k.Text)
		}
	}
	return nil
}

func (f *finder) view(c *Client) string {
	t, says := locale.T(), ""
	switch {
	case f.query == "":
	case len(f.found) == 0:
		says = t.Get("agents-nothing-found")
	default:
		says = t.Get("agents-find-nth", i18n.Int("nth", int64(f.at+1)), i18n.Int("count", int64(len(f.found))))
	}
	return framed(strong.Render(t.Get("agents-find"))+"\n\n"+typing(f.query, says, c.inside()), true, c.column())
}

func (f *finder) hints(c *Client) []hint {
	var out []hint
	if f.at > 0 {
		out = append(out, hint{"Up", "agents-find-before"})
	} else if f.query != "" && c.seen.Earlier {
		out = append(out, hint{"Up", "agents-earlier"})
	}
	if f.at+1 < len(f.found) {
		out = append(out, hint{"Down", "agents-find-after"})
	}
	return append(out, hint{"Esc", "agents-close"})
}

// lit is a line with the folded query standing out in it wherever it is.
func lit(line, query string) string {
	text := folded(ansi.Strip(line))
	if query == "" || !strings.Contains(text, query) {
		return line
	}
	var out strings.Builder
	at, wide := 0, ansi.StringWidth(query)
	for rest := text; ; {
		before, after, ok := strings.Cut(rest, query)
		if !ok {
			break
		}
		from := at + ansi.StringWidth(before)
		out.WriteString(ansi.Cut(line, at, from))
		out.WriteString(selected.Render(ansi.Strip(ansi.Cut(line, from, from+wide))))
		at, rest = from+wide, after
	}
	out.WriteString(ansi.Cut(line, at, ansi.StringWidth(text)))
	return out.String()
}
