package docrender

import (
	"encoding/binary"
	"errors"
	"image"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	lysinter "github.com/stubbedev/lys/lib/inter"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/render/fonttest"

	"github.com/stubbedev/lys/desktop/dochelper"
	"github.com/stubbedev/lys/desktop/i18n"
)

// fixtureFont reads a font of lib/render's or lib/woff2's test fonts.
func fixtureFont(t *testing.T, lib, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", "lib", lib, "testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// openFont writes data to a file called name and has a Reader open it.
func openFont(t *testing.T, name string, data []byte) (*Reader, dochelper.Info, error) {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	r := newReader(t, time.UTC, nil)
	info, err := r.Open(dochelper.Opening{Path: path}, reading)
	t.Cleanup(func() {
		if err := r.Close(); err != nil {
			t.Error(err)
		}
	})
	return r, info, err
}

// specimenOf is the specimen r has open.
func specimenOf(t *testing.T, r *Reader) *specimen {
	t.Helper()
	s, ok := r.d.(*specimen)
	if !ok {
		t.Fatalf("the reader opened a %T, want a specimen", r.d)
	}
	return s
}

// rowsOf are the texts of page's rows, and the sizes they are set at.
func rowsOf(p specimenPage) ([]string, []float64) {
	var texts []string
	var sizes []float64
	for _, r := range p.rows {
		texts = append(texts, r.text)
		sizes = append(sizes, r.px)
	}
	return texts, sizes
}

var english = func() words {
	w, err := wordsOf(nil)
	if err != nil {
		panic(err)
	}
	return w
}()

// wrapped is text as face at px wraps it to a specimen page's measure.
func wrapped(face *render.Typeface, text string, px float64) []string {
	return face.Wrap(text, specimenWidth-2*specimenMargin, px)
}

// A font of one style opens as one page: its family's name, set in
// Inter and dim, then the sample line at each of specimenSizes and the
// specimen's lines, set in the face itself and wrapped to the page's
// measure; a TTF and a WOFF2 alike.
// The page's text is its rows, each character boxed within the page.
func TestAFontOpensAsItsSpecimen(t *testing.T) {
	sample := english.say("preview-font-sample")
	inter, err := render.LoadFont(lysinter.Regular)
	if err != nil {
		t.Fatal(err)
	}
	wantTexts := []string{"Inter"}
	wantSizes := []float64{headingPx}
	for _, px := range specimenSizes {
		rows := wrapped(inter, sample, px)
		if px == specimenSizes[0] && len(rows) < 2 {
			t.Fatalf("the sample line at %vpt fits on one row of the page's measure", px)
		}
		for _, row := range rows {
			wantTexts, wantSizes = append(wantTexts, row), append(wantSizes, px)
		}
	}
	for _, l := range specimenLines {
		wantTexts, wantSizes = append(wantTexts, l), append(wantSizes, specimenLinePx)
	}
	for name, data := range map[string][]byte{"Inter.ttf": lysinter.Regular, "Inter.woff2": fixtureFont(t, "woff2", "inter.woff2")} {
		r, info, err := openFont(t, name, data)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if info.Pages() != 1 || info.Sizes[0].W != specimenWidth || info.Layout != dochelper.Paged || len(info.Outline) != 0 {
			t.Fatalf("%s holds %+v, want one page %d wide", name, info, specimenWidth)
		}
		s := specimenOf(t, r)
		texts, sizes := rowsOf(s.pages[0])
		if !slices.Equal(texts, wantTexts) || !slices.Equal(sizes, wantSizes) {
			t.Errorf("%s's specimen sets %q at %v, want %q at %v", name, texts, sizes, wantTexts, wantSizes)
		}
		for i, row := range s.pages[0].rows {
			heading := i == 0
			if row.face.Family() != "Inter" || (row.colour == dimInk) != heading {
				t.Errorf("%s's row %q is set in %s, dim %v", name, row.text, row.face.Family(), row.colour == dimInk)
			}
			if w := row.face.Shape(row.text, row.px).Advance(); w > specimenWidth-2*specimenMargin {
				t.Errorf("%s's row %q is %v wide, past the measure", name, row.text, w)
			}
		}
		text, err := r.Text(0)
		if err != nil {
			t.Fatal(err)
		}
		page := dochelper.Box{X1: info.Sizes[0].W, Y1: info.Sizes[0].H}
		var said []string
		for _, l := range text.Lines {
			said = append(said, lineText(l))
			for _, c := range l.Chars {
				if c.Box.X0 < page.X0 || c.Box.X1 > page.X1 || c.Box.Y0 < 0 || c.Box.Y1 > page.Y1 || c.Box.X1 < c.Box.X0 {
					t.Errorf("%s: %q lies at %+v, outside its page %+v", name, c.Rune, c.Box, page)
				}
			}
		}
		if !slices.Equal(said, wantTexts) {
			t.Errorf("%s's page says %q, want %q", name, said, wantTexts)
		}
	}
}

// A font collection opens as a page for each face it holds, and a
// variable font for each of its named instances, each page under the
// style's family and name, its sample set in that style at its
// coordinates; the outline names each style's page.
func TestAFontOpensAsAPageForEachStyle(t *testing.T) {
	quicksand := fixtureFont(t, "render", "Quicksand-VF.ttf")
	ttc, err := fonttest.Collection(lysinter.Regular, fixtureFont(t, "render", "Cantarell-Regular.ttf"), quicksand)
	if err != nil {
		t.Fatal(err)
	}
	type style struct {
		name, family string
		variations   []render.Variation
	}
	var instances []style
	for i, name := range []string{"Light", "Regular", "Medium", "SemiBold", "Bold"} {
		instances = append(instances, style{"Quicksand " + name, "Quicksand", []render.Variation{{Tag: "wght", Value: float32(300 + 100*i)}}})
	}
	for name, tc := range map[string]struct {
		data []byte
		want []style
	}{
		"Quicksand.ttf": {quicksand, instances},
		"Fonts.ttc":     {ttc, append([]style{{"Inter Regular", "Inter", nil}, {"Cantarell Regular", "Cantarell", nil}}, instances...)},
	} {
		r, info, err := openFont(t, name, tc.data)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if info.Pages() != len(tc.want) || len(info.Outline) != len(tc.want) {
			t.Fatalf("%s holds %d pages and %d outline entries, want %d", name, info.Pages(), len(info.Outline), len(tc.want))
		}
		s := specimenOf(t, r)
		for i, want := range tc.want {
			rows := s.pages[i].rows
			if o := info.Outline[i]; o.Title != want.name || o.Page != i {
				t.Errorf("%s's outline entry %d is %+v, want %q on page %d", name, i, o, want.name, i)
			}
			sampled := len(wrapped(rows[1].face, english.say("preview-font-sample"), specimenStylePx))
			if len(rows) != 1+sampled+len(specimenLines) || rows[0].text != want.name || rows[1].px != specimenStylePx {
				t.Errorf("%s's page %d sets %d rows under %q, want %d under %q", name, i+1, len(rows), rows[0].text, 1+sampled+len(specimenLines), want.name)
				continue
			}
			if face := rows[1].face; face.Family() != want.family || !slices.Equal(face.Variations(), want.variations) {
				t.Errorf("%s's page %d sets its sample in %s at %v, want %s at %v", name, i+1, face.Family(), face.Variations(), want.family, want.variations)
			}
		}
	}
}

// A font of more than FontStyles styles opens as its first FontStyles,
// the last page saying the rest are left out.
func TestAFontOpensAsItsFirstStylesAlone(t *testing.T) {
	quicksand := fixtureFont(t, "render", "Quicksand-VF.ttf")
	copies := make([][]byte, FontStyles/5+1)
	for i := range copies {
		copies[i] = quicksand
	}
	ttc, err := fonttest.Collection(copies...)
	if err != nil {
		t.Fatal(err)
	}
	r, info, err := openFont(t, "Many.ttc", ttc)
	if err != nil {
		t.Fatal(err)
	}
	if info.Pages() != FontStyles {
		t.Fatalf("Many.ttc holds %d pages, want %d", info.Pages(), FontStyles)
	}
	rows := specimenOf(t, r).pages[FontStyles-1].rows
	want := english.say("preview-font-styles-more", i18n.Str("shown", english.l.Integer(FontStyles)))
	if last := rows[len(rows)-1]; last.text != want || last.colour != dimInk {
		t.Errorf("the last page ends %q, want %q", last.text, want)
	}
	for _, p := range specimenOf(t, r).pages[:FontStyles-1] {
		if texts, _ := rowsOf(p); slices.Contains(texts, want) {
			t.Errorf("a page before the last says %q", want)
		}
	}
}

// A file that begins as a font and does not read as one is damaged, and
// one past FontBytes too large; a file that does not begin as a font,
// whatever it is called, opens as a document.
func TestAFontThatDoesNotReadFails(t *testing.T) {
	ttc, err := fonttest.Collection(lysinter.Regular)
	if err != nil {
		t.Fatal(err)
	}
	damaged := slices.Clone(ttc)
	binary.BigEndian.PutUint32(damaged[12:], uint32(len(ttc)))
	huge := append([]byte("OTTO"), make([]byte, FontBytes)...)
	for name, tc := range map[string]struct {
		data []byte
		want error
	}{
		"damaged.ttc": {damaged, dochelper.ErrDamaged},
		"empty.ttc":   {[]byte("ttcf\x00\x01\x00\x00\x00\x00\x00\x00"), dochelper.ErrDamaged},
		"fake.ttf":    {[]byte("\x00\x01\x00\x00 and nothing a font holds"), dochelper.ErrDamaged},
		"fake.woff2":  {[]byte("wOF2 not a font either, though it starts like one"), dochelper.ErrDamaged},
		"huge.otf":    {huge, dochelper.ErrTooLarge},
	} {
		if _, _, err := openFont(t, name, tc.data); !errors.Is(err, tc.want) {
			t.Errorf("opening %s = %v, want %v", name, err, tc.want)
		}
	}
	r, _, err := openFont(t, "note.ttf", []byte("not a font at all"))
	if _, isDoc := r.d.(*Document); err != nil || !isDoc {
		t.Errorf("a .ttf that does not begin as a font opens as %T, %v, want a document", r.d, err)
	}
}

// A tile of a specimen page is drawn on paper, the rows reaching into
// it in ink and nothing past them: the sample row's band holds ink,
// the margin left of it and the band under the last row none.
func TestASpecimenTileDrawsItsRows(t *testing.T) {
	r, info, err := openFont(t, "Inter.ttf", lysinter.Regular)
	if err != nil {
		t.Fatal(err)
	}
	const scale = 1.5
	size := info.Sizes[0].At(scale)
	tile := dochelper.Tile{Scale: scale, Rect: image.Rectangle{Max: size}}
	if err := info.CheckTile(tile); err != nil {
		t.Fatal(err)
	}
	img, err := r.Render(tile)
	if err != nil {
		t.Fatal(err)
	}
	if img.Rect.Size() != size {
		t.Fatalf("the tile is %v, want %v", img.Rect.Size(), size)
	}
	inked := func(rect image.Rectangle) int {
		n := 0
		for y := rect.Min.Y; y < rect.Max.Y; y++ {
			for x := rect.Min.X; x < rect.Max.X; x++ {
				if c := img.RGBAAt(x, y); c.R < 128 {
					n++
				}
			}
		}
		return n
	}
	rows := specimenOf(t, r).pages[0].rows
	sample := rows[1]
	band := image.Rect(0, int((sample.baseline-sample.ascent)*scale), size.X, int((sample.baseline+sample.descent)*scale))
	if inked(band) == 0 {
		t.Errorf("the sample row's band %v holds no ink", band)
	}
	if n := inked(image.Rect(0, 0, int(specimenMargin*scale)-2, size.Y)); n != 0 {
		t.Errorf("the left margin holds %d inked pixels", n)
	}
	last := rows[len(rows)-1]
	if n := inked(image.Rect(0, int((last.baseline+last.descent)*scale)+2, size.X, size.Y)); n != 0 {
		t.Errorf("under the last row lie %d inked pixels", n)
	}
	if c := img.RGBAAt(0, 0); c.R != 255 || c.G != 255 || c.B != 255 || c.A != 255 {
		t.Errorf("the paper is %v, want white", c)
	}
	part := dochelper.Tile{Scale: scale, Rect: image.Rect(10, band.Min.Y, 200, band.Max.Y)}
	piece, err := r.Render(part)
	if err != nil {
		t.Fatal(err)
	}
	for y := range part.Rect.Dy() {
		for x := range part.Rect.Dx() {
			if piece.RGBAAt(x, y) != img.RGBAAt(part.Rect.Min.X+x, part.Rect.Min.Y+y) {
				t.Fatalf("the tile %v differs from the whole page at %d,%d", part.Rect, x, y)
			}
		}
	}
	if links, err := r.Links(0); err != nil || len(links) != 0 {
		t.Errorf("a specimen leads to %v, %v", links, err)
	}
	if _, err := r.Attachment("a/b"); err == nil || !strings.Contains(err.Error(), "no attachment") {
		t.Errorf("a specimen hands over an attachment: %v", err)
	}
}
