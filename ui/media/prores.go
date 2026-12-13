package media

import (
	"errors"
	"fmt"
	"image"
	"io"
	"time"

	"github.com/stubbedev/lys/lib/media/demux"
	"github.com/stubbedev/lys/lib/media/prores"
)

// The matrices of 10-bit limited-range YCbCr, luma from 64 to 940 and
// chroma about 512, to 8-bit RGB in 16.16 fixed point.
var (
	bt601Limited10  = yuvMatrix{ky: 19077, yoff: 64, rv: 26149, gu: 6419, gv: 13320, bu: 33050}
	bt709Limited10  = yuvMatrix{ky: 19077, yoff: 64, rv: 29372, gu: 3494, gv: 8731, bu: 34610}
	bt2020Limited10 = yuvMatrix{ky: 19077, yoff: 64, rv: 27503, gu: 3069, gv: 10657, bu: 35091}
)

const (
	chromaMid10 = 512
	alphaMax10  = prores.SampleMax
)

// proresMatrix is the matrix of a ProRes frame's matrix_coefficients
// code: BT.601 for 5 and 6, BT.2020 for 9 and 10, and BT.709 for 1 and
// for a frame that names none, ProRes being made for HD.
func proresMatrix(code uint8) yuvMatrix {
	switch code {
	case 5, 6:
		return bt601Limited10
	case 9, 10:
		return bt2020Limited10
	}
	return bt709Limited10
}

// proresFile is a media file's ProRes video, decoded in Go a frame at a
// time into the Stream's RGBA buffers.
type proresFile struct {
	path  string
	demux *demux.File
	info  Info
	dec   *prores.Decoder
}

func (f *proresFile) Info() Info { return f.info }

// ReadFrame decodes the next frame into dst. Every ProRes frame is a
// keyframe, and the frames come in presentation order.
func (f *proresFile) ReadFrame(dst *image.RGBA) (time.Duration, error) {
	p, err := f.demux.ReadPacket()
	if errors.Is(err, io.EOF) {
		return 0, io.EOF
	}
	if err != nil {
		return 0, fmt.Errorf("media: %w", err)
	}
	fr, err := f.dec.Decode(p.Data)
	if err != nil {
		return 0, fmt.Errorf("media: %s: the frame at %v: %w", f.path, p.PTS, err)
	}
	if fr.Width != f.info.Width || fr.Height != f.info.Height {
		return 0, fmt.Errorf("media: %s: a %dx%d frame at %v in a %dx%d track: %w", f.path, fr.Width, fr.Height, p.PTS, f.info.Width, f.info.Height, prores.ErrInvalidFrame)
	}
	proresToRGBA(dst, fr)
	return p.PTS, nil
}

func (f *proresFile) Seek(t time.Duration) error {
	if _, err := f.demux.Seek(t); err != nil {
		return fmt.Errorf("media: %w", err)
	}
	return nil
}

func (f *proresFile) Close() error { return f.demux.Close() }

// audibleProRes is a file's ProRes video and its sound.
type audibleProRes struct {
	*proresFile
	*sound
}

func (f *audibleProRes) Close() error { return errors.Join(f.proresFile.Close(), f.close()) }

// proresToRGBA converts a decoded frame to dst, of its size: its matrix
// applied, a 4:2:2 frame's chroma interpolated between the samples
// co-sited with even pixels, and alpha premultiplied.
func proresToRGBA(dst *image.RGBA, f *prores.Frame) {
	m := proresMatrix(f.Matrix)
	cw := f.ChromaWidth()
	for y := range f.Height {
		row := dst.Pix[y*dst.Stride : y*dst.Stride+4*f.Width]
		luma := f.Y[y*f.Stride : y*f.Stride+f.Width]
		cb := f.Cb[y*f.ChromaStride : y*f.ChromaStride+cw]
		cr := f.Cr[y*f.ChromaStride : y*f.ChromaStride+cw]
		var alpha []uint16
		if f.A != nil {
			alpha = f.A[y*f.Stride : y*f.Stride+f.Width]
		}
		for x, l := range luma {
			c := x
			if f.Chroma == prores.Chroma422 {
				c = x >> 1
			}
			u, v := int32(cb[c]), int32(cr[c])
			if f.Chroma == prores.Chroma422 && x&1 == 1 && c+1 < cw {
				u, v = (u+int32(cb[c+1])+1)>>1, (v+int32(cr[c+1])+1)>>1
			}
			u, v = u-chromaMid10, v-chromaMid10
			yy := (int32(l)-m.yoff)*m.ky + 1<<15
			p := row[4*x : 4*x+4]
			r, g, b := clamp8((yy+m.rv*v)>>16), clamp8((yy-m.gu*u-m.gv*v)>>16), clamp8((yy+m.bu*u)>>16)
			if alpha == nil {
				p[0], p[1], p[2], p[3] = r, g, b, 255
				continue
			}
			a := int32(alpha[x])
			p[0], p[1], p[2] = premultiply(r, a), premultiply(g, a), premultiply(b, a)
			p[3] = uint8((a*255 + alphaMax10/2) / alphaMax10) //nolint:gosec // at most 255
		}
	}
}

// premultiply is c scaled by a 10-bit alpha, rounded.
func premultiply(c uint8, a int32) uint8 {
	return uint8((int32(c)*a + alphaMax10/2) / alphaMax10) //nolint:gosec // at most 255
}
