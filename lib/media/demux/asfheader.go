package demux

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"strings"

	"github.com/stubbedev/lys/lib/media/internal/fourcc"
	"github.com/stubbedev/lys/lib/media/internal/riffwave"
)

// The GUIDs of what an ASF file is read for, as a file stores them
// (Advanced Systems Format Specification 01.20.05, section 10).
const (
	asfGUIDHeader             = "\x30\x26\xb2\x75\x8e\x66\xcf\x11\xa6\xd9\x00\xaa\x00\x62\xce\x6c" // 75B22630-668E-11CF-A6D9-00AA0062CE6C
	asfGUIDData               = "\x36\x26\xb2\x75\x8e\x66\xcf\x11\xa6\xd9\x00\xaa\x00\x62\xce\x6c" // 75B22636-668E-11CF-A6D9-00AA0062CE6C
	asfGUIDSimpleIndex        = "\x90\x08\x00\x33\xb1\xe5\xcf\x11\x89\xf4\x00\xa0\xc9\x03\x49\xcb" // 33000890-E5B1-11CF-89F4-00A0C90349CB
	asfGUIDFileProperties     = "\xa1\xdc\xab\x8c\x47\xa9\xcf\x11\x8e\xe4\x00\xc0\x0c\x20\x53\x65" // 8CABDCA1-A947-11CF-8EE4-00C00C205365
	asfGUIDStreamProperties   = "\x91\x07\xdc\xb7\xb7\xa9\xcf\x11\x8e\xe6\x00\xc0\x0c\x20\x53\x65" // B7DC0791-A9B7-11CF-8EE6-00C00C205365
	asfGUIDHeaderExtension    = "\xb5\x03\xbf\x5f\x2e\xa9\xcf\x11\x8e\xe3\x00\xc0\x0c\x20\x53\x65" // 5FBF03B5-A92E-11CF-8EE3-00C00C205365
	asfGUIDExtendedStream     = "\xcb\xa5\xe6\x14\x72\xc6\x32\x43\x83\x99\xa9\x69\x52\x06\x5b\x5a" // 14E6A5CB-C672-4332-8399-A96952065B5A
	asfGUIDContentDescription = "\x33\x26\xb2\x75\x8e\x66\xcf\x11\xa6\xd9\x00\xaa\x00\x62\xce\x6c" // 75B22633-668E-11CF-A6D9-00AA0062CE6C
	asfGUIDExtendedContent    = "\x40\xa4\xd0\xd2\x07\xe3\xd2\x11\x97\xf0\x00\xa0\xc9\x5e\xa8\x50" // D2D0A440-E307-11D2-97F0-00A0C95EA850
	asfGUIDMetadataObject     = "\xea\xcb\xf8\xc5\xaf\x5b\x77\x48\x84\x67\xaa\x8c\x44\xfa\x4c\xca" // C5F8CBEA-5BAF-4877-8467-AA8C44FA4CCA
	asfGUIDMetadataLibrary    = "\x94\x1c\x23\x44\x98\x94\xd1\x49\xa1\x41\x1d\x13\x4e\x45\x70\x54" // 44231C94-9498-49D1-A141-1D134E457054
	asfGUIDContentEncryption  = "\xfb\xb3\x11\x22\x23\xbd\xd2\x11\xb4\xb7\x00\xa0\xc9\x55\xfc\x6e" // 2211B3FB-BD23-11D2-B4B7-00A0C955FC6E
	asfGUIDExtendedEncryption = "\x14\xe6\x8a\x29\x22\x26\x17\x4c\xb9\x35\xda\xe0\x7e\xe9\x28\x9c" // 298AE614-2622-4C17-B935-DAE07EE9289C
	asfGUIDAdvancedEncryption = "\x33\x85\x05\x43\x81\x69\xe6\x49\x9b\x74\xad\x12\xcb\x86\xd5\x8c" // 43058533-6981-49E6-9B74-AD12CB86D58C
	asfGUIDAudioMedia         = "\x40\x9e\x69\xf8\x4d\x5b\xcf\x11\xa8\xfd\x00\x80\x5f\x5c\x44\x2b" // F8699E40-5B4D-11CF-A8FD-00805F5C442B
	asfGUIDVideoMedia         = "\xc0\xef\x19\xbc\x4d\x5b\xcf\x11\xa8\xfd\x00\x80\x5f\x5c\x44\x2b" // BC19EFC0-5B4D-11CF-A8FD-00805F5C442B
	asfGUIDAudioSpread        = "\x50\xcd\xc3\xbf\x8f\x61\xcf\x11\x8b\xb2\x00\xaa\x00\xb4\xe2\x20" // BFC3CD50-618F-11CF-8BB2-00AA00B4E220
)

const (
	// asfObjectHeader is an object's GUID and its size.
	asfObjectHeader = 24
	// asfHeaderFixed is the header object before the objects in it.
	asfHeaderFixed = asfObjectHeader + 6

	asfBroadcast    = 1
	asfNumberMask   = 0x7f
	asfEncrypted    = 0x8000
	asfBitmapHeader = 40
	// waveExtraAt is where the size of the codec's own bytes in a
	// WAVEFORMATEX lies, the bytes after it.
	waveExtraAt = 16

	// The value types of an attribute.
	asfText      = 0
	asfByteArray = 1
	asfDWord     = 3

	// asfWholeFile is the stream number of an attribute of the file.
	asfWholeFile = 0
)

// asfTags are the attributes that name each tag.
var asfTags = [...]struct {
	name string
	tag  tag
}{{"Title", tagTitle}, {"Author", tagArtist}, {"WM/AlbumTitle", tagAlbum}}

// littleFields reads little-endian fields, as fields does big-endian ones.
type littleFields struct{ fields }

func (f *littleFields) u16() uint16 {
	if b := f.take(2); b != nil {
		return binary.LittleEndian.Uint16(b)
	}
	return 0
}

func (f *littleFields) u32() uint32 {
	if b := f.take(4); b != nil {
		return binary.LittleEndian.Uint32(b)
	}
	return 0
}

func (f *littleFields) u64() uint64 {
	if b := f.take(8); b != nil {
		return binary.LittleEndian.Uint64(b)
	}
	return 0
}

// guid is the next GUID, as stored.
func (f *littleFields) guid() string { return string(f.take(16)) }

// text is the next n bytes as UTF-16.
func (f *littleFields) text(n int) string { return utf16Text(f.take(n), binary.LittleEndian) }

// eachASFObject calls fn with each object b holds: its GUID and what
// follows its size. Fewer bytes than an object's header at the end are
// padding.
func eachASFObject(b []byte, fn func(guid string, body []byte) error) error {
	for len(b) >= asfObjectHeader {
		size := binary.LittleEndian.Uint64(b[16:])
		if size < asfObjectHeader || size > uint64(len(b)) {
			return fmt.Errorf("an object of %d bytes in %d: %w", size, len(b), ErrMalformed)
		}
		if err := fn(string(b[:16]), b[asfObjectHeader:size]); err != nil {
			return err
		}
		b = b[size:]
	}
	return nil
}

// asfHeader is what the header object says of the file.
type asfHeader struct {
	streams []*asfStream
	meta    metadata
	// packets is how many data packets there are, play how long the file
	// is with its preroll, in units of 100 ns, and preroll how far its
	// times are behind, in milliseconds.
	packets    uint64
	play       uint64
	preroll    uint64
	broadcast  bool
	packetSize uint32
	// aspect is the shape of each stream's pixels, by its number, the
	// file's at asfWholeFile.
	aspect map[uint16]*[2]uint32
}

// parseASFHeader reads the objects of a header object.
func parseASFHeader(b []byte) (*asfHeader, error) {
	h := &asfHeader{aspect: map[uint16]*[2]uint32{}}
	if err := eachASFObject(b, h.object); err != nil {
		return nil, err
	}
	if h.packetSize == 0 {
		return nil, fmt.Errorf("an ASF header without the file's properties: %w", ErrMalformed)
	}
	if len(h.streams) == 0 {
		return nil, fmt.Errorf("an ASF file without a video or audio stream: %w", ErrMalformed)
	}
	for _, s := range h.streams {
		for _, number := range [...]uint16{uint16(s.number), asfWholeFile} {
			if a := h.aspect[number]; s.track.Kind == Video && a != nil && s.track.AspectX == 0 {
				s.track.AspectX, s.track.AspectY = reducedAspect(uint64(s.track.Width)*uint64(a[0]), uint64(s.track.Height)*uint64(a[1])) //nolint:gosec // sizes are positive
			}
		}
	}
	return h, nil
}

func (h *asfHeader) object(guid string, body []byte) error {
	f := littleFields{fields{b: body}}
	var err error
	switch guid {
	case asfGUIDFileProperties:
		err = h.fileProperties(&f)
	case asfGUIDStreamProperties:
		err = h.stream(&f)
	case asfGUIDHeaderExtension:
		const reserved = 16 + 2
		f.skip(reserved)
		size := f.u32()
		if objects := f.take(int(size)); !f.short {
			return eachASFObject(objects, h.object)
		}
	case asfGUIDExtendedStream:
		err = h.extendedStream(&f)
	case asfGUIDContentDescription:
		title, author := int(f.u16()), int(f.u16())
		const others = 3 * 2
		f.skip(others)
		h.meta.offerTag(tagTitle, f.text(title))
		h.meta.offerTag(tagArtist, f.text(author))
	case asfGUIDExtendedContent:
		for n := f.u16(); n > 0 && !f.short && err == nil; n-- {
			name := f.text(int(f.u16()))
			kind := f.u16()
			err = h.attribute(asfWholeFile, name, kind, f.take(int(f.u16())))
		}
	case asfGUIDMetadataObject, asfGUIDMetadataLibrary:
		for n := f.u16(); n > 0 && !f.short && err == nil; n-- {
			f.skip(2)
			stream, nameSize, kind, size := f.u16(), f.u16(), f.u16(), f.u32()
			name := f.text(int(nameSize))
			err = h.attribute(stream, name, kind, f.take(int(size)))
		}
	case asfGUIDContentEncryption, asfGUIDExtendedEncryption, asfGUIDAdvancedEncryption:
		return fmt.Errorf("%w: %w", errASFEncrypted, errors.ErrUnsupported)
	}
	if err == nil && f.short {
		err = fmt.Errorf("a header object of %d bytes, cut short: %w", len(body), ErrMalformed)
	}
	return err
}

var errASFEncrypted = errors.New("the file is protected by DRM and cannot be read")

func (h *asfHeader) fileProperties(f *littleFields) error {
	const identity = 16 + 8 + 8
	f.skip(identity)
	h.packets, h.play = f.u64(), f.u64()
	f.skip(8)
	h.preroll = f.u64()
	h.broadcast = f.u32()&asfBroadcast != 0
	least, most := f.u32(), f.u32()
	if !f.short && (least != most || least < asfMinPacket || least > maxPacketBytes) {
		return fmt.Errorf("data packets of %d to %d bytes: %w", least, most, ErrMalformed)
	}
	h.packetSize = least
	return nil
}

// extendedStream reads an extended stream properties object for the stream
// properties object it may end with.
func (h *asfHeader) extendedStream(f *littleFields) error {
	const beforeCounts, extension = 60, 16 + 2
	f.skip(beforeCounts)
	names, extensions := f.u16(), f.u16()
	for ; names > 0 && !f.short; names-- {
		f.skip(2)
		f.skip(int(f.u16()))
	}
	for ; extensions > 0 && !f.short; extensions-- {
		f.skip(extension)
		f.skip(int(f.u32()))
	}
	return eachASFObject(f.b, func(guid string, body []byte) error {
		if guid != asfGUIDStreamProperties {
			return nil
		}
		return h.object(guid, body)
	})
}

// attribute takes what a descriptor of the file or of a stream says.
func (h *asfHeader) attribute(stream uint16, name string, kind uint16, value []byte) error {
	switch kind {
	case asfText:
		for _, t := range asfTags {
			if t.name == name {
				h.meta.offerTag(t.tag, utf16Text(value, binary.LittleEndian))
			}
		}
	case asfByteArray:
		switch name {
		case "WM/Picture":
			return h.meta.offerASFPicture(value)
		case "ID3":
			return h.meta.offerID3(value)
		}
	case asfDWord:
		axis := strings.Index("XY", strings.TrimPrefix(name, "AspectRatio"))
		if len(value) != 4 || !strings.HasPrefix(name, "AspectRatio") || axis < 0 || len(name) != len("AspectRatioX") {
			return nil
		}
		if h.aspect[stream] == nil {
			h.aspect[stream] = &[2]uint32{}
		}
		h.aspect[stream][axis] = binary.LittleEndian.Uint32(value)
	}
	return nil
}

// offerASFPicture takes the picture of a WM/Picture attribute: its type,
// its size, its MIME type and description, and its bytes.
func (m *metadata) offerASFPicture(b []byte) error {
	f := littleFields{fields{b: b}}
	kind, size := f.u8(), f.u32()
	mime := f.utf16String()
	f.utf16String()
	data := f.take(int(size))
	if f.short {
		return fmt.Errorf("a WM/Picture of %d bytes, cut short: %w", len(b), ErrMalformed)
	}
	if mime != pictureLink {
		m.offerPicture(data, kind == pictureFrontCover)
	}
	return nil
}

// utf16String is the text up to the next NUL, which it reads past.
func (f *littleFields) utf16String() string {
	for i := 0; i+1 < len(f.b); i += 2 {
		if f.b[i] == 0 && f.b[i+1] == 0 {
			return f.text(i + 2)
		}
	}
	f.short = true
	return ""
}

// stream reads a stream properties object. Streams other than sound and
// video, such as scripts, are none of the file's tracks.
func (h *asfHeader) stream(f *littleFields) error {
	kind, correction := f.guid(), f.guid()
	f.skip(8)
	size, correctionSize := f.u32(), f.u32()
	flags := f.u16()
	f.skip(4)
	properties := littleFields{fields{b: f.take(int(size))}}
	spread := littleFields{fields{b: f.take(int(correctionSize))}}
	if f.short {
		return nil
	}
	s := &asfStream{number: uint8(flags & asfNumberMask)}
	for _, known := range h.streams {
		if known.number == s.number {
			return nil
		}
	}
	var err error
	switch kind {
	case asfGUIDVideoMedia:
		err = s.video(&properties)
	case asfGUIDAudioMedia:
		if correction == asfGUIDAudioSpread {
			s.spread = asfSpread{span: int(spread.u8()), packet: int(spread.u16()), chunk: int(spread.u16())}
		}
		err = s.audio(properties.b)
	default:
		return nil
	}
	if err != nil {
		return fmt.Errorf("stream %d: %w", s.number, err)
	}
	if flags&asfEncrypted != 0 {
		return fmt.Errorf("%w: %w", errASFEncrypted, errors.ErrUnsupported)
	}
	h.streams = append(h.streams, s)
	return nil
}

// video reads a video stream's properties (section 9.2).
func (s *asfStream) video(f *littleFields) error {
	width, height := f.u32(), f.u32()
	const flags, beforeFourCC, afterFourCC = 1, 16, asfBitmapHeader - 20
	f.skip(flags)
	format := littleFields{fields{b: f.take(int(f.u16()))}}
	format.skip(beforeFourCC)
	tag := format.take(4)
	format.skip(afterFourCC)
	if f.short || format.short {
		return fmt.Errorf("video properties cut short: %w", ErrMalformed)
	}
	const maxSide = 1 << 16
	if width == 0 || height == 0 || width > maxSide || height > maxSide {
		return fmt.Errorf("a frame of %dx%d: %w", width, height, ErrMalformed)
	}
	s.track = Track{Kind: Video, Width: int(width), Height: int(height), Config: format.b}
	s.track.Codec, s.track.CodecName = asfVideoCodec(string(tag))
	switch {
	case s.track.CodecName == fourcc.WVC1:
		// A byte of ASF's own comes before the sequence header.
		if i := bytes.Index(s.track.Config, []byte{0, 0, 1}); i >= 0 {
			s.track.Config = s.track.Config[i:]
		}
	case s.track.Codec == H264 && (len(s.track.Config) == 0 || s.track.Config[0] != avcCVersion):
		s.annexB = newStartCodes(&h264Syntax{})
	}
	return nil
}

const (
	avcCVersion = 1
)

// asfVideoCodec is the codec a FourCC names, and its name: the FourCC, or
// for a codec no decoder reads the name people know it by.
func asfVideoCodec(tag string) (Codec, string) {
	if codec, ok := aviCodec(tag); ok {
		return codec, tag
	}
	upper := strings.ToUpper(tag)
	switch upper {
	case fourcc.WMV3, fourcc.WVC1:
		return VC1, upper
	case "MP4S", "M4S2", "MP4V", "XVID", "DIVX", "DX50", "FMP4":
		return MPEG4, tag
	case "H264", "X264", "AVC1":
		return H264, tag
	case "WMV1":
		return Unknown, "Windows Media Video 7"
	case "WMV2":
		return Unknown, "Windows Media Video 8"
	case "WMVA":
		return Unknown, "Windows Media Video 9 Advanced Profile, beta"
	case "WMVP", "WVP2":
		return Unknown, "Windows Media Video Image"
	case "MSS1", "MSS2":
		return Unknown, "Windows Media Screen"
	case "MPG4", "MP41":
		return Unknown, "MPEG-4 version 1"
	case "MP42":
		return Unknown, "MPEG-4 version 2"
	case "MP43", "DIV3":
		return Unknown, "MPEG-4 version 3"
	}
	return Unknown, fmt.Sprintf("ASF %q", tag)
}

// The WAVE format tags of sound in ASF files.
const (
	waveFormatVoice9    = 0x000a
	waveFormatVoice10   = 0x000b
	waveFormatMP2       = 0x0050
	waveFormatWMA1      = 0x0160
	waveFormatWMA2      = 0x0161
	waveFormatWMAPro    = 0x0162
	waveFormatLossless  = 0x0163
	waveFormatRawAAC    = 0x00ff
	waveFormatMPEGHEAAC = 0x1610
	waveFormatAC3       = 0x2000
)

// audio reads a WAVEFORMATEX.
func (s *asfStream) audio(b []byte) error {
	w, err := parseWaveFormat(b)
	if err != nil {
		return err
	}
	if err := checkPCMLayout(w.rate, w.channels); err != nil {
		return err
	}
	extra := littleFields{fields{b: b[waveExtraAt:]}}
	var config []byte
	if len(extra.b) > 0 {
		if config = extra.take(int(extra.u16())); extra.short {
			return fmt.Errorf("a WAVEFORMATEX of %d bytes, cut short: %w", len(b), ErrMalformed)
		}
	}
	s.track = Track{Kind: Audio, SampleRate: w.rate, Channels: w.channels, Speakers: w.speakers, Config: config, CodecName: fmt.Sprintf("WAVE format 0x%04x", w.tag)}
	if sample := w.sample(); sample.Valid() {
		s.track.Codec, s.track.Sample, s.track.Config = PCM, sample, nil
		return nil
	}
	name := &s.track.CodecName
	switch w.tag {
	case waveFormatMP2:
		s.track.Codec = MP2
	case aviMP3:
		s.track.Codec = MP3
	case waveFormatAC3:
		s.track.Codec = AC3
	case waveFormatRawAAC:
		s.track.Codec = AAC
		return s.track.configureAAC(config)
	case waveFormatMPEGHEAAC:
		// HEAACWAVEINFO: the payload's type and the rest of its 12
		// bytes, then the AudioSpecificConfig.
		const raw, info = 0, 12
		if len(config) <= info || binary.LittleEndian.Uint16(config) != raw {
			*name = "AAC in a stream of its own framing"
			return nil
		}
		s.track.Codec, s.track.Config = AAC, config[info:]
		return s.track.configureAAC(s.track.Config)
	case waveFormatWMA1:
		*name = "Windows Media Audio 1"
	case waveFormatWMA2:
		*name = "Windows Media Audio 2"
	case waveFormatWMAPro:
		*name = "Windows Media Audio Pro"
	case waveFormatLossless:
		*name = "Windows Media Audio Lossless"
	case waveFormatVoice9, waveFormatVoice10:
		*name = "Windows Media Audio Voice"
	case riffwave.Extensible:
		*name = "WAVE format of a GUID"
	}
	return nil
}
