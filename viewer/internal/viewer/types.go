package viewer

import (
	"slices"

	"github.com/stubbedev/lys/desktop/dochelper"
	"github.com/stubbedev/lys/desktop/mime"
	"github.com/stubbedev/lys/desktop/shell/preview"
	"github.com/stubbedev/lys/lib/media/demux"
	"github.com/stubbedev/lys/lib/mediatype"
)

var pictureSubtypes = map[string][]string{
	mediatype.PNM: {"image/x-portable-bitmap", "image/x-portable-graymap", "image/x-portable-pixmap"},
}

var containerTypes = map[demux.Format][]string{
	demux.MP4: {
		mediatype.MP4, mediatype.QuickTime, "video/3gpp", "video/3gpp2", "video/x-m4v",
		mediatype.MP4Audio, "audio/3gpp", "audio/3gpp2", "audio/x-m4a", "audio/x-m4b",
	},
	demux.Matroska: {"video/matroska", mediatype.Matroska, "audio/matroska", "audio/x-matroska"},
	demux.WebM:     {mediatype.WebM, mediatype.WebMAudio},
	demux.Ogg: {
		mediatype.OggVideo, "video/x-theora+ogg", mediatype.Ogg, mediatype.Opus, "audio/x-flac+ogg", "audio/x-opus+ogg", "audio/x-speex+ogg", "audio/x-vorbis+ogg",
	},
	demux.NativeFLAC: {mediatype.FLAC, mediatype.XFLAC},
	demux.MPEGAudio:  {mediatype.MP3, mediatype.XMP3, "audio/mp2"},
	demux.WAV:        {"audio/vnd.wave", mediatype.WAV, mediatype.XWAV},
	demux.AIFF:       {"audio/x-aifc", "audio/x-aiff"},
	demux.CAF:        {"audio/x-caf"},
	demux.AVI:        {"video/vnd.avi", mediatype.AVI},
	demux.RawDV:      {"video/dv"},
	demux.MPEGTS:     {mediatype.MPEGTS},
	demux.MPEGPS:     {mediatype.MPEGVideo},
	demux.ADTS:       {mediatype.AAC},
	demux.FLV:        {"video/x-flv"},
	demux.ASF:        {mediatype.ASF, "video/x-ms-wmv", "video/x-ms-asf", "audio/x-ms-wma"},
}

func MimeTypes() []string {
	var types []string
	for _, t := range preview.PictureTypes() {
		types = append(types, t)
		types = append(types, pictureSubtypes[t]...)
	}
	for _, claimed := range containerTypes {
		types = append(types, claimed...)
	}
	types = append(types, dochelper.Types()...)
	slices.Sort(types)
	return slices.Compact(types)
}

type opens struct {
	db    *mime.Database
	types []string
}

func newOpens(db *mime.Database) opens { return opens{db: db, types: MimeTypes()} }

func (o opens) name(path string) bool { return o.isA(path, o.types) }

func (o opens) document(path string) bool { return o.isA(path, dochelper.Types()) }

func (o opens) isA(path string, types []string) bool {
	t := o.db.TypeByName(path)
	return slices.ContainsFunc(types, func(claimed string) bool { return o.db.IsA(t, claimed) })
}
