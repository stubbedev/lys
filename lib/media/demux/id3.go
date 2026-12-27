package demux

import (
	"bytes"
	"encoding/binary"
	"fmt"
)

const (
	id3HeaderSize   = 10
	id3Unsync       = 0x80
	id3Extended     = 0x40
	id3Footer       = 0x10
	id3v24Unsync    = 0x0002
	id3v24Length    = 0x0001
	id3v24Hidden    = 0x000c
	id3v23Hidden    = 0x00c0
	id3v23Group     = 0x0020
	id3TextLatin1   = 0
	id3TextUTF16BOM = 1
	id3TextUTF16BE  = 2
	id3TextUTF8     = 3
)

// id3TextTag is the tag a text frame names, in versions 2.3 and 2.4
// and in 2.2; ok is false for any other frame.
func id3TextTag(id string) (t tag, ok bool) {
	switch id {
	case "TIT2", "TT2":
		return tagTitle, true
	case "TPE1", "TP1":
		return tagArtist, true
	case "TALB", "TAL":
		return tagAlbum, true
	}
	return 0, false
}

// id3Size is the length of the ID3v2 tag at b's start, its header and
// footer included; ok is false where none starts.
func id3Size(b []byte) (int64, bool) {
	if len(b) < id3HeaderSize || string(b[:3]) != "ID3" || b[3] == 0xff || b[4] == 0xff || b[6]|b[7]|b[8]|b[9] >= 0x80 {
		return 0, false
	}
	n := int64(id3HeaderSize) + int64(syncsafe(b[6:10]))
	if b[5]&id3Footer != 0 {
		n += id3HeaderSize
	}
	return n, true
}

func syncsafe(b []byte) uint32 {
	var v uint32
	for _, c := range b {
		v = v<<7 | uint32(c&0x7f)
	}
	return v
}

// undoUnsync takes out the zero bytes unsynchronisation puts after
// each 0xff.
func undoUnsync(b []byte) []byte {
	return bytes.ReplaceAll(b, []byte{0xff, 0}, []byte{0xff})
}

// offerID3 takes the pictures and tags of an ID3v2 tag, b holding it
// whole: APIC frames of versions 2.3 and 2.4, PIC frames of 2.2, and
// the title, artist and album text frames of each.
func (m *metadata) offerID3(b []byte) error {
	malformed := func(why string) error {
		return fmt.Errorf("ID3v2 tag of %d bytes: %s: %w", len(b), why, ErrMalformed)
	}
	if len(b) < id3HeaderSize || string(b[:3]) != "ID3" {
		return malformed("no ID3v2 header")
	}
	version, flags := b[3], b[5]
	end := id3HeaderSize + int(syncsafe(b[6:10]))
	if end > len(b) {
		return malformed("size past its bytes")
	}
	body := b[id3HeaderSize:end]
	if flags&id3Unsync != 0 && version < 4 {
		body = undoUnsync(body)
	}
	if flags&id3Extended != 0 && version >= 3 {
		if len(body) < 4 {
			return malformed("extended header")
		}
		n := int(binary.BigEndian.Uint32(body)) + 4
		if version == 4 {
			n = int(syncsafe(body[:4]))
		}
		if n > len(body) || n < 4 {
			return malformed("extended header size")
		}
		body = body[n:]
	}
	idSize, headSize := 4, 10
	if version == 2 {
		idSize, headSize = 3, 6
	}
	for len(body) >= headSize && body[0] != 0 {
		id := string(body[:idSize])
		var size int
		var frameFlags uint16
		switch version {
		case 2:
			size = int(body[3])<<16 | int(body[4])<<8 | int(body[5])
		case 3:
			size = int(binary.BigEndian.Uint32(body[4:]))
			frameFlags = binary.BigEndian.Uint16(body[8:])
		default:
			size = int(syncsafe(body[4:8]))
			frameFlags = binary.BigEndian.Uint16(body[8:])
		}
		if size < 0 || size > len(body)-headSize {
			return malformed(fmt.Sprintf("frame %q of %d bytes", id, size))
		}
		data := body[headSize : headSize+size]
		body = body[headSize+size:]
		t, text := id3TextTag(id)
		if !text && id != "APIC" && id != "PIC" {
			continue
		}
		data, ok := id3FrameData(version, frameFlags, data)
		if !ok {
			continue
		}
		if text {
			m.offerTag(t, id3Text(data))
			continue
		}
		if err := m.offerID3Picture(version, data); err != nil {
			return fmt.Errorf("ID3v2 %s frame: %w", id, err)
		}
	}
	return nil
}

// id3Text is the first string of a text frame's data in the encoding
// its first byte names; an empty frame or an unknown encoding is no
// text.
func id3Text(b []byte) string {
	if len(b) == 0 {
		return ""
	}
	encoding, s := b[0], b[1:]
	switch encoding {
	case id3TextLatin1:
		if i := bytes.IndexByte(s, 0); i >= 0 {
			s = s[:i]
		}
		return latin1(s)
	case id3TextUTF8:
		if i := bytes.IndexByte(s, 0); i >= 0 {
			s = s[:i]
		}
		return validUTF8(s)
	case id3TextUTF16BE:
		return utf16Text(s, binary.BigEndian)
	case id3TextUTF16BOM:
		switch {
		case len(s) >= 2 && s[0] == 0xff && s[1] == 0xfe:
			return utf16Text(s[2:], binary.LittleEndian)
		case len(s) >= 2 && s[0] == 0xfe && s[1] == 0xff:
			return utf16Text(s[2:], binary.BigEndian)
		}
		return utf16Text(s, binary.BigEndian)
	}
	return ""
}

// id3FrameData is a frame's data as its flags leave it; ok is false for
// a compressed or encrypted frame.
func id3FrameData(version byte, flags uint16, data []byte) ([]byte, bool) {
	switch version {
	case 3:
		if flags&id3v23Hidden != 0 {
			return nil, false
		}
		if flags&id3v23Group != 0 && len(data) > 0 {
			data = data[1:]
		}
	case 4:
		if flags&id3v24Hidden != 0 {
			return nil, false
		}
		if flags&id3v24Length != 0 {
			if len(data) < 4 {
				return nil, false
			}
			data = data[4:]
		}
		if flags&id3v24Unsync != 0 {
			data = undoUnsync(data)
		}
	}
	return data, true
}

// offerID3Picture takes the image of an APIC or PIC frame's data.
func (m *metadata) offerID3Picture(version byte, b []byte) error {
	if len(b) < 2 {
		return fmt.Errorf("%d bytes: %w", len(b), ErrMalformed)
	}
	encoding := b[0]
	b = b[1:]
	var mime string
	if version == 2 {
		if len(b) < 3 {
			return fmt.Errorf("no image format: %w", ErrMalformed)
		}
		mime, b = string(b[:3]), b[3:]
	} else {
		i := bytes.IndexByte(b, 0)
		if i < 0 {
			return fmt.Errorf("unterminated MIME type: %w", ErrMalformed)
		}
		mime, b = string(b[:i]), b[i+1:]
	}
	if len(b) < 1 {
		return fmt.Errorf("no picture type: %w", ErrMalformed)
	}
	kind := b[0]
	b = b[1:]
	end := -1
	switch encoding {
	case id3TextUTF16BOM, id3TextUTF16BE:
		for i := 0; i+1 < len(b); i += 2 {
			if b[i] == 0 && b[i+1] == 0 {
				end = i + 2
				break
			}
		}
	default:
		if i := bytes.IndexByte(b, 0); i >= 0 {
			end = i + 1
		}
	}
	if end < 0 {
		return fmt.Errorf("unterminated description: %w", ErrMalformed)
	}
	if mime != pictureLink {
		m.offerPicture(b[end:], kind == pictureFrontCover)
	}
	return nil
}

// skipID3 is where the ID3v2 tags at a file's start end; it calls tag,
// if not nil, with each.
func skipID3(src *source, tag func(off, size int64) error) (int64, error) {
	off := int64(0)
	for {
		b, err := src.upTo(off, id3HeaderSize)
		if err != nil {
			return 0, err
		}
		n, ok := id3Size(b)
		if !ok {
			return off, nil
		}
		if tag != nil {
			if err := tag(off, n); err != nil {
				return 0, err
			}
		}
		off += n
	}
}

// offerLeadingID3 takes the ID3v2 tags at a file's start, and returns where
// they end.
func (m *metadata) offerLeadingID3(src *source) (int64, error) {
	return skipID3(src, func(off, size int64) error {
		tag, err := src.load(off, size, fmt.Sprintf("ID3v2 tag at offset %d", off))
		if err != nil {
			return err
		}
		if err := m.offerID3(tag); err != nil {
			return fmt.Errorf("offset %d: %w", off, err)
		}
		return nil
	})
}

// offerTrailingTags takes an ID3v1 tag at a file's end, and returns where
// the stream before it, and before an APEv2 tag, ends.
func (m *metadata) offerTrailingTags(src *source) (int64, error) {
	end := src.size
	if tail, err := src.view(end-id3v1Size, id3v1Size); err == nil && string(tail[:3]) == "TAG" {
		end -= id3v1Size
		m.offerID3v1(tail)
	}
	footer, err := src.view(end-apeFooterSize, apeFooterSize)
	if err != nil || string(footer[:8]) != "APETAGEX" {
		return end, nil
	}
	size := int64(binary.LittleEndian.Uint32(footer[12:]))
	if binary.LittleEndian.Uint32(footer[20:])&apeHasHeader != 0 {
		size += apeFooterSize
	}
	if size > end {
		return 0, fmt.Errorf("APEv2 tag of %d bytes in %d: %w", size, end, ErrMalformed)
	}
	return end - size, nil
}
