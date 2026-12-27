package media

import (
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"time"

	"github.com/stubbedev/lys/lib/gpu"
	"github.com/stubbedev/lys/lib/media/demux"
)

// soundCodecs are the audio codecs OpenFile decodes.
var soundCodecs = []demux.Codec{demux.AAC, demux.Opus, demux.Vorbis, demux.FLAC, demux.MP3, demux.MP2, demux.ALAC, demux.PCM, demux.AMR, demux.AC3, demux.EAC3, demux.WMA1, demux.WMA2, demux.WMAPro, demux.WMALossless, demux.WMAVoice}

// y4mMagic opens a YUV4MPEG2 stream.
const y4mMagic = "YUV4MPEG2 "

// OpenFile opens a media file: a YUV4MPEG2 stream, known by its magic,
// read seekable as NewY4M reads one, else a file demuxed in process:
// MP4, Matroska/WebM, Ogg, native FLAC, MPEG audio (MP3), WAV, AIFF,
// CAF, AVI, MPEG-TS, MPEG-PS, ADTS, FLV, ASF or raw DV. Its first video
// track decodes on the GPU of the Video showing it (a TextureSource),
// but for the codecs no GPU decodes, Apple ProRes, Motion JPEG, DV, VP8,
// Theora, MPEG-1, MPEG-2, VC-1, WMV 7 and 8, MS-MPEG-4, MPEG-4 Part 2,
// H.263, Sorenson Spark and QuickTime's PNG, Animation and uncompressed video, which decode in Go
// to RGBA (a FrameSource and Seeker), and its first sound track in
// AAC-LC, Opus, Vorbis, FLAC, MP3, MP2, AC-3, E-AC-3, Apple Lossless,
// Windows Media Audio or uncompressed PCM, μ-law or A-law decodes in
// Go, so the source is Audible when the file's sound plays. A file
// of sound alone plays with its cover art for a picture, a neutral
// placeholder when it embeds none, its Info carrying the tags it names;
// one whose sound is all in other codecs is a demux.UnsupportedCodecError.
// A video whose sound does not decode plays without it,
// Info.SoundError saying why. A video codec no decoder reads fails as a
// demux.UnsupportedCodecError naming the codec. A file with neither
// video nor sound, or with a cover that does not decode, is an error
// too; a video codec the device does not decode fails when the Video
// first shows the stream. Seeking lands on the keyframe before the
// target and decodes from there.
func OpenFile(path string) (Source, error) {
	fd, err := os.Open(path) //nolint:gosec // the media file the caller names
	if err != nil {
		return nil, fmt.Errorf("media: open %s: %w", path, err)
	}
	y4m, err := startsY4M(fd)
	if err != nil {
		return nil, errors.Join(fmt.Errorf("media: read %s: %w", path, err), fd.Close())
	}
	if y4m {
		src, err := NewY4M(fd)
		if err != nil {
			return nil, errors.Join(fmt.Errorf("media: open %s: %w", path, err), fd.Close())
		}
		return src, nil
	}
	if err := fd.Close(); err != nil {
		return nil, fmt.Errorf("media: close %s: %w", path, err)
	}
	f, err := demux.OpenFile(path)
	if err != nil {
		return nil, fmt.Errorf("media: open %s: %w", path, err)
	}
	src, err := newFile(path, f)
	if err != nil {
		return nil, errors.Join(err, f.Close())
	}
	return src, nil
}

// startsY4M reports whether f starts with the magic of a YUV4MPEG2
// stream, and leaves it at its start.
func startsY4M(f *os.File) (bool, error) {
	head := make([]byte, len(y4mMagic))
	n, err := f.ReadAt(head, 0)
	if err != nil && !errors.Is(err, io.EOF) {
		return false, err
	}
	return n == len(head) && string(head) == y4mMagic, nil
}

// soundTrack is the index of f's first sound track in a codec OpenFile
// decodes, -1 when it has no sound, or when its sound is all in other
// codecs, which the error names.
func soundTrack(f *demux.File) (int, error) {
	tracks := f.Tracks()
	if ai := slices.IndexFunc(tracks, func(t demux.Track) bool { return t.Kind == demux.Audio && slices.Contains(soundCodecs, t.Codec) }); ai >= 0 {
		return ai, nil
	}
	if other := slices.IndexFunc(tracks, func(t demux.Track) bool { return t.Kind == demux.Audio }); other >= 0 {
		return -1, fmt.Errorf("media: %w", f.Unsupported(other))
	}
	return -1, nil
}

// newFile makes the source of the file f, which the source owns once
// it is made.
func newFile(path string, f *demux.File) (Source, error) {
	tracks := f.Tracks()
	ai, soundErr := soundTrack(f)
	duration := f.Duration()
	vi := slices.IndexFunc(tracks, func(t demux.Track) bool { return t.Kind == demux.Video })
	if vi < 0 {
		if soundErr != nil {
			return nil, soundErr
		}
		if ai < 0 {
			return nil, fmt.Errorf("media: %s has neither video nor sound", path)
		}
		snd, err := openSound(path, f, tracks[ai])
		if err != nil {
			return nil, err
		}
		if duration == 0 {
			duration = tracks[ai].Duration
		}
		sf, err := newSoundFile(path, snd, duration, f.Cover(), f.Tags())
		if err != nil {
			return nil, err
		}
		return Frames(sf), nil
	}
	if err := f.Select(vi); err != nil {
		return nil, fmt.Errorf("media: %w", err)
	}
	video := tracks[vi]
	if video.Codec == demux.Unknown {
		return nil, fmt.Errorf("media: %w", f.Unsupported(vi))
	}
	if duration == 0 {
		duration = video.Duration
	}
	codec, cpu := cpuCodecOf(video.Codec)
	if cpu && codec.aspect != nil && video.AspectX == 0 {
		var err error
		if video.AspectX, video.AspectY, err = streamAspect(path, f, video, codec.aspect); err != nil {
			return nil, err
		}
	}
	info := Info{
		Width: video.Width, Height: video.Height, Duration: duration,
		Rotation: video.Rotation, AspectX: video.AspectX, AspectY: video.AspectY,
		ColorPrimaries: video.ColorPrimaries, TransferCharacteristics: video.TransferCharacteristics,
		MatrixCoefficients: video.MatrixCoefficients, FullRange: video.FullRange,
	}
	pictures, predicted := pictureCodecOf(video.Codec)
	if cpu || predicted {
		w, h, err := displaySize(video.Width, video.Height, video.Rotation, video.AspectX, video.AspectY)
		if err != nil {
			return nil, fmt.Errorf("media: %s: %w", path, err)
		}
		info.Width, info.Height = w, h
	}
	var snd *sound
	if ai >= 0 {
		audio, err := demux.OpenFile(path)
		if err != nil {
			return nil, fmt.Errorf("media: open the sound of %s: %w", path, err)
		}
		if snd, soundErr = openSound(path, audio, tracks[ai]); soundErr != nil {
			if err := audio.Close(); err != nil {
				return nil, fmt.Errorf("media: close the sound of %s: %w", path, err)
			}
		} else if snd.fallback != nil {
			soundErr = snd.fallback
		}
	}
	info.SoundError = soundErr
	if predicted {
		src, err := newPicturesFile(path, f, video, info, pictures)
		switch {
		case err != nil && snd != nil:
			return nil, errors.Join(err, snd.close())
		case err != nil:
			return nil, err
		case snd == nil:
			return Frames(src), nil
		}
		return Frames(&audiblePictures{picturesFile: src, sound: snd}), nil
	}
	if cpu {
		src, err := newCPUFile(path, f, video, info, codec)
		switch {
		case err != nil && snd != nil:
			return nil, errors.Join(err, snd.close())
		case err != nil:
			return nil, err
		case snd == nil:
			return Frames(src), nil
		}
		return Frames(&audibleCPU{cpuFile: src, sound: snd}), nil
	}
	src := &file{path: path, demux: f, video: video, unsupported: f.Unsupported(vi), info: info}
	if snd == nil {
		return Textures(src), nil
	}
	return Textures(&audibleFile{file: src, sound: snd}), nil
}

// file is a media file's video, its packets read by the Stream's packet
// goroutine and decoded on the GPU.
type file struct {
	path        string
	demux       *demux.File
	video       demux.Track
	unsupported error
	info        Info
}

func (f *file) Info() Info { return f.info }

func (f *file) NewVideoDecoder(dev *gpu.Device) (VideoDecoder, error) {
	dec, err := dev.NewVideoDecoder(f.video)
	switch {
	case errors.Is(err, gpu.ErrNoVideoDecoder):
		return nil, fmt.Errorf("media: %w: %w", f.unsupported, err)
	case err != nil:
		return nil, fmt.Errorf("media: %s: %w", f.path, err)
	}
	return dec, nil
}

func (f *file) ReadPacket() (demux.Packet, error) {
	p, err := f.demux.ReadPacket()
	if err != nil && !errors.Is(err, io.EOF) {
		return demux.Packet{}, fmt.Errorf("media: %w", err)
	}
	return p, err
}

func (f *file) Seek(t time.Duration) error {
	if err := f.demux.Seek(t); err != nil {
		return fmt.Errorf("media: %w", err)
	}
	return nil
}

func (f *file) Close() error { return f.demux.Close() }

// audibleFile is a file's video decoded on the GPU and its sound.
type audibleFile struct {
	*file
	*sound
}

func (f *audibleFile) Close() error { return errors.Join(f.file.Close(), f.close()) }
