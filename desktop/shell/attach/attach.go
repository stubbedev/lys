// Package attach is how a message takes files and pictures beside its text: by
// pasting them into its field, by dropping them on the window, and as a picture
// that is small enough to be sent to a model.
package attach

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

	"github.com/stubbedev/lys/desktop/shell/preview"
	"github.com/stubbedev/lys/lib/mediatype"
	"github.com/stubbedev/lys/ui/transfer"
	"github.com/stubbedev/lys/ui/widget"
)

const (
	// pictureSide is the longest side a picture is sent with: models scale a
	// larger one down to about this themselves.
	pictureSide = 1568
	// pngMost is the largest PNG sent; a picture that makes a larger one, as a
	// photo does, goes as a JPEG.
	pngMost     = 1 << 20
	jpegQuality = 85
)

// Picture is a picture as it is sent.
type Picture struct {
	MIME string
	Data []byte
}

// PictureOfFile is the picture in the file at path, to be sent.
func PictureOfFile(ctx context.Context, src preview.Sources, path string) (Picture, error) {
	return sent(preview.PictureOfFile(ctx, src, path, image.Pt(pictureSide, pictureSide)))
}

// PictureOfData is the picture that a file with data shows, to be sent.
func PictureOfData(ctx context.Context, src preview.Sources, data []byte) (Picture, error) {
	return sent(preview.PictureOfData(ctx, src, data, image.Pt(pictureSide, pictureSide)))
}

func sent(pic preview.FittedPicture, err error) (Picture, error) {
	if err != nil {
		return Picture{}, err
	}
	img := pic.Image
	var out bytes.Buffer
	if err := png.Encode(&out, img); err != nil {
		return Picture{}, fmt.Errorf("encode a picture to send: %w", err)
	}
	if out.Len() <= pngMost {
		return Picture{MIME: mediatype.PNG, Data: out.Bytes()}, nil
	}
	flat := image.NewRGBA(img.Rect)
	draw.Draw(flat, flat.Rect, image.White, image.Point{}, draw.Src)
	draw.Draw(flat, flat.Rect, img, img.Rect.Min, draw.Over)
	out.Reset()
	if err := jpeg.Encode(&out, flat, &jpeg.Options{Quality: jpegQuality}); err != nil {
		return Picture{}, fmt.Errorf("encode a picture to send: %w", err)
	}
	return Picture{MIME: mediatype.JPEG, Data: out.Bytes()}, nil
}

// Field is a text area that files and pictures can be pasted in.
type Field struct {
	*widget.TextArea
	// Take takes what was pasted, and reports false for what is text.
	Take func(kind string, data []byte) bool
}

// HitTest implements widget.Widget: a click focuses the field rather than
// the text area in it, which takes text alone.
func (f *Field) HitTest(at widget.Point) widget.Widget { return f.HitLeaf(f, at) }

// PasteMimes implements widget.ContentPaster: files, then text, which a
// table copied is offered as beside its picture, then pictures.
func (*Field) PasteMimes() []string {
	return slices.Concat([]string{mediatype.URIList}, transfer.TextMimes(), transfer.ImageMimes())
}

// PasteContent implements widget.ContentPaster.
func (f *Field) PasteContent(kind string, data []byte) {
	if f.Take(kind, data) {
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

// Target is a box that files and pictures can be dropped on.
type Target struct {
	*widget.Box
	Take func(kind string, data []byte) bool
	// Over hears whether something is held over it.
	Over func(on bool)
}

// DragEnter implements widget.DragEnterer.
func (*Target) DragEnter(mimes []string, _ widget.Point) string {
	for _, kind := range append([]string{mediatype.URIList}, transfer.ImageMimes()...) {
		if slices.Contains(mimes, kind) {
			return kind
		}
	}
	return ""
}

// SetDragOver implements widget.DragOverSetter.
func (t *Target) SetDragOver(on bool) { t.Over(on) }

// Drop implements widget.Dropper.
func (t *Target) Drop(kind string, data []byte, _ widget.Point) { t.Take(kind, data) }
