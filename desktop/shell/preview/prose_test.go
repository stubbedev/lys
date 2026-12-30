package preview

import (
	"context"
	"encoding/base64"
	"image"
	"path/filepath"
	"testing"

	uidoc "github.com/stubbedev/lys/ui/document"
)

func TestProsePathIsAWholeLocalPath(t *testing.T) {
	for destination, want := range map[string]string{
		"/tmp/a b.png":             "/tmp/a b.png",
		"/tmp/a%20b.png":           "/tmp/a b.png",
		"~/Pictures/cat.png":       "/home/me/Pictures/cat.png",
		"file:///tmp/cat.png":      "/tmp/cat.png",
		"file://localhost/cat.png": "/cat.png",
		"file://server/cat.png":    "",
		"cat.png":                  "",
		"//server/cat.png":         "",
		"https://x.org/cat.png":    "",
		"data:image/png;base64,AA": "",
		"":                         "",
	} {
		if got := ProsePath("/home/me", destination); got != want {
			t.Errorf("%q names %q, want %q", destination, got, want)
		}
	}
}

func TestAMessagesPicturesAreItsOwnAndTheUsersFiles(t *testing.T) {
	h := newHarness(t)
	home := t.TempDir()
	data := pngData(t, gradient(160, 90))
	path := writeFile(t, filepath.Join(home, "cat.png"), data)
	writeFile(t, filepath.Join(home, "notes.txt"), []byte("text"))
	inline := "data:image/png;base64," + base64.StdEncoding.EncodeToString(data)
	src := h.src
	src.Own = func(_ context.Context, address string) ([]byte, error) {
		if address != "own:cat" {
			return nil, ErrNoPicture
		}
		return data, nil
	}
	pics := NewProsePictures(src, home, image.Pt(80, 80))
	for _, c := range []struct {
		destination string
		shows       bool
	}{
		{path, true},
		{"~/cat.png", true},
		{inline, true},
		{"own:cat", true},
		{"own:dog", false},
		{"cat.png", false},
		{"~/gone.png", false},
		{"~/notes.txt", false},
		{"https://x.org/cat.png", false},
		{"data:image/png;base64,%%%", false},
		{"data:text/plain;base64,AAAA", false},
	} {
		blocks := []uidoc.Block{uidoc.Quote{Blocks: []uidoc.Block{uidoc.Picture{Destination: c.destination}}}}
		pics.Resolve(t.Context(), blocks)
		got := blocks[0].(uidoc.Quote).Blocks[0].(uidoc.Picture)
		if !c.shows {
			if got.Image != nil {
				t.Errorf("%.40s shows a picture", c.destination)
			}
			continue
		}
		if got.Image == nil {
			t.Errorf("%.40s shows no picture", c.destination)
			continue
		}
		if b := got.Image.Bounds(); b.Dx() != 80 || b.Dy() != 45 || got.Size != image.Pt(160, 90) {
			t.Errorf("%.40s is held at %v of %v, want it scaled into 80 by 80", c.destination, b, got.Size)
		}
	}
	if held := h.src.Pictures.Held(); held != 0 {
		t.Errorf("the budget still holds %d bytes", held)
	}
}

func TestProseBeginsWithARuleRatherThanFrontMatter(t *testing.T) {
	blocks := ProseBlocks("---\ntitle: x\n---\n")
	if _, ok := blocks[0].(uidoc.Rule); !ok {
		t.Errorf("a message laid out as %#v", blocks)
	}
}

func TestAMessageKeepsItsLines(t *testing.T) {
	const src = "one\n*two*\n\n- a\n  b\n"
	for name, c := range map[string]struct {
		blocks []uidoc.Block
		want   []string
	}{
		"a message": {ProseBlocks(src), []string{"one\ntwo", "a\nb"}},
		"a file":    {fileBlocks(src), []string{"one two", "a b"}},
	} {
		item := c.blocks[1].(uidoc.List).Items[0].Blocks[0]
		for i, block := range []uidoc.Block{c.blocks[0], item} {
			if got := block.(uidoc.Paragraph).Text.Text(); got != c.want[i] {
				t.Errorf("%s has %q, want %q", name, got, c.want[i])
			}
		}
	}
}

func fileBlocks(src string) []uidoc.Block {
	blocks, _ := markdownBlocks(src, false)
	return blocks
}
