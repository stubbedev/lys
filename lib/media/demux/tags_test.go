package demux

import (
	"bytes"
	"encoding/binary"
	"errors"
	"testing"
)

// id3Frame is an ID3v2.3 or 2.4 frame of id holding data.
func id3Frame(id string, data []byte) []byte {
	f := append([]byte(id), binary.BigEndian.AppendUint32(nil, uint32(len(data)))...)
	return append(append(f, 0, 0), data...)
}

func id3Tag(version byte, frames ...[]byte) []byte {
	body := bytes.Join(frames, nil)
	n := len(body)
	return append([]byte{'I', 'D', '3', version, 0, 0, byte(n >> 21 & 0x7f), byte(n >> 14 & 0x7f), byte(n >> 7 & 0x7f), byte(n & 0x7f)}, body...)
}

func id3v1(title, artist, album string) []byte {
	b := make([]byte, id3v1Size)
	copy(b, "TAG")
	copy(b[id3v1Title:], title)
	copy(b[id3v1Artist:], artist)
	copy(b[id3v1Album:], album)
	return b
}

// An MP3 file's tags are its ID3v2 text frames, in each of their text
// encodings, and an ID3v1 tag at its end names what they do not.
func TestMP3Tags(t *testing.T) {
	cbr := audioFixture(t, "cbr.mp3")
	utf16 := []byte{1, 0xff, 0xfe, 'S', 0, 0xe9, 0, 'a', 0, 0, 0}
	v23 := id3Tag(3,
		id3Frame("TIT2", utf16),
		id3Frame("TPE1", []byte("\x00Bj\xf6rk\x00")),
		id3Frame("TXXX", []byte("\x03ignored")),
	)
	v24 := id3Tag(4, id3Frame("TALB", []byte("\x03Album \xe2\x80\x94 one\x00two")), id3Frame("TIT2", []byte("\x02\x00X\x00Y")))
	v22 := id3Tag(2, []byte("TT2\x00\x00\x04\x00Old"), []byte("TP1\x00\x00\x02\x09?"))
	for _, c := range []struct {
		name string
		file []byte
		want Tags
	}{
		{"ID3v2.3", append(bytes.Clone(v23), cbr...), Tags{Title: "Séa", Artist: "Björk"}},
		{"ID3v2.4 then ID3v1", append(append(bytes.Clone(v24), cbr...), id3v1("v1 title", "v1 artist", "v1 album")...), Tags{Title: "XY", Artist: "v1 artist", Album: "Album — one"}},
		{"ID3v2.2", append(bytes.Clone(v22), cbr...), Tags{Title: "Old"}},
		{"ID3v1 alone", append(bytes.Clone(cbr), id3v1("Only", "", "Here")...), Tags{Title: "Only", Album: "Here"}},
		{"none", cbr, Tags{}},
	} {
		f := openBytes(t, c.file, c.name)
		if got := f.Tags(); got != c.want {
			t.Errorf("%s: tags %+v, want %+v", c.name, got, c.want)
		}
		if n := len(readPackets(t, f)); n != 16 {
			t.Errorf("%s: %d packets, want the 16 frames", c.name, n)
		}
	}
}

// vorbisComments is a Vorbis comment block of comments.
func vorbisComments(comments ...string) []byte {
	b := binary.LittleEndian.AppendUint32(nil, 3)
	b = append(b, "lys"...)
	b = binary.LittleEndian.AppendUint32(b, uint32(len(comments)))
	for _, c := range comments {
		b = binary.LittleEndian.AppendUint32(b, uint32(len(c)))
		b = append(b, c...)
	}
	return b
}

// withFLACBlock is the native FLAC file b with a metadata block of typ
// holding body after its STREAMINFO.
func withFLACBlock(b []byte, typ byte, body []byte) []byte {
	at := len(flacMagic) + 4 + 34
	block := append([]byte{typ, byte(len(body) >> 16), byte(len(body) >> 8), byte(len(body))}, body...)
	return append(append(bytes.Clone(b[:at]), block...), b[at:]...)
}

// A FLAC file's tags are its Vorbis comments, their field names in any
// case and the first of a repeated one taken; a comment block cut short
// fails the file with ErrMalformed.
func TestFLACTags(t *testing.T) {
	tone := audioFixture(t, "tone.flac")
	tagged := withFLACBlock(tone, 4, vorbisComments("title=Tone", "ARTIST=First", "Artist=Second", "ALBUMARTIST=Not the album", "Album=Fixtures"))
	f := openBytes(t, tagged, "tagged")
	if want := (Tags{Title: "Tone", Artist: "First", Album: "Fixtures"}); f.Tags() != want {
		t.Errorf("tags %+v, want %+v", f.Tags(), want)
	}
	if f.Cover() == nil || len(readPackets(t, f)) != 8 {
		t.Error("the tagged file lost its cover or its frames")
	}
	cut := vorbisComments("TITLE=Tone")
	cut = cut[:len(cut)-2]
	broken := withFLACBlock(tone, 4, cut)
	if _, err := Open(bytes.NewReader(broken), int64(len(broken)), "broken"); !errors.Is(err, ErrMalformed) {
		t.Errorf("a comment running past its block: %v, want ErrMalformed", err)
	}
}

func mp4Box(typ string, payload ...[]byte) []byte {
	body := bytes.Join(payload, nil)
	return append(append(binary.BigEndian.AppendUint32(nil, uint32(8+len(body))), typ...), body...)
}

func ilstItem(item string, typ uint32, value string) []byte {
	return mp4Box(item, mp4Box("data", binary.BigEndian.AppendUint32(nil, typ), make([]byte, 4), []byte(value)))
}

// An MP4 file's tags are its item list's UTF-8 title, artist and album;
// items of another type name nothing, and a data box too short for its
// header fails with ErrMalformed.
func TestMP4Tags(t *testing.T) {
	meta := func(items ...[]byte) []byte {
		return append(make([]byte, 4), append(mp4Box("hdlr", make([]byte, 25)), mp4Box("ilst", items...)...)...)
	}
	m := &mp4File{}
	err := m.parseMeta(meta(
		ilstItem("\xa9nam", ilstUTF8, "Title"),
		ilstItem("\xa9ART", 21, "binary"),
		ilstItem("\xa9ART", ilstUTF8, "Artist"),
		ilstItem("\xa9too", ilstUTF8, "Lavf"),
		ilstItem("covr", 14, "\x89PNG"),
		ilstItem("\xa9alb", ilstUTF8, "Album"),
	))
	if want := (Tags{Title: "Title", Artist: "Artist", Album: "Album"}); err != nil || m.meta.tags != want || string(m.meta.cover) != "\x89PNG" {
		t.Errorf("tags %+v, cover %q: %v; want %+v and the covr item", m.meta.tags, m.meta.cover, err, want)
	}
	err = (&mp4File{}).parseMeta(meta(mp4Box("\xa9nam", mp4Box("data", []byte{0, 0, 0, 1}))))
	if !errors.Is(err, ErrMalformed) {
		t.Errorf("a data box of 4 bytes: %v, want ErrMalformed", err)
	}
}
