// Package media is lys-ui's playback framework, GTK's GtkMediaStream in
// pure Go: a Source decodes frames (and, when Audible, sound), and a
// Stream plays one on the loop with play, pause, seek, loop, volume and
// a clock that follows the audio when there is any. widget.Video paints
// a Stream and widget.MediaControls drives it.
//
// Built-in sources: animated images (NewAnimation), YUV4MPEG2 (NewY4M),
// both decoded on the CPU, and MP4, Matroska/WebM, Ogg, FLAC, MP3, WAV,
// AIFF and CAF files (OpenFile), demuxed in process, their H.264, H.265,
// AV1 and VP9 video decoded through Vulkan Video on the GPU the windows
// draw with, their ProRes, Motion JPEG, QuickTime PNG, Animation and
// uncompressed video in Go, and their AAC, Opus, Vorbis, FLAC, MP3,
// AC-3, E-AC-3, Apple Lossless and uncompressed sound in Go. A file of sound alone shows its cover art, or a neutral
// placeholder, while it plays, and names its title, artist and album
// in its Info. Sound
// plays through the PulseAudio native protocol, which PulseAudio and
// pipewire-pulse serve.
//
//	src, err := media.OpenFile("talk.mp4")
//	stream := media.NewStream(application, src, "talk")
//	video := widget.NewVideo(face, 13, stream)
//	stream.Play()
package media

import (
	"errors"
	"image"
	"io"
	"time"

	"github.com/stubbedev/lys/lib/gpu"
	"github.com/stubbedev/lys/lib/media/demux"
	"github.com/stubbedev/lys/lib/pulse/native"
	"github.com/stubbedev/lys/lib/render"
)

// AudioFormat is the PCM an Audible source delivers: interleaved
// signed 16-bit little-endian samples at Rate, one per speaker of
// Layout in its order. The sound server converts it to its sink's.
type AudioFormat struct {
	Rate   int
	Layout native.ChannelMap
}

func (f AudioFormat) frameBytes() int { return 2 * len(f.Layout) }

// Info describes a source's video.
type Info struct {
	// Width and Height are the frame size in pixels.
	Width, Height int
	// Duration is the length; zero when the source cannot know it.
	Duration time.Duration
	// Tags are the title, artist and album a file of sound alone
	// names; empty for any other source.
	Tags demux.Tags
	// SoundAlone is set on a file of sound alone, whose picture is its
	// cover art or a placeholder.
	SoundAlone bool
	// SoundError is why a video's sound does not play: its codec has
	// no decoder, or its decoder does not open. It is nil for a video
	// whose sound plays or that has none.
	SoundError error
	// Rotation is a video's display rotation in degrees clockwise,
	// from its container's track header.
	Rotation int
	// AspectX and AspectY are a video's display aspect ratio in
	// reduced form, from its container's pixel aspect and clean
	// aperture, else the one a DV video's frames state; zero when
	// neither names one.
	AspectX, AspectY int
	// ColorPrimaries, TransferCharacteristics and MatrixCoefficients
	// are a video's colour signalling codes (ISO/IEC 23091-2), zero
	// when its container names none; FullRange is its full-range flag.
	ColorPrimaries, TransferCharacteristics, MatrixCoefficients uint16
	FullRange                                                   bool
}

// infoCloser is what every source of video has: its Info, and a Close
// that may be called from any goroutine at any time and must unblock a
// read in progress.
type infoCloser interface {
	Info() Info
	Close() error
}

// Source is a video a Stream plays: exactly one of a FrameSource,
// decoded on the CPU, made a Source by Frames, or a TextureSource,
// decoded on the GPU, made one by Textures. Match hands it to the
// function for its kind; the capabilities it has besides (Seeker,
// Audible, StillSource, PictureSource, YUVSource) are those of the source Match hands
// over.
type Source interface {
	infoCloser
	Match(frames func(FrameSource), textures func(TextureSource))
	sealed()
}

// Frames is src as a Source.
func Frames(src FrameSource) Source { return framesSource{src} }

// Textures is src as a Source.
func Textures(src TextureSource) Source { return texturesSource{src} }

type framesSource struct{ FrameSource }

type texturesSource struct{ TextureSource }

func (s framesSource) Match(frames func(FrameSource), _ func(TextureSource)) { frames(s.FrameSource) }

func (s texturesSource) Match(_ func(FrameSource), textures func(TextureSource)) {
	textures(s.TextureSource)
}

func (framesSource) sealed()   {}
func (texturesSource) sealed() {}

// FrameSource is a source decoding its frames on the CPU, in
// presentation order. ReadFrame and Seek are called from one goroutine.
type FrameSource interface {
	infoCloser
	// ReadFrame decodes the next frame into dst, which is Info's size,
	// and returns its presentation time. It returns io.EOF after the
	// last frame.
	ReadFrame(dst *image.RGBA) (time.Duration, error)
}

// TextureSource is a source whose video the GPU decodes: it hands out
// the video track's packets in decode order, and the Stream decodes
// them on the device of the Video showing it (Stream.UseDevice).
// ReadPacket and Seek are called from one goroutine, NewVideoDecoder
// from the device's.
type TextureSource interface {
	infoCloser
	Seeker
	// NewVideoDecoder opens a decoder of the video track on dev, an
	// error naming the codec and the file where dev decodes none. A
	// Stream that moves to another device closes the decoder and opens
	// one on the next.
	NewVideoDecoder(dev *gpu.Device) (VideoDecoder, error)
	// ReadPacket returns the video track's next packet, its Data valid
	// until the next ReadPacket or Seek, and io.EOF after the last.
	// After Seek(t) the packets start at the keyframe at or before t.
	ReadPacket() (demux.Packet, error)
}

// VideoDecoder decodes a TextureSource's packets on one GPU device,
// what a *gpu.VideoDecoder does: Decode takes the packets in decode
// order, Next hands out the frames they complete in presentation order,
// nil when there is none yet, Flush hands out the frames held back at
// the track's end, Reset drops what is decoding for a seek, and Close
// releases the decoder with every frame it handed out. Next waits for
// nothing: a frame's picture may still be decoding (its Decoded tells).
// Busy reports, without waiting, a decoder so far behind the packets it
// took that Decode of another could wait for it: the Stream holds its
// next packet back until the following tick. A device that was lost
// fails Decode, Reset and Busy with gpu.ErrDeviceLost.
type VideoDecoder interface {
	Busy() (bool, error)
	Decode(p demux.Packet) error
	Next() *gpu.VideoFrame
	Flush()
	Reset() error
	Close()
}

// StillSource is a FrameSource whose frames are rasters it keeps
// unchanged for its whole life, a decoded animation's: the stream shows
// them as they are, under their own identity, so each is copied nowhere
// and a GPU uploads it once however often it plays. ReadStill takes the
// place of ReadFrame.
type StillSource interface {
	ReadStill() (render.StillImage, time.Duration, error)
}

// PictureSource is a FrameSource that shows the same pictures again as
// it loops, an animation compositing its frames as they are read:
// Picture identifies the picture the last ReadFrame filled its buffer
// with, the same each time, so what is made of one can be kept.
type PictureSource interface {
	Picture() render.ImageID
}

// Seeker is a source that can reposition: after Seek(t) the next frame
// read is the one showing at t.
type Seeker interface {
	Seek(t time.Duration) error
}

// Audible is a source with a sound track.
type Audible interface {
	// AudioFormat is the layout of the PCM OpenAudio returns.
	AudioFormat() AudioFormat
	// OpenAudio returns the track from t as PCM in AudioFormat;
	// closing it stops the decoding.
	OpenAudio(t time.Duration) (io.ReadCloser, error)
}

var (
	errClosed = errors.New("media: the source is closed")
	errNoYUV  = errors.New("media: the source decodes no 4:2:0 YUV")
)

type mutedFrames struct{ FrameSource }

type seekableMutedFrames struct {
	mutedFrames
	Seeker
}

type mutedTextures struct{ TextureSource }

// WithoutAudio returns src with its sound track hidden, for playback
// with no audio output at all (a muted Stream still opens one).
func WithoutAudio(src Source) Source {
	var muted Source
	src.Match(func(f FrameSource) {
		if seeker, ok := f.(Seeker); ok {
			muted = Frames(seekableMutedFrames{mutedFrames{f}, seeker})
			return
		}
		muted = Frames(mutedFrames{f})
	}, func(t TextureSource) {
		muted = Textures(mutedTextures{t})
	})
	return muted
}
