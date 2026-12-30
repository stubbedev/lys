package widgets

import (
	"github.com/stubbedev/lys/ui/widget"
)

// WordedButton is a button of an icon and words, which name it to a screen reader
// too, as what an empty state offers has.
func WordedButton(face widget.TextFace, icon, words string, do func()) *widget.Button {
	b := widget.NewButton(widget.NewButtonContent(face, icon, words), 0, 0)
	b.SetAccessibleName(words)
	b.OnClick = do
	return b
}
