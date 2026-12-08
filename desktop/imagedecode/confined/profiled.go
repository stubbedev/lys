package confined

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/draw"

	"github.com/stubbedev/lys/lib/icc"
	"github.com/stubbedev/lys/lib/icc/lut"
	"github.com/stubbedev/lys/lib/parallel"

	"github.com/stubbedev/lys/desktop/imagedecode"
)

// isProfiled reports the head of a picture of a format decoded in
// process that the helper decodes to convert by its colour profile
// (imagedecode.ConvertsConfined): a JPEG, PNG or WebP by its magic, and
// a TIFF, whose magic camera raw files share, by its profile.
func isProfiled(head []byte) bool {
	switch {
	case bytes.HasPrefix(head, []byte{0xff, 0xd8, 0xff}),
		bytes.HasPrefix(head, []byte("\x89PNG\r\n\x1a\n")),
		len(head) >= 12 && string(head[:4]) == "RIFF" && string(head[8:12]) == "WEBP":
		return true
	case bytes.HasPrefix(head, []byte("II*\x00")), bytes.HasPrefix(head, []byte("MM\x00*")):
		return imagedecode.ConvertsConfined(bytes.NewReader(head))
	}
	return false
}

// decodeProfiled decodes a picture of a format decoded in process, as
// imagedecode.Decode does, converted to sRGB by the colour profile it
// embeds: one package icc converts by as imagedecode converts by it,
// one of tables, CMYK or Lab by package lut.
func decodeProfiled(data []byte, maxPixels int) (image.Image, error) {
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrDamaged, err)
	}
	if err := checkSize(cfg.Width, cfg.Height, maxPixels); err != nil {
		return nil, err
	}
	var t *lut.Transform
	if profile, err := imagedecode.EmbeddedProfile(bytes.NewReader(data)); err == nil {
		if _, err := icc.Parse(profile); err != nil {
			if t, err = lut.Parse(profile); err != nil {
				return nil, fmt.Errorf("%w: its colour profile: %w", profileError(err), err)
			}
		}
	}
	img, err := imagedecode.Decode(data)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrDamaged, err)
	}
	if t == nil {
		return img, nil
	}
	return convertByTable(img, t)
}

// profileError is the package's error for a profile lut refuses.
func profileError(err error) error {
	if errors.Is(err, lut.ErrUnsupported) {
		return ErrUnsupported
	}
	return ErrDamaged
}

// convertByTable is img converted to sRGB by t: a CMYK picture by a
// CMYK profile, an RGB or grey one by an RGB or grey profile; its rows
// spread over the background workers, each with a cache of its own.
func convertByTable(img image.Image, t *lut.Transform) (*image.NRGBA, error) {
	b := img.Bounds()
	out := image.NewNRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	cmyk, isCMYK := img.(*image.CMYK)
	if isCMYK != (t.Channels() == 4) {
		return nil, fmt.Errorf("%w: a colour profile of %d channels for a %T picture", ErrDamaged, t.Channels(), img)
	}
	if !isCMYK {
		draw.Draw(out, out.Rect, img, b.Min, draw.Src)
	}
	conv := t.Converter()
	grey := t.Channels() == 1
	parallel.Each(b.Dy(), func() func(int) {
		cache := newColourCache(conv)
		return func(y int) {
			dst := out.Pix[y*out.Stride : y*out.Stride+4*b.Dx()]
			if isCMYK {
				src := cmyk.Pix[y*cmyk.Stride : y*cmyk.Stride+4*b.Dx()]
				for x := 0; x < len(src); x += 4 {
					dst[x], dst[x+1], dst[x+2] = cache.rgb([4]uint8(src[x : x+4]))
					dst[x+3] = 0xff
				}
				return
			}
			for x := 0; x < len(dst); x += 4 {
				dev := [4]uint8{dst[x], dst[x+1], dst[x+2]}
				if grey {
					dev = [4]uint8{dst[x]}
				}
				dst[x], dst[x+1], dst[x+2] = cache.rgb(dev)
			}
		}
	})
	return out, nil
}

// cacheBits is the log2 of how many colours a colourCache holds.
const cacheBits = 16

// colourCache holds the last colours converted, each in the slot its
// hash picks: neighbouring pixels of a photo mostly share a colour,
// whose conversion through a table is many times the lookup.
type colourCache struct {
	conv    *lut.Converter
	keys    []uint32
	set     []bool
	colours [][3]uint8
}

func newColourCache(conv *lut.Converter) *colourCache {
	return &colourCache{conv: conv, keys: make([]uint32, 1<<cacheBits), set: make([]bool, 1<<cacheBits), colours: make([][3]uint8, 1<<cacheBits)}
}

// rgb is the eight-bit sRGB colour of the device colour dev.
func (c *colourCache) rgb(dev [4]uint8) (uint8, uint8, uint8) {
	key := uint32(dev[0]) | uint32(dev[1])<<8 | uint32(dev[2])<<16 | uint32(dev[3])<<24
	slot := (key * 0x9E3779B1) >> (32 - cacheBits)
	if c.set[slot] && c.keys[slot] == key {
		v := c.colours[slot]
		return v[0], v[1], v[2]
	}
	r, g, b := c.conv.RGB(dev)
	c.keys[slot], c.set[slot], c.colours[slot] = key, true, [3]uint8{r, g, b}
	return r, g, b
}
