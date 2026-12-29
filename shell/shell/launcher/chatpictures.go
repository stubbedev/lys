package launcher

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/draw"
	"image/jpeg"
	"image/png"
	"slices"
	"strings"

	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/shell/preview"
	"github.com/stubbedev/lys/lib/mediatype"
	"github.com/stubbedev/lys/shell/service/launcher/conversation"
	"github.com/stubbedev/lys/shell/service/launcher/search"
	"github.com/stubbedev/lys/ui/transfer"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

const (
	// sentPictureSide is the longest side a picture is sent with: models
	// scale a larger one down to about this themselves.
	sentPictureSide = 1568
	// sentPicturePNGMax is the largest PNG sent; a picture that makes a
	// larger one, as a photo does, goes as a JPEG.
	sentPicturePNGMax  = 1 << 20
	sentPictureQuality = 85
	// chatThumbPx is the side of an attached picture's box, in logical
	// pixels at scale 1.
	chatThumbPx = 56
)

// chatPictures reads the pictures attached to a message through src.
type chatPictures struct{ src preview.Sources }

// Named implements search.PictureReader.
func (r chatPictures) Named(name string) bool { return preview.PictureNamed(r.src.MIME, name) }

// Read implements search.PictureReader.
func (r chatPictures) Read(ctx context.Context, from search.PictureSource) ([]byte, error) {
	fit := image.Pt(sentPictureSide, sentPictureSide)
	var pic preview.FittedPicture
	var err error
	switch from := from.(type) {
	case search.PictureFile:
		pic, err = preview.PictureOfFile(ctx, r.src, string(from), fit)
	case search.PictureData:
		pic, err = preview.PictureOfData(ctx, r.src, from, fit)
	default:
		return nil, fmt.Errorf("launcher: attach a picture: no way to read a %T", from)
	}
	if err != nil {
		return nil, err
	}
	return encodeSent(pic.Image)
}

func encodeSent(img *image.RGBA) ([]byte, error) {
	var out bytes.Buffer
	if err := png.Encode(&out, img); err != nil {
		return nil, fmt.Errorf("launcher: encode a picture to send: %w", err)
	}
	if out.Len() <= sentPicturePNGMax {
		return out.Bytes(), nil
	}
	flat := image.NewRGBA(img.Rect)
	draw.Draw(flat, flat.Rect, image.White, image.Point{}, draw.Src)
	draw.Draw(flat, flat.Rect, img, img.Rect.Min, draw.Over)
	out.Reset()
	if err := jpeg.Encode(&out, flat, &jpeg.Options{Quality: sentPictureQuality}); err != nil {
		return nil, fmt.Errorf("launcher: encode a picture to send: %w", err)
	}
	return out.Bytes(), nil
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

// chatField is the field of a chat: a text area pictures can be pasted in.
type chatField struct {
	*widget.TextArea
	// take takes what was pasted, and reports false for what is text.
	take func(kind string, data []byte) bool
}

// HitTest implements widget.Widget: a click focuses the field rather than
// the text area in it, which takes text alone.
func (f *chatField) HitTest(at widget.Point) widget.Widget { return f.HitLeaf(f, at) }

// PasteMimes implements widget.ContentPaster: files, then text, which a
// table copied is offered as beside its picture, then pictures.
func (*chatField) PasteMimes() []string {
	return slices.Concat([]string{mediatype.URIList}, transfer.TextMimes(), transfer.ImageMimes())
}

// PasteContent implements widget.ContentPaster.
func (f *chatField) PasteContent(kind string, data []byte) {
	if f.take(kind, data) {
		return
	}
	text := string(data)
	if kind == mediatype.URIList {
		uris := transfer.ParseURIList(data)
		for i, uri := range uris {
			if path, ok := transfer.URIPath(uri); ok {
				uris[i] = path
			}
		}
		text = strings.Join(uris, "\n")
	}
	f.Insert(text)
}

// chatBox is a chat's dialog, which pictures can be dropped on.
type chatBox struct {
	*widget.Box
	take func(kind string, data []byte) bool
	over func(on bool)
}

// DragEnter implements widget.DragEnterer.
func (*chatBox) DragEnter(mimes []string, _ widget.Point) string {
	for _, kind := range append([]string{mediatype.URIList}, transfer.ImageMimes()...) {
		if slices.Contains(mimes, kind) {
			return kind
		}
	}
	return ""
}

// SetDragOver implements widget.DragOverSetter.
func (b *chatBox) SetDragOver(on bool) { b.over(on) }

// Drop implements widget.Dropper.
func (b *chatBox) Drop(kind string, data []byte, _ widget.Point) { b.take(kind, data) }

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
