package media

import (
	"errors"
	"fmt"
	"image"
	"io"
	"time"

	"github.com/stubbedev/lys/lib/media/demux"
)

// codedFrame is a frame as a packet carries it, and whether it is a
// keyframe.
type codedFrame struct {
	data []byte
	key  bool
}

// packetDecoder decodes the packets of a video track that each show a
// whole frame, drawn anew or over the one before, into RGBA of the
// track's size.
type packetDecoder interface {
	decode(dst *image.RGBA, frame codedFrame) error
}

// cpuCodec is a video codec decoded in Go: how its decoder opens for a
// track, the largest frame it decodes, which bounds the buffers a
// Stream allocates for the track before any frame is read, and, for a
// codec whose packets may carry more than one frame, how a packet
// splits into its frames in presentation order, nil for a codec whose
// packet is one frame, and for a codec whose frames state their display
// aspect, a packet's in reduced form, nil for one whose frames do not.
type cpuCodec struct {
	open                           func(demux.Track) (packetDecoder, error)
	maxWidth, maxHeight, maxPixels int
	appendFrames                   func(frames [][]byte, packet []byte) ([][]byte, error)
	aspect                         func(packet []byte) (x, y int, err error)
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
	case demux.ScreenVideo:
		return screenVideoCodec, true
	case demux.ScreenVideo2:
		return screenVideo2Codec, true
	}
	return cpuCodec{}, false
}

// cpuFile is a media file's video decoded in Go a frame at a time into
// the Stream's RGBA buffers.
type cpuFile struct {
	path         string
	demux        *demux.File
	video        demux.Track
	info         Info
	dec          packetDecoder
	appendFrames func(frames [][]byte, packet []byte) ([][]byte, error)
	packet       demux.Packet
	frames       [][]byte
	next         int
}

// streamAspect is the display aspect the first packet of f's selected
// video states by aspect, f left to read that packet again; 0:0 for a
// video of no packets.
func streamAspect(path string, f *demux.File, video demux.Track, aspect func([]byte) (int, int, error)) (x, y int, err error) {
	p, err := f.ReadPacket()
	if errors.Is(err, io.EOF) {
		return 0, 0, nil
	}
	if err != nil {
		return 0, 0, fmt.Errorf("media: %w", err)
	}
	if x, y, err = aspect(p.Data); err != nil {
		return 0, 0, fmt.Errorf("media: %s: the aspect of the %s packet at %v: %w", path, video.Codec, p.PTS, err)
	}
	if err := f.Seek(p.PTS); err != nil {
		return 0, 0, fmt.Errorf("media: %w", err)
	}
	return x, y, nil
}

// newCPUFile makes the source of video, of f, decoded by codec: a coded
// frame size past the codec's bound is unsupported.
func newCPUFile(path string, f *demux.File, video demux.Track, info Info, codec cpuCodec) (*cpuFile, error) {
	if w, h := video.Width, video.Height; w < 1 || h < 1 || w > codec.maxWidth || h > codec.maxHeight || w*h > codec.maxPixels {
		return nil, fmt.Errorf("media: %s: a %dx%d %s video, past the %dx%d of %d pixels it decodes: %w", path, w, h, video.Codec, codec.maxWidth, codec.maxHeight, codec.maxPixels, errors.ErrUnsupported)
	}
	dec, err := codec.open(video)
	if err != nil {
		return nil, fmt.Errorf("media: %s: %w", path, err)
	}
	if dec, err = orientedDecoder(dec, video, info); err != nil {
		return nil, fmt.Errorf("media: %s: %w", path, err)
	}
	appendFrames := codec.appendFrames
	if appendFrames == nil {
		appendFrames = appendPacket
	}
	return &cpuFile{path: path, demux: f, video: video, info: info, dec: dec, appendFrames: appendFrames}, nil
}

// orientedDecoder is dec, its frames turned to the display size and
// orientation of video where they are not those it is coded at.
func orientedDecoder(dec packetDecoder, video demux.Track, info Info) (packetDecoder, error) {
	if info.Width == video.Width && info.Height == video.Height && video.Rotation%360 == 0 {
		return dec, nil
	}
	return newTransformDecoder(dec, video.Width, video.Height, info.Width, info.Height, video.Rotation, video.AspectX, video.AspectY)
}

func appendPacket(frames [][]byte, packet []byte) ([][]byte, error) {
	return append(frames, packet), nil
}

func (f *cpuFile) Info() Info { return f.info }

// ReadFrame decodes the next frame into dst; the frames come in
// presentation order. The frames of a packet that carries several
// share its duration evenly.
func (f *cpuFile) ReadFrame(dst *image.RGBA) (time.Duration, error) {
	if f.next == len(f.frames) {
		if err := f.readPacket(); err != nil {
			return 0, err
		}
	}
	i := f.next
	f.next++
	pts := f.packet.PTS + f.packet.Duration*time.Duration(i)/time.Duration(len(f.frames))
	if err := f.dec.decode(dst, codedFrame{data: f.frames[i], key: f.packet.Key}); err != nil {
		return 0, fmt.Errorf("media: %s: the %s frame at %v: %w", f.path, f.video.Codec, pts, err)
	}
	return pts, nil
}

func (f *cpuFile) readPacket() error {
	p, err := f.demux.ReadPacket()
	if errors.Is(err, io.EOF) {
		return io.EOF
	}
	if err != nil {
		return fmt.Errorf("media: %w", err)
	}
	f.packet, f.next = p, 0
	if f.frames, err = f.appendFrames(f.frames[:0], p.Data); err != nil {
		return fmt.Errorf("media: %s: the %s packet at %v: %w", f.path, f.video.Codec, p.PTS, err)
	}
	if len(f.frames) > 1 && p.Duration == 0 {
		f.frames = f.frames[:0]
		return fmt.Errorf("media: %s: the %s packet at %v carries %d frames and no duration to time them by", f.path, f.video.Codec, p.PTS, len(f.frames))
	}
	return nil
}

func (f *cpuFile) Seek(t time.Duration) error {
	f.frames, f.next = f.frames[:0], 0
	if err := f.demux.Seek(t); err != nil {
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
