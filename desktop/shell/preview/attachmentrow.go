package preview

import (
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/shell/widgets"
	"github.com/stubbedev/lys/desktop/styling"
)

// NewAttachmentRow is the row the attachments a message carries list
// in, each an AttachmentButton, as a view lists a message file's and
// Quick Look a lys-mail message's; hidden until its host shows it.
func NewAttachmentRow() *widget.Box {
	th := widget.Current()
	row := widget.NewBox(widget.Row, th.Spacing, th.Padding)
	row.AddClass("preview-attachments")
	row.SetAccessibleName(i18n.T("preview-attachments"))
	row.SetVisible(false)
	return row
}

// AttachmentButton is the attachment of a message named name, of size
// bytes, in an attachment row: a button saying both in font, which
// shows it on a click.
func AttachmentButton(font render.Font, name string, size int64, show func()) *widget.Button {
	label := name + " (" + i18n.Shell().ByteSize(uint64(max(size, 0))) + ")"
	b := widget.NewButton(widget.NewLabel(widget.TextFace{Font: font, Px: widgets.TextPx(styling.Caption, 1)}, label, 0), 0, 0)
	b.AddClass(css.Flat, "preview-attachment")
	b.SetAccessibleName(i18n.T("preview-attachment-show", i18n.Str("name", label)))
	b.OnClick = show
	return b
}
