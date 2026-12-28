package launcher

import (
	"context"
	"image"
	"reflect"
	"slices"
	"strings"
	"sync"

	"github.com/stubbedev/lys/desktop/feed"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/shell/preview"
	"github.com/stubbedev/lys/lib/fileuri"
	"github.com/stubbedev/lys/shell/service/launcher/conversation"
	uidoc "github.com/stubbedev/lys/ui/document"
	"github.com/stubbedev/lys/ui/widget"
)

const (
	// transcriptPictureH is the tallest a picture in a message shows, in
	// logical pixels at scale 1.
	transcriptPictureH = 320
	// transcriptPictureHeld is how many times its shown size a picture is
	// held at most, for a dense output.
	transcriptPictureHeld = 2
)

// transcript shows a conversation, each of its items a message on a plate
// of its own, and follows it as it goes on. What it shows is made off the
// UI loop.
type transcript struct {
	view   *uidoc.View
	spawn  func(func())
	invoke func(func())
	home   string
	fit    image.Point
	// changed runs once a newer conversation shows, nil for nobody.
	changed func()

	following *following
	shown     conversation.Conversation
	// attached are the pictures attached to the next message, made within
	// thumb pixels.
	attached []attachment
	thumb    image.Point
}

// following is a transcript keeping up with one conversation.
type following struct {
	stop context.CancelFunc
	wake chan struct{}

	mu     sync.Mutex
	opened map[conversation.ID]bool
}

// newTranscript is a transcript showing nothing, its code copied by copyCode.
func newTranscript(d Deps, px func(int) int, spawn func(func()), copyCode func(string)) *transcript {
	t := &transcript{view: preview.NewDocumentView(d.Font, "launcher-chat"), spawn: spawn, invoke: d.Invoke, home: d.Home}
	h := px(transcriptPictureH)
	t.fit = image.Pt(transcriptPictureHeld*3*h, transcriptPictureHeld*h)
	t.thumb = image.Pt(transcriptPictureHeld*px(chatThumbPx), transcriptPictureHeld*px(chatThumbPx))
	t.view.KeepFocus()
	t.view.SetPictureLimit(h)
	t.view.SetCodeSpanGround()
	t.view.SetCodeBar(uidoc.CodeBar{Icon: symbolic.Copy, Name: shelllocale.T("launcher-ai-copy-code"), Run: copyCode})
	return t
}

// follow shows the conversation now gives from its end, and again each
// time watch says it changed, until ctx ends or leave. Pictures load
// through src.
func (t *transcript) follow(ctx context.Context, src preview.Sources, now func() conversation.Conversation, watch func(changed func()) (stop func())) {
	t.leave()
	ctx, stop := context.WithCancel(ctx)
	f := &following{stop: stop, wake: make(chan struct{}, 1), opened: map[conversation.ID]bool{}}
	t.following = f
	newest := feed.NewLatest(t.invoke, func(m transcriptMade) {
		if ctx.Err() == nil {
			t.show(m)
		}
	})
	t.spawn(func() {
		defer watch(f.nudge)()
		maker := transcriptMaker{pictures: preview.NewProsePictures(src, t.home, t.fit), src: src, thumb: t.thumb}
		for {
			c := now()
			newest.Give(transcriptMade{conversation: c, document: maker.document(ctx, c, f.isOpen), attached: maker.attachments(ctx, c.Attached)})
			select {
			case <-ctx.Done():
				return
			case <-f.wake:
			}
		}
	})
}

// leave stops following, and shows nothing.
func (t *transcript) leave() {
	if t.following == nil {
		return
	}
	t.following.stop()
	t.following = nil
	t.shown, t.attached = conversation.Conversation{}, nil
	t.view.Mark(uidoc.Mark{})
	t.view.SetDocument(nil)
}

func (t *transcript) show(m transcriptMade) {
	opens := t.view.Document() == nil
	t.shown, t.attached = m.conversation, m.attached
	t.view.Update(m.document)
	if opens {
		t.view.End()
	}
	if t.changed != nil {
		t.changed()
	}
}

// toggle opens the tool call id names to its arguments and result, or
// closes it.
func (t *transcript) toggle(id conversation.ID) {
	f := t.following
	f.mu.Lock()
	f.opened[id] = !f.opened[id]
	f.mu.Unlock()
	f.nudge()
}

// nudge has the conversation made and shown again.
func (f *following) nudge() {
	select {
	case f.wake <- struct{}{}:
	default:
	}
}

func (f *following) isOpen(id conversation.ID) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.opened[id]
}

// itemAt is the item the section named shows, false for none.
func (t *transcript) itemAt(section string) (conversation.Item, bool) {
	i := t.indexOf(section)
	if i < 0 {
		return conversation.Item{}, false
	}
	return t.shown.Items[i], true
}

func (t *transcript) indexOf(section string) int {
	return slices.IndexFunc(t.shown.Items, func(it conversation.Item) bool { return it.ID.String() == section })
}

// target is what m marks: the zero Target for nothing.
func (t *transcript) target(m uidoc.Mark) conversation.Target {
	it, ok := t.itemAt(m.Section)
	if !ok {
		return conversation.Target{}
	}
	target := conversation.Target{Item: it.ID}
	if parts := t.view.Document().Parts(m.Section); m.Part >= 0 && m.Part < len(parts) {
		target.Part = t.part(parts[m.Part])
	}
	return target
}

func (t *transcript) part(p uidoc.Part) conversation.Part {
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

// transcriptMade is a conversation ready to show.
type transcriptMade struct {
	conversation conversation.Conversation
	document     *uidoc.Document
	attached     []attachment
}

// transcriptMaker makes a conversation's documents one after the other,
// each item again only when it shows differently.
type transcriptMaker struct {
	pictures *preview.ProsePictures
	made     map[conversation.ID]transcriptItem
	src      preview.Sources
	thumb    image.Point
	attached []attachment
}

type transcriptItem struct {
	item    conversation.Item
	open    bool
	section *uidoc.Section
}

func (m *transcriptMaker) document(ctx context.Context, c conversation.Conversation, open func(conversation.ID) bool) *uidoc.Document {
	made := make(map[conversation.ID]transcriptItem, len(c.Items))
	sections := make([]*uidoc.Section, len(c.Items))
	for i, it := range c.Items {
		now := transcriptItem{item: it, open: open(it.ID)}
		if was, ok := m.made[it.ID]; ok && was.open == now.open && reflect.DeepEqual(was.item, now.item) {
			now = was
		} else {
			spec := itemSection(it, now.open)
			spec.Tight = i > 0 && isCall(it) && isCall(c.Items[i-1])
			m.pictures.Resolve(ctx, spec.Blocks)
			now.section = uidoc.NewSection(spec)
		}
		made[it.ID], sections[i] = now, now.section
	}
	m.made = made
	return uidoc.Compose(sections)
}

func isCall(it conversation.Item) bool {
	_, ok := it.Body.(conversation.ToolCall)
	return ok
}

// itemSection is it as a section, a tool call with its arguments and
// result when open.
func itemSection(it conversation.Item, open bool) uidoc.SectionSpec {
	spec := uidoc.SectionSpec{Name: it.ID.String()}
	switch b := it.Body.(type) {
	case conversation.Asked:
		spec.Kind, spec.Hug, spec.Blocks = "asked", true, slices.Concat(pictureBlocks(b.Pictures), askedBlocks(b.Text))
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
		spec.Kind, spec.Blocks = "failed", []uidoc.Block{plain(b.Reason)}
	}
	if len(spec.Blocks) == 0 {
		spec.Blocks = []uidoc.Block{plain("")}
	}
	return spec
}

func plain(text string) uidoc.Paragraph { return uidoc.Paragraph{Text: uidoc.Inline{{Text: text}}} }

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
			blocks = append(blocks, plain(shelllocale.T(detail.title)), uidoc.Code{Text: detail.text, Language: detail.language})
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

// codeFence opens and closes a block of code in what is asked.
const codeFence = "```"

// askedBlocks is what the user typed as they typed it, but for code
// between fences.
func askedBlocks(text string) []uidoc.Block {
	var blocks []uidoc.Block
	var prose []string
	flush := func() {
		if t := strings.Trim(strings.Join(prose, "\n"), "\n"); t != "" {
			blocks = append(blocks, plain(t))
		}
		prose = prose[:0]
	}
	lines := strings.Split(text, "\n")
	for i := 0; i < len(lines); i++ {
		if language, ok := strings.CutPrefix(lines[i], codeFence); ok {
			rest := lines[i+1:]
			if end := slices.IndexFunc(rest, func(l string) bool { return strings.TrimSpace(l) == codeFence }); end >= 0 {
				flush()
				blocks = append(blocks, uidoc.Code{Text: strings.Join(rest[:end], "\n"), Language: strings.TrimSpace(language)})
				i += end + 1
				continue
			}
		}
		prose = append(prose, lines[i])
	}
	flush()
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
