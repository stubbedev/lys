package tui

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"charm.land/bubbles/v2/textarea"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/desk"
	"github.com/stubbedev/lys/agents/internal/client/locale"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/lib/fileuri"
	"github.com/stubbedev/lys/lib/urischeme"
)

// tallest is how many rows the field grows to.
const tallest = 10

// prompt is where the next prompt of a session is written.
type prompt struct {
	c     *Client
	area  textarea.Model
	files []agentsapi.File
	// drafts are what was written in the sessions that were left.
	drafts  map[agentsapi.SessionID]desk.Draft
	sending bool

	// at is the word that something is offered for, left one that the offers
	// were closed at, and chosen which of offers is marked.
	at, left desk.Word
	offers   []desk.Offer
	chosen   int
	// commands and paths are those that were read for the session.
	commands, prompts []agentsapi.Command
	paths             []string
}

func newPrompt(c *Client) prompt {
	return prompt{c: c, area: newArea(2), drafts: map[agentsapi.SessionID]desk.Draft{}}
}

func (p *prompt) draft() desk.Draft {
	return desk.Draft{Text: p.area.Value(), Files: slices.Clone(p.files)}
}

func (p *prompt) write(d desk.Draft) {
	p.area.SetValue(d.Text)
	p.area.MoveToEnd()
	p.files = d.Files
	p.at, p.left, p.offers = desk.Word{}, desk.Word{}, nil
}

// turnTo writes to another session, with what was written there before. What was
// written without a session, "", goes along.
func (p *prompt) turnTo(from, to agentsapi.SessionID) {
	d := p.draft()
	switch {
	case from == "":
		p.write(p.drafts[to].Before(d))
	case d.Empty():
		delete(p.drafts, from)
		p.write(p.drafts[to])
	default:
		p.drafts[from] = d
		p.write(p.drafts[to])
	}
	p.commands, p.prompts, p.paths = nil, nil, nil
}

func (p *prompt) update(msg tea.Msg) tea.Cmd {
	var cmd tea.Cmd
	p.area, cmd = p.area.Update(msg)
	return tea.Batch(cmd, p.offer())
}

func (p *prompt) pressed(k tea.KeyPressMsg) tea.Cmd {
	c := p.c
	if len(p.offers) > 0 {
		switch k.String() {
		case "up", "down":
			by := 1
			if k.String() == "up" {
				by = len(p.offers) - 1
			}
			p.chosen = (p.chosen + by) % len(p.offers)
			return nil
		case "enter":
			if !p.offers[p.chosen].Problem {
				p.take(p.offers[p.chosen])
			}
			return nil
		case "esc":
			p.left, p.offers = p.at.Place(), nil
			return nil
		}
	}
	switch k.String() {
	case "enter":
		return p.submit()
	case "esc":
		if c.seen != nil && c.seen.Works() {
			return c.waits("agents-stop-failed", c.cfg.Service.Cancel)
		}
		return nil
	case "up":
		if p.area.Line() > 0 || p.area.LineInfo().RowOffset > 0 {
			break
		}
		if c.seen != nil && len(c.seen.Queue) > 0 {
			return c.waits("agents-take-back-failed", c.cfg.Service.ClearQueue)
		}
		if !c.fresh() {
			c.turnFocus()
		}
		return nil
	case "down":
		if c.fresh() && c.listed() > 0 && p.area.Line() == p.area.LineCount()-1 {
			c.focus, c.start.chosen = onList, 0
			return nil
		}
	case "backspace":
		if p.area.Line() == 0 && p.area.Column() == 0 && len(p.files) > 0 {
			p.files = p.files[:len(p.files)-1]
			return nil
		}
	}
	return p.update(k)
}

// submit sends what is written.
func (p *prompt) submit() tea.Cmd {
	c, d := p.c, p.draft()
	if p.sending || c.seen == nil {
		return nil
	}
	if d.Empty() && (len(c.seen.Queue) == 0 || c.seen.Turn != nil) {
		return nil
	}
	p.sending = true
	p.write(desk.Draft{})
	c.talk.up = 0
	id, in := c.session, c.seen.Session.Workspace
	return call(c, func(ctx context.Context) (agentsapi.Accepted, error) {
		return desk.Send(ctx, c.cfg.Service, in, id, d)
	}, func(_ agentsapi.Accepted, err error) tea.Cmd {
		p.sending = false
		if err != nil {
			p.putBack(id, d)
			c.problem = desk.WhyNotSent(err)
		}
		return nil
	})
}

// putBack has what was sent stand in its session again, before what was written
// since.
func (p *prompt) putBack(id agentsapi.SessionID, d desk.Draft) {
	if id != p.c.session {
		p.drafts[id] = d.Before(p.drafts[id])
		return
	}
	p.write(d.Before(p.draft()))
}

// waits has what waited written again after do: the end of the turn, or taking
// it back.
func (c *Client) waits(failed string, do func(context.Context, agentsapi.SessionID) ([]agentsapi.Waiting, error)) tea.Cmd {
	id := c.session
	return call(c, func(ctx context.Context) ([]agentsapi.Waiting, error) { return do(ctx, id) }, func(waited []agentsapi.Waiting, err error) tea.Cmd {
		if err != nil {
			return c.failed(failed, err)
		}
		if back := desk.WrittenAgain(waited); !back.Empty() {
			c.field.putBack(id, back)
		}
		return nil
	})
}

// offer offers what the word before the caret may become, and reads that anew
// as one is begun.
func (p *prompt) offer() tea.Cmd {
	at, ok := desk.WordAt(p.area.Value(), p.area.Line(), p.area.Column())
	if !ok || p.c.seen == nil {
		p.at, p.left, p.offers = desk.Word{}, desk.Word{}, nil
		return nil
	}
	begun := at.Place() != p.at.Place()
	p.at = at
	if begun {
		p.left = desk.Word{}
	}
	p.rank()
	if !begun {
		return nil
	}
	return p.read(at.Mark)
}

func (p *prompt) rank() {
	p.chosen, p.offers = 0, nil
	switch {
	case p.at == (desk.Word{}) || p.left == p.at.Place():
	case p.at.Mark == desk.CommandMark:
		p.offers = desk.BestOffers(desk.CommandOffers(slices.Concat(p.commands, p.prompts)), p.at.Rest)
	default:
		p.offers = desk.BestOffers(desk.FileOffers(p.paths), p.at.Rest)
	}
}

func (p *prompt) read(mark string) tea.Cmd {
	c, s := p.c, p.c.seen.Session
	if mark == desk.CommandMark {
		return tea.Batch(
			readOffers(p, func(ctx context.Context) ([]agentsapi.Command, error) {
				return c.cfg.Service.Commands(ctx, s.Workspace)
			}, &p.commands),
			readOffers(p, func(ctx context.Context) ([]agentsapi.Command, error) { return c.cfg.Service.Prompts(ctx, s.ID) }, &p.prompts),
		)
	}
	root := c.projects.WorksIn(s)
	return readOffers(p, func(ctx context.Context) ([]string, error) { return desk.FilesOf(ctx, root) }, &p.paths)
}

func readOffers[T any](p *prompt, read func(context.Context) ([]T, error), to *[]T) tea.Cmd {
	id := p.c.session
	return call(p.c, read, func(got []T, err error) tea.Cmd {
		switch {
		case id != p.c.session:
		case err != nil:
			return p.c.failed("agents-offers-failed", err)
		default:
			*to = got
			p.rank()
		}
		return nil
	})
}

// take writes the offer in place of its word.
func (p *prompt) take(o desk.Offer) {
	lines := strings.Split(p.area.Value(), "\n")
	line := []rune(lines[p.at.Line])
	end := p.at.From + len([]rune(p.at.Mark+p.at.Rest))
	put := string(line[:p.at.From]) + p.at.Mark + o.Name + " "
	lines[p.at.Line] = put + string(line[end:])
	at := p.at.Line
	p.area.SetValue(strings.Join(lines, "\n"))
	for p.area.Line() > at {
		p.area.CursorUp()
	}
	p.area.SetCursorColumn(len([]rune(put)))
	p.at, p.left, p.offers = desk.Word{}, desk.Word{}, nil
}

// pasted writes what was pasted, or has the file go with the prompt that it is
// the path of.
func (c *Client) pasted(text string) tea.Cmd {
	if c.chooser != nil {
		c.chooser.query += strings.Join(strings.Fields(text), " ")
		c.chooser.at = 0
		return nil
	}
	if c.finder != nil {
		c.finder.write(&c.talk, c.finder.query+strings.Join(strings.Fields(text), " "))
		return nil
	}
	if c.ask != nil && c.ask.entry != nil && c.focus == onAsk {
		return c.ask.write(tea.PasteMsg{Content: text})
	}
	if c.focus == onNothing {
		return nil
	}
	if c.ask != nil && c.ask.secret != nil && c.focus == onAsk {
		if !c.ask.settled {
			return nil
		}
		return c.ask.writeHidden(tea.PasteMsg{Content: strings.TrimRight(text, "\r\n")})
	}
	c.focus = onField
	path, ok := pathOf(text)
	if !ok || c.seen == nil {
		return c.field.update(tea.PasteMsg{Content: text})
	}
	root, id := c.projects.WorksIn(c.seen.Session), c.session
	return call(c, func(context.Context) (*agentsapi.File, error) { return pictureAt(path) }, func(f *agentsapi.File, err error) tea.Cmd {
		switch {
		case id != c.session:
			return nil
		case err != nil:
			return c.field.update(tea.PasteMsg{Content: text})
		case f == nil:
			return c.field.update(tea.PasteMsg{Content: desk.Named(root, path) + " "})
		case len(c.field.files) == agentsapi.MaxFiles:
			c.problem = locale.T().Get("agents-too-many-files", i18n.Int("count", agentsapi.MaxFiles))
			return nil
		}
		c.field.files = append(c.field.files, *f)
		return nil
	})
}

// pathOf is the path that a terminal writes for a file that is dropped on it:
// as it is, in quotes, with spaces behind backslashes, or as an address.
func pathOf(text string) (string, bool) {
	text = strings.TrimSpace(text)
	if strings.Contains(text, "\n") {
		return "", false
	}
	if strings.HasPrefix(text, urischeme.AnyFile) {
		return fileuri.Path(text)
	}
	if bare := strings.Trim(text, `'"`); len(bare) == len(text)-2 {
		text = bare
	} else {
		text = strings.ReplaceAll(text, `\ `, " ")
	}
	return text, filepath.IsAbs(text)
}

// pictureAt is the picture at path, nil for another file, and an error where
// there is none.
func pictureAt(path string) (*agentsapi.File, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() > agentsapi.MaxFile {
		return nil, nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	f := agentsapi.File{Name: filepath.Base(path), MIME: http.DetectContentType(data), Data: data}
	if !f.IsPicture() {
		return nil, nil
	}
	return &f, nil
}

// view is the field with what goes along and holds for the prompt below it, in
// a frame.
func (p *prompt) view() string {
	c, t, wide := p.c, locale.T(), p.c.inside()
	switch {
	case c.seen == nil:
		p.area.Placeholder = ""
	case !c.fresh():
		p.area.Placeholder = t.Get("agents-field-goes-on")
	default:
		p.area.Placeholder = i18n.Unisolated(t.Get("agents-field-new", i18n.Str("project", c.projects.NameOf(c.seen.Session))))
	}
	inside := p.area.View() + "\n"
	if len(p.files) > 0 {
		names := make([]string, len(p.files))
		for i, f := range p.files {
			names[i] = desk.FileName(f)
		}
		inside += "\n" + quiet.Render(short(strings.Join(names, between), wide))
	}
	if c.seen != nil {
		s := c.seen.Session
		model := joined(s.Model.Name(), t.Get(desk.EffortMessages[s.Effort]))
		inside += "\n" + spread(quiet.Render(t.Get(desk.ApprovalMessages[s.Approvals])), quiet.Render(model), wide)
	} else {
		inside += "\n"
	}
	return framed(inside, c.focus == onField && c.chooser == nil && c.finder == nil, c.column())
}

// offered are the lines of what is offered over the field.
func (p *prompt) offered() []string {
	wide := p.c.inside()
	out := make([]string, len(p.offers))
	for i, o := range p.offers {
		label := short(o.Label, wide)
		look := quiet
		if o.Problem {
			look = wrong
		}
		detail := ""
		if room := wide - lipgloss.Width(label) - len(between); room > 0 {
			detail = look.Render(short(oneLine(o.Detail), room))
		}
		out[i] = listed(spread(label, detail, wide), i == p.chosen)
	}
	return out
}
