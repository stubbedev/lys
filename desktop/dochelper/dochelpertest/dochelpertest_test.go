package dochelpertest_test

import (
	"errors"
	"image"
	"os"
	"path/filepath"
	"testing"

	"github.com/stubbedev/lys/lib/testhome"

	"github.com/stubbedev/lys/desktop/dochelper"
	"github.com/stubbedev/lys/desktop/dochelper/dochelpertest"
)

func TestMain(m *testing.M) {
	dochelpertest.RunIfServing()
	testhome.Run(m)
}

func fixture(name string) string {
	return filepath.Join("..", "..", "docrender", "testdata", name)
}

// The test binary installed as lys-docthumb serves a document, though
// its build cannot hold it to the serving memory, and fails one it
// cannot read with the error docrender tells it by.
func TestTheInstalledTestBinaryServesDocuments(t *testing.T) {
	open := dochelper.Opener(dochelpertest.Installed(t))
	c := open(dochelper.Opening{Path: fixture("cairo.pdf")})
	t.Cleanup(func() { _ = c.Close() })
	info, err := c.Info()
	if err != nil {
		t.Fatalf("opening cairo.pdf: %v", err)
	}
	if info.Pages() == 0 {
		t.Fatal("cairo.pdf served with no pages")
	}
	tile := dochelper.Tile{Page: 0, Scale: 0.25, Rect: image.Rect(0, 0, 16, 16)}
	img, err := c.Render(tile)
	if err != nil {
		t.Fatalf("rendering %+v of cairo.pdf: %v", tile, err)
	}
	if img.Rect.Size() != tile.Rect.Size() {
		t.Errorf("rendering %+v of cairo.pdf drew %v, want %v", tile, img.Rect.Size(), tile.Rect.Size())
	}
	enc := open(dochelper.Opening{Path: fixture("encrypted.pdf")})
	t.Cleanup(func() { _ = enc.Close() })
	if _, err := enc.Info(); !errors.Is(err, dochelper.ErrEncrypted) {
		t.Errorf("opening encrypted.pdf = %v, want ErrEncrypted", err)
	}
}

// The test binary serving documents links the renderer, which
// LinksRenderer finds in its function table.
func TestTheServingTestBinaryLinksTheRenderer(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	if links, err := dochelper.LinksRenderer(exe); err != nil || !links {
		t.Errorf("the serving test binary links the renderer %v, %v", links, err)
	}
}
