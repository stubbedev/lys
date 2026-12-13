package demux

import (
	"cmp"
	"fmt"

	"github.com/stubbedev/lys/lib/internal/matroska"
)

// mkvAlbumLevel is the TargetTypeValue of an album, the default; a tag
// of a lower one names a track of it.
const mkvAlbumLevel = 50

// mkvTags are the names a Matroska file gives its sound, by where it
// gives them: the tags of its tracks, those of the album, and its
// segment's title.
type mkvTags struct {
	trackTitle, albumTitle, album string
	trackArtist, albumArtist      string
	segmentTitle                  string
}

// parseTags reads a Tags element's payload: each Tag naming the whole
// file, an album or a track, not one naming an edition, chapter or
// attachment.
func (t *mkvTags) parseTags(b []byte) error {
	return eachElement(b, func(id matroska.ID, p []byte) error {
		if id != matroska.Tag {
			return nil
		}
		if err := t.parseTag(p); err != nil {
			return fmt.Errorf("tags: %w", err)
		}
		return nil
	})
}

func (t *mkvTags) parseTag(b []byte) error {
	level, about := uint64(mkvAlbumLevel), true
	err := eachElement(b, func(id matroska.ID, p []byte) error {
		if id != matroska.Targets {
			return nil
		}
		return eachElement(p, func(id matroska.ID, v []byte) error {
			var err error
			switch id {
			case matroska.TargetTypeValue:
				level, err = ebmlUint(v)
			case matroska.TagEditionUID, matroska.TagChapterUID, matroska.TagAttachmentUID:
				var uid uint64
				uid, err = ebmlUint(v)
				about = about && uid == 0
			}
			return err
		})
	})
	if err != nil || !about {
		return err
	}
	return eachElement(b, func(id matroska.ID, p []byte) error {
		if id != matroska.SimpleTag {
			return nil
		}
		var name, value string
		if err := eachElement(p, func(id matroska.ID, v []byte) error {
			switch id {
			case matroska.TagName:
				name = validUTF8(v)
			case matroska.TagString:
				value = validUTF8(v)
			}
			return nil
		}); err != nil {
			return err
		}
		t.take(name, value, level < mkvAlbumLevel)
		return nil
	})
}

// take keeps the first value of each name the tags give, of a track's
// tag or of the album's.
func (t *mkvTags) take(name, value string, track bool) {
	var field *string
	switch {
	case name == "TITLE" && track:
		field = &t.trackTitle
	case name == "TITLE":
		field = &t.albumTitle
	case name == "ARTIST" && track:
		field = &t.trackArtist
	case name == "ARTIST":
		field = &t.albumArtist
	case name == "ALBUM":
		field = &t.album
	default:
		return
	}
	if *field == "" {
		*field = value
	}
}

// offer gives m the tags: the title a track's tag gives, else the
// segment's, else the album's; the artist of the track, else of the
// album; the album an ALBUM tag names, else the album's title where the
// title is another.
func (t *mkvTags) offer(m *metadata) {
	title := cmp.Or(t.trackTitle, t.segmentTitle, t.albumTitle)
	m.offerTag(tagTitle, title)
	m.offerTag(tagArtist, cmp.Or(t.trackArtist, t.albumArtist))
	m.offerTag(tagAlbum, t.album)
	if title != t.albumTitle {
		m.offerTag(tagAlbum, t.albumTitle)
	}
}
