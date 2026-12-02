package preview

import (
	"image"
	"os"
	"path/filepath"
	"testing"

	"github.com/stubbedev/lys/lib/golden"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/anim"
	"github.com/stubbedev/lys/ui/widget"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/gobolditalic"
	"golang.org/x/image/font/gofont/goitalic"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/shell/apptheme"
	"github.com/stubbedev/lys/desktop/shell/treetest"
)

// goldenText is the tolerance a shot of w by h pixels of text carries.
// The same bytes render identically on a machine, but text rasterizes a
// level or two differently between runners whose font configuration
// differs, which moves a few glyph pixels and nothing else: at most a
// hundredth of the shot may differ, and a line that moved, a colour
// that changed or a block that vanished is thousands of pixels past it.
func goldenText(w, h int) golden.Tolerance {
	return golden.Tolerance{ChannelDiff: 255, MaxMismatch: w * h / 100}
}

// goldenPad is the margin around the view in a shot.
const goldenPad = 8

// goldenFiles makes the file each renderer's shot shows, every one of a
// fixed size and modification time, so the detail lines never change.
func goldenFiles(t *testing.T) map[string]string {
	t.Helper()
	dir := t.TempDir()
	picture := pngData(t, gradient(160, 90))
	picture = append(picture, make([]byte, 32<<10-len(picture))...)
	folder := filepath.Join(dir, "Holiday")
	for i, size := range []int{1500, 2500, 4096} {
		writeFile(t, filepath.Join(folder, "photo-"+string(rune('a'+i))+".jpg"), make([]byte, size))
	}
	if err := os.Chtimes(folder, stamp, stamp); err != nil {
		t.Fatal(err)
	}
	return map[string]string{
		"image":    writeFile(t, filepath.Join(dir, "sunset.png"), picture),
		"text":     writeFile(t, filepath.Join(dir, "main.go"), []byte("package main\n\nimport \"fmt\"\n\n// main greets.\nfunc main() {\n\tfmt.Println(\"hello\", 42)\n}\n")),
		"folder":   folder,
		"fallback": writeFile(t, filepath.Join(dir, "notes.thing"), make([]byte, 700)),
		"markdown": writeFile(t, filepath.Join(dir, "README.md"), []byte(goldenMarkdown)),
	}
}

// goldenMarkdown uses every construct a Markdown preview shows: headings
// of three levels, emphasis, strong, struck, code and linked text, an
// image's description, a nested and a numbered and a task list, a
// quote holding a list, a rule, a table, and fences tagged go, json and
// sh and none.
const goldenMarkdown = "# Notes\n\n" +
	"Text with *emphasis*, **strength**, ~~a strike~~, `code` and a [link](https://x.org), ![a picture](cat.png).\n\n" +
	"## Lists\n\n- one\n  - nested\n- two\n\n3. three\n4. four\n\n- [ ] open\n- [x] done\n\n" +
	"> A quote\n>\n> - with a point\n\n---\n\n" +
	"### A table\n\n| name | size |\n|:-----|-----:|\n| a.go | 12 |\n| b.go | 3,400 |\n\n" +
	"```go\nfunc main() {\n\tfmt.Println(\"hello\", 42) // greet\n}\n```\n\n" +
	"```json\n{\"name\": \"lys\", \"size\": 3, \"ok\": true}\n```\n\n" +
	"```sh\nif [ -n \"$HOME\" ]; then echo $HOME; fi # home\n```\n\n" +
	"```\nplain text, no language\n```\n"

// goldenVariants shapes strong and emphasized text in the Go family's
// own bold and italic faces. The preview resolves a family's faces
// through the installed fonts, which a runner's font set makes a
// different choice of; a shot that pinned the look would then differ by
// the heading's glyphs alone.
func goldenVariants(t *testing.T) widget.VariantFunc {
	t.Helper()
	faces := make([]*render.Typeface, 3)
	for i, data := range [][]byte{gobold.TTF, goitalic.TTF, gobolditalic.TTF} {
		f, err := render.LoadFont(data)
		if err != nil {
			t.Fatalf("golden variant face: %v", err)
		}
		faces[i] = f
	}
	return func(bold, italic bool) *render.Typeface {
		switch {
		case bold && italic:
			return faces[2]
		case bold:
			return faces[0]
		case italic:
			return faces[1]
		}
		return nil
	}
}

// goldenPalettes are the dark and light variants of the palette the
// goldens show.
var goldenPalettes = []struct {
	name       string
	appearance config.Appearance
}{{"dark", config.AppearanceDark}, {"light", config.AppearanceLight}}

// goldenShot checks the view showing path, edited by edit, under the
// shell's stylesheet in appearance against the golden name.
func goldenShot(t *testing.T, name string, appearance config.Appearance, edit func(*Config), path string) {
	t.Helper()
	prev := widget.Current()
	t.Cleanup(func() { widget.SetTheme(prev) })
	// The shot pins every face it draws: the stylesheet asks for Inter and
	// JetBrains Mono by name, and a runner's installed fonts make that a
	// different choice of face, hence different advances and a different
	// layout. The bold and italic faces come from goldenVariants.
	regular := treetest.Font(t)
	widget.SetFaceResolver(func(string, int) (render.Font, bool) { return regular, true })
	t.Cleanup(func() { widget.SetFaceResolver(nil) })
	cfg := config.Defaults()
	cfg.Styling.PaletteBaseTheme, cfg.Styling.Appearance = "catppuccin-mocha", appearance
	sheet := apptheme.New(cfg).Sheet
	h := newHarness(t)
	v := h.view(edit)
	v.markdown.SetVariants(goldenVariants(t))
	root := v.Root()
	root.AttachStylesheet(sheet)
	h.show(v, path)
	size := widget.SizeWithin(root, widget.Size{W: 1200, H: 1600})
	for range 4 {
		root.Arrange(render.Rect{X: goldenPad, Y: goldenPad, W: size.W, H: size.H})
	}
	w, hgt := size.W+2*goldenPad, size.H+2*goldenPad
	stride := render.Stride(w)
	buf := make([]byte, stride*hgt)
	cv := render.New(buf, stride, w, hgt)
	cv.Clear(cv.Rect(), widget.Current().Bg)
	root.Paint(cv)
	golden.Check(t, filepath.Join("testdata", "golden"), name, render.NRGBA(buf, stride, w, hgt), goldenText(w, hgt))
}

// Each renderer's view under the shell's stylesheet, in the dark and
// the light variant of its palette, as the goldens show it: the
// picture fitted, the code highlighted, the folder counted, a file
// nothing renders as its icon over its name and detail line, and a
// Markdown file laid out whole in a text box that holds it, its code
// colored as the code view colors code.
func TestTheRenderersInEitherTheme(t *testing.T) {
	t.Cleanup(anim.SetInstant(true))
	files := goldenFiles(t)
	tall := func(c *Config) { c.Text = image.Pt(560, 1400) }
	for _, renderer := range []string{"image", "text", "folder", "fallback", "markdown"} {
		for _, palette := range goldenPalettes {
			name := renderer + "-" + palette.name
			t.Run(name, func(t *testing.T) {
				var edit func(*Config)
				if renderer == "markdown" {
					edit = tall
				}
				goldenShot(t, name, palette.appearance, edit, files[renderer])
			})
		}
	}
}
