package chat

import (
	"strings"

	"charm.land/lipgloss/v2"

	"github.com/stubbedev/lys/agents/internal/tui/common"
	"github.com/stubbedev/lys/agents/internal/tui/list"
	"github.com/stubbedev/lys/agents/internal/tui/message"
	"github.com/stubbedev/lys/agents/internal/tui/styles"
)

// PicturesID is the ID of the item with the pictures that a message names.
func PicturesID(messageID string) string { return messageID + ":pictures" }

// PicturesItem draws the pictures that an answer names by their paths.
type PicturesItem struct {
	*list.Versioned
	*cachedMessageItem
	*focusableMessageItem
	*hoverableMessageItem

	id     string
	sty    *styles.Styles
	images *common.ImageStore
	slots  imageSlots
	spans  []imageSpan
}

var (
	_ MessageItem = (*PicturesItem)(nil)
	_ ImageHolder = (*PicturesItem)(nil)
	_ ImageTarget = (*PicturesItem)(nil)
)

// NewPicturesItem is the item with the pictures that msg names, nil for none.
func NewPicturesItem(sty *styles.Styles, msg *message.Message) MessageItem {
	slots := referencedSlots(msg)
	if len(slots) == 0 {
		return nil
	}
	v := list.NewVersioned()
	return &PicturesItem{
		Versioned: v, cachedMessageItem: newCachedMessageItem(v), focusableMessageItem: newFocusableMessageItem(v), hoverableMessageItem: newHoverableMessageItem(v),
		id: PicturesID(msg.ID), sty: sty, slots: slots,
	}
}

func referencedSlots(msg *message.Message) imageSlots {
	var slots imageSlots
	for _, ref := range msg.ReferencedImages() {
		slots = append(slots, imageSlot{source: common.NewImageSourceFile(ref.Name, ref.Path)})
	}
	return slots
}

// renderThumbnails draws the images one below the other, and tells which lines
// each is on when the first of them is firstLine.
func renderThumbnails(sty *styles.Styles, store *common.ImageStore, images []common.InlineImage, width, firstLine int) (string, []imageSpan) {
	var blocks []string
	var spans []imageSpan
	line := firstLine
	for _, img := range images {
		block, ok := renderThumbnail(sty, store, img, width)
		if !ok {
			continue
		}
		height := lipgloss.Height(block)
		blocks = append(blocks, block)
		spans = append(spans, imageSpan{start: line, end: line + height - 1, img: img})
		line += height
	}
	return strings.Join(blocks, "\n"), spans
}

// ID implements MessageItem.
func (p *PicturesItem) ID() string { return p.id }

// Finished implements list.Item.
func (p *PicturesItem) Finished() bool { return len(p.slots.pending()) == 0 }

// RawRender implements [MessageItem].
func (p *PicturesItem) RawRender(width int) string {
	width = messageContentWidth(width)
	content, _, ok := p.getCachedRender(width)
	if !ok {
		content, p.spans = renderThumbnails(p.sty, p.images, p.slots.images(), width, 0)
		p.setCachedRender(content, width, lipgloss.Height(content))
	}
	return content
}

// Render implements MessageItem.
func (p *PicturesItem) Render(width int) string {
	prefix := p.sty.Messages.AssistantBlurred
	if p.focused || p.hovered {
		prefix = p.sty.Messages.AssistantFocused
	}
	return prefixLines(p.RawRender(width), prefix.Render())
}

// SetImageStore implements [ImageHolder].
func (p *PicturesItem) SetImageStore(store *common.ImageStore) {
	p.images = store
	wantThumbnails(store, p.slots.images())
	p.invalidate()
}

// InlineImages implements [ImageHolder].
func (p *PicturesItem) InlineImages() []common.InlineImage { return p.slots.images() }

// PendingImages implements [ImageHolder].
func (p *PicturesItem) PendingImages() []*common.ImageSource { return p.slots.pending() }

// ResolveImage implements [ImageHolder].
func (p *PicturesItem) ResolveImage(msg common.ImageDecodedMsg) bool {
	if !p.slots.resolve(msg) {
		return false
	}
	wantThumbnails(p.images, p.slots.images())
	p.invalidate()
	return true
}

func imageOnLine(spans []imageSpan, line int) (common.InlineImage, bool) {
	for _, span := range spans {
		if line >= span.start && line <= span.end {
			return span.img, true
		}
	}
	return common.InlineImage{}, false
}

// ImageAt implements [ImageTarget].
func (p *PicturesItem) ImageAt(line int) (common.InlineImage, bool) {
	return imageOnLine(p.spans, line)
}

// SelectedImage implements [ImageTarget].
func (p *PicturesItem) SelectedImage() (common.InlineImage, bool) {
	if len(p.spans) == 0 {
		return common.InlineImage{}, false
	}
	return p.spans[0].img, true
}
