package media

import (
	"errors"
	"fmt"
	"image"
	"io"
	"time"

	"github.com/stubbedev/lys/lib/media/demux"
	"github.com/stubbedev/lys/lib/media/yuv"
)

// pictureDecoder decodes in Go a video whose pictures predict from each
// other: a packet may complete no picture, or several. Its pictures are in
// display order, and valid until its next call.
type pictureDecoder interface {
	Decode(packet []byte, pts time.Duration) ([]*yuv.Picture, error)
	// Flush is what the decoder held back for reordering at the end.
	Flush() []*yuv.Picture
	// Reset prepares the decoder for a keyframe, after a seek.
	Reset()
}

// pictureCodec is a video codec a pictureDecoder decodes: how one opens for
// a track, and the largest frame it decodes, as a cpuCodec's.
type pictureCodec struct {
	open                           func(demux.Track) (pictureDecoder, error)
	maxWidth, maxHeight, maxPixels int
	// hdBT709 is set where a high definition video that names no matrix is
	// BT.709, as broadcasts and discs are.
	hdBT709 bool
}

// The matrix_coefficients codes (ISO/IEC 23091-2) of BT.709 and of a
// video that names none, and the size past which video is high definition.
const (
	matrixBT709       = 1
	matrixUnspecified = 2
	sdMaxWidth        = 1024
	sdMaxHeight       = 576
)

func (c pictureCodec) matrixOf(t demux.Track) uint16 {
	named := t.MatrixCoefficients != 0 && t.MatrixCoefficients != matrixUnspecified
	if !named && c.hdBT709 && (t.Width > sdMaxWidth || t.Height > sdMaxHeight) {
		return matrixBT709
	}
	return t.MatrixCoefficients
}

// pictureCodecOf is the codec a pictureDecoder decodes c by, false for any
// other.
func pictureCodecOf(c demux.Codec) (pictureCodec, bool) {
	switch c {
	case demux.MPEG4, demux.H263:
		return mpeg4Codec, true
	case demux.VP8:
		return vp8Codec, true
	case demux.Theora:
		return theoraCodec, true
	case demux.MPEG2:
		return mpeg2Codec, true
	case demux.VC1:
		return vc1Codec, true
	case demux.MSMPEG4:
		return msmpeg4Codec, true
	case demux.VP6:
		return vp6Codec, true
	}
	return pictureCodec{}, false
}

// pictureFrame draws the picture it holds, the packetDecoder that a
// transformDecoder turns to its display size and orientation.
type pictureFrame struct {
	picture *yuv.Picture
	matrix  yuvMatrix
}

func (f *pictureFrame) decode(dst *image.RGBA, _ codedFrame) error {
	p := f.picture
	if p.Width != dst.Rect.Dx() || p.Height != dst.Rect.Dy() {
		return fmt.Errorf("%w: a %dx%d picture in a %dx%d track", ErrInvalidFrame, p.Width, p.Height, dst.Rect.Dx(), dst.Rect.Dy())
	}
	pictureToRGBA(dst, p, f.matrix)
	return nil
}

// picturesFile is a media file's video decoded by a pictureDecoder into the
// Stream's RGBA buffers.
type picturesFile struct {
	path  string
	demux *demux.File
	video demux.Track
	info  Info
	dec   pictureDecoder
	frame *pictureFrame
	out   packetDecoder
	queue []*yuv.Picture
	ended bool
}

// newPicturesFile makes the source of video, of f, decoded by codec: a
// frame size past the codec's bound is unsupported.
func newPicturesFile(path string, f *demux.File, video demux.Track, info Info, codec pictureCodec) (*picturesFile, error) {
	if w, h := video.Width, video.Height; w < 1 || h < 1 || w > codec.maxWidth || h > codec.maxHeight || w*h > codec.maxPixels {
		return nil, fmt.Errorf("media: %s: a %dx%d %s video, past the %dx%d of %d pixels it decodes: %w", path, w, h, video.Codec, codec.maxWidth, codec.maxHeight, codec.maxPixels, errors.ErrUnsupported)
	}
	dec, err := codec.open(video)
	if err != nil {
		return nil, fmt.Errorf("media: %s: %w", path, err)
	}
	frame := &pictureFrame{matrix: uncompressedMatrix8(codec.matrixOf(video), video.FullRange)}
	out, err := orientedDecoder(frame, video, info)
	if err != nil {
		return nil, fmt.Errorf("media: %s: %w", path, err)
	}
	return &picturesFile{path: path, demux: f, video: video, info: info, dec: dec, frame: frame, out: out}, nil
}

func (f *picturesFile) Info() Info { return f.info }

// ReadFrame draws the next picture into dst.
func (f *picturesFile) ReadFrame(dst *image.RGBA) (time.Duration, error) {
	for len(f.queue) == 0 {
		if f.ended {
			return 0, io.EOF
		}
		if err := f.readPacket(); err != nil {
			return 0, err
		}
	}
	p := f.queue[0]
	f.queue = f.queue[1:]
	f.frame.picture = p
	if err := f.out.decode(dst, codedFrame{}); err != nil {
		return 0, fmt.Errorf("media: %s: the %s frame at %v: %w", f.path, f.video.Codec, p.PTS, err)
	}
	return p.PTS, nil
}

func (f *picturesFile) readPacket() error {
	p, err := f.demux.ReadPacket()
	if errors.Is(err, io.EOF) {
		f.ended = true
		f.queue = f.dec.Flush()
		return nil
	}
	if err != nil {
		return fmt.Errorf("media: %w", err)
	}
	if f.queue, err = f.dec.Decode(p.Data, p.PTS); err != nil {
		return fmt.Errorf("media: %s: the %s frame at %v: %w: %w", f.path, f.video.Codec, p.PTS, ErrInvalidFrame, err)
	}
	return nil
}

func (f *picturesFile) Seek(t time.Duration) error {
	if err := f.demux.Seek(t); err != nil {
		return fmt.Errorf("media: %w", err)
	}
	f.dec.Reset()
	f.queue, f.ended = nil, false
	return nil
}

func (f *picturesFile) Close() error { return f.demux.Close() }

// audiblePictures is a file's video decoded by a pictureDecoder and its
// sound.
type audiblePictures struct {
	*picturesFile
	*sound
}

func (f *audiblePictures) Close() error { return errors.Join(f.picturesFile.Close(), f.close()) }
