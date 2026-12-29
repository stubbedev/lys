package launcher

import (
	"context"
	"fmt"
	"image"
	"slices"

	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/shell/attach"
	"github.com/stubbedev/lys/desktop/shell/preview"
	"github.com/stubbedev/lys/lib/mediatype"
	"github.com/stubbedev/lys/shell/service/launcher/conversation"
	"github.com/stubbedev/lys/shell/service/launcher/search"
	"github.com/stubbedev/lys/ui/transfer"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

// chatThumbPx is the side of an attached picture's box, in logical pixels at
// scale 1.
const chatThumbPx = 56

// chatPictures reads the pictures attached to a message through src.
type chatPictures struct{ src preview.Sources }

// Named implements search.PictureReader.
func (r chatPictures) Named(name string) bool { return preview.PictureNamed(r.src.MIME, name) }

// Read implements search.PictureReader.
func (r chatPictures) Read(ctx context.Context, from search.PictureSource) ([]byte, error) {
	var pic attach.Picture
	var err error
	switch from := from.(type) {
	case search.PictureFile:
		pic, err = attach.PictureOfFile(ctx, r.src, string(from))
	case search.PictureData:
		pic, err = attach.PictureOfData(ctx, r.src, from)
	default:
		return nil, fmt.Errorf("launcher: attach a picture: no way to read a %T", from)
	}
	return pic.Data, err
}

// picturesIn are the pictures data, pasted or dropped as kind, holds or
// names, and none for anything else.
func (r chatPictures) picturesIn(kind string, data []byte) []search.PictureSource {
	if slices.Contains(transfer.ImageMimes(), kind) {
		return []search.PictureSource{search.PictureData(data)}
	}
	if kind != mediatype.URIList {
		return nil
	}
	var out []search.PictureSource
	for _, path := range transfer.FilePaths(transfer.ParseURIList(data)) {
		if r.Named(path) {
			out = append(out, search.PictureFile(path))
		}
	}
	return out
}

// attachPictures attaches the pictures in data, and reports whether there
// were any.
func (c *chatDialog) attachPictures(kind string, data []byte) bool {
	p := c.p()
	if p == nil || c.chat == nil {
		return false
	}
	found := chatPictures{src: p.preview.sources}.picturesIn(kind, data)
	if len(found) > 0 {
		p.eng.AttachToChat(found)
	}
	return len(found) > 0
}

// attachment is an attached picture ready to show.
type attachment struct {
	id  int
	img image.Image
}

// attachedPictures makes the pictures attached within thumb pixels, each once.
type attachedPictures struct {
	src   preview.Sources
	thumb image.Point
	made  []attachment
}

func (m *attachedPictures) of(ctx context.Context, attached []conversation.Attachment) []attachment {
	out := make([]attachment, 0, len(attached))
	for _, a := range attached {
		if i := slices.IndexFunc(m.made, func(made attachment) bool { return made.id == a.ID }); i >= 0 {
			out = append(out, m.made[i])
			continue
		}
		made := attachment{id: a.ID}
		if pic, err := preview.PictureOfData(ctx, m.src, a.Data, m.thumb); err == nil {
			made.img = pic.Image
		}
		out = append(out, made)
	}
	m.made = out
	return out
}

// showAttached shows the pictures attached, each with a button that lets
// go of it.
func (c *chatDialog) showAttached(attached []attachment) {
	if slices.Equal(attached, c.attached) {
		return
	}
	c.attached = attached
	c.thumbs.Clear()
	for _, a := range attached {
		c.thumbs.Append(c.thumb(a))
	}
	c.tray.SetVisible(len(attached) > 0)
}

func (c *chatDialog) thumb(a attachment) widget.Widget {
	side := c.px(chatThumbPx)
	img := widget.NewImage(a.img)
	img.SetScale(widget.ImageCover)
	img.SetSizeRequest(side, side)
	img.SetAccessibleName(shelllocale.T("launcher-ai-picture"))
	remove := widget.NewButton(widget.NewThemeIcon(symbolic.X, c.px(14)), c.px(4), c.px(chatButtonRound))
	remove.AddClass("launcher-chat-detach", css.Flat)
	remove.SetFocusOnClick(false)
	remove.SetTooltip(shelllocale.T("launcher-ai-detach"))
	remove.SetAccessibleName(shelllocale.T("launcher-ai-detach"))
	remove.OnClick = func() { c.chat.Detach(a.id) }
	box := widget.NewBox(widget.Row, c.px(2), 0)
	box.AddClass("launcher-chat-attached")
	box.AppendAligned(img, false, widget.AlignCenter)
	box.AppendAligned(remove, false, widget.AlignStart)
	return box
}

// detachLast lets go of the picture attached last, with nothing written
// that the key would delete.
func (c *chatDialog) detachLast() bool {
	if c.chosen() || c.field.Text() != "" || len(c.attached) == 0 {
		return false
	}
	c.chat.Detach(c.attached[len(c.attached)-1].id)
	return true
}
