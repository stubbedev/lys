// Package launcher is the launcher engine, the rofi-replacement core:
// the Mode contract, the matching and ranking
// engine, run history with frecency, the rofi hook and template
// grammar, and the Session that ties them together. Pure logic, no
// widgets - the surface lives in shell/launcher. The modes themselves
// are in service/launcher/modes.
package launcher

import "github.com/stubbedev/lys/desktop/mime"

// ItemFlags is a row's presentation and behavior bits (rofi row
// metadata).
type ItemFlags uint8

// Row flags.
const (
	// FlagUrgent styles the row urgent (rofi -u, row option urgent).
	FlagUrgent ItemFlags = 1 << iota
	// FlagActive styles the row active (rofi -a, row option active).
	FlagActive
	// FlagNonselectable marks a row that cannot be activated.
	FlagNonselectable
	// FlagPermanent keeps a row visible whatever the filter.
	FlagPermanent
	// FlagMarkup marks the display text as Pango markup.
	FlagMarkup
)

// Icon is where a row icon comes from: an IconName, an IconFile, an
// IconMime, or an IconThumbnail. A nil Icon is no icon.
type Icon interface {
	// Source is the icon-theme name or the image file the row shows at
	// once, a file's type found in types.
	Source(types *mime.Database) string
	// Thumbnail is the file the row's final icon is a thumbnail of, ""
	// when Source is final.
	Thumbnail() string
}

// IconName is a freedesktop icon-theme name.
type IconName string

// IconFile is an image file on disk.
type IconFile string

// IconMime is the icon-theme glyph of a file's mimetype, the file
// named, its type found when the row is drawn.
type IconMime string

// IconThumbnail is a thumbnail of Path, generated on demand (rofi
// thumbnail://). It carries its own Fallback because a
// file nothing can thumbnail still has to show something, and the row
// is drawn before any thumbnail exists.
type IconThumbnail struct {
	// Path is the file to picture.
	Path string
	// Fallback is the icon-theme icon shown until (or instead of) the
	// thumbnail: an IconName or an IconMime.
	Fallback Icon
}

// FileThumbnail is a thumbnail of file, its mimetype glyph until (or
// instead of) the thumbnail.
func FileThumbnail(file string) IconThumbnail {
	return IconThumbnail{Path: file, Fallback: IconMime(file)}
}

// Source implements Icon.
func (i IconName) Source(*mime.Database) string { return string(i) }

// Thumbnail implements Icon.
func (IconName) Thumbnail() string { return "" }

// Source implements Icon.
func (i IconFile) Source(*mime.Database) string { return string(i) }

// Thumbnail implements Icon.
func (IconFile) Thumbnail() string { return "" }

// Source implements Icon: the glyph of the file's type in types.
func (i IconMime) Source(types *mime.Database) string {
	return types.FileIcon(types.TypeByName(string(i)))
}

// Thumbnail implements Icon.
func (IconMime) Thumbnail() string { return "" }

// Source implements Icon: the fallback, until the thumbnail exists.
func (i IconThumbnail) Source(types *mime.Database) string { return i.Fallback.Source(types) }

// Thumbnail implements Icon.
func (i IconThumbnail) Thumbnail() string { return i.Path }

// Item is one list entry. Its index in the mode's item slice is its
// identity: modes get that index back on activate and delete.
type Item struct {
	// Display is the text shown (Pango markup when FlagMarkup is set).
	Display string
	// Secondary is plain text shown after Display, smaller and dimmed:
	// what a row says besides its name (a file's folder). The matcher
	// does not see it.
	Secondary string
	// MatchText is what the matcher sees: the display plus invisible
	// meta keywords.
	MatchText string
	// Icon is the optional row icon.
	Icon Icon
	// Info is opaque per-row data handed back on selection (ROFI_INFO);
	// nil when the row carries none.
	Info *string
	// Flags are the row's presentation and behavior bits.
	Flags ItemFlags
}

// NewItem is a plain item whose display text doubles as its match text.
func NewItem(display string) Item {
	return Item{Display: display, MatchText: display}
}

// Has reports whether every bit of f is set.
func (f ItemFlags) Has(bits ItemFlags) bool { return f&bits == bits }
