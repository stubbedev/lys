package doc

import (
	"errors"
	"image/color"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/iwa"
	"github.com/stubbedev/lys/lib/iwa/iwatest"
	"github.com/stubbedev/lys/lib/third_party/folio/html"
)

// writeFiles writes files under dir.
func writeFiles(t *testing.T, dir string, files map[string][]byte) {
	t.Helper()
	for name, b := range files {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, b, 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

// An iWork document shows the preview it carries, as a zip or as a
// package directory: a current one its first page's picture, at its
// size, once its document's archive reads whole; an older one its full
// Preview.pdf, its text read.
func TestAnIWorkDocumentShowsItsPreview(t *testing.T) {
	pages := iwatest.Pages(64, 48, color.NRGBA{255, 0, 0, 255})
	dir := filepath.Join(t.TempDir(), "notes.pages")
	writeFiles(t, dir, pages)
	for name, open := range map[string]func() (Document, error){
		"zip":     func() (Document, error) { return Load(iwatest.Zip(pages)) },
		"package": func() (Document, error) { return Open(dir, html.Plain) },
	} {
		t.Run(name, func(t *testing.T) {
			d, err := open()
			if err != nil {
				t.Fatal(err)
			}
			defer d.Close()
			if d.Kind() != KindSVG || d.NumPages() != 1 {
				t.Fatalf("the document is %v of %d pages, want its preview's one", d.Kind(), d.NumPages())
			}
			p, err := d.Page(0)
			if err != nil {
				t.Fatal(err)
			}
			if b := p.Bounds(); b.X1-b.X0 != 64 || b.Y1-b.Y0 != 48 {
				t.Errorf("the page is %gx%g, want its preview's 64x48", b.X1-b.X0, b.Y1-b.Y0)
			}
			img, err := p.ImageDPI(96)
			if err != nil {
				t.Fatal(err)
			}
			if c := img.RGBAAt(32, 24); c.R < 240 || c.G > 20 || c.B > 20 {
				t.Errorf("the preview's middle is %v, want red", c)
			}
		})
	}
	old, err := Load(iwatest.Zip(iwatest.OldPages("An older page")))
	if err != nil {
		t.Fatal(err)
	}
	defer old.Close()
	if old.Kind() != KindPDF {
		t.Fatalf("the older document is %v, want its Preview.pdf", old.Kind())
	}
	p, err := old.Page(0)
	if err != nil {
		t.Fatal(err)
	}
	if text, err := p.Text(); err != nil || !strings.Contains(text, "An older page") {
		t.Errorf("the older document's preview reads %q (%v), want its text", text, err)
	}
}

// An iWork document whose archive does not read is damaged, as the
// archive's error says, and one carrying no preview is unsupported.
func TestAnIWorkDocumentWithoutItsPreviewOrWholeArchiveFails(t *testing.T) {
	damaged := iwatest.Pages(8, 8, color.NRGBA{A: 255})
	damaged["Index/Document.iwa"] = damaged["Index/Document.iwa"][:10]
	if _, err := Load(iwatest.Zip(damaged)); !errors.Is(err, iwa.ErrInvalid) {
		t.Errorf("a document of a cut archive opens with %v, want the archive invalid", err)
	}
	bare := iwatest.Pages(8, 8, color.NRGBA{A: 255})
	delete(bare, "preview.jpg")
	if _, err := Load(iwatest.Zip(bare)); !errors.Is(err, ErrUnsupported) {
		t.Errorf("a document of no preview opens with %v, want unsupported", err)
	}
}
