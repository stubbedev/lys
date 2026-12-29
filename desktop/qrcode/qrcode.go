// Package qrcode reads the QR code in a picture and makes one of a text.
package qrcode

import (
	"errors"
	"fmt"
	"image"
	"image/color"
	"slices"

	"github.com/makiuchi-d/gozxing"
	zxing "github.com/makiuchi-d/gozxing/qrcode"
	"github.com/makiuchi-d/gozxing/qrcode/decoder"
)

var (
	// ErrNoCode answers a picture that holds no code.
	ErrNoCode = errors.New("no code found")
	// ErrTooLong is a text that no code has room for.
	ErrTooLong = errors.New("too long for a QR code")
)

// quiet is how many modules of nothing stand around a code.
const quiet = 4

// Encode is the QR code of payload, dark on white, at most side by side: as many
// whole pixels to a module as that has room for, one at the least.
func Encode(payload string, side int) (*image.Gray, error) {
	m, err := zxing.NewQRCodeWriter().Encode(payload, gozxing.BarcodeFormat_QR_CODE, 0, 0, map[gozxing.EncodeHintType]any{
		gozxing.EncodeHintType_CHARACTER_SET: "UTF-8", gozxing.EncodeHintType_MARGIN: quiet, gozxing.EncodeHintType_ERROR_CORRECTION: decoder.ErrorCorrectionLevel_L,
	})
	if err != nil {
		return nil, fmt.Errorf("%w: %d bytes: %w", ErrTooLong, len(payload), err)
	}
	w, px := m.GetWidth(), max(1, side/m.GetWidth())
	img := image.NewGray(image.Rect(0, 0, w*px, w*px))
	for y := range w * px {
		for x := range w * px {
			if !m.Get(x/px, y/px) {
				img.SetGray(x, y, color.Gray{Y: 0xff})
			}
		}
	}
	return img, nil
}

// Decode is the payload of the QR code in img, ErrNoCode when it holds none.
func Decode(img *image.RGBA) (string, error) {
	w, h := img.Rect.Dx(), img.Rect.Dy()
	src, err := gozxing.NewPlanarYUVLuminanceSource(luminance(img), w, h, 0, 0, w, h, false)
	if err != nil {
		return "", fmt.Errorf("cannot read the picture for a QR code: %w", err)
	}
	bmp, err := gozxing.NewBinaryBitmap(gozxing.NewHybridBinarizer(src))
	if err != nil {
		return "", fmt.Errorf("cannot read the picture for a QR code: %w", err)
	}
	res, err := zxing.NewQRCodeReader().Decode(bmp, map[gozxing.DecodeHintType]any{gozxing.DecodeHintType_TRY_HARDER: true})
	if _, missing := errors.AsType[gozxing.NotFoundException](err); missing {
		return "", ErrNoCode
	}
	if err != nil {
		return "", fmt.Errorf("cannot decode the QR code: %w", err)
	}
	return res.GetText(), nil
}

func luminance(img *image.RGBA) []byte {
	w, h := img.Rect.Dx(), img.Rect.Dy()
	out := make([]byte, 0, w*h)
	for y := range h {
		at := img.PixOffset(img.Rect.Min.X, img.Rect.Min.Y+y)
		for px := range slices.Chunk(img.Pix[at:at+w*4], 4) {
			r, g, b, a := uint32(px[0])*0x101, uint32(px[1])*0x101, uint32(px[2])*0x101, uint32(px[3])*0x101
			lum := (r + 2*g + b) * 255 / (4 * 0xffff)
			out = append(out, byte((lum*a+(0xffff-a)*255)/0xffff)) //nolint:gosec // a blend of two values at most 255
		}
	}
	return out
}
