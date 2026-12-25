package htmlview

import (
	"context"
	"errors"
	"fmt"

	"github.com/stubbedev/lys/lib/third_party/onehtml"
	"github.com/stubbedev/lys/lib/third_party/onerender"
)

// ErrPanicked is work made for a document off its goroutine, a layout or a
// tile, that panicked.
var ErrPanicked = errors.New("htmlview: work off the document's goroutine panicked")

// reflow is a layout being made of a document off the goroutine it belongs
// to: into, for the viewport at, over once done is closed, with err.
type reflow struct {
	into *layout
	at   Viewport
	stop context.CancelFunc
	done chan struct{}
	err  error
}

func (r *reflow) over() bool {
	select {
	case <-r.done:
		return true
	default:
		return false
	}
}

// reflowing is how a document comes to be laid out at another viewport:
// asked is the one its host asked for last, and reflow the layout being made
// for one, nil when none is. wants is what it is to be made of. pressed says a
// press holds the document as it is laid out, under the pointer.
type reflowing struct {
	asked   Viewport
	wants   version
	reflow  *reflow
	pressed bool
}

// version is what a reader made of a document: which of its details are open,
// in doc, and how it is read.
type version struct {
	doc     *onehtml.Document
	reading Reading
}

func (s laidSource) version() version { return version{doc: s.doc, reading: s.look.Reading} }

// Fit has the document shown at the viewport. Where its layout serves that,
// drawn larger or smaller at most, it is there at once. Else it stays as it is
// laid out, in the viewport's device pixels, while a layout for the viewport
// is made off this goroutine, for Land to put in its place. One is made at a
// time, the next for the viewport asked for last, so however many are asked
// for, no more are made than there is time for.
func (d *Document) Fit(at Viewport) error {
	if !at.valid() {
		return fmt.Errorf("%w: %+v", ErrViewport, at)
	}
	if d.isAt(at) || at == d.asked && d.reflow != nil {
		d.asked = at
		return nil
	}
	if err := d.halt(); err != nil {
		return err
	}
	d.asked = at
	if d.rezoom(at) {
		d.pictures.refit()
		return d.restart()
	}
	d.layOut(d.another())
	if at.DPR == d.at.DPR {
		return nil
	}
	d.pictures.refit()
	d.rescale(at.DPR)
	return d.restart()
}

// Reading is how the document is read, or about to be.
func (d *Document) Reading() Reading { return d.wants.reading }

// ReadAs has the document read as r. It stays as it is until Land puts that in
// place.
func (d *Document) ReadAs(r Reading) {
	d.want(version{doc: d.wants.doc, reading: r})
}

func (d *Document) want(v version) {
	if d.wants = v; !d.isAsAsked() {
		d.layOut(d.another())
	}
}

// isAsAsked reports whether the document shows as its host asked for last.
func (d *Document) isAsAsked() bool {
	return d.isAt(d.asked) && d.source.version() == d.wants
}

// layOut makes a layout as asked for on into, unless one is being made.
func (d *Document) layOut(into *layout) {
	if d.reflow != nil {
		return
	}
	if into.source.version() != d.wants {
		into.source.doc, into.source.look.Reading = d.wants.doc, d.wants.reading
		into.page, into.colours, into.photos, into.spans = nil, nil, nil, nil
	}
	ctx, stop := context.WithCancel(context.Background())
	r := &reflow{into: into, at: d.asked, stop: stop, done: make(chan struct{})}
	d.reflow = r
	go func() {
		defer d.news.tell()
		defer close(r.done)
		defer func() {
			if p := recover(); p != nil {
				r.err = fmt.Errorf("%w: %v", ErrPanicked, p)
			}
		}()
		r.err = r.into.fit(ctx, r.at)
	}()
}

// landLayout puts the layout made last in place of the one shown, and
// reports whether it did: one made for another viewport than the last asked
// for gives its page, styled and with its text shaped, to the next. The page
// shown before goes, so a document that is not being resized has only one.
func (d *Document) landLayout() (bool, error) {
	r := d.reflow
	if r == nil || !r.over() || d.pressed {
		return false, nil
	}
	r.stop()
	d.reflow = nil
	if r.at != d.asked || r.into.source.version() != d.wants {
		if !d.isAsAsked() {
			d.layOut(r.into)
		}
		return false, r.err
	}
	if r.err != nil {
		d.reflowing, d.changes = d.asIs(), d.pictures.changes()
		return false, r.err
	}
	if d.at != r.at {
		d.pictures.refit()
	}
	before := d.page
	d.layout = r.into
	if !d.page.PicturesCame() {
		d.pictures.change()
	}
	err := errors.Join(d.take(before), d.restart())
	d.page.TrimWorkspace()
	return true, err
}

// take gives the document's page the selection and the keyboard focus of
// from, the one it was shown on before.
func (d *Document) take(from *onerender.Page) error {
	doc := d.shownDocument()
	of := func(id onerender.NodeID) onerender.NodeID {
		if n := from.DOMNode(id); n.Valid() {
			return d.page.NodeOf(doc.NodeAt(n.Index()))
		}
		return onerender.NoNode
	}
	if anchor, focus, ok := from.Selection(); ok {
		anchor.Node, focus.Node = of(anchor.Node), of(focus.Node)
		d.page.SetSelection(anchor, focus)
	}
	focused := from.Focused()
	if focused == onerender.NoNode {
		return nil
	}
	if _, err := d.recoloured(func() onerender.Change {
		d.page.Focus(of(focused), onerender.FocusOptions{FromKeyboard: true})
		return onerender.ChangeRelayout
	}); err != nil {
		return err
	}
	return d.restyled()
}

// forget gives up the layout being made.
func (d *Document) forget() {
	if d.reflow != nil {
		d.reflow.stop()
	}
	d.reflowing = d.asIs()
}

// asIs asks for nothing but what is shown.
func (d *Document) asIs() reflowing {
	return reflowing{asked: d.at, wants: d.source.version()}
}
