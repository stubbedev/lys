package mime

import "github.com/stubbedev/lys/lib/mediatype"

// FontCollectionMagic is what a TrueType or OpenType collection begins
// with.
const FontCollectionMagic = "ttcf"

// lysGlobs are lys's globs, read before any data directory's, so a name
// that also matches a shared-mime-info glob of the same weight is
// typed by its contents, and by these types where there are none.
// shared-mime-info names .otc only as an OpenDocument chart template,
// though OpenType collections are named so, and has no glob for a Mac
// suitcase (.dfont), which its magic then types as an ICO picture by the
// resource fork's first bytes.
const lysGlobs = "50:" + mediatype.FontCollection + ":*.otc\n50:" + mediatype.FontCollection + ":*.dfont\n"

// lysMagic are lys's magic rules, sniffed beside every data directory's:
// shared-mime-info gives a font collection no magic.
var lysMagic = []magicSection{{priority: 50, mime: mediatype.FontCollection, rules: []magicRule{{offset: 0, rangeLen: 1, value: []byte(FontCollectionMagic)}}}}
