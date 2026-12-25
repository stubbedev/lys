package htmlview

import (
	"image"
	"math"

	"github.com/stubbedev/lys/lib/third_party/onerender"
	"github.com/stubbedev/lys/lib/xcursor"
)

// Box is a rectangle of a document in CSS px.
type Box struct{ X, Y, W, H float64 }

// Hover moves the pointer over the document point (x, y), restyling what the
// document's :hover rules name, and reports the shape it takes there and
// whether what the document shows changed.
func (d *Document) Hover(x, y float64) (shape string, changed bool, err error) {
	vx, vy := d.atPoint(x, y)
	to, text := d.page.Under(vx, vy)
	if from := d.hover; to != from {
		d.hover = to
		changed, err = d.restyle(from, to, func() onerender.Change {
			return d.page.Pointer(onerender.PointerInput{Action: onerender.PointerMove, X: vx, Y: vy})
		})
	}
	return d.shape(to, text), changed, err
}

// shape is the pointer's over el, or over text of it: xcursor.ShapePointer over
// a link, xcursor.ShapeText over text that asks for no shape of its own, empty
// for the arrow.
func (d *Document) shape(el onerender.NodeID, text bool) string {
	switch kind := d.page.CursorOf(el).Kind; {
	case kind == xcursor.ShapePointer:
		return xcursor.ShapePointer
	case kind == xcursor.ShapeDefault && text:
		return xcursor.ShapeText
	}
	return ""
}

// Leave takes the pointer off the document, reporting whether that
// changed what it shows.
func (d *Document) Leave() (bool, error) {
	from := d.hover
	d.hover = onerender.NoNode
	return d.restyle(from, onerender.NoNode, func() onerender.Change {
		return d.page.Pointer(onerender.PointerInput{Action: onerender.PointerLeave})
	})
}

// FocusNextLink moves the keyboard focus to the document's next link
// or summary, reporting false when it runs past the last: the document then holds
// no focus.
func (d *Document) FocusNextLink() (bool, error) {
	return d.tab(onerender.KeyInput{Key: tabKey})
}

// FocusPrevLink moves the keyboard focus to the document's previous
// one, the last with none focused, reporting false when it runs past
// the first: the document then holds no focus.
func (d *Document) FocusPrevLink() (bool, error) {
	return d.tab(onerender.KeyInput{Key: tabKey, Modifiers: onerender.ModShift})
}

func (d *Document) tab(key onerender.KeyInput) (bool, error) {
	from := d.page.Focused()
	_, err := d.restyle(from, onerender.NoNode, func() onerender.Change {
		return max(d.page.KeyDown(key), d.page.KeyUp(key))
	})
	to := d.page.Focused()
	if err == nil && to != onerender.NoNode {
		err = d.redraw(d.band(to))
	}
	return to != onerender.NoNode, err
}

const tabKey = "Tab"

// Focused is the box in the document of what the keyboard focus is on: a link,
// or the summary of a details element.
func (d *Document) Focused() (Box, bool) {
	id := d.page.Focused()
	if id == onerender.NoNode {
		return Box{}, false
	}
	r, ok := d.page.BoundingClientRect(id)
	if !ok {
		return Box{}, false
	}
	z := d.zoom()
	return Box{X: r.X * z, Y: r.Y * z, W: r.W * z, H: r.H * z}, true
}

// Activate opens or closes the details element whose summary the document
// point (x, y) is on, or gives the address of the link that is there.
func (d *Document) Activate(x, y float64) (href string, err error) {
	el, _ := d.page.Under(d.atPoint(x, y))
	return d.activate(el)
}

// ActivateFocused is Activate for what the keyboard focus is on.
func (d *Document) ActivateFocused() (href string, err error) { return d.activate(d.page.Focused()) }

func (d *Document) activate(id onerender.NodeID) (href string, err error) {
	tree := d.page.Tree()
	for ; id != onerender.NoNode; id = tree.Parent(id) {
		switch tree.Tag(id) {
		case "a":
			if href, ok := tree.Attr(id, "href"); ok && href != "" {
				return href, nil
			}
		case "summary":
			if of := tree.Parent(id); of != onerender.NoNode && tree.Tag(of) == "details" {
				return "", d.toggle(of)
			}
		}
	}
	return "", nil
}

func (d *Document) restyle(from, to onerender.NodeID, apply func() onerender.Change) (bool, error) {
	change, err := d.recoloured(apply)
	switch {
	case err != nil:
		return false, err
	case change >= onerender.ChangeRelayout:
		return true, d.relayOut()
	case change < onerender.ChangePatch:
		return false, nil
	}
	return true, d.redraw(d.pathBand(from, to))
}

func (d *Document) pathBand(a, b onerender.NodeID) image.Rectangle {
	tree := d.page.Tree()
	above := map[onerender.NodeID]bool{}
	for n := b; n != onerender.NoNode; n = tree.Parent(n) {
		above[n] = true
	}
	var band image.Rectangle
	shared := onerender.NoNode
	for n := a; n != onerender.NoNode; n = tree.Parent(n) {
		if above[n] {
			shared = n
			break
		}
		band = band.Union(d.band(n))
	}
	for n := b; n != shared; n = tree.Parent(n) {
		band = band.Union(d.band(n))
	}
	return band
}

func (d *Document) band(id onerender.NodeID) image.Rectangle {
	r, ok := d.page.BoundingClientRect(id)
	if !ok {
		return image.Rectangle{}
	}
	return d.rows(r)
}

// rows are the device rows of the document r lies in, from edge to edge.
func (d *Document) rows(r onerender.Rect) image.Rectangle {
	if !(r.H > 0) {
		return image.Rectangle{}
	}
	top := float64(r.Y * d.laid.DPR)
	return image.Rect(0, int(math.Floor(top)), d.DeviceWidth(), int(math.Ceil(top+float64(r.H*d.laid.DPR))))
}
