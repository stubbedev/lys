// Package demux reads the tracks and packets of MP4 (ISO BMFF),
// Matroska/WebM and Ogg files, native FLAC streams, MPEG audio (MP3)
// files, the WAV (RIFF, RF64 and BW64), AIFF/AIFF-C and CAF files of
// uncompressed sound, the CAF files of Apple Lossless, AVI files
// (OpenDML's included), MPEG transport and program streams, bare MPEG
// video, ADTS, FLV, ASF and raw DV streams, in pure Go.
//
// Open sniffs the container, enumerates its tracks (codec, frame size
// or sample rate and channels, the codec's configuration record) and
// returns a File that reads packets in file order with their
// timestamps and seeks to keyframes: through the sample tables (stss)
// of an MP4, its fragments' sample flags, or a Matroska file's Cues.
// A Matroska file without Cues for the track seeks through an index
// built by scanning its clusters once, on the first seek, as an Ogg
// file does through its pages and an MP3 file through its frames; a
// FLAC stream bisects the file for the frame, a file of uncompressed
// sound starts at the frame itself, and a CAF file of Apple Lossless at
// the packet its packet table places the frame in. Cover returns the
// picture a file embeds as its cover art, Tags the title, artist and
// album it names.
//
//	f, err := demux.OpenFile("clip.mkv")
//	for _, t := range f.Tracks() { ... }
//	p, err := f.ReadPacket() // io.EOF after the last packet
//	err = f.Seek(30 * time.Second)
//
// Every size and count read from the file is checked against the
// bytes around it before anything is allocated for it, so a malformed
// file fails with an error instead of exhausting memory.
package demux

import (
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"time"

	"github.com/stubbedev/lys/lib/filemagic"
	"github.com/stubbedev/lys/lib/media/lpcm"
)

// Format is a container format.
type Format uint8

// The formats Open reads.
const (
	MP4 Format = iota + 1
	Matroska
	WebM
	Ogg
	NativeFLAC
	MPEGAudio
	WAV
	AIFF
	CAF
	AVI
	// RawDV is a DV camera's stream, DIF frames back to back.
	RawDV
	// MPEGTS is an MPEG-2 transport stream, Blu-ray's and camcorders'
	// M2TS included.
	MPEGTS
	// MPEGPS is an MPEG program or system stream, a DVD's VOB included,
	// or a bare MPEG video stream.
	MPEGPS
	// ADTS is a stream of AAC frames.
	ADTS
	// FLV is Flash Video.
	FLV
	// ASF is Advanced Systems Format, that of WMV and WMA files.
	ASF
)

func (f Format) String() string {
	switch f {
	case MP4:
		return "MP4"
	case Matroska:
		return "Matroska"
	case WebM:
		return "WebM"
	case Ogg:
		return "Ogg"
	case NativeFLAC:
		return "FLAC"
	case MPEGAudio:
		return "MPEG audio"
	case WAV:
		return "WAV"
	case AIFF:
		return "AIFF"
	case CAF:
		return "CAF"
	case AVI:
		return "AVI"
	case RawDV:
		return "raw DV"
	case MPEGTS:
		return "MPEG-TS"
	case MPEGPS:
		return "MPEG-PS"
	case ADTS:
		return "ADTS"
	case FLV:
		return "FLV"
	case ASF:
		return "ASF"
	}
	return fmt.Sprintf("Format(%d)", uint8(f))
}

// Kind is what a track carries.
type Kind uint8

// The kinds of track.
const (
	Other Kind = iota
	Video
	Audio
	Subtitle
)

func (k Kind) String() string {
	//exhaustive:enforce
	switch k {
	case Video:
		return "video"
	case Audio:
		return "audio"
	case Subtitle:
		return "subtitle"
	case Other:
	}
	return "other"
}

// Codec is a coding format a track is in.
type Codec uint8

// The codecs the demuxer recognises. Unknown is any other, named by
// the track's CodecName.
const (
	Unknown Codec = iota
	H264
	H265
	AV1
	VP8
	VP9
	Opus
	Vorbis
	AAC
	FLAC
	MP3
	// PCM is uncompressed sound, its samples coded as the track's
	// Sample says.
	PCM
	// ALAC is Apple Lossless.
	ALAC
	// ProRes is Apple ProRes, of any profile; CodecName tells which.
	ProRes
	// MJPEG is Motion JPEG, each packet a JPEG picture or two fields.
	MJPEG
	// PNG is a video whose packets are PNG pictures.
	PNG
	// RLE is Apple QuickTime Animation ("rle "), each packet an RLE-coded
	// RGBA frame.
	RLE
	// Raw is uncompressed video, its pixel layout named by CodecName
	// ("raw ", "2vuy", "yuv2", "v210") and Depth.
	Raw
	// AC3 is Dolby Digital (AC-3) and EAC3 its Enhanced extension.
	AC3
	EAC3
	// AMR is Adaptive Multi-Rate narrowband speech (AMR-NB).
	AMR
	// MPEG4 is MPEG-4 Part 2 Visual (ISO/IEC 14496-2).
	MPEG4
	// H263 is ITU-T H.263 baseline video, which QuickTime's h263 and
	// s263 sample entries carry.
	H263
	// DV is DV25, DVCPRO, DVCPRO50 and DVCPRO HD video, each packet
	// one DIF frame: a 720-line one may carry two video frames.
	DV
	// MPEG2 is MPEG-1 and MPEG-2 video (ISO/IEC 11172-2 and 13818-2),
	// each packet a coded picture, or both fields of one, with the
	// headers before it.
	MPEG2
	// Theora is Xiph.Org's Theora, its Config the three headers laced
	// as Vorbis's are.
	Theora
	// VC1 is SMPTE 421M video, CodecName its FourCC: "WMV3" for the
	// Simple and Main profiles, whose Config is the sequence header, and
	// "WVC1" for the Advanced one, whose Config is the sequence and entry
	// point headers with their start codes.
	VC1
	// MP2 is MPEG audio Layer I and II.
	MP2
	// MSMPEG4 is Microsoft's MPEG-4 versions 1 to 3 and Windows Media
	// Video 7 and 8, CodecName its FourCC.
	MSMPEG4
	// WMA1 to WMAVoice are the Windows Media Audio codecs, which the
	// track's Wave configures beside its Config.
	WMA1
	WMA2
	WMAPro
	WMALossless
	WMAVoice
	// ScreenVideo and ScreenVideo2 are the screen captures of Flash, whose
	// decoder has to be told a packet's Key.
	ScreenVideo
	ScreenVideo2
	// VP6 is On2's VP6, CodecName the FourCC of how the container stores
	// it.
	VP6
	// Nellymoser is Nellymoser Asao, the mono speech of Flash.
	Nellymoser
	// Speex is Xiph.Org's Speex, its Config the header of an Ogg stream,
	// nil in Flash Video, which has none.
	Speex
)

var codecNames = [...]string{
	Unknown:      "unknown",
	H264:         "H.264",
	H265:         "H.265",
	AV1:          "AV1",
	VP8:          "VP8",
	VP9:          "VP9",
	Opus:         "Opus",
	Vorbis:       "Vorbis",
	AAC:          "AAC",
	FLAC:         "FLAC",
	MP3:          "MP3",
	PCM:          "PCM",
	ALAC:         "ALAC",
	ProRes:       "ProRes",
	MJPEG:        "Motion JPEG",
	PNG:          "PNG",
	RLE:          "QuickTime Animation",
	Raw:          "uncompressed video",
	AC3:          "AC-3",
	EAC3:         "E-AC-3",
	AMR:          "AMR-NB",
	MPEG4:        "MPEG-4 Part 2",
	H263:         "H.263",
	DV:           "DV",
	MPEG2:        "MPEG-2",
	Theora:       "Theora",
	VC1:          "VC-1",
	MP2:          "MPEG audio Layer II",
	MSMPEG4:      "MS-MPEG-4",
	WMA1:         "Windows Media Audio 1",
	WMA2:         "Windows Media Audio 2",
	WMAPro:       "Windows Media Audio Pro",
	WMALossless:  "Windows Media Audio Lossless",
	WMAVoice:     "Windows Media Audio Voice",
	ScreenVideo:  "Flash Screen Video",
	ScreenVideo2: "Flash Screen Video 2",
	VP6:          "On2 VP6",
	Nellymoser:   "Nellymoser Asao",
	Speex:        "Speex",
}

func (c Codec) String() string {
	if int(c) < len(codecNames) {
		return codecNames[c]
	}
	return fmt.Sprintf("Codec(%d)", uint8(c))
}

// Track is one stream of a file.
type Track struct {
	// Index is the track's position in Tracks, which Packet.Track
	// and Select name it by.
	Index int
	Kind  Kind
	Codec Codec
	// CodecName is the container's own name for the codec: an MP4
	// sample entry type ("avc1") or a Matroska codec ID
	// ("V_MPEG4/ISO/AVC").
	CodecName string
	// Config is the codec's configuration record: avcC for H.264,
	// hvcC for H.265, av1C for AV1, vpcC for VP9 in MP4 (empty in
	// Matroska), an OpusHead for Opus (built from dOps in MP4), the
	// Xiph-laced identification, comment and setup headers for Vorbis
	// (see XiphHeaders), the AudioSpecificConfig for AAC, the body
	// of the STREAMINFO block for FLAC and the magic cookie for ALAC
	// (the ALACSpecificConfig, which a CAF file may put after frma and
	// alac atoms). A Matroska ProRes track's is the FourCC naming its
	// profile; its packets are frames as MOV holds them, the frame
	// header the Matroska codec mapping leaves out put back.
	Config []byte
	// Width and Height are a video track's coded frame size.
	Width, Height int
	// Depth is a video sample entry's depth field: bits per pixel for
	// QuickTime Animation, and the pixel layout depth for "raw "; zero
	// when the container does not say.
	Depth int
	// Rotation is a video track's display rotation in degrees
	// clockwise from its coded picture, from the track header's matrix.
	Rotation int
	// AspectX and AspectY are a video track's display aspect ratio in
	// reduced form, from its pixel aspect (pasp) and clean aperture
	// (clap) boxes; zero when the track names none.
	AspectX, AspectY int
	// ColorPrimaries, TransferCharacteristics and MatrixCoefficients
	// are a video track's colr codes (ISO/IEC 23091-2), zero when it
	// names none; FullRange is its full-range flag.
	ColorPrimaries, TransferCharacteristics, MatrixCoefficients uint16
	FullRange                                                   bool
	// SampleRate and Channels describe an audio track.
	SampleRate, Channels int
	// Sample is how a PCM track codes its samples, interleaved a
	// frame at a time; zero for any other codec.
	Sample lpcm.Format
	// Wave is the framing a Windows Media Audio track's WAVEFORMATEX
	// states; zero for any other codec.
	Wave WaveFraming
	// Speakers places the channels of a WAV track whose
	// WAVE_FORMAT_EXTENSIBLE header names their positions, or of a FLAC
	// track whose WAVEFORMATEXTENSIBLE_CHANNEL_MASK comment does; zero
	// where the file names none.
	Speakers Speakers
	// Duration is the track's length; zero when the file does not
	// say.
	Duration time.Duration
	// CodecDelay is the decoder output to drop at the stream's start
	// as the container states it: an MP4 edit list's media time (AAC
	// encoder priming, Opus pre-skip) or a Matroska CodecDelay. Packet
	// timestamps have it subtracted, so the first packet of such a
	// track starts before zero. An Opus track whose container states
	// none still has its pre-skip in the OpusHead.
	CodecDelay time.Duration
	// SeekPreRoll is how long before a seek target the decoder has
	// to start to converge (80 ms for Opus).
	SeekPreRoll time.Duration
}

// WaveFraming is what a WAVEFORMATEX says of a compressed stream: the
// average bytes a second, the bytes of a block and the bits of a decoded
// sample.
type WaveFraming struct {
	ByteRate, BlockAlign, BitsPerSample int
}

// Speakers is a WAVE channel mask (dwChannelMask): bit i set places a
// channel at the i-th WAVE speaker position (front left, front right,
// front centre, LFE, back left, back right, front left and right of
// centre, back centre, side left and right, then the seven top
// positions), the channels in the order of their bits.
type Speakers uint32

// Packet is one access unit or audio frame of a track.
type Packet struct {
	Track int
	// PTS is when the packet's first frame is presented. Packets come
	// in decode order, so reordered video's PTS do not increase
	// monotonically.
	PTS time.Duration
	// Duration is how long the packet presents; zero when the
	// container does not say.
	Duration time.Duration
	// Key is set on packets a decoder can start at.
	Key bool
	// Data is the packet as the container stores it: length-prefixed
	// NAL units for H.264 and H.265 (the prefix size is in Config).
	// It is valid until the next ReadPacket or Seek.
	Data []byte
}

// UnsupportedCodecError is a track whose codec has no decoder.
type UnsupportedCodecError struct {
	File  string
	Track int
	Codec string
}

func (e *UnsupportedCodecError) Error() string {
	return fmt.Sprintf("demux: %s: track %d: codec %s is not supported", e.File, e.Track, e.Codec)
}

// ErrMalformed is a file whose structure is invalid; errors wrap it
// with what was being read and where.
var ErrMalformed = errors.New("malformed file")

// ErrUnknownFormat is a file in none of the formats Open reads.
var ErrUnknownFormat = errors.New("in no container lys reads")

// container is what a format implements: its tracks, packets in file
// order, positioning before a keyframe, and what it says of its sound.
type container interface {
	tracks() []Track
	duration() time.Duration
	next(selected []bool, buf []byte) (Packet, error)
	seek(track int, t time.Duration, selected []bool) error
	metadata() *metadata
}

// File is an open media file. A File belongs to one goroutine.
type File struct {
	name     string
	format   Format
	c        container
	selected []bool
	buf      []byte
	closer   io.Closer
}

// OpenFile opens and demuxes the file at path. Close closes it.
func OpenFile(path string) (*File, error) {
	fd, err := os.Open(path) //nolint:gosec // the media file the caller names
	if err != nil {
		return nil, fmt.Errorf("demux: %w", err)
	}
	st, err := fd.Stat()
	if err != nil {
		_ = fd.Close()
		return nil, fmt.Errorf("demux: %w", err)
	}
	f, err := Open(fd, st.Size(), path)
	if err != nil {
		_ = fd.Close()
		return nil, err
	}
	f.closer = fd
	return f, nil
}

// minFileBytes is less than any file of a container Open reads has.
const minFileBytes = 12

// fileHead is a file's first bytes, which name most containers, zero past
// the end of a shorter one.
type fileHead [16]byte

func (h fileHead) magic() string { return string(h[:4]) }

// form is the type a RIFF or IFF file names after its size.
func (h fileHead) form() string { return string(h[8:12]) }

// containerFormat is how a container is recognised and opened.
type containerFormat struct {
	is   func(*source, fileHead) bool
	open func(*source, fileHead) (container, Format, error)
}

// containers are tried in order: those a magic number names before those
// only their first frames tell.
var containers = [...]containerFormat{
	{
		func(_ *source, h fileHead) bool { return h.magic() == ebmlMagic },
		func(src *source, _ fileHead) (container, Format, error) {
			m, webm, err := openMKV(src)
			if err != nil {
				return nil, Matroska, err
			}
			if webm {
				return m, WebM, nil
			}
			c, err := withH264(m)
			return c, Matroska, err
		},
	},
	{
		func(_ *source, h fileHead) bool { return isMP4Box(h[4:8]) },
		func(src *source, _ fileHead) (container, Format, error) { c, err := openMP4(src); return c, MP4, err },
	},
	{
		func(_ *source, h fileHead) bool { return h.magic() == oggMagic },
		func(src *source, _ fileHead) (container, Format, error) { c, err := openOgg(src); return c, Ogg, err },
	},
	{
		func(_ *source, h fileHead) bool { return h.magic() == flacMagic },
		func(src *source, _ fileHead) (container, Format, error) {
			c, err := openFLAC(src)
			return c, NativeFLAC, err
		},
	},
	{
		func(_ *source, h fileHead) bool { return h.magic() == filemagic.RIFF && h.form() == aviForm },
		func(src *source, _ fileHead) (container, Format, error) {
			f, err := openAVI(src)
			if err != nil {
				return nil, AVI, err
			}
			c, err := withH264(f)
			return c, AVI, err
		},
	},
	{
		func(_ *source, h fileHead) bool { return isWAV(h[:]) },
		func(src *source, h fileHead) (container, Format, error) {
			c, err := openWAV(src, h.magic() != filemagic.RIFF)
			return c, WAV, err
		},
	},
	{
		func(_ *source, h fileHead) bool {
			return h.magic() == formMagic && (h.form() == aiffMagic || h.form() == aifcMagic)
		},
		func(src *source, h fileHead) (container, Format, error) {
			c, err := openAIFF(src, h.form() == aifcMagic)
			return c, AIFF, err
		},
	},
	{
		func(_ *source, h fileHead) bool { return h.magic() == cafMagic },
		func(src *source, _ fileHead) (container, Format, error) { c, err := openCAF(src); return c, CAF, err },
	},
	{
		func(_ *source, h fileHead) bool { return isFLV(h[:]) },
		func(src *source, _ fileHead) (container, Format, error) { c, err := openFLV(src); return c, FLV, err },
	},
	{
		func(_ *source, h fileHead) bool { return isASF(h[:]) },
		func(src *source, _ fileHead) (container, Format, error) { c, err := openASF(src); return c, ASF, err },
	},
	{
		func(src *source, _ fileHead) bool { return isRawDV(src) },
		func(src *source, _ fileHead) (container, Format, error) {
			c, err := openRawDV(src)
			return c, RawDV, err
		},
	},
	{
		func(src *source, _ fileHead) bool { return isTS(src) },
		func(src *source, _ fileHead) (container, Format, error) { c, err := openTS(src); return c, MPEGTS, err },
	},
	{
		func(src *source, _ fileHead) bool { return isPS(src) },
		func(src *source, _ fileHead) (container, Format, error) { c, err := openPS(src); return c, MPEGPS, err },
	},
	{
		func(src *source, _ fileHead) bool { return isADTS(src) },
		func(src *source, _ fileHead) (container, Format, error) { c, err := openADTS(src); return c, ADTS, err },
	},
	{
		func(src *source, _ fileHead) bool { return isMP3(src) },
		func(src *source, _ fileHead) (container, Format, error) {
			c, err := openMP3(src)
			return c, MPEGAudio, err
		},
	},
}

// ebmlMagic is the ID of the EBML header a Matroska file starts with.
const ebmlMagic = "\x1a\x45\xdf\xa3"

// Open demuxes the size bytes of r. name is how errors refer to the
// file.
func Open(r io.ReaderAt, size int64, name string) (*File, error) {
	var head fileHead
	n, err := r.ReadAt(head[:], 0)
	if n < minFileBytes {
		if err == nil || errors.Is(err, io.EOF) {
			err = ErrUnknownFormat
		}
		return nil, fmt.Errorf("demux: %s: read the header: %w", name, err)
	}
	src := &source{r: r, size: size}
	f := &File{name: name}
	i := slices.IndexFunc(containers[:], func(c containerFormat) bool { return c.is(src, head) })
	if i < 0 {
		return nil, fmt.Errorf("demux: %s: %w", name, ErrUnknownFormat)
	}
	if f.c, f.format, err = containers[i].open(src, head); err != nil {
		return nil, fmt.Errorf("demux: %s: %w", name, err)
	}
	f.selected = make([]bool, len(f.c.tracks()))
	for i := range f.selected {
		f.selected[i] = true
	}
	return f, nil
}

// Name is the name the file was opened with.
func (f *File) Name() string { return f.name }

// Format is the file's container format.
func (f *File) Format() Format { return f.format }

// Tracks are the file's tracks, in the container's order.
func (f *File) Tracks() []Track { return f.c.tracks() }

// Duration is the file's length; zero when the file does not say.
func (f *File) Duration() time.Duration { return f.c.duration() }

// Select limits ReadPacket to the tracks given; the others' data is
// not read. Every track is selected after Open.
func (f *File) Select(tracks ...int) error {
	sel := make([]bool, len(f.selected))
	for _, t := range tracks {
		if t < 0 || t >= len(sel) {
			return fmt.Errorf("demux: %s: select track %d of %d", f.name, t, len(sel))
		}
		sel[t] = true
	}
	f.selected = sel
	return nil
}

// ReadPacket returns the next packet of the selected tracks in file
// order, or io.EOF after the last.
func (f *File) ReadPacket() (Packet, error) {
	p, err := f.c.next(f.selected, f.buf[:0])
	if err != nil {
		if errors.Is(err, io.EOF) {
			return Packet{}, io.EOF
		}
		return Packet{}, fmt.Errorf("demux: %s: %w", f.name, err)
	}
	f.buf = p.Data[:0]
	return p, nil
}

// Seek positions the file so the next packets start at the latest
// keyframe of the seek track presented at or before t less its
// SeekPreRoll: the first selected video track, else the first selected
// track. Other selected tracks resume at their packets presented from
// that keyframe's time less their own SeekPreRoll. A caller wanting
// output from t decodes from there and drops what presents before t.
func (f *File) Seek(t time.Duration) error {
	track := -1
	for i, tr := range f.c.tracks() {
		if !f.selected[i] {
			continue
		}
		if tr.Kind == Video {
			track = i
			break
		}
		if track < 0 {
			track = i
		}
	}
	if track < 0 {
		return fmt.Errorf("demux: %s: seek to %v with no track selected", f.name, t)
	}
	if err := f.c.seek(track, t-f.c.tracks()[track].SeekPreRoll, f.selected); err != nil {
		return fmt.Errorf("demux: %s: seek track %d to %v: %w", f.name, track, t, err)
	}
	return nil
}

// Cover is the picture the file embeds as its cover art, as stored
// (JPEG or PNG mostly): an MP4's covr item, a FLAC PICTURE block, an
// Ogg stream's METADATA_BLOCK_PICTURE comment, an ID3v2 APIC frame (of
// an MP3 file, or the ID3 chunk of a WAV or AIFF file) or a Matroska
// image attachment, the front cover where the file marks one (a
// Matroska attachment named cover.jpg or cover.png). It is nil when the
// file holds none.
func (f *File) Cover() []byte {
	return f.c.metadata().cover
}

// Tags are the title, artist and album the file names, each the first
// the file gives: from an ID3v2 tag (of an MP3 file, or the ID3 chunk
// of a WAV or AIFF file), an ID3v1 tag ending an MP3 or FLAC file,
// Vorbis comments (of FLAC, Vorbis and Opus), an MP4 item list, a WAV
// file's LIST INFO chunk, an AIFF file's NAME and AUTH chunks, a CAF
// file's info chunk or a Matroska file's Tags and segment title: a
// track's TITLE and ARTIST before the album's, the album's TITLE its
// album where it is not the title, and a tag naming an edition, chapter
// or attachment not at all.
func (f *File) Tags() Tags {
	return f.c.metadata().tags
}

// Unsupported is the error for a track whose codec the caller cannot
// decode, naming the codec and the file.
func (f *File) Unsupported(track int) error {
	t := f.c.tracks()[track]
	name := t.CodecName
	if t.Codec != Unknown {
		name = fmt.Sprintf("%s (%s)", t.Codec, t.CodecName)
	}
	return &UnsupportedCodecError{File: f.name, Track: track, Codec: name}
}

// Close closes the file OpenFile opened; for a File from Open it does
// nothing.
func (f *File) Close() error {
	if f.closer == nil {
		return nil
	}
	return f.closer.Close()
}
