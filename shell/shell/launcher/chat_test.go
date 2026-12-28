package launcher

import (
	"context"
	"image"
	"image/color"
	"image/png"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/shell/apptheme"
	"github.com/stubbedev/lys/desktop/shell/preview"
	"github.com/stubbedev/lys/lib/evdev"
	"github.com/stubbedev/lys/lib/render"
	engine "github.com/stubbedev/lys/shell/service/launcher"
	"github.com/stubbedev/lys/shell/service/launcher/conversation"
	"github.com/stubbedev/lys/shell/service/launcher/search"
	"github.com/stubbedev/lys/shell/service/launcheripc"
	uidoc "github.com/stubbedev/lys/ui/document"
	"github.com/stubbedev/lys/ui/widget"
)

// fakeChat is a chat a test writes. It records what is asked of it.
type fakeChat struct {
	mu       sync.Mutex
	shown    conversation.Conversation
	watchers map[int]func()
	watched  int
	did      []string
	pictures chatPictures
	numbered int
}

func (f *fakeChat) Conversation() conversation.Conversation {
	f.mu.Lock()
	defer f.mu.Unlock()
	c := f.shown
	c.Items = slices.Clone(c.Items)
	return c
}

func (f *fakeChat) Watch(changed func()) (stop func()) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.watchers == nil {
		f.watchers = map[int]func(){}
	}
	f.watched++
	id := f.watched
	f.watchers[id] = changed
	return func() {
		f.mu.Lock()
		defer f.mu.Unlock()
		delete(f.watchers, id)
	}
}

func (f *fakeChat) change(do func(*conversation.Conversation)) {
	f.mu.Lock()
	do(&f.shown)
	watchers := make([]func(), 0, len(f.watchers))
	for _, w := range f.watchers {
		watchers = append(watchers, w)
	}
	f.mu.Unlock()
	for _, w := range watchers {
		w()
	}
}

func (f *fakeChat) record(what string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.did = append(f.did, what)
}

func (f *fakeChat) recorded() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.did)
}

func describe(t conversation.Target) string {
	if t.Part != nil {
		return "part " + t.Part.Copied()
	}
	return "item " + t.Item.String()
}

func (f *fakeChat) Offer(t conversation.Target) search.Offer {
	act := func(title string) search.Action {
		return search.Action{Title: title, Run: func(context.Context) search.Outcome {
			f.record(title + " " + describe(t))
			return search.LeaveActions{}
		}}
	}
	return search.Offer{Title: "Chat", Actions: []search.Action{act("first"), act("second")}}
}

func (f *fakeChat) Attach(ctx context.Context, from []search.PictureSource) search.Outcome {
	for _, source := range from {
		data, err := f.pictures.Read(ctx, source)
		if err != nil {
			return search.Failed{Summary: "unreadable", Err: err}
		}
		f.change(func(c *conversation.Conversation) {
			f.numbered++
			c.Attached = append(slices.Clone(c.Attached), conversation.Attachment{ID: f.numbered, Data: data})
		})
	}
	return search.Stay{}
}

func (f *fakeChat) Detach(id int) {
	f.change(func(c *conversation.Conversation) {
		c.Attached = slices.DeleteFunc(slices.Clone(c.Attached), func(a conversation.Attachment) bool { return a.ID == id })
	})
}

func (f *fakeChat) ChoosePicture() search.Outcome {
	f.record("choose picture")
	return search.Stay{}
}

func (f *fakeChat) EndEdit() {
	f.record("end edit")
	f.change(func(c *conversation.Conversation) { c.Editing = conversation.ID{} })
}

func (f *fakeChat) Stop() { f.record("stop") }

func (f *fakeChat) level() *search.Level {
	return &search.Level{Title: "AI Chat", Placeholder: "Ask a follow-up…", Chat: f, Submit: func(_ context.Context, text string) search.Outcome {
		f.record("send " + text)
		return search.SetQuery{}
	}}
}

type chatHarness struct {
	*panelHarness
	p    *panel
	chat *fakeChat
	data []byte
}

func item(message int, body conversation.Body) conversation.Item {
	return conversation.Item{ID: conversation.ID{Message: message}, Body: body}
}

func openChat(t *testing.T, items ...conversation.Item) *chatHarness {
	t.Helper()
	useBundledIcons(t)
	h := &chatHarness{panelHarness: newPanelHarness(t), data: make([]byte, render.Stride(renderW)*renderH)}
	h.s.d.Sheet = apptheme.New(h.cfg).Sheet
	h.chat = &fakeChat{shown: conversation.Conversation{Title: "Sorting", Provider: "Claude · opus", Context: conversation.Context{Used: 420, Budget: 8192}, Items: items}}
	h.chat.pictures = chatPictures{src: h.s.previewSources()}
	sess, _ := launcheripc.NewSession(1, searchOptions(), false, nil)
	h.s.showPanel(sess, h.cfg, h.s.searchRoot(h.cfg), search.Push{Level: h.chat.level()})
	h.p = h.s.panel
	h.until("the chat", func() bool {
		return h.p.frame.Chat != nil && len(h.dialog().transcript.shown.Items) == len(items) && h.dialog().transcript.shown.Provider != ""
	})
	h.paint()
	return h
}

func (h *chatHarness) dialog() *chatDialog { return h.p.v.chat }

func (h *chatHarness) paint() { paintPanel(h.p, h.data) }

func (h *chatHarness) press(keys ...string) {
	for _, k := range keys {
		h.key(k)
		h.paint()
	}
}

func (h *chatHarness) marked() string {
	m := h.dialog().mark
	if m.Section == "" {
		return ""
	}
	if m.Part == uidoc.WholeSection {
		return m.Section
	}
	return m.Section + "#" + string(rune('0'+m.Part))
}

func (h *chatHarness) did(want ...string) {
	h.t.Helper()
	h.until("the chat to do "+strings.Join(want, ", "), func() bool { return slices.Equal(h.chat.recorded(), want) })
}

func testPicture(t *testing.T) string {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, 480, 270))
	for y := range 270 {
		for x := range 480 {
			img.SetNRGBA(x, y, color.NRGBA{R: uint8(x / 2), G: uint8(y / 2), B: 180, A: 255})
		}
	}
	path := filepath.Join(t.TempDir(), "plot.png")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
	return path
}

const sortAnswer = "Use `slices.SortFunc`, which takes a **comparison**:\n\n```go\nslices.SortFunc(people, func(a, b Person) int {\n\treturn cmp.Compare(a.Age, b.Age)\n})\n```\n\n- It is *not* stable\n- See [the docs](https://pkg.go.dev/slices)\n"

func fullChat(t *testing.T) []conversation.Item {
	return []conversation.Item{
		item(1, conversation.Asked{Text: "How do I sort people by age in Go?"}),
		{ID: conversation.ID{Message: 2, Call: 1}, Body: conversation.ToolCall{Name: "file_search", Arguments: `{"query": "sort"}`, Result: "main.go", State: conversation.CallSucceeded}},
		{ID: conversation.ID{Message: 2, Call: 2}, Body: conversation.ToolCall{Name: "file_read", State: conversation.CallFailed, Result: "denied"}},
		item(3, conversation.Answered{Text: sortAnswer}),
		item(4, conversation.Asked{Text: "Plot it\n```sh\nplot ages\n```"}),
		item(5, conversation.Answered{Text: "Here it is:\n\n![ages](" + testPicture(t) + ")\n"}),
		item(6, conversation.Failed{Reason: "The request timed out"}),
	}
}

func TestChatRenders(t *testing.T) {
	h := openChat(t, fullChat(t)...)
	h.paint()
	savePanel(t, h.data, "chat-1-end")
	if h.dialog().field.Bounds().Empty() || h.dialog().transcript.view.Widget().(*widget.Scroll).Bounds().Empty() {
		t.Fatal("the chat shows no field or no transcript")
	}
	h.press("Up", "Up")
	savePanel(t, h.data, "chat-2-picture")
	h.press("Up", "Up")
	savePanel(t, h.data, "chat-3-answer")
	h.press("Tab")
	savePanel(t, h.data, "chat-4-code")
	h.press("Up", "Up", "Return")
	h.until("the call opened", func() bool { return len(h.dialog().transcript.view.Document().Parts("2.1")) == 2 })
	h.paint()
	savePanel(t, h.data, "chat-5-call")
	h.press("Escape")
	h.dialog().field.SetText("one\ntwo\nthree")
	h.chat.change(func(c *conversation.Conversation) {
		c.Answering, c.Editing = true, conversation.ID{Message: 4}
		c.Items = append(c.Items, item(7, conversation.Answered{State: conversation.Growing}))
	})
	h.until("the growing answer", func() bool { return len(h.dialog().transcript.shown.Items) == 8 })
	h.dialog().transcript.view.End()
	h.paint()
	savePanel(t, h.data, "chat-6-growing")
}

func TestAnEmptyChatInvitesAQuestion(t *testing.T) {
	h := openChat(t)
	savePanel(t, h.data, "chat-0-empty")
	if !h.dialog().empty.Visible() {
		t.Error("an empty chat shows nothing")
	}
	h.press("Up", "Tab")
	if h.marked() != "" {
		t.Errorf("%q is selected in an empty chat", h.marked())
	}
}

func TestTheKeyboardWalksTheMessages(t *testing.T) {
	h := openChat(t, fullChat(t)...)
	for i, step := range []struct{ key, want string }{
		{"Down", ""},
		{"Up", "6.0"},
		{"Up", "5.0"},
		{"Up", "4.0"},
		{"Up", "3.0"},
		{"Up", "2.2"},
		{"Up", "2.1"},
		{"Up", "1.0"},
		{"Up", "1.0"},
		{"Down", "2.1"},
		{"End", "6.0"},
		{"Home", "1.0"},
		{"Tab", "3.0#0"},
		{"Tab", "3.0#1"},
		{"Tab", "4.0#0"},
		{"Tab", "5.0#0"},
		{"Tab", "5.0#0"},
		{"Shift+Tab", "4.0#0"},
		{"Escape", ""},
		{"Tab", "5.0#0"},
		{"Up", "4.0"},
		{"Escape", ""},
		{"Shift+Tab", "5.0#0"},
		{"Down", "6.0"},
		{"Down", ""},
	} {
		h.press(step.key)
		if got := h.marked(); got != step.want {
			t.Fatalf("step %d, %s selects %q, want %q", i, step.key, got, step.want)
		}
	}
	h.did()
}

func TestATallMessageScrollsBeforeTheNextIsSelected(t *testing.T) {
	tall := strings.Repeat("a line of the answer\n\n", 60)
	h := openChat(t, item(1, conversation.Asked{Text: "go"}), item(2, conversation.Answered{Text: tall}), item(3, conversation.Asked{Text: "more"}))
	h.press("Up", "Up")
	if at, _ := h.dialog().transcript.view.Span("2.0"); at.Top < 0 || at.Bottom <= at.View {
		t.Fatalf("a tall answer selected stands at %+v, want its start", at)
	}
	scrolled := 0
	for h.marked() == "2.0" {
		h.press("Down")
		if scrolled++; scrolled > 100 {
			t.Fatal("Down never leaves the answer")
		}
	}
	if scrolled < 5 || h.marked() != "3.0" {
		t.Errorf("%d presses of Down went through the answer to %q", scrolled, h.marked())
	}
}

func TestEnterSendsOrActsOnWhatIsSelected(t *testing.T) {
	h := openChat(t, fullChat(t)...)
	h.dialog().field.SetText("and by name?")
	h.press("Return")
	h.did("send and by name?")
	h.until("an empty field", func() bool { return h.dialog().field.Text() == "" })
	h.press("Up", "Up", "Return")
	h.did("send and by name?", "first item 5.0")
	h.press("Control+Return")
	h.did("send and by name?", "first item 5.0", "second item 5.0")
	h.press("Escape", "Shift+Tab", "Shift+Tab", "Return")
	h.did("send and by name?", "first item 5.0", "second item 5.0", "first part plot ages")
}

func TestTypingGoesBackToTheField(t *testing.T) {
	h := openChat(t, fullChat(t)...)
	h.press("Up")
	h.dialog().field.InsertRune('x')
	if h.marked() != "" || h.dialog().field.Text() != "x" {
		t.Errorf("typing leaves %q selected and %q in the field", h.marked(), h.dialog().field.Text())
	}
	h.press("Shift+Return")
	if got := h.dialog().field.Text(); got != "x\n" {
		t.Errorf("Shift+Enter makes the field %q", got)
	}
	if h.key("Up") {
		t.Error("Up on the field's second line is taken from it")
	}
	h.dialog().field.SetCursor(0, 0)
	h.press("Up")
	if h.marked() != "6.0" {
		t.Errorf("Up on the first line selects %q", h.marked())
	}
	if h.key("a") || h.marked() != "" {
		t.Error("a letter does not go back to the field")
	}
}

func TestCopyStaysInTheChat(t *testing.T) {
	h := openChat(t, fullChat(t)...)
	var copied []string
	h.s.d.Copy = func(text string) error {
		copied = append(copied, text)
		return nil
	}
	if h.key("Control+c") {
		t.Error("Ctrl+C with nothing selected is taken from the field")
	}
	h.press("Up", "Control+c", "Escape", "Tab", "Up", "Up", "Tab", "Control+c")
	if want := []string{"The request timed out", "slices.SortFunc(people, func(a, b Person) int {\n\treturn cmp.Compare(a.Age, b.Age)\n})\n"}; !slices.Equal(copied, want) {
		t.Errorf("copied %q, want %q", copied, want)
	}
	if h.p.v.Notice.Text() != shelllocale.T("launcher-ai-copied") {
		t.Errorf("the footer says %q", h.p.v.Notice.Text())
	}
	h.timers[len(h.timers)-1].fn()
	if h.p.v.Notice.Text() != "" || h.p.closing {
		t.Error("the footer goes on saying so, or the panel closed")
	}
}

func TestEscapeEndsAnEditBeforeItLeaves(t *testing.T) {
	h := openChat(t, fullChat(t)...)
	h.chat.change(func(c *conversation.Conversation) { c.Editing = conversation.ID{Message: 4} })
	h.until("the edit", func() bool { return h.dialog().editing.Visible() })
	h.dialog().field.SetText("changed")
	h.press("Escape")
	h.did("end edit")
	h.until("the edit over", func() bool { return !h.dialog().editing.Visible() })
	if h.dialog().field.Text() != "" {
		t.Errorf("the edit leaves %q in the field", h.dialog().field.Text())
	}
	h.press("Escape")
	h.until("the root", func() bool { return h.p.depth == 0 })
	if h.dialog().box.Visible() || !h.p.v.Input.Visible() || h.p.win.(*fakeWindow).focused() != widget.Widget(h.p.v.Entry) {
		t.Error("the search is not back with the keyboard")
	}
	h.until("the chat let go of", func() bool {
		h.chat.mu.Lock()
		defer h.chat.mu.Unlock()
		return len(h.chat.watchers) == 0
	})
}

func TestTheDraftOutlivesTheActionsPanel(t *testing.T) {
	h := openChat(t, fullChat(t)...)
	if h.p.win.(*fakeWindow).focused() != widget.Widget(h.dialog().field) {
		t.Fatal("the chat's field has not the keyboard")
	}
	h.dialog().field.SetText("a draft")
	h.press("Up", "Control+k")
	h.until("the actions", func() bool {
		return h.p.frame.Chat == nil && slices.Equal(h.p.rowTitles(), []string{"first", "second"})
	})
	if h.dialog().box.Visible() {
		t.Error("the chat shows over its actions")
	}
	h.press("Escape")
	h.until("the chat", func() bool { return h.p.frame.Chat != nil })
	if h.dialog().field.Text() != "a draft" || h.marked() != "6.0" {
		t.Errorf("back in the chat the field holds %q, with %q selected", h.dialog().field.Text(), h.marked())
	}
}

func TestAGrowingAnswerIsFollowedOnlyFromTheEnd(t *testing.T) {
	h := openChat(t, item(1, conversation.Asked{Text: "go"}))
	grow := func(lines int) conversation.Item {
		return item(2, conversation.Answered{Text: strings.Repeat("a line\n\n", lines), State: conversation.Growing})
	}
	h.chat.change(func(c *conversation.Conversation) { c.Answering, c.Items = true, append(c.Items, grow(0)) })
	show := func(lines int) {
		h.chat.change(func(c *conversation.Conversation) { c.Items[1] = grow(lines) })
		h.until("the answer", func() bool { it, _ := h.dialog().transcript.itemAt("2.0"); return it == grow(lines) })
		h.paint()
		h.paint()
	}
	for _, lines := range []int{5, 20, 40, 41} {
		show(lines)
		if at, _ := h.dialog().transcript.view.Span("2.0"); at.Bottom > at.View {
			t.Errorf("with %d lines the end lies %d below the view", lines, at.Bottom-at.View)
		}
	}
	h.press("Page_Up", "Page_Up")
	before, _ := h.dialog().transcript.view.Span("2.0")
	show(60)
	if after, _ := h.dialog().transcript.view.Span("2.0"); after.Top != before.Top {
		t.Errorf("reading back, the answer moved from %d to %d as it grew", before.Top, after.Top)
	}
	if !h.dialog().spinner.Spinning() {
		t.Error("nothing says an answer is under way")
	}
	h.press("Control+period")
	h.dialog().send.OnClick()
	h.did("stop", "stop")
}

func TestAToolCallOpensToWhatItSaid(t *testing.T) {
	h := openChat(t, fullChat(t)...)
	parts := func() int { return len(h.dialog().transcript.view.Document().Parts("2.1")) }
	h.dialog().clicked(uidoc.Mark{Section: "2.1", Part: uidoc.WholeSection})
	h.until("the arguments and the result", func() bool { return parts() == 2 })
	h.press("Return")
	h.until("the call closed", func() bool { return parts() == 0 })
	h.did()
}

func TestAPictureShowsInTheChat(t *testing.T) {
	h := openChat(t, fullChat(t)...)
	h.press("Shift+Tab")
	picture, ok := h.dialog().target().Part.(conversation.Picture)
	if !ok || !filepath.IsAbs(picture.Address) {
		t.Fatalf("the last part is %#v, want the picture", h.dialog().target().Part)
	}
	if shown, ok := h.dialog().lookable(); !ok || shown.Path != picture.Address {
		t.Errorf("Quick Look shows %+v", shown)
	}
	h.press("Escape")
	if _, ok := h.dialog().lookable(); ok || h.key("space") {
		t.Error("Space in the field is taken from it")
	}
}

func TestAPictureOnTheNetworkIsALink(t *testing.T) {
	h := openChat(t, item(1, conversation.Answered{Text: "![a cat](https://x.org/cat.png)\n"}))
	h.press("Tab")
	if got := h.dialog().target().Part; got != nil && got != (conversation.Link{Address: "https://x.org/cat.png"}) {
		t.Errorf("a picture on the network is %#v", got)
	}
	h.press("Escape")
	h.did()
}

func TestAskedTextIsAsTypedButForFencedCode(t *testing.T) {
	text := func(s string) uidoc.Block { return uidoc.Paragraph{Text: uidoc.Inline{{Text: s}}} }
	for _, c := range []struct {
		name, text string
		want       []uidoc.Block
	}{
		{"markup stays", "a *b* # c\n- d", []uidoc.Block{text("a *b* # c\n- d")}},
		{"a fence", "see\n```go\na := 1\n\nb\n```\nok", []uidoc.Block{text("see"), uidoc.Code{Text: "a := 1\n\nb", Language: "go"}, text("ok")}},
		{"an open fence", "see\n```go\na", []uidoc.Block{text("see\n```go\na")}},
		{"nothing", "", nil},
	} {
		if got := askedBlocks(c.text); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: %#v, want %#v", c.name, got, c.want)
		}
	}
}

func TestOnlyAnItemThatChangedIsMadeAgain(t *testing.T) {
	maker := transcriptMaker{pictures: preview.NewProsePictures(preview.Sources{}, "", image.Pt(1, 1))}
	closed := func(conversation.ID) bool { return false }
	c := conversation.Conversation{Items: []conversation.Item{item(1, conversation.Asked{Text: "a"}), item(2, conversation.Answered{Text: "b"})}}
	maker.document(t.Context(), c, closed)
	first := maps.Clone(maker.made)
	c.Items = append(slices.Clone(c.Items[:1]), item(2, conversation.Answered{Text: "b c"}))
	maker.document(t.Context(), c, closed)
	asked, answered := conversation.ID{Message: 1}, conversation.ID{Message: 2}
	if maker.made[asked].section != first[asked].section || maker.made[answered].section == first[answered].section {
		t.Error("the message that stayed was made again, or the one that grew was not")
	}
}

func TestAStoredChatShowsInThePreviewPane(t *testing.T) {
	h := newPanelHarness(t)
	h.s.d.Sheet = apptheme.New(h.cfg).Sheet
	p, _ := h.openPanel()
	h.typed(p, "alpha")
	h.waitTitles(p, "Alpha Docs", "Alpha Issues", webRow("alpha"))
	pane := p.v.pane
	chat := func() conversation.Conversation {
		return conversation.Conversation{Provider: "Claude", Items: fullChat(t)}
	}
	p.preview.fetch(t.Context(), pane, engine.Preview{Chat: chat}, func(engine.PreviewContent, error) { t.Error("a chat is content") })
	h.until("the chat", func() bool { return len(pane.chat.shown.Items) > 0 })
	p.v.setHasPreview(true, p)
	p.v.retarget(p)
	data := make([]byte, render.Stride(renderW)*renderH)
	paintPanel(p, data)
	savePanel(t, data, "chat-7-stored")
	if pane.chat.view.Scroll().Bounds().Empty() {
		t.Error("the pane shows no chat")
	}
	pane.show(nil, engine.PreviewContent{Text: "text"}, nil)
	if pane.chat.view.Scroll().Visible() || pane.chat.following != nil {
		t.Error("the chat stays beside the next row's text")
	}
}

func TestTheMouseSelectsAndOpensActionsWithTheFieldFocused(t *testing.T) {
	h := openChat(t, fullChat(t)...)
	h.press("Control+Home")
	h.paint()
	router := h.p.win.(*fakeWindow).router
	press := func(section string, button uint32) {
		t.Helper()
		at, ok := h.dialog().transcript.view.Span(section)
		if !ok || at.Top < 0 || at.Bottom > at.View {
			t.Fatalf("section %s stands at %+v", section, at)
		}
		b := h.dialog().transcript.view.Scroll().Bounds()
		p := widget.Point{X: b.X + b.W - 30, Y: b.Y + at.Bottom - 4}
		router.Move(p)
		router.Press(button, p, 0, widget.NoInputTime)
		router.Release(button, p, widget.NoInputTime)
	}
	press("3.0", evdev.BTNLeft)
	if h.marked() != "3.0" {
		t.Errorf("a click on the answer selects %q", h.marked())
	}
	press("3.0", evdev.BTNLeft)
	if h.marked() != "" {
		t.Errorf("a second click leaves %q selected", h.marked())
	}
	if router.Focused() != widget.Widget(h.dialog().field) {
		t.Error("a click took the keyboard from the field")
	}
	press("1.0", evdev.BTNRight)
	h.until("the actions", func() bool { return h.p.frame.Chat == nil })
	if h.marked() != "1.0" {
		t.Errorf("the actions are for %q", h.marked())
	}
}

// The first message of a chat stands clear of the line under the header.
func TestTheFirstMessageStandsClearOfTheHeader(t *testing.T) {
	h := openChat(t, fullChat(t)...)
	h.press("Control+Home")
	h.paint()
	c := h.dialog()
	if gap := c.transcript.view.Scroll().Bounds().Y - c.page.Bounds().Y; gap != c.px(chatPad) {
		t.Errorf("the first message starts %dpx under the header, want %d", gap, c.px(chatPad))
	}
}
