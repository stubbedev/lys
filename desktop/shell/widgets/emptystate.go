package widgets

import (
	"github.com/stubbedev/lys/ui/widget"
)

// EmptyState is the empty-state template, its text in face, on lys-ui's StatusPage: the
// icon on its muted tile over the title and the wrapped description,
// centered in whatever page holds it.
func EmptyState(face widget.TextFace, icon, title, description string) *widget.StatusPage {
	page, _ := EmptyStateIcon(face, icon, title, description)
	return page
}

// EmptyStateIcon is EmptyState that also hands back its icon, for
// pages whose glyph follows state.
func EmptyStateIcon(face widget.TextFace, icon, title, description string) (*widget.StatusPage, *widget.Icon) {
	page := widget.NewStatusPage(face.Font, "", title, description)
	page.AddClass("empty-state")
	glyph := widget.NewThemeIcon(icon, int(face.Px*1.7))
	page.SetIcon(glyph)
	return page, glyph
}
