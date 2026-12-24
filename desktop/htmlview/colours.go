package htmlview

import (
	"fmt"
	"slices"
	"strings"

	"github.com/stubbedev/lys/desktop/colorformat"
	"github.com/stubbedev/lys/lib/third_party/onehtml"
	"github.com/stubbedev/lys/lib/third_party/onerender"
)

// paleChannel is the least each channel of a background has that counts as
// the white of the page a message was written on.
const paleChannel = 0xfa

// hiddenContrast is the contrast below which a colour hides the text it is
// given, as a preheader's white on white does.
const hiddenContrast = 1.1

// keptContrast is how much of the contrast a colour is to have on the paper
// it must have already to stay as written.
const keptContrast = 0.9

// darkQuery is the media feature a document that styles itself for a dark
// theme names.
const darkQuery = "prefers-color-scheme"

// ground is what lies behind an element: the paper, or a background of the
// document's own, whose colour is not known where a picture or a gradient is
// part of it.
type ground struct {
	colour RGB
	own    bool
	unseen bool
}

// coloring is the paper a document is drawn on and the colours its text
// has there.
type coloring struct {
	look  Look
	paper RGB
	// doc is the document edited to have them, and media the state of its
	// rules they were chosen in ([onerender.Page.MediaState]).
	doc   *onehtml.Document
	media string
	// ink and link are the colours of text and links the document gives none.
	ink, link RGB
	// written are the papers the document's own colours were chosen for.
	written []RGB
	// panelled is a document that has backgrounds of its own.
	panelled bool
	fits     map[RGB]RGB
	// texts are the colours of the document's elements, by their index in it.
	texts []textColour
}

// textColour is the colour an element's text is written in, what it lies on,
// and the colour it is shown in there.
type textColour struct {
	written, shown RGB
	on             ground
	known          bool
}

// coloured chooses the paper of the document in its look and the edits that
// have it read there, giving its page at the viewport, styled and not yet laid
// out. One without backgrounds of its own lies on the theme's paper, whatever
// colours its text has, and so does one with them that is written for a dark
// theme too, in one. Any other is drawn on white, as it was written for.
func (s laidSource) coloured(at Viewport) (*onerender.Page, *coloring, error) {
	page, err := s.loaded(s.doc, at)
	if err != nil {
		return nil, nil, err
	}
	look := s.look
	c := &coloring{look: look, media: at.media(page), paper: look.Paper, ink: look.ink(), link: look.Link, written: []RGB{webPaper}, fits: map[RGB]RGB{}}
	schemes := schemesOf(page)
	dark := slices.Contains(schemes, "dark")
	if dark && (look.Dark || !slices.Contains(schemes, "light")) {
		c.written = append(c.written, darkCanvas)
	}
	c.panelled = hasPanels(page)
	if c.doc, _, err = edited(page, s.doc, c.base(page, look.Dark && (dark || asksForDark(s.doc)))); err != nil {
		return nil, nil, err
	}
	for _, inks := range []func(*onerender.Page) []inked{c.settled, c.inks} {
		if c.doc, _, err = edited(page, c.doc, editsOf(page, inks(page))); err != nil {
			return nil, nil, err
		}
	}
	return page, c, nil
}

// edited is doc, the document of page, with edits made, which page follows.
func edited(page *onerender.Page, doc *onehtml.Document, edits []onehtml.Edit) (*onehtml.Document, onerender.Change, error) {
	if len(edits) == 0 {
		return doc, onerender.ChangeNone, nil
	}
	doc, changes, err := doc.Apply(edits...)
	if err != nil {
		return nil, onerender.ChangeNone, fmt.Errorf("htmlview: editing the document: %w", err)
	}
	change, err := page.Update(doc, changes)
	if err != nil {
		return nil, onerender.ChangeNone, fmt.Errorf("htmlview: styling the edited document: %w", err)
	}
	return doc, change, nil
}

// recoloured has the text read on what lies behind it after apply changed
// the page's styles, as a pointer over a link does, until the next time.
func (d *Document) recoloured(apply func() onerender.Change) (onerender.Change, error) {
	undone, err := d.settledColours()
	if err != nil {
		return onerender.ChangeNone, err
	}
	change := max(undone, apply())
	if change < onerender.ChangePatch {
		return change, nil
	}
	inks := d.colours.inks(d.page)
	for _, to := range inks {
		d.passing = append(d.passing, attributeOf(d.page, to.id))
	}
	_, redone, err := edited(d.page, d.shownDocument(), editsOf(d.page, inks))
	return max(change, redone), err
}

// settledColours takes back the colours of what the pointer is over.
func (d *Document) settledColours() (onerender.Change, error) {
	_, undone, err := edited(d.page, d.shownDocument(), editsOf(d.page, d.passing))
	d.passing = nil
	return undone, err
}

// unhovered takes the pointer off the page, with the colours it gave.
func (d *Document) unhovered() error {
	_, err := d.settledColours()
	d.page.Pointer(onerender.PointerInput{Action: onerender.PointerLeave})
	d.hover = onerender.NoNode
	return err
}

// shownDocument is the document as its page has it: fitted to the viewport,
// and with the colours of what the pointer is over.
func (l *layout) shownDocument() *onehtml.Document {
	return l.page.DOMNode(l.page.Tree().Root()).Document()
}

// pageEdit is an edit of an element of a page, made in the document the page
// has at the time.
type pageEdit interface {
	edit(page *onerender.Page) onehtml.Edit
}

func editsOf[E pageEdit](page *onerender.Page, made []E) []onehtml.Edit {
	edits := make([]onehtml.Edit, len(made))
	for i, e := range made {
		edits[i] = e.edit(page)
	}
	return edits
}

// inked gives an element's text a colour.
type inked struct {
	id     onerender.NodeID
	colour RGB
}

func (i inked) edit(page *onerender.Page) onehtml.Edit {
	return style(page.DOMNode(i.id), "color", i.colour.css())
}

// styled gives an element a style attribute, or none.
type styled struct {
	id    onerender.NodeID
	value string
	has   bool
}

func attributeOf(page *onerender.Page, id onerender.NodeID) styled {
	value, has := page.DOMNode(id).Get(styleAttribute)
	return styled{id: id, value: value, has: has}
}

func (s styled) edit(page *onerender.Page) onehtml.Edit {
	if !s.has {
		return onehtml.RemoveAttribute(page.DOMNode(s.id), styleAttribute)
	}
	return onehtml.SetAttribute(page.DOMNode(s.id), styleAttribute, s.value)
}

const styleAttribute = "style"

// schemesOf are the colour schemes the document says it is written for.
func schemesOf(page *onerender.Page) []string {
	tree := page.Tree()
	st := tree.Style(tree.Root())
	if st == nil {
		return nil
	}
	return strings.Fields(strings.ToLower(st.ColorScheme))
}

// asksForDark reports whether doc has styles for a dark theme.
func asksForDark(doc *onehtml.Document) bool {
	for _, sheet := range doc.Stylesheets() {
		for r := range sheet.Rules() {
			if slices.ContainsFunc(r.AtRules(), func(at string) bool { return strings.Contains(strings.ToLower(at), darkQuery) }) {
				return true
			}
		}
	}
	return false
}

// shownElements visits the elements of page that generate boxes, each before
// those in it, with what lies behind it.
func shownElements(page *onerender.Page, paper RGB, visit func(id onerender.NodeID, st *onerender.Style, on ground)) {
	type entry struct {
		id onerender.NodeID
		on ground
	}
	tree := page.Tree()
	stack := []entry{{tree.Root(), ground{colour: paper}}}
	for len(stack) > 0 {
		e := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		st := tree.Style(e.id)
		if tree.Kind(e.id) != onerender.NodeElement || st == nil || st.Display == onerender.DisplayNone {
			continue
		}
		on := e.on.under(st)
		visit(e.id, st, on)
		for c := range tree.Children(e.id) {
			stack = append(stack, entry{c, on})
		}
	}
}

// under is the ground of an element of style st that lies on g.
func (g ground) under(st *onerender.Style) ground {
	if bg := st.BackgroundColor; bg.A > 0 {
		g = ground{colour: over(bg, g.colour), own: true, unseen: g.unseen && bg.A < 1}
	}
	if len(st.Paint.Layers) > 0 {
		g.own, g.unseen = true, true
	}
	return g
}

// over is c drawn on paper.
func over(c onerender.Color, paper RGB) RGB {
	mix := func(c float32, paper uint8, a float32) uint8 {
		v := float32(c*a) + float32(float32(paper)/255*(1-a))
		return uint8(float32(min(max(v, 0), 1)*255) + 0.5)
	}
	return RGB{R: mix(c.R, paper.R, c.A), G: mix(c.G, paper.G, c.A), B: mix(c.B, paper.B, c.A)}
}

func (c RGB) pale() bool { return min(c.R, c.G, c.B) >= paleChannel }

// hasPanels reports whether a box of the page has a background that is not
// the white of its paper; one behind a few words of a line, as a marker's,
// is no box.
func hasPanels(page *onerender.Page) bool {
	panels := false
	shownElements(page, webPaper, func(_ onerender.NodeID, st *onerender.Style, on ground) {
		if st.Display == onerender.DisplayInline || !on.own {
			return
		}
		panels = panels || on.unseen || !on.colour.pale()
	})
	return panels
}

// base are the edits that lay the document on its paper: without panels, or
// written for the dark theme it is shown in, on the theme's; else on white,
// with the text a browser gives it, but for the size where the document sets
// none.
func (c *coloring) base(page *onerender.Page, darkToo bool) []onehtml.Edit {
	if !c.panelled {
		return paleCleared(page)
	}
	if darkToo {
		return nil
	}
	root := page.DOMNode(page.Tree().Root())
	c.paper, c.ink, c.link = webPaper, webInk, webLink
	edits := []onehtml.Edit{style(root, inkProperty, c.ink.css()), style(root, linkProperty, c.link.css())}
	if !unsized(page, c.look.TextPx) {
		edits = append(edits, style(root, textProperty, "medium"), style(root, leadingProperty, "normal"))
	}
	return edits
}

// paleCleared are the edits that take the page's white from behind the
// text, for the paper to show.
func paleCleared(page *onerender.Page) []onehtml.Edit {
	var edits []onehtml.Edit
	shownElements(page, webPaper, func(id onerender.NodeID, st *onerender.Style, _ ground) {
		if st.BackgroundColor.A > 0 && over(st.BackgroundColor, webPaper).pale() {
			edits = append(edits, style(page.DOMNode(id), "background-color", "transparent"))
		}
	})
	return edits
}

// unsized reports whether at least half of the page's text has the size the
// look gives text without one of its own, textPx.
func unsized(page *onerender.Page, textPx float64) bool {
	tree := page.Tree()
	left, total := 0, 0
	shownElements(page, webPaper, func(id onerender.NodeID, st *onerender.Style, _ ground) {
		for c := range tree.Children(id) {
			if tree.Kind(c) != onerender.NodeText {
				continue
			}
			n := len(strings.TrimSpace(tree.Text(c)))
			total += n
			if st.FontSize == textPx {
				left += n
			}
		}
	})
	return left*2 >= total
}

// settled takes down the colours the document is written in and gives those
// it is to be shown in: of the elements a colour comes from, which those in
// them take over unless they set the same one themselves (inks).
func (c *coloring) settled(page *onerender.Page) []inked {
	tree := page.Tree()
	c.texts = make([]textColour, page.DOMNode(tree.Root()).Document().Len())
	var out []inked
	shownElements(page, c.paper, func(id onerender.NodeID, st *onerender.Style, on ground) {
		n := page.DOMNode(id)
		if !n.Valid() || st.Color.A == 0 {
			return
		}
		written := over(st.Color, webPaper)
		t := textColour{written: written, shown: c.inkOn(written, on), on: on, known: true}
		c.texts[n.Index()] = t
		has := written
		if parent := page.DOMNode(tree.Parent(id)); parent.Valid() {
			if from := c.texts[parent.Index()]; from.known && from.written == written {
				has = from.shown
			}
		}
		if t.shown != has {
			out = append(out, inked{id: id, colour: t.shown})
		}
	})
	return out
}

// inks are the colours of the elements that are not shown in the one they
// are to have: one the settled colours did not reach, or one restyled since.
func (c *coloring) inks(page *onerender.Page) []inked {
	var out []inked
	shownElements(page, c.paper, func(id onerender.NodeID, st *onerender.Style, on ground) {
		n := page.DOMNode(id)
		if !n.Valid() || st.Color.A == 0 {
			return
		}
		has := over(st.Color, webPaper)
		written := has
		if t := c.texts[n.Index()]; t.known && has == t.shown {
			if on == t.on {
				return
			}
			written = t.written
		}
		if want := c.inkOn(written, on); want != has {
			out = append(out, inked{id: id, colour: want})
		}
	})
	return out
}

// inkOn is the colour text written in one is to have on g. The document's
// own choice stands on a background of its own.
func (c *coloring) inkOn(written RGB, g ground) RGB {
	given := written == c.ink || written == c.link
	switch {
	case g.unseen, g.own != given:
		return written
	case !g.own:
		return c.fit(written)
	}
	plain := webInk
	if written == c.link && c.link != c.ink {
		plain = webLink
	}
	if contrast(written, g.colour) >= contrast(plain, g.colour) {
		return written
	}
	return plain
}

func contrast(a, b RGB) float64 { return colorformat.RGB(a).Contrast(colorformat.RGB(b)) }

// fit is colour, moved in lightness alone until it has the contrast on the
// paper that it had on the one it was chosen for, or as much as the theme's
// ink has: a grey, that is. The stronger its hue the closer to what reads
// alone, for a red to stay red and not turn pink. One that hid its text there
// hides it here.
func (c *coloring) fit(colour RGB) RGB {
	if fitted, ok := c.fits[colour]; ok {
		return fitted
	}
	want := 0.0
	for _, paper := range c.written {
		want = max(want, contrast(colour, paper))
	}
	fitted := colour
	if want < hiddenContrast {
		fitted = c.paper
	} else if want = colourful(colour, min(want, contrast(c.ink, c.paper))); contrast(colour, c.paper) < want*keptContrast {
		fitted = c.lit(colour, want)
	}
	c.fits[colour] = fitted
	return fitted
}

// readContrast is the contrast text reads at, a little above the 4.5 that
// WCAG 2.x asks, and strongChroma the Oklab chroma from which a colour is
// asked for no more.
const (
	readContrast = 5.0
	strongChroma = 0.1
)

// colourful is the contrast asked of colour where a grey is asked for grey.
func colourful(colour RGB, grey float64) float64 {
	_, chroma, _ := colorformat.RGB(colour).OKLCH()
	return grey - float64(max(grey-readContrast, 0)*min(chroma/strongChroma, 1))
}

// lit is the colour of colour's hue nearest to it in lightness, on the ink's
// side of the paper, that has the contrast want on the paper.
func (c *coloring) lit(colour RGB, want float64) RGB {
	_, chroma, hue := colorformat.RGB(colour).OKLCH()
	near, _, _ := colorformat.RGB(c.paper).OKLCH()
	ink, _, _ := colorformat.RGB(c.ink).OKLCH()
	far := 0.0
	if ink > near {
		far = 1
	}
	best := c.ink
	for range lightnessSteps {
		mid := (near + far) / 2
		if got := inGamut(mid, chroma, hue); contrast(got, c.paper) >= want {
			best, far = got, mid
		} else {
			near = mid
		}
	}
	return best
}

// lightnessSteps halve the lightness between a paper and black or white to
// less than an 8-bit channel's step.
const lightnessSteps = 9

// inGamut is the colour of lightness l and hue h that has as much of chroma
// as sRGB holds there.
func inGamut(l, chroma, hue float64) RGB {
	for ; chroma > 0.005; chroma *= 0.9 {
		if c, ok := colorformat.FromOKLCH(l, chroma, hue); ok {
			return RGB(c)
		}
	}
	c, _ := colorformat.FromOKLCH(l, 0, hue)
	return RGB(c)
}
