package onerender

import (
	"strconv"
	"strings"

	"github.com/stubbedev/lys/lib/third_party/onehtml"
)

// Style classes. Reading a typed Style from the cascade costs a few hundred
// property lookups, and a document of thousands of rows has a handful of
// distinct looks. The computed value of every property follows from the
// parent's computed style and the declarations that won for the element
// (CSS Cascade 5 section 4.4 onwards), so two elements with the same parent
// class, the same tag and language, and the same winning declarations have the
// same typed style. The first such element is parsed; the others copy it.
//
// A class id names a computed style, never an element: ids only grow, so one
// that outlives the element it came from still names the same style.

const (
	styleClassNone   uint32 = 0 // the parent's class is not known: parse in full
	styleClassNoElem uint32 = 1 // the parent is not an element (the root)
	styleClassMax           = 8192
)

type styleClass struct {
	id uint32
	st *Style // the typed style before the per-element adjustments; never handed out
}

// styleClassVerify makes every copy be compared with a full parse; tests set it.
var styleClassVerify bool

// styleClassSame, set by tests, compares two styles deeply (NaN equals NaN).
var styleClassSame func(a, b *Style) bool

// elementStyle is ComputedFrom for an element of the document. A border colour
// taken with inherit is the parent's computed colour (CSS 2.2 section 6.2.1):
// a currentcolor border that the cascade resolved against the child's own
// color is read again from the parent, so border: inherit does not pick up
// the child's text colour.
func (p *Page) elementStyle(n onehtml.Node, cs *onehtml.ComputedStyle) *Style {
	st := p.computedFrom(cs)
	p.resolveMotionURL(st)
	if cs == nil || p.styles == nil {
		return st
	}
	for i, e := range edgeProps {
		if src, ok := cs.Source(e.color); ok && src.Inherited {
			if pn := n.Parent(); pn.Valid() && pn.Kind() == onehtml.ElementNode {
				if pcs := p.styles.ComputedStyle(pn); pcs != nil {
					st.BorderColor[i] = parseColor(pcs.Get(e.color))
				}
			}
		}
	}
	return st
}

// classOf finds the class of element n. It returns the class id and the
// shared template to copy, or, when the element has no class or no template
// yet, own: a style parsed in full for this element alone.
func (p *Page) classOf(n onehtml.Node, cs *onehtml.ComputedStyle) (id uint32, tmpl, own *Style) {
	idx := n.Index()
	p.growDOM(idx)
	for len(p.clsOf) <= idx {
		p.clsOf = append(p.clsOf, 0)
	}
	parent := styleClassNoElem
	if pn := n.Parent(); pn.Valid() && pn.Kind() == onehtml.ElementNode {
		if pi := pn.Index(); pi < len(p.clsOf) {
			parent = p.clsOf[pi]
		} else {
			parent = styleClassNone
		}
	}
	if parent == styleClassNone || p.dropDep {
		p.clsOf[idx] = styleClassNone
		return styleClassNone, nil, p.elementStyle(n, cs)
	}
	// The key is built in a reused buffer; a lookup converts it without
	// copying, and only a new class keeps a string.
	kb := strconv.AppendUint(p.keyBuf[:0], uint64(parent), 10)
	kb = append(kb, 0)
	kb = append(kb, n.Name()...)
	kb = append(kb, 0)
	if a, ok := n.Attribute("lang"); ok {
		kb = append(kb, a.Value()...)
	}
	sheetRel := false
	for _, name := range cs.DeclaredProperties() {
		v := cs.Get(name)
		if strings.Contains(v, "url(") {
			sheetRel = true // a sheet-relative address: the class cannot say which sheet
			break
		}
		kb = append(kb, 0)
		kb = append(kb, name...)
		// The attributes of an element and of its table give way to what an
		// author sets, also where that is the user agent's own value.
		if src, ok := cs.Source(name); ok && src.Kind == onehtml.SourceSheet && src.Origin == onehtml.OriginUserAgent {
			kb = append(kb, 2)
		}
		kb = append(kb, 1)
		kb = append(kb, v...)
	}
	if !sheetRel {
		// Custom properties are read for the host scope; the rest do not reach
		// the typed style.
		kb = append(kb, 2)
		kb = append(kb, cs.Get("--host-scope")...)
		kb = p.appendDeviceKey(kb, n, cs)
	}
	p.keyBuf = kb
	if sheetRel {
		p.clsOf[idx] = p.nextClass()
		return styleClassNone, nil, p.elementStyle(n, cs)
	}
	if c, ok := p.classes[string(kb)]; ok {
		p.clsOf[idx] = c.id
		if styleClassVerify {
			if full := p.elementStyle(n, cs); styleClassSame != nil && !styleClassSame(full, c.st) {
				panic("style class copy differs from a full parse: " + strings.ReplaceAll(string(kb), "\x00", "|"))
			}
		}
		return c.id, c.st, nil
	}
	st := p.elementStyle(n, cs)
	id = p.nextClass()
	p.clsOf[idx] = id
	if len(p.classes) < styleClassMax {
		if p.classes == nil {
			p.classes = map[string]styleClass{}
		}
		tmpl := new(Style)
		*tmpl = *st
		p.classes[string(kb)] = styleClass{id: id, st: tmpl}
	}
	return id, nil, st
}

func (p *Page) appendDeviceKey(kb []byte, n onehtml.Node, cs *onehtml.ComputedStyle) []byte {
	if p.opts.DevicePixelRatio == 1 {
		return kb
	}
	kb = append(kb, 4)
	kb = strconv.AppendFloat(kb, p.opts.DevicePixelRatio, 'g', -1, 64)
	for _, e := range edgeProps {
		if v := cs.Get(e.width); v == "" || v == "0px" {
			continue
		}
		v, ok := declaredValue(p.styles, n, cs, e.width)
		if !ok {
			continue
		}
		kb = append(kb, 3)
		kb = append(kb, e.side...)
		kb = append(kb, 1)
		kb = append(kb, v...)
	}
	return kb
}

func (p *Page) nextClass() uint32 {
	if p.classSeq < 2 {
		p.classSeq = 2
	}
	p.classSeq++
	return p.classSeq
}

// Final styles. The adjustments made after the class template (language,
// presentational hints, line-height and font fixes) read the element's tag and
// attributes, its parent's final style and, for table cells, the table's
// attributes. Elements of a plain tag that agree on all of those get the same
// final style, so they share one read-only Style instead of a copy of a few
// kilobytes each. Nothing writes to a node's Style after it is set.

type finalStyle struct {
	id uint32
	st *Style
}

// finalSharable says whether elements of the tag may share a final style:
// plain content, pictures and tables, never a form control or a tag whose
// hints read more than its own attributes and its table's.
func finalSharable(name string) bool {
	switch name {
	case "table", "tr", "td", "th", "tbody", "thead", "tfoot", "center", "font", "img", "div", "span", "p", "li", "ul", "ol", "dl", "dt", "dd",
		"h1", "h2", "h3", "h4", "h5", "h6", "b", "i", "u", "em", "strong", "code", "pre", "small", "sub", "sup",
		"section", "article", "header", "footer", "nav", "main", "aside", "blockquote", "a", "label", "br":
		return true
	}
	return false
}

// attrIgnored says an attribute no style adjustment reads.
func attrIgnored(name string) bool {
	switch name {
	case "id", "class", "style", "title", "href", "lang", "src", "srcset", "alt":
		return true
	}
	return len(name) > 5 && (name[:5] == "data-" || name[:5] == "aria-")
}

// finalKey builds the key of n's final style into p.keyBuf and reports
// whether n may share one.
func (p *Page) finalKey(n onehtml.Node, cid uint32, parent NodeID) bool {
	if p.pseudoRules || cid <= styleClassNoElem+1 {
		return false
	}
	name := n.Name()
	if !finalSharable(name) {
		return false
	}
	pn := n.Parent()
	if !pn.Valid() || pn.Kind() != onehtml.ElementNode {
		return false
	}
	pi := pn.Index()
	if pi >= len(p.finOf) || p.finOf[pi] == 0 || pi >= len(p.domNode) || p.domNode[pi] != parent {
		return false
	}
	kb := strconv.AppendUint(p.keyBuf[:0], uint64(cid), 10)
	kb = append(kb, 0)
	kb = strconv.AppendUint(kb, uint64(p.finOf[pi]), 10)
	for a := range n.Attrs() {
		an := a.Name()
		if attrIgnored(an) {
			continue
		}
		kb = append(kb, 0)
		kb = append(kb, an...)
		kb = append(kb, 1)
		kb = append(kb, a.Value()...)
	}
	if name == "td" || name == "th" {
		kb = append(kb, 2)
		if t, ok := n.Table(); ok {
			for _, an := range [...]string{"cellpadding", "border", "bordercolor"} {
				if v, ok := t.Get(an); ok {
					kb = append(kb, 0)
					kb = append(kb, an...)
					kb = append(kb, 1)
					kb = append(kb, v...)
				}
			}
		}
	}
	p.keyBuf = kb
	return true
}

func (p *Page) setFinal(idx int, id uint32) {
	for len(p.finOf) <= idx {
		p.finOf = append(p.finOf, 0)
	}
	p.finOf[idx] = id
}

func (p *Page) nextFinal() uint32 {
	p.finSeq++
	return p.finSeq
}
