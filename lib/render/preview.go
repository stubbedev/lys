package render

import (
	"bytes"
	"errors"
	"fmt"
	"image"
)

// maxPreviewPixels is the most pixels a picture is decoded from by
// DecodePreview.
const maxPreviewPixels = 64 << 20

// ErrNoPreview is data DecodePreview makes no picture of.
var ErrNoPreview = errors.New("render: not a picture that can be shown")

// DecodePreview is the picture data encodes, shrunk to fit side by side. One
// of more pixels than a preview is worth is refused undecoded.
func DecodePreview(data []byte, side int) (image.Image, error) {
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrNoPreview, err)
	}
	if cfg.Width <= 0 || cfg.Height <= 0 || int64(cfg.Width)*int64(cfg.Height) > maxPreviewPixels {
		return nil, fmt.Errorf("%w: %dx%d pixels", ErrNoPreview, cfg.Width, cfg.Height)
	}
	img, err := DecodeImage(data)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrNoPreview, err)
	}
	w, h := cfg.Width, cfg.Height
	if w <= side && h <= side {
		return img, nil
	}
	if w >= h {
		w, h = side, max(1, h*side/w)
	} else {
		w, h = max(1, w*side/h), side
	}
	return Resample(img, img.Bounds(), w, h), nil
}
