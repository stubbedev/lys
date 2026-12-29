package client

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"io/fs"
	"net/http"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/shell/offloop"
	"github.com/stubbedev/lys/desktop/shell/widgets"
	"github.com/stubbedev/lys/lib/frontmatter"
	"github.com/stubbedev/lys/lib/link"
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
		if data, ok := c.picture(home, l.id, p.URL()); ok {
			out[p] = data
		}
	}
	return out, nil
}

// picture is the file at the address of a picture in the note id, false for one
// that is not in home, the folder of the notes.
func (c *Client) picture(home string, id notesapi.ID, address string) ([]byte, bool) {
	file, beside := id.Beside(address)
	if !beside {
		return nil, false
	}
	at, err := within(home, filepath.Join(home, file))
	var data []byte
	if err == nil {
		data, err = c.cfg.ReadFile(at)
	}
	if err != nil {
		c.cfg.Log.Printf("notes: the picture %s: %v", file, err)
	}
	return data, err == nil
}

// formatted is a note with the pictures of its folder in it, and the others,
// which are left out.
func (c *Client) formatted(ctx context.Context, l leaving) (d richtext.Doc, without []string, err error) {
	files, err := c.pictures(ctx, l)
	if err != nil {
		return richtext.Doc{}, nil, err
	}
	held := map[richtext.Picture]richtext.Picture{}
	for p, data := range files {
		kind := http.DetectContentType(data)
		if !mediatype.IsImage(kind) {
			c.cfg.Log.Printf("notes: the picture %s is %s", p.URL(), kind)
			continue
		}
		if held[p], err = richtext.PictureAt(urischeme.DataURL(kind, data), p.Name()); err != nil {
			return richtext.Doc{}, nil, err
		}
	}
	d, without = l.showing(func(p richtext.Picture) bool { return !held[p].IsZero() })
	return d.WithPictures(func(p richtext.Picture) richtext.Picture { return held[p] }), without, nil
}

// showing is the note as it reads with those of its pictures that there reports,
// and the names of the others.
func (l leaving) showing(there func(richtext.Picture) bool) (d richtext.Doc, without []string) {
	d = l.document().WithoutPictures(func(p richtext.Picture) bool {
		if there(p) {
			return false
		}
		without = append(without, pictureName(p.Name(), p.URL()))
		return true
	})
	return d, without
}

// pictureName is what a picture is called by, its file for one without a name.
func pictureName(name, address string) string {
	if name != "" {
		return name
	}
	return filepath.Base(address)
}

// copyMarkdown puts the note that is open on the clipboard as it is written.
func (c *Client) copyMarkdown() { c.copies(transfer.Text(c.leaving().text), c.copyMarkdown) }

// copyFormatted puts it there as other programs format text.
func (c *Client) copyFormatted() {
	l := c.leaving()
	ask(c, func(ctx context.Context) (transfer.Content, error) {
		d, _, err := c.formatted(ctx, l)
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
	// files is what a note is at a path.
	files func(c *Client, ctx context.Context, l leaving, path string) (exported, error)
}

// exported is a note on its way into files, the note itself the last of them.
type exported struct {
	// folder is made for the pictures, "" where there are none beside the note.
	folder string
	files  []exportedFile
	// without are the pictures that are left out, by their names.
	without []string
}

type exportedFile struct {
	path string
	data []byte
}

var (
	markdownFile = format{extension: notesapi.Extension, files: (*Client).markdown}
	webPage      = format{extension: ".html", files: func(c *Client, ctx context.Context, l leaving, path string) (exported, error) {
		d, without, err := c.formatted(ctx, l)
		return exported{files: []exportedFile{{path, []byte(d.Page(l.title))}}, without: without}, err
	}}
	pdfFile = format{extension: ".pdf", files: (*Client).printed}
)

// markdown is a note as it is written, with its pictures in a folder beside it
// that has its name.
func (c *Client) markdown(ctx context.Context, l leaving, path string) (exported, error) {
	home, err := c.cfg.Service.Home(ctx)
	if err != nil {
		return exported{}, err
	}
	folder := strings.TrimSuffix(path, filepath.Ext(path))
	if folder == path {
		folder += "-files"
	}
	var out exported
	moved, taken := map[string]string{}, map[string]bool{}
	text := richtext.ReadMarkdown(l.text).WithPictureAddresses(func(address string) string {
		if to, ok := moved[address]; ok {
			return to
		}
		moved[address] = address
		file, beside := l.id.Beside(address)
		if !beside {
			return address
		}
		data, ok := c.picture(home, l.id, address)
		if !ok {
			out.without = append(out.without, filepath.Base(file))
			return address
		}
		out.folder = folder
		name := free(filepath.Base(file), taken)
		out.files = append(out.files, exportedFile{filepath.Join(folder, name), data})
		moved[address] = link.Escape(filepath.Base(folder) + "/" + name)
		return moved[address]
	}).Markdown()
	out.files = append(out.files, exportedFile{path, []byte(text)})
	return out, nil
}

// free is name, or the first after it by number that is not among taken.
func free(name string, taken map[string]bool) string {
	stem, ext := strings.TrimSuffix(name, filepath.Ext(name)), filepath.Ext(name)
	for n := 2; taken[strings.ToLower(name)]; n++ {
		name = fmt.Sprintf("%s %d%s", stem, n, ext)
	}
	taken[strings.ToLower(name)] = true
	return name
}

// export asks where to, and writes the note that is open there.
func (c *Client) export(f format) {
	l := c.leaving()
	name := l.id.Stem()
	if name == "" {
		name = locale.T().Get("notes-untitled")
	}
	c.cfg.Host.SaveFile(locale.T().Get("notes-export"), name+f.extension, func(path string) { c.exportTo(l, f, path, keepOthers) })
}

// overwrite is what becomes of other files where the pictures of a note go. The
// file of the note itself was asked about where it was chosen.
type overwrite uint8

const (
	keepOthers overwrite = iota
	replaceOthers
)

// errTaken is a picture that would take the place of another file.
var errTaken = errors.New("another file is in its place")

func (c *Client) exportTo(l leaving, f format, path string, o overwrite) {
	offloop.Call(c.ctx, c.cfg.Host, exportTimeout, func(ctx context.Context) (exported, error) {
		e, err := f.files(c, ctx, l, path)
		if err != nil {
			return e, err
		}
		return e, c.write(e, o)
	}, func(e exported, err error) {
		t := locale.T()
		switch {
		case errors.Is(err, errTaken):
			c.cfg.Log.Printf("notes: export to %s: %v", path, err)
			c.cfg.Host.Offer(t.Get("notes-export-taken", i18n.Str("folder", filepath.Base(e.folder))), t.Get("notes-replace"), func() { c.exportTo(l, f, path, replaceOthers) })
		case err != nil:
			c.failed(t.Get("notes-export-failed"), err, func() { c.exportTo(l, f, path, o) })
		default:
			said := t.Get("notes-exported", i18n.Str("name", filepath.Base(path)))
			if len(e.without) > 0 {
				said = t.Get("notes-exported-without", i18n.Str("name", filepath.Base(path)), i18n.Str("pictures", some(e.without)))
			}
			c.cfg.Host.Offer(said, t.Get("notes-show-in-files"), func() { c.cfg.Host.ShowInFiles(path) })
		}
	})
}

// write puts the files of e in place, none where another is in the place of a
// picture and stays.
func (c *Client) write(e exported, o overwrite) error {
	pictures := e.files[:len(e.files)-1]
	if o == keepOthers {
		for _, f := range pictures {
			there, err := c.cfg.ReadFile(f.path)
			if err == nil && !bytes.Equal(there, f.data) {
				return fmt.Errorf("%s: %w", f.path, errTaken)
			}
			if err != nil && !errors.Is(err, fs.ErrNotExist) {
				return err
			}
		}
	}
	if e.folder != "" {
		if err := c.cfg.MakeFolder(e.folder); err != nil {
			return err
		}
	}
	for _, f := range e.files {
		if err := c.cfg.WriteFile(f.path, f.data); err != nil {
			return err
		}
	}
	return nil
}

// namedWithout is how many of the pictures that were left out are named.
const namedWithout = 3

func some(names []string) string {
	if len(names) > namedWithout {
		names = append(slices.Clone(names[:namedWithout]), "…")
	}
	return strings.Join(names, ", ")
}

// printed is a note as a PDF. Its pages are drawn on the loop one at a time and
// packed beside it.
func (c *Client) printed(ctx context.Context, l leaving, path string) (exported, error) {
	files, err := c.pictures(ctx, l)
	if err != nil {
		return exported{}, err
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
	shown, without := l.showing(func(p richtext.Picture) bool { return images[p] != nil })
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
				text.SetDocument(shown)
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
			c.onPaper(ctx, func(*widget.Stylesheet) { widget.PaintPage(cv, pages, page, corner(lay)) })
		},
		Text: func(page int, lay app.PageLayout) (text []widget.PrintedText, links []widget.PrintedLink) {
			c.onPaper(ctx, func(*widget.Stylesheet) { text, links = pages.Text(page, corner(lay)) })
			return text, links
		},
	})
	if err := errors.Join(ctx.Err(), err); err != nil {
		return exported{}, fmt.Errorf("lay the note out on paper: %w", err)
	}
	return exported{files: []exportedFile{{path, out.Bytes()}}, without: without}, nil
}

// corner is where what is printed on a page starts.
func corner(lay app.PageLayout) widget.Point {
	return widget.Point{X: lay.Printable.X, Y: lay.Printable.Y}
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
