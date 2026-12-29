package mcp

import (
	"bytes"
	"fmt"
	"image"
	"image/jpeg"
	"image/png"
	"math"

	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/desktop/imagedecode"
	"github.com/stubbedev/lys/lib/exif"
	"github.com/stubbedev/lys/lib/mediatype"
	"github.com/stubbedev/lys/lib/render"
)

// maxResultBytes is the most text, and the most of a picture, that one result
// has, so a huge listing or file cannot flood the client's context.
const maxResultBytes = 256 << 10

// maxDataBytes is the most data that one result has as base64, which is a third
// longer and has the rest of the result beside it.
const maxDataBytes = maxResultBytes / 2

const (
	// maxDecodedBytes is the most that a picture takes up while it is made
	// smaller.
	maxDecodedBytes = 512 << 20
	// longestSide is the most pixels that a picture made smaller has on a side.
	longestSide = 4096
	jpegQuality = 85
)

// elsewhere tells how a client gets data that is too long for one answer of the
// tool, empty for a tool that does not answer with data.
func elsewhere(tool string) string {
	switch tool {
	case "clipboard_get":
		return "`lysctl clipboard get` prints all of it"
	case "file_read":
		return fmt.Sprintf("read it in parts of up to %d bytes with offset and length, or copy it with file_copy", maxDataBytes)
	case "mail_attachment":
		return "save it to a file with mail_save"
	case "mail_display":
		return "`lysctl mail display` prints all of it"
	case "mail_raw":
		return "`lysctl mail raw` prints all of it"
	case "note_read":
		return "`lysctl note read` prints all of it"
	}
	return ""
}

// tooLong is the error of a tool whose answer is too long, with the way to get
// all of it.
func tooLong(tool string, reason error) error {
	if how := elsewhere(tool); how != "" {
		return fmt.Errorf("%w; %s", reason, how)
	}
	return reason
}

// smaller is the encoded picture made to fit into a result, and its type. It
// has as many pixels as fit, turned as the picture says it is shown.
func smaller(picture []byte) (fitting []byte, kind, note string, err error) {
	_, decoded, err := imagedecode.MeasureData(picture)
	if err != nil {
		return nil, "", "", err
	}
	if decoded > maxDecodedBytes {
		return nil, "", "", fmt.Errorf("it takes up %s when it is decoded", op.Bytes(uint64(decoded)).Text)
	}
	stored, err := imagedecode.Decode(picture)
	if err != nil {
		return nil, "", "", err
	}
	turned := imagedecode.OrientationOf(picture, "a picture for an MCP client")
	size := stored.Bounds().Size()
	width, height := turned.Size(size.X, size.Y)
	size = scaled(size, min(1, longestSide/float64(max(width, height))))
	for {
		shown := render.Resample(stored, stored.Bounds(), size.X, size.Y)
		if turned != exif.TopLeft {
			w, h := turned.Size(size.X, size.Y)
			upright := image.NewRGBA(image.Rect(0, 0, w, h))
			if err := turned.Draw(upright, shown); err != nil {
				return nil, "", "", err
			}
			shown = upright
		}
		fitting, kind, err = encoded(shown)
		if err != nil {
			return nil, "", "", err
		}
		if len(fitting) <= maxResultBytes {
			return fitting, kind, fmt.Sprintf("The picture has %dx%d pixels and %s. This is one of %dx%d pixels, which fits into an answer.",
				width, height, op.Bytes(uint64(len(picture))).Text, shown.Rect.Dx(), shown.Rect.Dy()), nil
		}
		size = scaled(size, min(0.9, 0.95*math.Sqrt(maxResultBytes/float64(len(fitting)))))
	}
}

func scaled(size image.Point, by float64) image.Point {
	return image.Pt(max(1, int(float64(size.X)*by)), max(1, int(float64(size.Y)*by)))
}

// encoded is the picture as a JPEG, or as a PNG when it can be seen through.
func encoded(picture *image.RGBA) (data []byte, kind string, err error) {
	var out bytes.Buffer
	if picture.Opaque() {
		err = jpeg.Encode(&out, picture, &jpeg.Options{Quality: jpegQuality})
		return out.Bytes(), mediatype.JPEG, err
	}
	err = png.Encode(&out, picture)
	return out.Bytes(), mediatype.PNG, err
}
