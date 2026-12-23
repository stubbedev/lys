package notifyview

import (
	"log"
	"path/filepath"

	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/shell/widgets"
	"github.com/stubbedev/lys/lib/fileuri"
	"github.com/stubbedev/lys/lib/icons/iconname"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

// FallbackIcon is the bell every unresolved notification shows.
const FallbackIcon = symbolic.Bell

// lookIcon is the glyph of the button previewing an attachment.
const lookIcon = symbolic.Eye

// Icon is a resolved notification icon: a theme name or an image file
// (ResolvedIcon). Exactly one is set.
type Icon struct {
	Name string
	File string
}

// NewIcon builds the widget for a resolved icon at size pixels: a file
// image, shown through icons with the generic glyph until it is decoded, or
// a theme icon. ready runs once a file shows.
func NewIcon(icon Icon, size int, icons *widgets.FileIcons, ready func()) *widget.Icon {
	if icon.File != "" {
		return icons.Icon(widgets.FileIcon{Path: icon.File, Fallback: FallbackIcon, Size: size}, ready)
	}
	return widget.NewThemeIconFallback(icon.Name, size)
}

// IsFileIcon reports whether an icon draws as a picture rather than a
// recolored glyph (an image, or a theme name that is not -symbolic):
// the card's icon box takes the file-icon class for it.
func IsFileIcon(icon Icon) bool {
	return icon.File != "" || !iconname.IsSymbolic(icon.Name)
}

// Attachment is the picture a notification attaches that its icon
// shows: the icon's file when it is imagePath's, the image-path hint
// or the cached PNG of inline image data; "" when the icon shows
// anything else.
func Attachment(icon Icon, imagePath string) string {
	if path, ok := fileuri.PathOf(imagePath); icon.File == "" || !ok || path != icon.File {
		return ""
	}
	return icon.File
}

// LookButton is the button previewing path, the picture a
// notification attaches, in Quick Look through look, its glyph size
// pixels and the file's name its tooltip; nil without a path or a look.
func LookButton(path string, look func(path string), size int) *widget.Button {
	if path == "" || look == nil {
		return nil
	}
	b := widget.NewButton(widget.NewThemeIcon(lookIcon, size), 0, 0)
	b.AddClass("notification-look", css.Ghost, css.Icon, css.Small)
	b.SetTooltip(filepath.Base(path))
	b.OnClick = func() { look(path) }
	return b
}

// Looker is a Look over look, Quick Look's, which shows a file until it
// closes: a failure to show is logged as what's. Nil without look.
func Looker(what string, look func(path string, closed func()) error) func(path string) {
	if look == nil {
		return nil
	}
	return func(path string) {
		if err := look(path, func() {}); err != nil {
			log.Printf("%s: quick look %s: %v", what, path, err)
		}
	}
}
