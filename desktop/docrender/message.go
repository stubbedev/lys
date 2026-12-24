package docrender

import (
	"context"
	"errors"
	"fmt"
	"image"
	"image/draw"
	"io"
	"math"
	"os"

	"github.com/stubbedev/memory-go"

	"github.com/stubbedev/lys/desktop/htmlview"
	"github.com/stubbedev/lys/mail/body"
	"github.com/stubbedev/lys/mail/bodyview"
)

// The page a message's thumbnail shows the top of: as wide in CSS px
// as a mail reader lays a message out, and tall as a portrait page of
// that width.
const (
	messagePageWidth  = 600
	messagePageHeight = 800
)

// messageLook is what a message's thumbnail is drawn in: a white page,
// as every document's thumbnail is, whatever the desktop's theme.
var messageLook = htmlview.Look{
	Paper:  htmlview.RGB{R: 0xff, G: 0xff, B: 0xff},
	Ink:    htmlview.RGB{R: 0x18, G: 0x18, B: 0x1c},
	Link:   htmlview.RGB{R: 0x10, G: 0x50, B: 0xd0},
	TextPx: 14,
}

// IsMessage reports whether the file at path is an Internet message
// (body.IsMessage, reading its head); a directory is none.
func IsMessage(path string) (bool, error) {
	f, err := os.Open(path) //nolint:gosec // the file the helper was asked to read
	if err != nil {
		return false, fmt.Errorf("docrender: %w", err)
	}
	defer func() { _ = f.Close() }()
	st, err := f.Stat()
	if err != nil {
		return false, fmt.Errorf("docrender: %w", err)
	}
	if !st.Mode().IsRegular() {
		return false, nil
	}
	head := make([]byte, body.HeadBytes)
	n, err := io.ReadFull(f, head)
	if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) && !errors.Is(err, io.EOF) {
		return false, fmt.Errorf("docrender: reading the head of %s: %w", path, err)
	}
	return body.IsMessage(head[:n]), nil
}

// MessageThumbnail draws the top of the message at path as lys-mail
// shows it (bodyview.File), its text set in fonts and its remote
// pictures left out, on a page messagePageWidth by messagePageHeight
// CSS px fitted into a size square. A message past body.MaxMessage is
// ErrTooLarge, one that does not read, or whose showing panicked,
// ErrDamaged.
func MessageThumbnail(path string, size int, fonts *htmlview.Fonts) (_ *image.RGBA, err error) {
	what := fmt.Sprintf("drawing the message %s into %dx%d", path, size, size)
	defer recovered(&err, what)
	if size <= 0 {
		return nil, fmt.Errorf("docrender: %s: an empty box", what)
	}
	f, err := os.Open(path) //nolint:gosec // the message the helper was asked to draw
	if err != nil {
		return nil, fmt.Errorf("docrender: %s: %w", what, err)
	}
	defer func() { _ = f.Close() }()
	scale := float64(size) / messagePageHeight
	at := htmlview.Viewport{Width: messagePageWidth, DPR: scale}
	var mem memory.Shared
	defer func() { err = errors.Join(err, mem.Close()) }()
	msg, err := bodyview.File(context.Background(), f, bodyview.Layout{Look: messageLook, Host: htmlview.Host{Fonts: fonts, Memory: &mem}, At: at})
	if err != nil {
		return nil, classify(what, err)
	}
	defer func() { err = errors.Join(err, msg.Document.Close()) }()
	if err := msg.Document.Settle(context.Background(), 0, size); err != nil {
		return nil, fmt.Errorf("docrender: %s: %w", what, err)
	}
	img := image.NewRGBA(image.Rect(0, 0, int(math.Ceil(messagePageWidth*scale)), size))
	if err := msg.Document.Draw(0, size, func(tile image.Image, top int) {
		draw.Draw(img, tile.Bounds().Add(image.Pt(0, top)), tile, tile.Bounds().Min, draw.Src)
	}); err != nil {
		return nil, fmt.Errorf("docrender: %s: %w", what, err)
	}
	return img, nil
}
