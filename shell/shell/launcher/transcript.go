package launcher

import (
	"context"
	"image"
	"slices"
	"sync"

	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/shell/preview"
	"github.com/stubbedev/lys/desktop/shell/transcript"
	"github.com/stubbedev/lys/desktop/shell/widgets"
	"github.com/stubbedev/lys/desktop/styling"
	"github.com/stubbedev/lys/lib/fileuri"
	"github.com/stubbedev/lys/shell/service/launcher/conversation"
	uidoc "github.com/stubbedev/lys/ui/document"
	"github.com/stubbedev/lys/ui/widget"
)

// chatTranscript shows a conversation, each of its items a message on a plate
// of its own, and follows it as it goes on.
type chatTranscript struct {
	*transcript.Transcript[transcriptShown]
	home string
	// changed runs once a newer conversation shows, nil for nobody.
	changed func()
	shown   conversation.Conversation
	// attached are the pictures attached to the next message, made within
	// thumb pixels.
	attached []attachment
	thumb    image.Point
	opened   *openCalls
}

// transcriptShown is a conversation, with the pictures attached to the next
// message ready to show.
type transcriptShown struct {
	conversation conversation.Conversation
	attached     []attachment
}

// openCalls are the tool calls that show their arguments and results.
type openCalls struct {
	mu   sync.Mutex
	open map[conversation.ID]bool
}

func (o *openCalls) toggle(id conversation.ID) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.open[id] = !o.open[id]
}

func (o *openCalls) has(id conversation.ID) bool {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.open[id]
}

// newTranscript is a transcript showing nothing, its code copied by copyCode.
func newTranscript(d Deps, px func(int) int, spawn func(func()), copyCode func(string)) *chatTranscript {
	t := &chatTranscript{home: d.Home, Transcript: transcript.New[transcriptShown](transcript.Config{
		Text: widget.TextFace{Font: d.Font, Px: widgets.TextPx(styling.Body, 1)}, Class: "launcher-chat", Px: px, Home: d.Home, Spawn: spawn, Invoke: d.Invoke,
		Copy: copyCode, CopyName: shelllocale.T("launcher-ai-copy-code"),
	})}
	thumb := transcript.PictureHeld * px(chatThumbPx)
	t.thumb = image.Pt(thumb, thumb)
	t.View.KeepFocus()
	return t
}

// follow shows the conversation now gives from its end, and again each
// time watch says it changed, until ctx ends or leave. Pictures load
// through src.
func (t *chatTranscript) follow(ctx context.Context, src preview.Sources, now func() conversation.Conversation, watch func(changed func()) (stop func())) {
	t.leave()
	opened := &openCalls{open: map[conversation.ID]bool{}}
	t.opened = opened
	thumbs := attachedPictures{src: src, thumb: t.thumb}
	t.Follow(ctx, src, func(ctx context.Context) (transcriptShown, []transcript.Item) {
		c := now()
		return transcriptShown{conversation: c, attached: thumbs.of(ctx, c.Attached)}, transcriptItems(c, opened.has)
	}, watch, func(s transcriptShown) {
		t.shown, t.attached = s.conversation, s.attached
		if t.changed != nil {
			t.changed()
		}
	})
}

// leave stops following, and shows nothing.
func (t *chatTranscript) leave() {
	t.Leave()
	t.shown, t.attached = conversation.Conversation{}, nil
}

// toggle opens the tool call id names to its arguments and result, or
// closes it.
func (t *chatTranscript) toggle(id conversation.ID) {
	t.opened.toggle(id)
	t.Nudge()
}

// itemAt is the item the section named shows, false for none.
func (t *chatTranscript) itemAt(section string) (conversation.Item, bool) {
	i := t.indexOf(section)
	if i < 0 {
		return conversation.Item{}, false
	}
	return t.shown.Items[i], true
}

func (t *chatTranscript) indexOf(section string) int {
	return slices.IndexFunc(t.shown.Items, func(it conversation.Item) bool { return it.ID.String() == section })
}

// target is what m marks: the zero Target for nothing.
func (t *chatTranscript) target(m uidoc.Mark) conversation.Target {
	it, ok := t.itemAt(m.Section)
	if !ok {
		return conversation.Target{}
	}
	target := conversation.Target{Item: it.ID}
	if parts := t.View.Document().Parts(m.Section); m.Part >= 0 && m.Part < len(parts) {
		target.Part = t.part(parts[m.Part])
	}
	return target
}

func (t *chatTranscript) part(p uidoc.Part) conversation.Part {
	switch p.Kind {
	case uidoc.PicturePart:
		if path := preview.ProsePath(t.home, p.Destination); path != "" {
			return conversation.Picture{Address: path}
		}
		return conversation.Picture{Address: p.Destination}
	case uidoc.LinkPart:
		return conversation.Link{Address: p.Destination}
	}
	return conversation.Code{Text: p.Text}
}

func transcriptItems(c conversation.Conversation, open func(conversation.ID) bool) []transcript.Item {
	type item struct {
		conversation.Item
		open, tight bool
	}
	items := make([]transcript.Item, len(c.Items))
	for i, it := range c.Items {
		of := item{Item: it, open: open(it.ID), tight: i > 0 && isCall(it) && isCall(c.Items[i-1])}
		items[i] = transcript.Item{Name: it.ID.String(), Of: of, Section: func() uidoc.SectionSpec {
			spec := itemSection(it, of.open)
			if of.tight {
				spec.Apart = uidoc.ApartNone
			}
			return spec
		}}
	}
	return items
}

func isCall(it conversation.Item) bool {
	_, ok := it.Body.(conversation.ToolCall)
	return ok
}

// itemSection is it as a section, a tool call with its arguments and
// result when open.
func itemSection(it conversation.Item, open bool) uidoc.SectionSpec {
	var spec uidoc.SectionSpec
	switch b := it.Body.(type) {
	case conversation.Asked:
		spec.Kind, spec.Hug, spec.Blocks = "asked", true, slices.Concat(pictureBlocks(b.Pictures), transcript.Typed(b.Text))
	case conversation.Answered:
		spec.Kind, spec.Blocks = "answered", preview.ProseBlocks(b.Text)
		switch {
		case b.State == conversation.Stopped:
			spec.Blocks = append(spec.Blocks, uidoc.Note{Text: shelllocale.T("launcher-ai-stopped")})
		case b.State == conversation.Growing && len(spec.Blocks) == 0:
			spec.Blocks = []uidoc.Block{uidoc.Note{Text: shelllocale.T("launcher-ai-thinking")}}
		}
	case conversation.ToolCall:
		spec.Kind, spec.Blocks = "call", callBlocks(b, open)
		if b.State == conversation.CallFailed {
			spec.Kind = "call-failed"
		}
	case conversation.Failed:
		spec.Kind, spec.Blocks = "failed", []uidoc.Block{transcript.Plain(b.Reason)}
	}
	if len(spec.Blocks) == 0 {
		spec.Blocks = []uidoc.Block{transcript.Plain("")}
	}
	return spec
}

// callStates are the words for how a call went.
var callStates = map[conversation.CallState]string{
	conversation.CallRunning:   "launcher-ai-tool-status-running",
	conversation.CallSucceeded: "launcher-ai-tool-status-succeeded",
	conversation.CallFailed:    "launcher-ai-tool-status-failed",
}

func callBlocks(c conversation.ToolCall, open bool) []uidoc.Block {
	sign := "+ "
	if open {
		sign = "− "
	}
	blocks := []uidoc.Block{uidoc.Paragraph{Text: uidoc.Inline{
		{Text: sign}, {Text: c.Name, Style: uidoc.Strong}, {Text: " · " + shelllocale.T(callStates[c.State])},
	}}}
	if !open {
		return blocks
	}
	for _, detail := range []struct{ title, text, language string }{
		{"launcher-ai-tool-arguments", c.Arguments, "json"},
		{"launcher-ai-tool-result", c.Result, ""},
	} {
		if detail.text != "" {
			blocks = append(blocks, transcript.Plain(shelllocale.T(detail.title)), uidoc.Code{Text: detail.text, Language: detail.language})
		}
	}
	return blocks
}

func pictureBlocks(paths []string) []uidoc.Block {
	blocks := make([]uidoc.Block, len(paths))
	for i, path := range paths {
		blocks[i] = uidoc.Picture{Destination: fileuri.FromPath(path), Text: uidoc.Inline{{Text: shelllocale.T("launcher-ai-picture")}}}
	}
	return blocks
}

// transcriptBox holds a transcript, and opens menu where a context menu
// is asked for.
type transcriptBox struct {
	*widget.Box
	menu func(at widget.Point)
}

// OpenContextMenu implements widget.ContextMenuOpener.
func (b *transcriptBox) OpenContextMenu(at widget.Point) { b.menu(at) }
