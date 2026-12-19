package media

import (
	"errors"
	"fmt"
	"image"
	"io"
	"time"

	"github.com/stubbedev/lys/lib/media/demux"
)

// packetDecoder decodes the packets of a video track that are each a
// whole frame, every one a keyframe, into RGBA of the track's size.
type packetDecoder interface {
	decode(dst *image.RGBA, packet []byte) error
}

// cpuCodec is a video codec decoded in Go: how its decoder opens for a
// track, and the largest frame it decodes, which bounds the buffers a
// Stream allocates for the track before any frame is read.
type cpuCodec struct {
	open                           func(demux.Track) (packetDecoder, error)
	maxWidth, maxHeight, maxPixels int
}

// cpuCodecOf is the codec decoded in Go of c, false for a codec decoded
// on the GPU or not at all.
func cpuCodecOf(c demux.Codec) (cpuCodec, bool) {
	switch c {
	case demux.ProRes:
		return proresCodec, true
	case demux.MJPEG:
		return mjpegCodec, true
	case demux.PNG:
		return pngVideoCodec, true
	case demux.RLE:
		return rleVideoCodec, true
	case demux.Raw:
		return rawVideoCodec, true
	case demux.DV:
		return dvCodec, true
	}
	return cpuCodec{}, false
}

// cpuFile is a media file's video decoded in Go a frame at a time into
// the Stream's RGBA buffers.
type cpuFile struct {
	path  string
	demux *demux.File
	video demux.Track
	info  Info
	dec   packetDecoder
}

// newCPUFile makes the source of video, of f, decoded by codec: a frame
// size past the codec's bound is unsupported.
func newCPUFile(path string, f *demux.File, video demux.Track, info Info, codec cpuCodec) (*cpuFile, error) {
	for _, size := range []struct{ w, h int }{{video.Width, video.Height}, {info.Width, info.Height}} {
		if w, h := size.w, size.h; w < 1 || h < 1 || w > codec.maxWidth || h > codec.maxHeight || w*h > codec.maxPixels {
			return nil, fmt.Errorf("media: %s: a %dx%d %s video, past the %dx%d of %d pixels it decodes: %w", path, w, h, video.Codec, codec.maxWidth, codec.maxHeight, codec.maxPixels, errors.ErrUnsupported)
		}
	}
	dec, err := codec.open(video)
	if err != nil {
		return nil, fmt.Errorf("media: %s: %w", path, err)
	}
	if info.Width != video.Width || info.Height != video.Height || ((video.Rotation%360)+360)%360 != 0 {
		if dec, err = newTransformDecoder(dec, video.Width, video.Height, info.Width, info.Height, video.Rotation, video.AspectX, video.AspectY); err != nil {
			return nil, fmt.Errorf("media: %s: %w", path, err)
		}
	}
	return &cpuFile{path: path, demux: f, video: video, info: info, dec: dec}, nil
}

func (f *cpuFile) Info() Info { return f.info }

// ReadFrame decodes the next frame into dst; the frames come in
// presentation order.
func (f *cpuFile) ReadFrame(dst *image.RGBA) (time.Duration, error) {
	p, err := f.demux.ReadPacket()
	if errors.Is(err, io.EOF) {
		return 0, io.EOF
	}
	if err != nil {
		return 0, fmt.Errorf("media: %w", err)
	}
	if err := f.dec.decode(dst, p.Data); err != nil {
		return 0, fmt.Errorf("media: %s: the %s frame at %v: %w", f.path, f.video.Codec, p.PTS, err)
	}
	return p.PTS, nil
}

func (f *cpuFile) Seek(t time.Duration) error {
	if _, err := f.demux.Seek(t); err != nil {
		return fmt.Errorf("media: %w", err)
	}
	return nil
}

func (f *cpuFile) Close() error { return f.demux.Close() }

// audibleCPU is a file's video decoded in Go and its sound.
type audibleCPU struct {
	*cpuFile
	*sound
}

func (f *audibleCPU) Close() error { return errors.Join(f.cpuFile.Close(), f.close()) }
