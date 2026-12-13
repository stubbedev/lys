package demux

import (
	"bytes"
	"encoding/binary"
	"errors"
	"slices"
	"testing"

	"github.com/stubbedev/lys/lib/internal/matroska"
)

// mkaLayout is where flac.mka's Segment and top-level elements lie.
type mkaLayout struct {
	segment element
	top     map[matroska.ID]element
}

func layoutOf(t *testing.T, b []byte) mkaLayout {
	t.Helper()
	head, err := parseHeader(b, 0)
	if err != nil {
		t.Fatal(err)
	}
	seg, err := parseHeader(b[head.end():], head.end())
	if err != nil {
		t.Fatal(err)
	}
	l := mkaLayout{segment: seg, top: map[matroska.ID]element{}}
	for off := seg.data; off < int64(len(b)); {
		e, err := parseHeader(b[off:], off)
		if err != nil {
			t.Fatal(err)
		}
		if _, dup := l.top[e.id]; !dup {
			l.top[e.id] = e
		}
		off = e.end()
	}
	return l
}

// respan is b with its bytes from start to end replaced by elems and a
// Void element filling the rest, so nothing after them moves.
func respan(t *testing.T, b []byte, start, end int64, elems ...[]byte) []byte {
	t.Helper()
	body := slices.Concat(elems...)
	pad := int(end-start) - len(body) - len(ebmlElement(matroska.Void, nil))
	if pad < 0 {
		t.Fatalf("%d bytes of elements in a span of %d", len(body), end-start)
	}
	return slices.Concat(b[:start], body, ebmlElement(matroska.Void, make([]byte, pad)), b[end:])
}

// shortElement is an element of id holding payload, its size in one
// byte where it fits.
func shortElement(id matroska.ID, payload []byte) []byte {
	if len(payload) >= 0x7f {
		return ebmlElement(id, payload)
	}
	b := binary.BigEndian.AppendUint32(nil, uint32(id))
	for len(b) > 1 && b[0] == 0 {
		b = b[1:]
	}
	return append(append(b, 0x80|byte(len(payload))), payload...)
}

func simpleTag(name, value string) []byte {
	return shortElement(matroska.SimpleTag, slices.Concat(shortElement(matroska.TagName, []byte(name)), shortElement(matroska.TagString, []byte(value))))
}

// tagOf is a Tag of the simple tags given, its Targets those given, none
// for the default of the album.
func tagOf(targets []byte, simple ...[]byte) []byte {
	var t []byte
	if targets != nil {
		t = shortElement(matroska.Targets, targets)
	}
	return shortElement(matroska.Tag, slices.Concat(append([][]byte{t}, simple...)...))
}

func targetLevel(level byte) []byte { return shortElement(matroska.TargetTypeValue, []byte{level}) }

// withTags is flac.mka with its Tags element holding tags, and its
// segment titled title unless that is empty.
func withTags(t *testing.T, title string, tags ...[]byte) []byte {
	t.Helper()
	b := audioFixture(t, "flac.mka")
	l := layoutOf(t, b)
	old := l.top[matroska.Tags]
	b = respan(t, b, old.off, old.end(), shortElement(matroska.Tags, slices.Concat(tags...)))
	if title == "" {
		return b
	}
	info, void := l.top[matroska.Info], l.top[matroska.Void]
	if void.end() != info.off {
		t.Fatal("flac.mka's Void does not lie before its Info")
	}
	payload := slices.Concat(b[info.data:info.end()], shortElement(matroska.Title, []byte(title)))
	return respan(t, b, void.off, info.end(), shortElement(matroska.Info, payload))
}

// A Matroska file's tags name its sound as FFmpeg writes them, the title
// its segment's and the rest the album's, and as mkvmerge does, a
// track's TITLE and ARTIST before the album's and the album's TITLE its
// album; a tag naming a chapter, and FFmpeg's own ENCODER and DURATION
// tags, name nothing.
func TestMatroskaTags(t *testing.T) {
	album := targetLevel(50)
	track := targetLevel(30)
	chapter := slices.Concat(track, shortElement(matroska.TagChapterUID, []byte{7}))
	for _, c := range []struct {
		name string
		data []byte
		want Tags
	}{
		{"FFmpeg", withTags(t, "Tone", tagOf(nil, simpleTag("ARTIST", "Generator"), simpleTag("ALBUM", "Fixtures"))), Tags{"Tone", "Generator", "Fixtures"}},
		{"mkvmerge", withTags(t, "", tagOf(album, simpleTag("TITLE", "Fixtures"), simpleTag("ARTIST", "Band")), tagOf(track, simpleTag("TITLE", "Tone"), simpleTag("ARTIST", "Generator"))), Tags{"Tone", "Generator", "Fixtures"}},
		{"an album alone", withTags(t, "", tagOf(album, simpleTag("TITLE", "Fixtures"), simpleTag("ARTIST", "Band"))), Tags{Title: "Fixtures", Artist: "Band"}},
		{"a chapter", withTags(t, "", tagOf(chapter, simpleTag("TITLE", "Chapter 1"), simpleTag("ARTIST", "Narrator"))), Tags{}},
		{"FFmpeg's own", audioFixture(t, "flac.mka"), Tags{}},
	} {
		if got := openBytes(t, c.data, c.name).Tags(); got != c.want {
			t.Errorf("%s: tags %+v, want %+v", c.name, got, c.want)
		}
	}
}

// Tags after the clusters, which the SeekHead points at, name the sound
// as well.
func TestMatroskaTagsTheSeekHeadPointsAt(t *testing.T) {
	b := audioFixture(t, "flac.mka")
	l := layoutOf(t, b)
	old := l.top[matroska.Tags]
	b = respan(t, b, old.off, old.end())
	at := int64(len(b))
	b = append(b, shortElement(matroska.Tags, tagOf(nil, simpleTag("TITLE", "Tone")))...)
	if l.segment.data-l.segment.off != 12 {
		t.Fatal("flac.mka's Segment size is not 8 bytes long")
	}
	binary.BigEndian.PutUint64(b[l.segment.data-8:], 0x01<<56|uint64(int64(len(b))-l.segment.data))
	seekTo(t, b, l, matroska.Tags, at-l.segment.data)
	if got := openBytes(t, b, "late").Tags(); got != (Tags{Title: "Tone"}) {
		t.Errorf("tags %+v, want the title of the tags past the clusters", got)
	}
}

// seekTo points the SeekHead entry of id at pos, which fits the bytes
// of the position it held.
func seekTo(t *testing.T, b []byte, l mkaLayout, id matroska.ID, pos int64) {
	t.Helper()
	head := l.top[matroska.SeekHead]
	found := false
	err := eachElement(b[head.data:head.end()], func(sid matroska.ID, entry []byte) error {
		if sid != matroska.Seek {
			return nil
		}
		var target []byte
		var position []byte
		if err := eachElement(entry, func(eid matroska.ID, p []byte) error {
			switch eid {
			case matroska.SeekID:
				target = p
			case matroska.SeekPosition:
				position = p
			}
			return nil
		}); err != nil {
			return err
		}
		if len(target) != 4 || matroska.ID(binary.BigEndian.Uint32(target)) != id {
			return nil
		}
		for i := range position {
			position[len(position)-1-i] = byte(pos >> (8 * i))
		}
		found = pos>>(8*len(position)) == 0
		return nil
	})
	if err != nil || !found {
		t.Fatalf("no SeekHead entry for %x to point at %d: %v", uint32(id), pos, err)
	}
}

// A SimpleTag running past its Tag, or a TargetTypeValue past eight
// bytes, fails the file with ErrMalformed.
func TestBrokenMatroskaTagsFail(t *testing.T) {
	long := simpleTag("TITLE", "Tone")
	long[len(shortElement(matroska.SimpleTag, nil))-1] += 10
	for name, tag := range map[string][]byte{
		"a SimpleTag past its Tag":     tagOf(nil, long),
		"a TargetTypeValue of 9 bytes": tagOf(shortElement(matroska.TargetTypeValue, make([]byte, 9)), simpleTag("TITLE", "Tone")),
	} {
		b := withTags(t, "", tag)
		if _, err := Open(bytes.NewReader(b), int64(len(b)), name); !errors.Is(err, ErrMalformed) {
			t.Errorf("%s: %v, want ErrMalformed", name, err)
		}
	}
}
