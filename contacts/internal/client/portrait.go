package client

import (
	"context"
	"slices"

	"github.com/stubbedev/lys/contacts/contactsapi"
	"github.com/stubbedev/lys/contacts/internal/client/locale"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/lib/mediatype"
	"github.com/stubbedev/lys/ui/transfer"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

// portrait is the picture of the person on the page. Another is chosen from a
// file, dropped on it or pasted there.
type portrait struct {
	*widget.Button
	card *card
}

func newPortrait(d *card) *portrait {
	b := widget.NewButton(d.c.faces.of(d.person.Summary, cardFace), 0, 0)
	b.AddClass(css.Ghost, "contacts-portrait")
	p := &portrait{Button: b, card: d}
	if len(d.writable()) == 0 {
		b.SetEnabled(false)
	}
	b.SetTooltip(d.c.actions.picture.Title(locale.T()))
	b.SetAccessibleName(d.c.actions.picture.Title(locale.T()))
	b.OnClick = func() { d.c.choosePicture(p) }
	return p
}

// pictureMimes are what is taken as a picture, files before the picture itself.
func pictureMimes() []string { return append([]string{mediatype.URIList}, transfer.ImageMimes()...) }

// PasteMimes implements widget.ContentPaster.
func (p *portrait) PasteMimes() []string {
	if len(p.card.writable()) == 0 {
		return nil
	}
	return pictureMimes()
}

// PasteContent implements widget.ContentPaster.
func (p *portrait) PasteContent(mime string, data []byte) {
	if mime != mediatype.URIList {
		p.card.setPicture(data)
		return
	}
	if paths := transfer.FilePaths(transfer.ParseURIList(data)); len(paths) > 0 {
		p.card.pictureFrom(paths[0])
	}
}

const dropping = "contacts-dropping"

// DragEnter implements widget.DragEnterer.
func (p *portrait) DragEnter(mimes []string, _ widget.Point) string {
	mime := transfer.Pick(p.PasteMimes(), func(m string) bool { return slices.Contains(mimes, m) })
	p.SetClass(dropping, mime != "")
	return mime
}

// DragLeave implements widget.DragLeaver.
func (p *portrait) DragLeave() { p.SetClass(dropping, false) }

// Drop implements widget.Dropper.
func (p *portrait) Drop(mime string, data []byte, _ widget.Point) {
	p.DragLeave()
	p.PasteContent(mime, data)
}

// choosePicture asks for a picture of the person on the page, or to take the one
// there is away.
func (c *Client) choosePicture(widget.Widget) {
	d := c.page.card()
	if d == nil || len(d.writable()) == 0 {
		return
	}
	choose := func() {
		c.cfg.Host.ChooseFiles(locale.T().Get("contacts-choose-picture"), func(paths []string) {
			if len(paths) > 0 {
				d.pictureFrom(paths[0])
			}
		})
	}
	if !slices.ContainsFunc(d.person.Cards, func(k contactsapi.Card) bool { return k.Picture }) {
		choose()
		return
	}
	c.menuAt(d.portrait, []widget.MenuItem{
		{Label: locale.T().Get("contacts-choose-picture"), OnClick: choose},
		{Label: locale.T().Get("contacts-no-picture"), Icon: c.cfg.Icon(symbolic.Delete), OnClick: func() { d.setPicture(nil) }},
	})
}

func (d *card) pictureFrom(path string) {
	c := d.c
	ask(c, func(context.Context) ([]byte, error) { return c.cfg.Files.Read(path) }, func(data []byte, err error) {
		if err != nil {
			c.failed(locale.T().Get("contacts-file-failed"), err, func() { d.pictureFrom(path) })
			return
		}
		d.setPicture(data)
	})
}

// setPicture gives the person a picture, or takes theirs away for none: from every card that has one, so that no other shows instead.
func (d *card) setPicture(data []byte) {
	c := d.c
	of := d.writable()
	if with := slices.DeleteFunc(slices.Clone(of), func(k contactsapi.Card) bool { return !k.Picture }); len(with) > 0 {
		of = with
	}
	text := "contacts-picture-set"
	if data == nil {
		text = "contacts-picture-removed"
	}
	ask(c, func(ctx context.Context) ([]contactsapi.Token, error) {
		var undo []contactsapi.Token
		for _, k := range of {
			done, err := c.cfg.Service.SetPicture(ctx, k.ID, data)
			if err != nil {
				return undo, err
			}
			undo = append(undo, done.Undo)
		}
		return undo, nil
	}, func(undo []contactsapi.Token, err error) {
		if len(undo) > 0 {
			c.changed(locale.T().Get(text), undo...)
		}
		if err != nil {
			c.failed(locale.T().Get("contacts-picture-failed"), err, func() { d.setPicture(data) })
		}
	})
}
