package confined

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/draw"
	"log"

	"github.com/stubbedev/lys/lib/icc"
	"github.com/stubbedev/lys/lib/icc/lut"
	"github.com/stubbedev/lys/lib/parallel"

	"github.com/stubbedev/lys/desktop/imagedecode"
)

// isProfiled reports a picture of a format decoded in process that the
// helper decodes (imagedecode.ErrNeedsHelper): one of a format that can
// embed a colour profile by its magic, and a TIFF, whose magic camera
// raw files share, by imagedecode.NeedsHelper.
func isProfiled(data []byte) bool {
	if imagedecode.ProfiledFormat(data) {
		return true
	}
	if _, ok := tiffOf(data); ok {
		return imagedecode.NeedsHelper(bytes.NewReader(data))
	}
	return false
}

// decodeProfiled decodes a picture of a format decoded in process, or a
// CMYK TIFF (decodeCMYKTIFF), converted to sRGB by the colour profile it
// embeds (convertByProfile).
func decodeProfiled(data []byte, maxPixels int) (image.Image, error) {
	img, profile, err := decodeStored(data, maxPixels)
	if err != nil {
		return nil, err
	}
	return convertByProfile(img, profile), nil
}

// decodeStored is a picture decodeProfiled decodes, its colours as
// stored, and the colour profile it embeds.
func decodeStored(data []byte, maxPixels int) (image.Image, []byte, error) {
	if isSeparatedTIFF(data) {
		img, err := decodeCMYKTIFF(data, maxPixels)
		if err != nil {
			return nil, nil, err
		}
		profile, err := imagedecode.EmbeddedProfile(bytes.NewReader(data))
		if err != nil && !errors.Is(err, imagedecode.ErrNoProfile) {
			return nil, nil, fmt.Errorf("%w: %w", ErrDamaged, err)
		}
		return img, profile, nil
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, nil, fmt.Errorf("%w: %w", ErrDamaged, err)
	}
	if err := checkSize(cfg.Width, cfg.Height, maxPixels); err != nil {
		return nil, nil, err
	}
	img, profile, err := imagedecode.DecodeStored(data)
	if err != nil {
		return nil, nil, fmt.Errorf("%w: %w", ErrDamaged, err)
	}
	return img, profile, nil
}

// convertByProfile is img converted to sRGB by profile (nil none): by
// its perceptual table, or its matrix and curves (package lut). A
// profile that does not convert (damaged, of a kind lut does not
// convert by, of another device than the picture's) leaves the picture
// as stored, its pixels whole, and is logged.
func convertByProfile(img image.Image, profile []byte) image.Image {
	if profile == nil {
		return img
	}
	if p, err := icc.Parse(profile); err == nil && p.Identity() {
		return img
	}
	t, err := lut.Parse(profile)
	if err == nil {
		var converted image.Image
		if converted, err = convertByTable(img, t); err == nil {
			return converted
		}
	}
	log.Printf("the picture shows uncorrected, as its colour profile does not convert: %v", err)
	return img
}

// convertCMYK is a CMYK picture converted to sRGB by profile
// (convertByProfile), with the opacity of shown, the picture as it
// shows without the profile, which it is where the profile does not
// convert.
func convertCMYK(cmyk *image.CMYK, profile []byte, shown *image.NRGBA) image.Image {
	converted := convertByProfile(cmyk, profile)
	if converted == image.Image(cmyk) {
		return shown
	}
	out := image.NewNRGBA(shown.Rect)
	draw.Draw(out, out.Rect, converted, converted.Bounds().Min, draw.Src)
	for i := 3; i < len(out.Pix); i += 4 {
		out.Pix[i] = shown.Pix[i]
	}
	return out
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
