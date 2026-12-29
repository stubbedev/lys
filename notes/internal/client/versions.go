package client

import (
	"context"
	"strings"
	"time"
	"unicode"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/shell/listrows"
	"github.com/stubbedev/lys/desktop/shell/widgets"
	"github.com/stubbedev/lys/desktop/styling"
	"github.com/stubbedev/lys/notes/internal/client/locale"
	"github.com/stubbedev/lys/notes/notesapi"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

const (
	// versionsH is how much of the versions shows over the one that is picked.
	versionsH = 160
	// diffContext is how many lines show around those that changed.
	diffContext = 2
	// diffColumns is how long a line is at most where versions are compared: a
	// paragraph of a note is one line.
	diffColumns = 44
)

// versions has what the open note once held, and what came since.
type versions struct {
	c    *Client
	id   notesapi.ID
	now  string
	root *widget.Box
	list *widget.List
	rows *listrows.Rows[notesapi.Version, int64]
	diff *widget.DiffView
	// back leads to the note, and restore puts the picked one in its place.
	back, restore *widget.Button
}

// showVersions lists the versions of the open note in its place.
func (c *Client) showVersions() {
	c.cfg.Desk.Settled(func() {
		n := c.page.note
		if n == nil {
			return
		}
		id, now := n.ID(), n.Text.Document().Markdown()
		ask(c, func(ctx context.Context) ([]notesapi.Version, error) { return c.cfg.Service.Versions(ctx, id) }, func(all []notesapi.Version, err error) {
			switch {
			case err != nil:
				c.failed(locale.T().Get("notes-versions-failed"), err, c.showVersions)
			case len(all) == 0:
				c.cfg.Host.Toast(locale.T().Get("notes-no-versions"), nil)
			case c.page.note == n:
				v := newVersions(c, id, now, all)
				c.page.compare(v)
				c.focusNote()
			}
		})
	})
}

func versionIDs(all []notesapi.Version) []int64 {
	out := make([]int64, len(all))
	for i, v := range all {
		out[i] = v.ID
	}
	return out
}

func newVersions(c *Client, id notesapi.ID, now string, all []notesapi.Version) *versions {
	cfg, t := c.cfg, locale.T()
	v := &versions{c: c, id: id, now: now}
	v.rows, v.list = listrows.New(versionIDs, func(_ int, was notesapi.Version) widget.Widget {
		l := widget.NewLabel(cfg.Face(styling.Body), v.when(was), 0)
		l.AddClass("notes-version")
		return l
	})
	v.list.SetAccessibleName(t.Get("notes-versions"))
	v.list.SetSelectionMode(widget.SelectionBrowse)
	v.list.OnSelect = func(int) { v.show() }
	v.back = c.iconButton(versionsBackAction)
	title := widget.NewLabel(cfg.Face(styling.Body), t.Get("notes-versions"), 0)
	title.AddClass(css.Heading)
	title.SetEllipsize(widget.EllipsizeEnd)
	v.restore = widget.NewButton(widget.NewLabel(cfg.Face(styling.Body), t.Get("notes-restore"), 0), 0, 0)
	v.restore.AddClass(css.SuggestedAction, css.Small)
	v.restore.OnClick = v.putBack
	bar := c.toolbar()
	bar.AppendAligned(v.back, false, widget.AlignCenter)
	bar.AppendAligned(title, true, widget.AlignCenter)
	bar.AppendAligned(v.restore, false, widget.AlignCenter)
	v.diff = widget.NewDiffView(cfg.Face(styling.Body), nil, widget.DiffConfig{Context: diffContext, Unnumbered: true, Words: widgets.DiffWords()})
	v.diff.AddClass("notes-diff")
	scroll := widget.NewScroll(widget.NewBox(widget.Column, 0, 0).Append(v.diff, false))
	scroll.VerticalOnly, scroll.FillX, scroll.FillY, scroll.ShowBars, scroll.Overlay = true, true, true, true, true
	above := widget.NewBox(widget.Column, 0, 0).Append(widgets.ScrolledList(v.list, v.list), true)
	above.SetSizeRequest(0, cfg.Px(versionsH))
	above.AddClass("notes-versions")
	v.root = widget.NewBox(widget.Column, 0, 0)
	v.root.Append(bar, false)
	v.root.Append(above, false)
	v.root.Append(scroll, true)
	v.rows.Reset(all)
	v.list.Select(0)
	return v
}

// when tells until when the note was so.
func (v *versions) when(was notesapi.Version) string {
	return shelllocale.Desktop().DateTime(time.Unix(0, was.At).In(v.c.cfg.Zone))
}

// show compares the picked version with what the note holds.
func (v *versions) show() {
	was, ok := v.rows.Selected()
	if !ok {
		return
	}
	ask(v.c, func(ctx context.Context) (*widget.DiffText, error) {
		text, err := v.c.cfg.Service.VersionText(ctx, v.id, was.ID)
		return widget.NewDiffText(apart(string(text)), apart(v.now), nil), err
	}, func(text *widget.DiffText, err error) {
		if now, _ := v.rows.Selected(); now.ID != was.ID {
			return
		}
		if err != nil {
			v.c.failed(reason(err), err, v.show)
			return
		}
		v.diff.SetText(text)
	})
}

func (v *versions) putBack() {
	was, ok := v.rows.Selected()
	if !ok {
		return
	}
	v.c.leaveVersions()
	v.c.change(locale.T().Get("notes-restored", i18n.Str("when", v.when(was))), func(ctx context.Context) (notesapi.Token, error) {
		return v.c.cfg.Service.Restore(ctx, v.id, was.ID)
	})
}

func (c *Client) toggleVersions() {
	if c.page.versions != nil {
		c.leaveVersions()
		return
	}
	c.showVersions()
}

// escape closes the history, or else the sidebar where that lies over the note.
func (c *Client) escape() {
	if c.page.versions != nil {
		c.leaveVersions()
		return
	}
	c.panes.CloseSidebar()
}

// leaveVersions goes back to the note.
func (c *Client) leaveVersions() {
	c.page.compare(nil)
	c.focusNote()
}

// apart is text with each sentence on a line of its own, and none longer than
// diffColumns, so that a change in one leaves the others as they are.
func apart(text string) string {
	var out strings.Builder
	for line := range strings.Lines(text) {
		columns, ended := 0, false
		for i, word := range strings.SplitAfter(line, " ") {
			if n := len([]rune(word)); i > 0 && (ended || columns+n > diffColumns) {
				out.WriteByte('\n')
				columns = 0
			}
			out.WriteString(word)
			columns += len([]rune(word))
			bare := strings.TrimRight(word, " ")
			ended = len(bare) > 2 && bare != word && strings.ContainsAny(bare[len(bare)-1:], ".!?") && !unicode.IsDigit(rune(bare[len(bare)-2]))
		}
	}
	return out.String()
}
