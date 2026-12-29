package widgets

import (
	"github.com/stubbedev/lys/lib/mediatype"
	"github.com/stubbedev/lys/ui/transfer"
	"github.com/stubbedev/lys/ui/widget/richtext"
)

// LinkContent is a link for the clipboard, which pastes into a text of Markdown
// as title, and into any other as its address.
func LinkContent(title, address string) (transfer.Content, error) {
	l, err := richtext.LinkTo(address)
	if err != nil {
		return transfer.Content{}, err
	}
	linked, _ := richtext.New().InsertText(richtext.Pos{}, richtext.Pos{}, title, richtext.Style{Link: l})
	return transfer.Merge(transfer.Bytes(mediatype.Markdown, []byte(linked.Markdown())), transfer.Text(address)), nil
}
