package media

import (
	"container/heap"
	"errors"
	"fmt"
	"image"
	"io"
	"time"

	"github.com/stubbedev/lys/lib/media/demux"
	"github.com/stubbedev/lys/lib/third_party/mpeg4"
)

// mpeg4Codec is the decoder bounds of MPEG-4 Part 2 and H.263 video.
var mpeg4Codec = cpuCodec{maxWidth: mpeg4.MaxWidth, maxHeight: mpeg4.MaxHeight, maxPixels: mpeg4.MaxPixels}

// mpeg4FrameDecoder turns the current MPEG-4 picture into RGBA for the
// transform decoder; the packet argument is unused.
type mpeg4FrameDecoder struct{ pic *mpeg4.Picture }

func (d *mpeg4FrameDecoder) decode(dst *image.RGBA, _ []byte) error {
	p := d.pic
	if p == nil {
		return fmt.Errorf("%w: no picture decoded", ErrInvalidFrame)
	}
	if p.Width != dst.Rect.Dx() || p.Height != dst.Rect.Dy() {
		return fmt.Errorf("%w: a %dx%d picture in a %dx%d track", ErrInvalidFrame, p.Width, p.Height, dst.Rect.Dx(), dst.Rect.Dy())
	}
	if len(p.Y) < p.Height*p.StrideY || len(p.Cb) < (p.Height/2)*p.StrideC || len(p.Cr) < (p.Height/2)*p.StrideC {
		return fmt.Errorf("%w: short MPEG-4 picture planes", ErrInvalidFrame)
	}
	for y := range p.Height {
		row := dst.Pix[y*dst.Stride:]
		yy := p.Y[y*p.StrideY:]
		var cb, cr []uint8
		if y/2 < p.Height/2 {
			cb = p.Cb[(y/2)*p.StrideC:]
			cr = p.Cr[(y/2)*p.StrideC:]
		}
		for x := range p.Width {
			c := x / 2
			u, v := int32(cb[c])-128, int32(cr[c])-128
			r, g, b := yuvPixel(int32(yy[x]), u, v, bt601Limited)
			pix := row[4*x : 4*x+4]
			pix[0], pix[1], pix[2], pix[3] = r, g, b, 255
		}
	}
	return nil
}

// timeHeap is a min-heap of packet presentation times assigned to the
// pictures the decoder returns in display order.
type timeHeap []time.Duration

func (h timeHeap) Len() int           { return len(h) }
func (h timeHeap) Less(i, j int) bool { return h[i] < h[j] }
func (h timeHeap) Swap(i, j int)      { h[i], h[j] = h[j], h[i] }
func (h *timeHeap) Push(x any) {
	v, ok := x.(time.Duration)
	if !ok {
		panic("timeHeap: not a duration")
	}
	*h = append(*h, v)
}

func (h *timeHeap) Pop() any {
	old := *h
	x := old[len(old)-1]
	*h = old[:len(old)-1]
	return x
}

type mpeg4Frame struct {
	img *image.RGBA
	pts time.Duration
}

// mpeg4File is an MPEG-4 Part 2 or H.263 video decoded in Go, keeping
// the decoder's reference frames across packets and returning pictures
// in display order.
type mpeg4File struct {
	path    string
	demux   *demux.File
	video   demux.Track
	info    Info
	dec     *mpeg4.Decoder
	config  []byte
	adapter *mpeg4FrameDecoder
	td      *transformDecoder
	times   timeHeap
	queue   []mpeg4Frame
	done    bool
}

func newMPEG4File(path string, f *demux.File, video demux.Track, info Info) (*mpeg4File, error) {
	for _, size := range []struct{ w, h int }{{video.Width, video.Height}, {info.Width, info.Height}} {
		if w, h := size.w, size.h; w < 1 || h < 1 || w > mpeg4Codec.maxWidth || h > mpeg4Codec.maxHeight || w*h > mpeg4Codec.maxPixels {
			return nil, fmt.Errorf("media: %s: a %dx%d %s video, past the %dx%d of %d pixels it decodes: %w", path, w, h, video.Codec, mpeg4Codec.maxWidth, mpeg4Codec.maxHeight, mpeg4Codec.maxPixels, errors.ErrUnsupported)
		}
	}
	adapter := &mpeg4FrameDecoder{}
	td, err := newTransformDecoder(adapter, video.Width, video.Height, info.Width, info.Height, video.Rotation, video.AspectX, video.AspectY)
	if err != nil {
		return nil, fmt.Errorf("media: %s: %w", path, err)
	}
	m := &mpeg4File{
		path: path, demux: f, video: video, info: info,
		dec: mpeg4.NewDecoder(video.CodecName), config: append([]byte(nil), video.Config...),
		adapter: adapter, td: td,
	}
	if err := m.feedConfig(); err != nil {
		return nil, fmt.Errorf("media: %s: %w", path, err)
	}
	return m, nil
}

func (m *mpeg4File) feedConfig() error {
	if len(m.config) == 0 {
		return nil
	}
	if !hasMPEG4StartCode(m.config) {
		return fmt.Errorf("%s configuration: %w: no start code", m.video.Codec, ErrInvalidFrame)
	}
	if _, err := m.dec.Decode(m.config); err != nil {
		return fmt.Errorf("%s configuration: %w", m.video.Codec, err)
	}
	return nil
}

func (m *mpeg4File) Info() Info { return m.info }

func (m *mpeg4File) push(p *mpeg4.Picture, pts time.Duration) error {
	img := image.NewRGBA(image.Rect(0, 0, m.video.Width, m.video.Height))
	m.adapter.pic = p
	if err := m.adapter.decode(img, nil); err != nil {
		return err
	}
	m.queue = append(m.queue, mpeg4Frame{img: img, pts: pts})
	return nil
}

func (m *mpeg4File) nextTime() time.Duration {
	if len(m.times) == 0 {
		return 0
	}
	v, _ := heap.Pop(&m.times).(time.Duration)
	return v
}

func (m *mpeg4File) enqueue(pics []*mpeg4.Picture) error {
	for _, p := range pics {
		if err := m.push(p, m.nextTime()); err != nil {
			return err
		}
	}
	return nil
}

func (m *mpeg4File) ReadFrame(dst *image.RGBA) (time.Duration, error) {
	for len(m.queue) == 0 {
		if m.done {
			return 0, io.EOF
		}
		p, err := m.demux.ReadPacket()
		if errors.Is(err, io.EOF) {
			m.done = true
			pics := m.dec.Flush()
			if len(pics) > 0 {
				if err := m.enqueue(pics); err != nil {
					return 0, fmt.Errorf("media: %s: the %s frame at the end: %w", m.path, m.video.Codec, err)
				}
			}
			continue
		}
		if err != nil {
			return 0, fmt.Errorf("media: %w", err)
		}
		if !hasMPEG4StartCode(p.Data) {
			return 0, fmt.Errorf("media: %s: the %s frame at %v: %w: no start code", m.path, m.video.Codec, p.PTS, ErrInvalidFrame)
		}
		c0, n0, d0 := m.dec.Stats()
		pics, err := m.dec.Decode(p.Data)
		c1, n1, d1 := m.dec.Stats()
		if c1 > c0 {
			heap.Push(&m.times, p.PTS)
		}
		for range d1 - d0 {
			if len(m.times) > 0 {
				heap.Pop(&m.times)
			}
		}
		if err != nil {
			return 0, fmt.Errorf("media: %s: the %s frame at %v: %w: %w", m.path, m.video.Codec, p.PTS, ErrInvalidFrame, err)
		}
		if err := m.enqueue(pics); err != nil {
			return 0, fmt.Errorf("media: %s: the %s frame at %v: %w", m.path, m.video.Codec, p.PTS, err)
		}
		_ = n0
		_ = n1
	}
	f := m.queue[0]
	m.queue = m.queue[1:]
	if err := checkFrameBuffer(dst, m.info.Width, m.info.Height); err != nil {
		return 0, err
	}
	// f.img is the decoded picture at coded size; apply the track's
	// rotation and aspect if it asks for one.
	if m.video.Width != m.info.Width || m.video.Height != m.info.Height || ((m.video.Rotation%360)+360)%360 != 0 {
		if err := m.transformInto(dst, f.img); err != nil {
			return 0, err
		}
	} else {
		copy(dst.Pix, f.img.Pix)
	}
	return f.pts, nil
}

// transformInto rotates and stretches src into dst as the track's
// display matrix and aspect require.
func (m *mpeg4File) transformInto(dst, src *image.RGBA) error {
	// m.adapter decoded f.img at coded size; transformDecoder's decode
	// takes a packet argument and calls adapter.decode, which would
	// re-run on the current picture, so reproduce its mapping directly
	// by wrapping the image as a picture decoder.
	wrapper := &rgbaPacketDecoder{img: src}
	td, err := newTransformDecoder(wrapper, m.video.Width, m.video.Height, m.info.Width, m.info.Height, m.video.Rotation, m.video.AspectX, m.video.AspectY)
	if err != nil {
		return err
	}
	return td.decode(dst, nil)
}

type rgbaPacketDecoder struct{ img *image.RGBA }

func (d *rgbaPacketDecoder) decode(dst *image.RGBA, _ []byte) error {
	if d.img.Rect.Dx() != dst.Rect.Dx() || d.img.Rect.Dy() != dst.Rect.Dy() {
		return fmt.Errorf("%w: a %dx%d picture in a %dx%d track", ErrInvalidFrame, d.img.Rect.Dx(), d.img.Rect.Dy(), dst.Rect.Dx(), dst.Rect.Dy())
	}
	copy(dst.Pix, d.img.Pix)
	return nil
}

func (m *mpeg4File) Seek(t time.Duration) error {
	if _, err := m.demux.Seek(t); err != nil {
		return fmt.Errorf("media: %w", err)
	}
	m.dec.Reset()
	m.times = m.times[:0]
	m.queue = m.queue[:0]
	m.done = false
	if err := m.feedConfig(); err != nil {
		return fmt.Errorf("media: %s: %w", m.path, err)
	}
	return nil
}

func (m *mpeg4File) Close() error { return m.demux.Close() }

// audibleMPEG4 is an MPEG-4 or H.263 file with sound.
type audibleMPEG4 struct {
	*mpeg4File
	*sound
}

func (f *audibleMPEG4) Close() error { return errors.Join(f.mpeg4File.Close(), f.close()) }

// hasMPEG4StartCode reports whether data starts a unit of an MPEG-4
// Part 2 or H.263 elementary stream: an MPEG-4 start code (00 00 01)
// or an H.263 picture start code (00 00 80 with its top six bits).
func hasMPEG4StartCode(data []byte) bool {
	for i := 0; i+2 < len(data); i++ {
		if data[i] != 0 || data[i+1] != 0 {
			continue
		}
		if data[i+2] == 1 || data[i+2]&0xfc == 0x80 {
			return true
		}
	}
	return false
}
