package docrender

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"io"
	"math"
	"os"
	"slices"
	"strings"

	lysinter "github.com/stubbedev/lys/lib/inter"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/woff2"

	"github.com/stubbedev/lys/desktop/dochelper"
	"github.com/stubbedev/lys/desktop/i18n"
)

// What a specimen reads: a font file of at most FontBytes, and its
// first FontStyles styles.
const (
	FontBytes  = 32 << 20
	FontStyles = 64
)

// fontMagics are what a font file begins with: a TrueType font, an
// OpenType font, Apple's TrueType and PostScript fonts, a collection, a
// WOFF and a WOFF2 font.
var fontMagics = [...]string{"\x00\x01\x00\x00", "OTTO", "true", "typ1", "ttcf", "wOFF", woff2.Signature}

// What a specimen page is made of, in points: its width and margin, the
// size its headings are set at, the sizes its sample line shows at for
// a font of one style, the size of that line for a font of several,
// and the lines set under it, at specimenLinePx. A row is followed by a
// gap of rowGap of its size.
const (
	specimenWidth   = 640
	specimenMargin  = 32
	headingPx       = 16
	specimenLinePx  = 20
	specimenStylePx = 32
	rowGap          = 0.25
)

var (
	specimenSizes = [...]float64{48, 32, 24, 16, 12}
	specimenLines = [...]string{"ABCDEFGHIJKLMNOPQRSTUVWXYZ", "abcdefghijklmnopqrstuvwxyz", "0123456789 .,:;!?&@#%()[]{}"}
)

// The colours a specimen is drawn in: the page, a style's lines and a
// heading.
var (
	paper  = render.RGB(255, 255, 255)
	ink    = render.RGB(0x1a, 0x1a, 0x1a)
	dimInk = render.RGB(0x6e, 0x6e, 0x6e)
)

// maxRise is how many times its size a row reaches above or below its
// baseline at most.
const maxRise = 4

// isFontFile reports whether the file at path begins as a font file
// does.
func isFontFile(path string) (bool, error) {
	f, err := os.Open(path) //nolint:gosec // the file the helper was asked to open
	if err != nil {
		return false, fmt.Errorf("docrender: opening %s: %w", path, err)
	}
	defer f.Close()
	var head [4]byte
	if _, err := io.ReadFull(f, head[:]); err != nil {
		if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
			return false, nil
		}
		return false, fmt.Errorf("docrender: reading %s: %w", path, err)
	}
	return slices.Contains(fontMagics[:], string(head[:])), nil
}

// specimen is a font file's specimen, a page of it for each of the
// file's styles, or one page for a font of a single style, laid out at
// specimenWidth: its rows on each page, and for a font of several
// styles the outline naming the page of each.
type specimen struct {
	path    string
	pages   []specimenPage
	outline []dochelper.Outline
}

// specimenPage is a page of a specimen: its rows and its height.
type specimenPage struct {
	rows   []specimenRow
	height float64
}

// specimenRow is one line of a page: its text set in face at px points
// in colour, its baseline down the page, and how far it reaches above
// and below it.
type specimenRow struct {
	face            *render.Typeface
	px              float64
	text            string
	colour          render.Color
	baseline        float64
	ascent, descent float64
}

// specimenStyle is one style of a font file, a face or a named
// instance, and its family and style name.
type specimenStyle struct {
	name string
	face *render.Typeface
}

// openSpecimen reads the font file at path, of at most FontBytes, a
// WOFF2 font unpacked, and lays out its specimen in w's words: every
// style it holds, the faces of a collection and the named instances of
// a variable font, up to FontStyles of them, and a line saying so when
// it holds more. A file past FontBytes is ErrTooLarge, and one that
// does not read as a font ErrDamaged.
func openSpecimen(path string, w words) (_ *specimen, err error) {
	what := "reading the font " + path
	defer recovered(&err, what)
	data, err := readFont(path, what)
	if err != nil {
		return nil, err
	}
	if bytes.HasPrefix(data, []byte(woff2.Signature)) {
		if data, err = woff2.Decode(data); err != nil {
			return nil, classify(what, err)
		}
	}
	faces, total, err := render.LoadFonts(data, FontStyles)
	if err != nil {
		return nil, fmt.Errorf("%w: %s: %w", dochelper.ErrDamaged, what, err)
	}
	if len(faces) == 0 {
		return nil, fmt.Errorf("%w: %s: it holds no font", dochelper.ErrDamaged, what)
	}
	heading, err := render.LoadFont(lysinter.Regular)
	if err != nil {
		return nil, fmt.Errorf("docrender: the face a specimen's headings are set in: %w", err)
	}
	styles, more := stylesOf(faces, total)
	return layOut(path, heading, styles, more, w), nil
}

// readFont reads the font file at path, for doing what, of at most
// FontBytes.
func readFont(path, what string) ([]byte, error) {
	f, err := os.Open(path) //nolint:gosec // the file the helper was asked to open
	if err != nil {
		return nil, fmt.Errorf("docrender: %s: %w", what, err)
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, FontBytes+1))
	if err != nil {
		return nil, fmt.Errorf("docrender: %s: %w", what, err)
	}
	if len(data) > FontBytes {
		return nil, fmt.Errorf("%w: %s: over %d bytes", dochelper.ErrTooLarge, what, FontBytes)
	}
	return data, nil
}

// stylesOf are the styles of faces, the first of the total a font file
// holds: each face, else each of its named instances, named by its
// family and style, the first FontStyles of them; more is whether the
// file holds others.
func stylesOf(faces []*render.Typeface, total int) ([]specimenStyle, bool) {
	more := total > len(faces)
	styles := make([]specimenStyle, 0, len(faces))
	for _, face := range faces {
		named := face.NamedInstances(FontStyles - len(styles) + 1)
		if len(named) == 0 {
			named = []render.NamedInstance{{Name: face.Style()}}
		}
		for _, n := range named {
			if len(styles) == FontStyles {
				return styles, true
			}
			styles = append(styles, specimenStyle{name: strings.TrimSpace(face.Family() + " " + n.Name), face: face.WithVariations(n.Variations...)})
		}
	}
	return styles, more
}

// layOut is the specimen of styles, the headings set in heading and
// said in w's words. A font of one style shows on one page its family's
// name, the sample line at specimenSizes, then specimenLines, all set
// in the face. A font of several shows each style on a page of its own,
// its name, the sample line at specimenStylePx and specimenLines, set
// in that style, and says at the end of the last when it leaves styles
// out.
func layOut(path string, heading *render.Typeface, styles []specimenStyle, more bool, w words) *specimen {
	sample := w.say("preview-font-sample")
	s := &specimen{path: path}
	if len(styles) == 1 && !more {
		face := styles[0].face
		var p pageLayout
		p.add(heading, headingPx, face.Family(), dimInk)
		for _, size := range specimenSizes {
			p.add(face, size, sample, ink)
		}
		p.lines(face)
		s.pages = []specimenPage{p.page()}
		return s
	}
	s.pages = make([]specimenPage, len(styles))
	s.outline = make([]dochelper.Outline, len(styles))
	for i, st := range styles {
		var p pageLayout
		p.add(heading, headingPx, st.name, dimInk)
		p.add(st.face, specimenStylePx, sample, ink)
		p.lines(st.face)
		if more && i == len(styles)-1 {
			p.add(heading, headingPx, w.say("preview-font-styles-more", i18n.Str("shown", w.l.Integer(int64(len(styles))))), dimInk)
		}
		s.pages[i] = p.page()
		s.outline[i] = dochelper.Outline{Title: st.name, Page: i}
	}
	return s
}

// pageLayout is a specimen page being laid out: its rows so far, and
// how far down the page the next one starts.
type pageLayout struct {
	rows []specimenRow
	y    float64
}

// add sets text in face at px points in colour, wrapped to the page's
// measure, under the rows laid out so far.
func (p *pageLayout) add(face *render.Typeface, px float64, text string, colour render.Color) {
	if p.y == 0 {
		p.y = specimenMargin
	}
	for _, line := range face.Wrap(text, specimenWidth-2*specimenMargin, px) {
		shaped := face.Shape(line, px)
		r := specimenRow{face: face, px: px, text: line, colour: colour, ascent: reach(shaped.Ascent(), px), descent: reach(shaped.Descent(), px)}
		r.baseline = p.y + r.ascent
		p.y = r.baseline + r.descent + rowGap*px
		p.rows = append(p.rows, r)
	}
}

// lines sets specimenLines in face at specimenLinePx.
func (p *pageLayout) lines(face *render.Typeface) {
	for _, line := range specimenLines {
		p.add(face, specimenLinePx, line, ink)
	}
}

// page is the page laid out, as tall as its rows and its margins.
func (p *pageLayout) page() specimenPage {
	height := float64(2 * specimenMargin)
	if n := len(p.rows); n > 0 {
		last := p.rows[n-1]
		height = last.baseline + last.descent + specimenMargin
	}
	return specimenPage{rows: p.rows, height: height}
}

// reach is how far a line set at px reaches above or below its
// baseline as a face says, held within maxRise times px: a face that
// says nothing sensible of itself reaches px.
func reach(v, px float64) float64 {
	if math.IsNaN(v) || v < 0 {
		return px
	}
	return min(v, maxRise*px)
}

// Info is what the specimen holds: its pages, each specimenWidth wide,
// and for a font of several styles the outline naming the page of each.
func (s *specimen) Info() (dochelper.Info, error) {
	info := dochelper.Info{Sizes: make([]dochelper.Size, len(s.pages)), Outline: s.outline}
	for i, p := range s.pages {
		info.Sizes[i] = dochelper.Size{W: specimenWidth, H: p.height}
	}
	return info, nil
}

// RenderTile draws tile t of its page, which the specimen's Info
// allows: the rows that reach into it, on paper.
func (s *specimen) RenderTile(t dochelper.Tile) (_ *image.RGBA, err error) {
	what := fmt.Sprintf("drawing %v of page %d of the specimen of %s at %g", t.Rect, t.Page+1, s.path, t.Scale)
	defer recovered(&err, what)
	size := t.Rect.Size()
	img := image.NewRGBA(image.Rectangle{Max: size})
	cv := render.New(img.Pix, img.Stride, size.X, size.Y)
	cv.Clear(render.Rect{W: size.X, H: size.Y}, paper)
	top, bottom := float64(t.Rect.Min.Y)/t.Scale, float64(t.Rect.Max.Y)/t.Scale
	x := int(math.Round(specimenMargin*t.Scale)) - t.Rect.Min.X
	for _, r := range s.pages[t.Page].rows {
		if r.baseline+r.descent+r.px < top || r.baseline-r.ascent-r.px > bottom {
			continue
		}
		r.face.Shape(r.text, r.px*t.Scale).Draw(cv, x, int(math.Round(r.baseline*t.Scale))-t.Rect.Min.Y, r.colour)
	}
	swapRedBlue(img.Pix)
	return img, nil
}

// swapRedBlue turns a canvas's pixels, ARGB in the byte order of a
// little-endian word, into an image.RGBA's.
func swapRedBlue(pix []byte) {
	for i := 0; i+3 < len(pix); i += 4 {
		pix[i], pix[i+2] = pix[i+2], pix[i]
	}
}

// Text is what page says, a row a line, each character's box the
// advance it takes along its row and the row's reach above and below
// its baseline.
func (s *specimen) Text(page int) (_ dochelper.Text, err error) {
	what := fmt.Sprintf("reading the text of page %d of the specimen of %s", page+1, s.path)
	defer recovered(&err, what)
	rows := s.pages[page].rows
	text := dochelper.Text{Lines: make([]dochelper.Line, 0, len(rows))}
	for _, r := range rows {
		carets := r.face.Shape(r.text, r.px).CaretPositions()
		line := dochelper.Line{Chars: make([]dochelper.Char, 0, len(carets))}
		i := 0
		for _, c := range r.text {
			x0, x1 := carets[i], carets[i+1]
			line.Chars = append(line.Chars, dochelper.Char{Rune: c, Box: dochelper.Box{
				X0: specimenMargin + min(x0, x1), Y0: r.baseline - r.ascent, X1: specimenMargin + max(x0, x1), Y1: r.baseline + r.descent,
			}})
			i++
		}
		text.Lines = append(text.Lines, line)
	}
	return text, nil
}

// Links are none: a specimen leads nowhere.
func (s *specimen) Links(int) ([]dochelper.Link, error) { return nil, nil }

// Attachment fails: a specimen carries no file.
func (s *specimen) Attachment(path string) ([]byte, error) {
	return nil, fmt.Errorf("docrender: the specimen of %s carries no attachment %s", s.path, path)
}

// Close lets the specimen go.
func (s *specimen) Close() error { return nil }
