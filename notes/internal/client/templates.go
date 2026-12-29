package client

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/notes/internal/client/editing"
	"github.com/stubbedev/lys/notes/internal/client/locale"
	"github.com/stubbedev/lys/notes/notesapi"
	"github.com/stubbedev/lys/ui/widget"
)

const (
	// TemplateFolder has the notes that others begin as.
	TemplateFolder = "Templates"

	maxTemplates = 100
)

// The words a template has for what is not known before a note is begun.
const (
	dateWord = "{date}"
	timeWord = "{time}"
)

// filled is the text of a template for a note begun at now.
func filled(template string, now time.Time) string {
	l := shelllocale.Desktop()
	return strings.NewReplacer(dateWord, l.Date(now), timeWord, l.Time(now)).Replace(template)
}

// meetingNote is the template there is without making one.
func meetingNote() string {
	t := locale.T()
	return "# " + t.Get("notes-meeting") + " " + dateWord + "\n\n" +
		"**" + t.Get("notes-meeting-people") + "** \n\n" +
		"## " + t.Get("notes-meeting-agenda") + "\n\n- \n\n" +
		"## " + t.Get("notes-meeting-notes") + "\n\n" +
		"## " + t.Get("notes-meeting-todos") + "\n\n- [ ] \n"
}

// chooseTemplate asks what a new note is to begin as.
func (c *Client) chooseTemplate(focused widget.Widget) {
	ask(c, func(ctx context.Context) ([]notesapi.Entry, error) {
		all, err := c.cfg.Service.List(ctx, notesapi.View{Kind: notesapi.Within, Name: TemplateFolder}, notesapi.Place{}, maxTemplates)
		if errors.Is(err, notesapi.ErrNoSuchFolder) {
			return nil, nil
		}
		return all, err
	}, func(all []notesapi.Entry, err error) {
		if err != nil {
			c.failed(locale.T().Get("notes-read-failed"), err, func() { c.chooseTemplate(focused) })
			return
		}
		items := []widget.MenuItem{{Label: locale.T().Get("notes-meeting-note"), Icon: c.cfg.Icon(symbolic.Users), OnClick: func() { c.Write(filled(meetingNote(), c.cfg.now())) }}}
		for i, e := range all {
			if i == 0 {
				items = append(items, widget.MenuSeparator())
			}
			items = append(items, widget.MenuItem{Label: editing.Called(e.Title), Icon: c.cfg.Icon(symbolic.FileText), OnClick: func() { c.writeFrom(e.ID) }})
		}
		c.menuAt(c.page.anchor(), items)
	})
}

func (c *Client) writeFrom(template notesapi.ID) {
	ask(c, func(ctx context.Context) ([]byte, error) { return c.cfg.Service.Read(ctx, template) }, func(text []byte, err error) {
		if err != nil {
			c.failed(reason(err), err, func() { c.writeFrom(template) })
			return
		}
		c.Write(filled(string(text), c.cfg.now()))
	})
}

// makeTemplate keeps the note that is open as one that others can begin as.
func (c *Client) makeTemplate() {
	text := c.page.note.Markdown()
	c.change(locale.T().Get("notes-template-made", i18n.Str("title", c.page.note.Title())), func(ctx context.Context) (notesapi.Token, error) {
		if _, err := c.cfg.Service.CreateFolder(ctx, TemplateFolder); err != nil && !errors.Is(err, notesapi.ErrFolderExists) {
			return "", err
		}
		made, err := c.cfg.Service.Create(ctx, TemplateFolder, text)
		return made.Undo, err
	})
}
