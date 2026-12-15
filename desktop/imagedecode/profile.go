package imagedecode

import (
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"io"
	"log"
	"os"

	"github.com/stubbedev/memory-go"

	"github.com/stubbedev/lys/lib/icc"
)

// ErrNeedsHelper is a picture of a format decoded in process that only
// lys-docthumb shows as it is: one whose colour profile package icc
// does not convert by (a profile of tables, CMYK or Lab), which the
// helper converts by, or a CMYK TIFF, which it alone decodes. The
// caller decodes it through the helper.
var ErrNeedsHelper = errors.New("imagedecode: the picture is decoded by lys-docthumb, which alone converts its colour profile")

// NeedsHelper reports whether the picture r holds is known before its
// pixels decode to need lys-docthumb (ErrNeedsHelper): every one but a
// JPEG XL picture, whose profile its codestream carries.
func NeedsHelper(r io.ReaderAt) bool {
	_, err := converterBefore(r, "")
	return errors.Is(err, ErrNeedsHelper)
}

// converterBefore is the converter of the profile the picture r holds
// embeds where its container says so (EmbeddedProfile), known before
// its pixels decode; nil for none. A profile only the helper converts
// by, or a CMYK TIFF, is ErrNeedsHelper; a damaged profile is logged as
// name's, and the picture shows uncorrected.
func converterBefore(r io.ReaderAt, name string) (*icc.Converter, error) {
	h := &headReader{r: r}
	if err := h.fill(); err != nil {
		return nil, err
	}
	if isSeparatedTIFF(h) {
		return nil, fmt.Errorf("%w: a CMYK TIFF", ErrNeedsHelper)
	}
	profile, err := embedded(h)
	if errors.Is(err, ErrNoProfile) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return converterFor(profile, name)
}

// converterFor is profile's converter: nil for none or for sRGB's, and
// for a damaged one, which is logged as name's (where name is not "")
// and leaves the picture uncorrected, as its pixels are whole;
// ErrNeedsHelper for one package icc does not convert by.
func converterFor(profile []byte, name string) (*icc.Converter, error) {
	if profile == nil {
		return nil, nil
	}
	p, err := icc.Parse(profile)
	switch {
	case errors.Is(err, icc.ErrUnsupported):
		return nil, fmt.Errorf("%w: %w", ErrNeedsHelper, err)
	case err != nil:
		if name != "" {
			log.Printf("imagedecode: %s shows uncorrected, as its colour profile is damaged: %v", name, err)
		}
		return nil, nil
	case p.Identity():
		return nil, nil
	}
	return p.Converter(), nil
}

// convert is d with its colours converted to sRGB by c (nil none): an
// eight-bit RGBA, NRGBA, grey or paletted picture in place, another
// (YCbCr, sixteen-bit) into an RGBA raster, in mem when it is not nil,
// d freed. A grey picture with an RGB profile, or the other way round,
// keeps its colours.
func convert(mem *memory.Shared, d Decoded, c *icc.Converter) (Decoded, error) {
	if c == nil {
		return d, nil
	}
	grey := c.Channels() == 1
	switch m := d.Image.(type) {
	case *image.RGBA:
		if !grey {
			convertPremultiplied(m.Pix, c)
		}
		return d, nil
	case *image.NRGBA:
		if !grey {
			for i := 0; i < len(m.Pix); i += 4 {
				m.Pix[i], m.Pix[i+1], m.Pix[i+2] = c.RGB(m.Pix[i], m.Pix[i+1], m.Pix[i+2])
			}
		}
		return d, nil
	case *image.Gray:
		if grey {
			for i, v := range m.Pix {
				m.Pix[i], _, _ = c.RGB(v, v, v)
			}
		}
		return d, nil
	case *image.Paletted:
		for i, col := range m.Palette {
			n, _ := color.NRGBAModel.Convert(col).(color.NRGBA)
			if grey {
				n.G, n.B = n.R, n.R
			}
			n.R, n.G, n.B = c.RGB(n.R, n.G, n.B)
			m.Palette[i] = n
		}
		return d, nil
	}
	_, isGrey := d.Image.(*image.Gray16)
	if grey != isGrey {
		return d, nil
	}
	b := d.Image.Bounds()
	out := Decoded{Image: image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))}
	if mem != nil {
		var err error
		if out, _, err = OffHeapRGBA(mem, b.Dx(), b.Dy()); err != nil {
			return Decoded{}, errors.Join(err, d.Free())
		}
	}
	dst, _ := out.Image.(*image.RGBA)
	draw.Draw(dst, dst.Rect, d.Image, b.Min, draw.Src)
	if err := d.Free(); err != nil {
		return Decoded{}, errors.Join(fmt.Errorf("freeing the pixels converted from: %w", err), out.Free())
	}
	convertPremultiplied(dst.Pix, c)
	return out, nil
}

// convertPremultiplied converts premultiplied RGBA pixels by c, each
// unpremultiplied first and premultiplied again.
func convertPremultiplied(pix []byte, c *icc.Converter) {
	for i := 0; i < len(pix); i += 4 {
		a := int(pix[i+3])
		if a == 0 {
			continue
		}
		px := pix[i : i+3 : i+3]
		if a == 255 {
			px[0], px[1], px[2] = c.RGB(px[0], px[1], px[2])
			continue
		}
		var n [3]uint8
		for k, v := range px {
			n[k] = uint8(min(255, (int(v)*255+a/2)/a)) //nolint:gosec // at most 255
		}
		n[0], n[1], n[2] = c.RGB(n[0], n[1], n[2])
		for k, v := range n {
			px[k] = uint8((int(v)*a + 127) / 255) //nolint:gosec // at most a
		}
	}
}

// NeedsHelperFile is NeedsHelper of the file at path; false for one it
// cannot open, whose decode then tells why.
func NeedsHelperFile(path string) bool {
	f, err := os.Open(path) //nolint:gosec // the caller's image path
	if err != nil {
		return false
	}
	defer f.Close()
	return NeedsHelper(newStream(f, f))
}
