package demux

import (
	"bytes"
	"cmp"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/stubbedev/lys/lib/media/internal/flacstream"
)

const (
	pictureFrontCover = 3
	// pictureLink is the MIME type of a picture that is a URL.
	pictureLink = "-->"
	// commentPicture is the Vorbis comment holding a FLAC PICTURE
	// block in base64.
	commentPicture = "METADATA_BLOCK_PICTURE="
	// commentChannelMask is the Vorbis comment holding a FLAC stream's
	// WAVE channel mask.
	commentChannelMask = "WAVEFORMATEXTENSIBLE_CHANNEL_MASK="
	id3v1Title         = 3
	id3v1Artist        = 33
	id3v1Album         = 63
	id3v1FieldSize     = 30
)

// Tags are the names a file gives its sound: the track's title, the
// artist's and the album's, each empty where the file names none.
type Tags struct {
	Title, Artist, Album string
}

// tag is one of the names Tags hold.
type tag uint8

const (
	tagTitle tag = iota + 1
	tagArtist
	tagAlbum
)

// commentTags are the Vorbis comment fields naming each tag.
var commentTags = [...]struct {
	field string
	tag   tag
}{{"TITLE=", tagTitle}, {"ARTIST=", tagArtist}, {"ALBUM=", tagAlbum}}

// metadata is what a file says of its sound beside it: the picture it
// embeds as its cover, the front cover where the file marks one, else
// the first picture it holds, and its tags, each the first the file
// names.
type metadata struct {
	cover []byte
	front bool
	tags  Tags
}

// wantsPicture reports whether a picture, the front cover or not, would
// replace the one taken so far.
func (m *metadata) wantsPicture(front bool) bool { return m.cover == nil || front && !m.front }

func (m *metadata) offerPicture(data []byte, front bool) {
	if len(data) == 0 || !m.wantsPicture(front) {
		return
	}
	m.cover, m.front = bytes.Clone(data), front
}

// offerTag takes value as t unless the file named t already; spaces
// and NULs around it are trimmed, and an empty value names nothing.
func (m *metadata) offerTag(t tag, value string) {
	field := m.field(t)
	if *field == "" {
		*field = strings.Trim(value, " \x00")
	}
}

func (m *metadata) field(t tag) *string {
	switch t {
	case tagTitle:
		return &m.tags.Title
	case tagArtist:
		return &m.tags.Artist
	case tagAlbum:
		return &m.tags.Album
	}
	panic(fmt.Sprintf("demux: tag %d", t))
}

// offerFLAC takes the picture of a FLAC PICTURE block's body.
func (m *metadata) offerFLAC(b []byte) error {
	f := fields{b: b}
	kind := f.u32()
	mime := f.take(int(f.u32()))
	f.skip(int(f.u32()))
	f.skip(16)
	data := f.take(int(f.u32()))
	if f.short {
		return fmt.Errorf("PICTURE of %d bytes: %w", len(b), ErrMalformed)
	}
	if string(mime) != pictureLink {
		m.offerPicture(data, kind == pictureFrontCover)
	}
	return nil
}

// offerComments takes the pictures and tags of a Vorbis comment block:
// the vendor string and the comments after it, without a framing bit.
func (m *metadata) offerComments(b []byte) error { return eachComment(b, m.offerComment) }

// eachComment calls fn with each comment of a Vorbis comment block: the
// vendor string and the comments after it, without a framing bit.
func eachComment(b []byte, fn func(comment []byte) error) error {
	malformed := func(what string) error {
		return fmt.Errorf("the Vorbis comments of %d bytes: %s: %w", len(b), what, ErrMalformed)
	}
	if len(b) < 4 {
		return malformed("no vendor length")
	}
	vendor := int64(binary.LittleEndian.Uint32(b))
	if vendor > int64(len(b)-4) {
		return malformed("vendor string")
	}
	b = b[4+vendor:]
	if len(b) < 4 {
		return malformed("no comment count")
	}
	count := binary.LittleEndian.Uint32(b)
	b = b[4:]
	for range count {
		if len(b) < 4 {
			return malformed("comment length")
		}
		n := int64(binary.LittleEndian.Uint32(b))
		if n > int64(len(b)-4) {
			return malformed("comment")
		}
		comment := b[4 : 4+n]
		b = b[4+n:]
		if err := fn(comment); err != nil {
			return err
		}
	}
	return nil
}

// commentSpeakers is the speakers the WAVEFORMATEXTENSIBLE_CHANNEL_MASK
// comment of a FLAC stream's Vorbis comment block places its channels
// at, the first such comment's, zero where there is none.
func commentSpeakers(b []byte) (Speakers, error) {
	var speakers Speakers
	found := false
	err := eachComment(b, func(comment []byte) error {
		value, ok := cutField(comment, commentChannelMask)
		if !ok || found {
			return nil
		}
		mask, err := strconv.ParseUint(string(value), 0, 32)
		if err != nil {
			return fmt.Errorf("%s%q: %w: %w", commentChannelMask, value, ErrMalformed, err)
		}
		speakers, found = Speakers(mask), true
		return nil
	})
	return speakers, err
}

// flacBlockSpeakers is commentSpeakers of the VORBIS_COMMENT block among
// a run of FLAC metadata blocks, zero where there is none.
func flacBlockSpeakers(blocks []byte) (Speakers, error) {
	var speakers Speakers
	err := flacstream.EachBlock(blocks, func(typ int, body []byte) error {
		if typ != flacstream.BlockVorbisComment {
			return nil
		}
		mask, err := commentSpeakers(body)
		speakers = cmp.Or(speakers, mask)
		return err
	})
	if err != nil && !errors.Is(err, ErrMalformed) {
		return 0, fmt.Errorf("%w: %w", ErrMalformed, err)
	}
	return speakers, err
}

// offerComment takes the picture or the tag one Vorbis comment holds.
func (m *metadata) offerComment(comment []byte) error {
	if value, ok := cutField(comment, commentPicture); ok {
		block, err := base64.StdEncoding.AppendDecode(nil, value)
		if err != nil {
			return fmt.Errorf("%s: %w: %w", commentPicture, ErrMalformed, err)
		}
		return m.offerFLAC(block)
	}
	for _, c := range commentTags {
		if value, ok := cutField(comment, c.field); ok {
			m.offerTag(c.tag, validUTF8(value))
		}
	}
	return nil
}

// cutField is the value of a Vorbis comment whose field name and its
// '=' are field, in any case.
func cutField(comment []byte, field string) ([]byte, bool) {
	if len(comment) < len(field) || !strings.EqualFold(string(comment[:len(field)]), field) {
		return nil, false
	}
	return comment[len(field):], true
}

// offerID3v1 takes the tags of the 128-byte ID3v1 tag that ends a file.
func (m *metadata) offerID3v1(b []byte) {
	for _, f := range [...]struct {
		at  int
		tag tag
	}{{id3v1Title, tagTitle}, {id3v1Artist, tagArtist}, {id3v1Album, tagAlbum}} {
		field := b[f.at : f.at+id3v1FieldSize]
		if i := bytes.IndexByte(field, 0); i >= 0 {
			field = field[:i]
		}
		m.offerTag(f.tag, latin1(field))
	}
}

// validUTF8 is b as text, invalid bytes replaced.
func validUTF8(b []byte) string {
	if utf8.Valid(b) {
		return string(b)
	}
	return strings.ToValidUTF8(string(b), "�")
}

// latin1 is b read as ISO-8859-1.
func latin1(b []byte) string {
	r := make([]rune, len(b))
	for i, c := range b {
		r[i] = rune(c)
	}
	return string(r)
}

// utf16Text is b read as UTF-16 in order, up to its first NUL.
func utf16Text(b []byte, order binary.ByteOrder) string {
	units := make([]uint16, 0, len(b)/2)
	for i := 0; i+1 < len(b); i += 2 {
		u := order.Uint16(b[i:])
		if u == 0 {
			break
		}
		units = append(units, u)
	}
	return string(utf16.Decode(units))
}
