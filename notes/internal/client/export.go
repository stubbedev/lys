package client

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"net/http"
	"path/filepath"
	"sync"
	"time"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/shell/offloop"
	"github.com/stubbedev/lys/desktop/shell/widgets"
	"github.com/stubbedev/lys/lib/frontmatter"
	"github.com/stubbedev/lys/lib/mediatype"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/urischeme"
	"github.com/stubbedev/lys/notes/internal/client/editing"
	"github.com/stubbedev/lys/notes/internal/client/locale"
	"github.com/stubbedev/lys/notes/notesapi"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/transfer"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/richtext"
)

const (
	// exportTimeout is how long a note may take to become a file.
	exportTimeout = 10 * time.Minute
	// paperMarginMM is what is left free around a page.
	paperMarginMM = 20
)

// leaving is the note that is open, on its way out of the notes.
type leaving struct {
	id    notesapi.ID
	title string
	text  string
}

func (c *Client) leaving() leaving {
	n := c.page.note
	return leaving{id: n.ID(), title: n.Title(), text: n.Text.Document().Markdown()}
}

// document is the note as it reads, without its settings.
func (l leaving) document() richtext.Doc {
	_, rest, _ := frontmatter.Cut(l.text)
	return richtext.ReadMarkdown(rest)
}

// pictures are the files of those pictures of a note that are in the folder of
// the notes.
func (c *Client) pictures(ctx context.Context, l leaving) (map[richtext.Picture][]byte, error) {
	home, err := c.cfg.Service.Home(ctx)
	if err != nil {
		return nil, err
	}
	out := map[richtext.Picture][]byte{}
	for _, p := range l.document().Pictures() {
		file, beside := l.id.Beside(p.URL())
		if !beside {
			continue
		}
		at, err := within(home, filepath.Join(home, file))
		if err == nil {
			out[p], err = c.cfg.ReadFile(at)
		}
		if err != nil {
			c.cfg.Log.Printf("notes: the picture %s: %v", file, err)
			delete(out, p)
		}
	}
	return out, nil
}

// formatted is a note with the pictures of its folder in it, and no others.
func (c *Client) formatted(ctx context.Context, l leaving) (richtext.Doc, error) {
	files, err := c.pictures(ctx, l)
	if err != nil {
		return richtext.Doc{}, err
	}
	held := map[richtext.Picture]richtext.Picture{}
	for p, data := range files {
		kind := http.DetectContentType(data)
		if !mediatype.IsImage(kind) {
			c.cfg.Log.Printf("notes: the picture %s is %s", p.URL(), kind)
			continue
		}
		if held[p], err = richtext.PictureAt(urischeme.DataURL(kind, data), p.Name()); err != nil {
			return richtext.Doc{}, err
		}
	}
	return l.showing(func(p richtext.Picture) bool { return !held[p].IsZero() }).WithPictures(func(p richtext.Picture) richtext.Picture { return held[p] }), nil
}

// showing is the note as it reads with those of its pictures that there reports.
func (l leaving) showing(there func(richtext.Picture) bool) richtext.Doc {
	return l.document().WithoutPictures(func(p richtext.Picture) bool { return !there(p) })
}

// copyMarkdown puts the note that is open on the clipboard as it is written.
func (c *Client) copyMarkdown() { c.copies(transfer.Text(c.leaving().text), c.copyMarkdown) }

// copyFormatted puts it there as other programs format text.
func (c *Client) copyFormatted() {
	l := c.leaving()
	ask(c, func(ctx context.Context) (transfer.Content, error) {
		d, err := c.formatted(ctx, l)
		return transfer.HTML(d.HTML(), l.document().Plain()), err
	}, func(content transfer.Content, err error) {
		if err != nil {
			c.failed(locale.T().Get("notes-not-copied"), err, c.copyFormatted)
			return
		}
		c.copies(content, c.copyFormatted)
	})
}

func (c *Client) copies(content transfer.Content, again func()) {
	if err := c.cfg.Host.Copy(content); err != nil {
		c.failed(locale.T().Get("notes-not-copied"), err, again)
		return
	}
	c.cfg.Host.Toast(locale.T().Get("notes-copied"), nil)
}

// format is a kind of file a note is exported as.
type format struct {
	extension string
	data      func(c *Client, ctx context.Context, l leaving) ([]byte, error)
}

var (
	markdownFile = format{extension: notesapi.Extension, data: func(_ *Client, _ context.Context, l leaving) ([]byte, error) { return []byte(l.text), nil }}
	webPage      = format{extension: ".html", data: func(c *Client, ctx context.Context, l leaving) ([]byte, error) {
		d, err := c.formatted(ctx, l)
		return []byte(d.Page(l.title)), err
	}}
	pdfFile = format{extension: ".pdf", data: (*Client).printed}
)

// export asks where to, and writes the note that is open there.
func (c *Client) export(f format) {
	l := c.leaving()
	name := l.id.Stem()
	if name == "" {
		name = locale.T().Get("notes-untitled")
	}
	c.cfg.Host.SaveFile(locale.T().Get("notes-export"), name+f.extension, func(path string) { c.exportTo(l, f, path) })
}

func (c *Client) exportTo(l leaving, f format, path string) {
	offloop.Call(c.ctx, c.cfg.Host, exportTimeout, func(ctx context.Context) (struct{}, error) {
		data, err := f.data(c, ctx, l)
		if err != nil {
			return struct{}{}, err
		}
		return struct{}{}, c.cfg.WriteFile(path, data)
	}, func(_ struct{}, err error) {
		t := locale.T()
		if err != nil {
			c.failed(t.Get("notes-export-failed"), err, func() { c.exportTo(l, f, path) })
			return
		}
		c.cfg.Host.Offer(t.Get("notes-exported", i18n.Str("name", filepath.Base(path))), t.Get("notes-show-in-files"), func() { c.cfg.Host.ShowInFiles(path) })
	})
}

// printed is a note as a PDF. Its pages are drawn on the loop one at a time and
// packed beside it.
func (c *Client) printed(ctx context.Context, l leaving) ([]byte, error) {
	files, err := c.pictures(ctx, l)
	if err != nil {
		return nil, err
	}
	paper := widgets.Metrics{Font: c.cfg.Font, Scale: 1}
	images := map[richtext.Picture]image.Image{}
	for p, data := range files {
		img, err := editing.DecodePicture(paper, data)
		if err != nil {
			c.cfg.Log.Printf("notes: the picture %s: %v", p.URL(), err)
			continue
		}
		images[p] = img
	}
	var out bytes.Buffer
	var pages *widget.BlockPages
	m := app.PageMargins{Top: paperMarginMM, Bottom: paperMarginMM, Left: paperMarginMM, Right: paperMarginMM}
	err = app.WritePDF(&out, app.PrintJob{
		Title: l.title,
		Setup: app.PageSetup{Paper: c.cfg.Paper, Margins: m},
		Pages: func(lay app.PageLayout) int {
			c.onPaper(ctx, func(sheet *widget.Stylesheet) {
				text := editing.NewText(paper, app.FontVariantsOf(paper.Font))
				text.AddClass("note-on-paper")
				text.AttachStylesheet(sheet)
				text.SetDocument(l.showing(func(p richtext.Picture) bool { return images[p] != nil }))
				for p, img := range images {
					text.SetPictureImage(p, img)
				}
				pages = text.Pages(widget.Size{W: lay.Printable.W, H: lay.Printable.H})
			})
			if pages == nil {
				return 0
			}
			return pages.Len()
		},
		Paint: func(cv *render.Canvas, page int, lay app.PageLayout) {
			c.onPaper(ctx, func(*widget.Stylesheet) { pages.Paint(cv, page, widget.Point{X: lay.Printable.X, Y: lay.Printable.Y}) })
		},
	})
	if err := errors.Join(ctx.Err(), err); err != nil {
		return nil, fmt.Errorf("lay the note out on paper: %w", err)
	}
	return out.Bytes(), nil
}

// onPaper runs paint on the loop with the look of a printed page and waits for
// it, or has it not run once ctx has ended.
func (c *Client) onPaper(ctx context.Context, paint func(sheet *widget.Stylesheet)) {
	var once sync.Once
	done := make(chan struct{})
	c.cfg.Host.Invoke(func() {
		once.Do(func() { c.cfg.OnPaper(paint) })
		close(done)
	})
	select {
	case <-done:
	case <-ctx.Done():
		once.Do(func() {})
	}
}
