package media

import (
	"errors"
	"fmt"
	"image"
	"math/bits"
)

// displaySize is the size a video of width x height shows at after its
// track's rotation and display aspect ratio: the coded frame scaled to
// the aspect ratio, then turned clockwise by rotation degrees.
func displaySize(width, height, rotation, aspectX, aspectY int) (int, int, error) {
	if width < 1 || height < 1 {
		return 0, 0, fmt.Errorf("media: video frame size %dx%d is not positive: %w", width, height, errors.ErrUnsupported)
	}
	rot := ((rotation % 360) + 360) % 360
	switch rot {
	case 0, 90, 180, 270:
	default:
		rot = 0
	}
	dispW := width
	if aspectX > 0 && aspectY > 0 {
		q, ok := scaledWidth(height, aspectX, aspectY)
		if !ok {
			return 0, 0, fmt.Errorf("media: display aspect %d:%d on a %dx%d video is past the decoder's bound: %w", aspectX, aspectY, width, height, errors.ErrUnsupported)
		}
		dispW = max(q, 1)
	}
	outW, outH := dispW, height
	if rot == 90 || rot == 270 {
		outW, outH = outH, outW
	}
	if outW > qtMaxWidth || outH > qtMaxHeight || outW*outH > qtMaxPixels {
		return 0, 0, fmt.Errorf("media: a %dx%d display of a %dx%d video is past the decoder's bound: %w", outW, outH, width, height, errors.ErrUnsupported)
	}
	return outW, outH, nil
}

// scaledWidth is height scaled by the aspect ratio aspectX:aspectY,
// rounded down, false when it overflows or is past qtMaxWidth.
func scaledWidth(height, aspectX, aspectY int) (int, bool) {
	hi, lo := bits.Mul64(uint64(height), uint64(aspectX)) //nolint:gosec // height and aspectX are positive and bounded by displaySize
	if hi >= uint64(aspectY) {                            //nolint:gosec // aspectY is positive
		return 0, false
	}
	q, _ := bits.Div64(hi, lo, uint64(aspectY)) //nolint:gosec // aspectY is positive
	if q > uint64(qtMaxWidth) {
		return 0, false
	}
	return int(q), true
}

// transformDecoder turns a packet decoder's coded frames to their
// display size and orientation.
type transformDecoder struct {
	dec        packetDecoder
	codedW     int
	codedH     int
	rotation   int
	unrotatedW int
	unrotatedH int
	outW, outH int
	tmp        *image.RGBA
}

func newTransformDecoder(dec packetDecoder, codedW, codedH, outW, outH, rotation, aspectX, aspectY int) (*transformDecoder, error) {
	if codedW < 1 || codedH < 1 {
		return nil, fmt.Errorf("media: video frame size %dx%d is not positive: %w", codedW, codedH, errors.ErrUnsupported)
	}
	unrotatedW := codedW
	if aspectX > 0 && aspectY > 0 {
		q, ok := scaledWidth(codedH, aspectX, aspectY)
		if !ok {
			return nil, fmt.Errorf("media: display aspect %d:%d on a %dx%d video is past the decoder's bound: %w", aspectX, aspectY, codedW, codedH, errors.ErrUnsupported)
		}
		unrotatedW = max(q, 1)
	}
	rot := ((rotation % 360) + 360) % 360
	switch rot {
	case 0, 90, 180, 270:
	default:
		rot = 0
	}
	expectW, expectH := unrotatedW, codedH
	if rot == 90 || rot == 270 {
		expectW, expectH = expectH, expectW
	}
	if outW != expectW || outH != expectH {
		return nil, fmt.Errorf("media: a %dx%d display of a %dx%d video, want %dx%d: %w", outW, outH, codedW, codedH, expectW, expectH, errors.ErrUnsupported)
	}
	return &transformDecoder{
		dec: dec, codedW: codedW, codedH: codedH,
		rotation: rot, unrotatedW: unrotatedW, unrotatedH: codedH,
		outW: outW, outH: outH,
		tmp: image.NewRGBA(image.Rect(0, 0, codedW, codedH)),
	}, nil
}

func (d *transformDecoder) decode(dst *image.RGBA, frame codedFrame) error {
	if err := checkFrameBuffer(dst, d.outW, d.outH); err != nil {
		return err
	}
	if err := d.dec.decode(d.tmp, frame); err != nil {
		return err
	}
	srcStride := d.tmp.Stride
	dstStride := dst.Stride
	dstBase := dst.PixOffset(dst.Rect.Min.X, dst.Rect.Min.Y)
	for y := range d.outH {
		row := dst.Pix[dstBase+y*dstStride:]
		for x := range d.outW {
			ux, uy := d.unrotate(x, y)
			sx := ux
			if d.unrotatedW != d.codedW {
				sx = ux * d.codedW / d.unrotatedW
			}
			sp := d.tmp.Pix[uy*srcStride+4*sx:]
			dp := row[4*x:]
			dp[0], dp[1], dp[2], dp[3] = sp[0], sp[1], sp[2], sp[3]
		}
	}
	return nil
}

func (d *transformDecoder) unrotate(x, y int) (int, int) {
	switch d.rotation {
	case 90:
		return y, d.codedH - 1 - x
	case 180:
		return d.unrotatedW - 1 - x, d.unrotatedH - 1 - y
	case 270:
		return d.unrotatedW - 1 - y, x
	}
	return x, y
}
