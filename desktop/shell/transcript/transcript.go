// Package transcript shows a conversation as it goes on: each of its messages
// a section of a document, which is made off the UI loop.
package transcript

import (
	"context"
	"image"
	"reflect"
	"slices"
	"strings"

	"github.com/stubbedev/lys/desktop/feed"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/shell/preview"
	uidoc "github.com/stubbedev/lys/ui/document"
	"github.com/stubbedev/lys/ui/widget"
)

const (
	// pictureH is the tallest a picture in a message shows, in logical pixels
	// at scale 1.
	pictureH = 320
	// PictureHeld is how many times its shown size a picture is held at most,
	// for a dense output.
	PictureHeld = 2
)

// Item is one message, or a piece of one.
type Item struct {
	// Name tells it from the others, the same as it grows.
	Name string
	// Of is all that it shows: Section makes it again only once Of is not
	// deeply equal to what it was.
	Of      any
	Section func() uidoc.SectionSpec
}

// Config is what a Transcript is made of.
type Config struct {
	Text widget.TextFace
	// Class is that of the view's widgets.
	Class string
	Px    func(int) int
	// Home is what ~ in the address of a picture is.
	Home string
	// Spawn runs what follows a conversation until it is left, and Invoke what
	// changes the view on the UI loop.
	Spawn, Invoke func(func())
	// Copy takes the code of a block whose button, named CopyName, is
	// pressed.
	Copy     func(code string)
	CopyName string
}

// Transcript follows a conversation, whose state at a time is a T.
type Transcript[T any] struct {
	View *uidoc.View
	cfg  Config
	fit  image.Point

	following *following
}

type following struct {
	stop context.CancelFunc
	wake chan struct{}
}

// New is a transcript that shows nothing.
func New[T any](cfg Config) *Transcript[T] {
	t := &Transcript[T]{View: preview.NewDocumentView(cfg.Text, cfg.Class), cfg: cfg}
	h := cfg.Px(pictureH)
	t.fit = image.Pt(PictureHeld*3*h, PictureHeld*h)
	t.View.SetPictureLimit(h)
	t.View.SetCodeSpanGround()
	t.View.SetCodeBar(uidoc.CodeBar{Icon: symbolic.Copy, Name: cfg.CopyName, Run: cfg.Copy})
	return t
}

// Follow shows what now gives from its end, and again each time watch says
// that it changed, until ctx ends or Leave. Pictures load through src, and
// shown hears of what shows once it does.
func (t *Transcript[T]) Follow(ctx context.Context, src preview.Sources, now func(context.Context) (T, []Item), watch func(changed func()) (stop func()), shown func(T)) {
	t.Leave()
	ctx, stop := context.WithCancel(ctx)
	f := &following{stop: stop, wake: make(chan struct{}, 1)}
	t.following = f
	type made struct {
		of  T
		doc *uidoc.Document
	}
	newest := feed.NewLatest(t.cfg.Invoke, func(m made) {
		if ctx.Err() != nil {
			return
		}
		opens := t.View.Document() == nil
		t.View.Update(m.doc)
		if opens {
			t.View.End()
		}
		shown(m.of)
	})
	t.cfg.Spawn(func() {
		defer watch(f.nudge)()
		m := maker{pictures: preview.NewProsePictures(src, t.cfg.Home, t.fit)}
		for {
			of, items := now(ctx)
			newest.Give(made{of: of, doc: m.document(ctx, items)})
			select {
			case <-ctx.Done():
				return
			case <-f.wake:
			}
		}
	})
}

// Leave stops following, and shows nothing.
func (t *Transcript[T]) Leave() {
	if t.following == nil {
		return
	}
	t.following.stop()
	t.following = nil
	t.View.Mark(uidoc.Mark{})
	t.View.SetDocument(nil)
}

// Follows reports whether there is a conversation that it follows.
func (t *Transcript[T]) Follows() bool { return t.following != nil }

// Nudge has the conversation made and shown again.
func (t *Transcript[T]) Nudge() {
	if t.following != nil {
		t.following.nudge()
	}
}

func (f *following) nudge() {
	select {
	case f.wake <- struct{}{}:
	default:
	}
}

// maker makes a conversation's documents one after the other, each item again
// only when it shows differently.
type maker struct {
	pictures *preview.ProsePictures
	made     map[string]madeItem
}

type madeItem struct {
	of      any
	section *uidoc.Section
}

func (m *maker) document(ctx context.Context, items []Item) *uidoc.Document {
	made := make(map[string]madeItem, len(items))
	sections := make([]*uidoc.Section, len(items))
	for i, it := range items {
		was, ok := m.made[it.Name]
		if !ok || !reflect.DeepEqual(was.of, it.Of) {
			spec := it.Section()
			spec.Name = it.Name
			m.pictures.Resolve(ctx, spec.Blocks)
			was = madeItem{of: it.Of, section: uidoc.NewSection(spec)}
		}
		made[it.Name], sections[i] = was, was.section
	}
	m.made = made
	return uidoc.Compose(sections)
}

// Plain is text without any markup.
func Plain(text string) uidoc.Paragraph { return uidoc.Paragraph{Text: uidoc.Inline{{Text: text}}} }

// codeFence opens and closes a block of code in what is typed.
const codeFence = "```"

// Typed is what the user typed as they typed it, but for code between fences.
func Typed(text string) []uidoc.Block {
	var blocks []uidoc.Block
	var prose []string
	flush := func() {
		if t := strings.Trim(strings.Join(prose, "\n"), "\n"); t != "" {
			blocks = append(blocks, Plain(t))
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
