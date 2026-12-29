package launcher

import (
	"math"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/shell/attach"
	"github.com/stubbedev/lys/desktop/shell/launcherview"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/shell/service/launcher/conversation"
	"github.com/stubbedev/lys/shell/service/launcher/search"
	uidoc "github.com/stubbedev/lys/ui/document"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

// The chat's measures, in logical pixels at scale 1.
const (
	chatHeight      = 640
	chatHeaderH     = 52
	chatIconPx      = 18
	chatFieldH      = 160
	chatStepPx      = 120
	chatPad         = 12
	chatButtonPad   = 8
	chatButtonRound = 10
)

// chatDialog is a chat level: its title and what answers it, the
// transcript, and the field the next message is written in. The keyboard
// focus stays in the field; the transcript shows what is selected.
type chatDialog struct {
	box        *attach.Target
	icon       *widget.Icon
	spinner    *widget.Spinner
	title      *widget.Label
	provider   *widget.Label
	context    *widget.Label
	transcript *chatTranscript
	page       *transcriptBox
	empty      *widget.Box
	emptyText  *widget.Label
	editing    *widget.Box
	thumbs     *widget.FlowBox
	tray       *widget.Box
	field      *attach.Field
	attach     *widget.Button
	send       *widget.Button
	sendIcon   *widget.Icon
	stopIcon   *widget.Icon
	step       int
	px         func(int) int
	attached   []attachment

	// chat is the conversation the dialog shows, nil for none, and depth
	// the depth of its level.
	chat  search.Chat
	depth int
	mark  uidoc.Mark
	// p is the panel the dialog acts for.
	p func() *panel
}

func newChatDialog(d Deps, px func(int) int, spawn func(func()), p func() *panel, changed func(string)) *chatDialog {
	c := &chatDialog{p: p, px: px, step: px(chatStepPx)}
	label := func(size float64, classes ...string) *widget.Label {
		l := widget.NewLabel(widget.TextFace{Font: d.Font, Px: size}, "", 0)
		l.AddClass(classes...)
		return l
	}
	body, small := launcherview.FontPx(), launcherview.SmallPx()

	header := widget.NewBox(widget.Row, px(10), 0)
	header.AddClass("launcher-chat-header")
	header.SetSizeRequest(0, px(chatHeaderH))
	header.SetPadding(render.Insets{Left: px(18), Right: px(18)})
	c.icon = widget.NewThemeIcon(symbolic.MessageCircle, px(chatIconPx))
	c.icon.AddClass("launcher-chat-icon")
	c.spinner = widget.NewSpinner(px(chatIconPx))
	header.AppendAligned(c.icon, false, widget.AlignCenter)
	header.AppendAligned(c.spinner, false, widget.AlignCenter)
	c.title = label(body, "launcher-chat-title")
	c.title.SetEllipsize(widget.EllipsizeEnd)
	header.AppendAligned(c.title, false, widget.AlignCenter)
	c.provider = label(small, css.DimLabel)
	c.provider.SetEllipsize(widget.EllipsizeEnd)
	header.AppendAligned(c.provider, true, widget.AlignCenter)
	c.context = label(small, "launcher-chat-context", css.DimLabel)
	header.AppendAligned(c.context, false, widget.AlignCenter)

	c.transcript = newTranscript(d, px, spawn, func(code string) { c.copied(code) })
	c.transcript.changed = c.refresh
	c.transcript.View.OnSectionClick(c.clicked)
	c.transcript.View.OnLinkClick(func(destination string) {
		c.act(conversation.Target{Part: conversation.Link{Address: destination}}, 0)
	})
	c.page = &transcriptBox{Box: widget.NewBox(widget.Column, 0, 0), menu: c.menuAt}
	c.page.SetPadding(render.Insets{Top: px(chatPad), Left: px(chatPad), Right: px(chatPad)})
	c.page.Append(c.transcript.View.Widget(), true)

	c.empty = widget.NewBox(widget.Column, px(6), 0)
	c.empty.AddClass("launcher-chat-empty")
	c.empty.SetPadding(render.Insets{Top: px(96), Left: px(48), Right: px(48)})
	glyph := widget.NewThemeIcon(symbolic.MessageCircle, px(40))
	glyph.AddClass(css.DimLabel)
	c.empty.AppendAligned(glyph, false, widget.AlignCenter)
	emptyTitle := label(math.Round(body*1.25), "launcher-chat-title")
	emptyTitle.SetText(shelllocale.T("launcher-ai-empty-title"))
	c.empty.AppendAligned(emptyTitle, false, widget.AlignCenter)
	c.emptyText = label(body, css.DimLabel)
	c.emptyText.SetWrap(true)
	c.emptyText.SetAlignment(render.AlignCenter)
	c.empty.Append(c.emptyText, false)

	c.editing = widget.NewBox(widget.Row, px(8), 0)
	c.editing.AddClass("launcher-chat-editing")
	c.editing.SetPadding(render.Insets{Left: px(20), Right: px(20), Top: px(4)})
	c.editing.AppendAligned(widget.NewThemeIcon(symbolic.Pencil, px(14)), false, widget.AlignCenter)
	editingText := label(small)
	editingText.SetText(shelllocale.T("launcher-ai-editing"))
	c.editing.AppendAligned(editingText, true, widget.AlignCenter)

	c.thumbs = widget.NewWrapBox(px(8), px(8), widget.JustifyStart)
	c.tray = widget.NewBox(widget.Column, 0, 0)
	c.tray.SetPadding(render.Insets{Left: px(chatPad), Right: px(chatPad), Top: px(8)})
	c.tray.Append(c.thumbs, false)
	c.tray.SetVisible(false)

	composer := widget.NewBox(widget.Row, px(8), 0)
	composer.AddClass("launcher-chat-composer")
	composer.SetMargin(render.Insets{Left: px(chatPad), Right: px(chatPad), Top: px(8), Bottom: px(chatPad)})
	composer.SetPadding(render.Insets{Left: px(6), Right: px(6), Top: px(6), Bottom: px(6)})
	c.attach = widget.NewButton(widget.NewThemeIcon(symbolic.Paperclip, px(chatIconPx)), px(chatButtonPad), px(chatButtonRound))
	c.attach.AddClass("launcher-chat-attach", css.Flat)
	c.attach.SetFocusOnClick(false)
	c.attach.SetTooltip(shelllocale.T("launcher-ai-attach"))
	c.attach.SetAccessibleName(shelllocale.T("launcher-ai-attach"))
	c.attach.OnClick = c.choosePicture
	composer.AppendAligned(c.attach, false, widget.AlignEnd)
	c.field = &attach.Field{TextArea: widget.NewTextArea(widget.TextFace{Font: d.Font, Px: body}, widget.Current().Text), Take: c.attachPictures}
	c.field.AddClass("launcher-chat-field")
	c.field.SetWrap(true)
	c.field.OnChanged = func() {
		c.choose(uidoc.Mark{})
		changed(c.field.Text())
	}
	scroll := widget.NewScroll(c.field)
	scroll.VerticalOnly = true
	scroll.SetMaxContentHeight(px(chatFieldH))
	composer.AppendAligned(scroll, true, widget.AlignCenter)
	c.sendIcon = widget.NewThemeIcon(symbolic.ArrowUp, px(chatIconPx))
	c.stopIcon = widget.NewThemeIcon(symbolic.Square, px(chatIconPx))
	icons := widget.NewBox(widget.Row, 0, 0)
	icons.Append(c.sendIcon, false)
	icons.Append(c.stopIcon, false)
	c.send = widget.NewButton(icons, px(chatButtonPad), px(chatButtonRound))
	c.send.AddClass("launcher-chat-send")
	c.send.SetFocusOnClick(false)
	c.send.OnClick = c.sendOrStop
	composer.AppendAligned(c.send, false, widget.AlignEnd)

	separator := widget.NewBox(widget.Column, 0, 0)
	separator.AddClass("launcher-search-separator")
	separator.SetSizeRequest(0, 1)

	c.box = &attach.Target{Box: widget.NewBox(widget.Column, 0, 0), Take: c.attachPictures, Over: func(on bool) { composer.SetClass("drop", on) }}
	c.box.AddClass("launcher-chat-dialog")
	c.box.Append(header, false)
	c.box.Append(separator, false)
	c.box.Append(c.page, true)
	c.box.Append(c.empty, true)
	c.box.Append(c.editing, false)
	c.box.Append(c.tray, false)
	c.box.Append(composer, false)
	c.box.SetVisible(false)
	c.refresh()
	return c
}

// open shows chat, the level depth deep.
func (c *chatDialog) open(chat search.Chat, depth int) {
	if chat == c.chat {
		return
	}
	p := c.p()
	c.close()
	c.chat, c.depth = chat, depth
	c.transcript.follow(p.ctx, p.s.previewSources(), chat.Conversation, chat.Watch)
}

// close lets go of the chat shown.
func (c *chatDialog) close() {
	c.chat, c.mark = nil, uidoc.Mark{}
	c.transcript.leave()
	c.setText("")
	c.refresh()
}

// setText puts text in the field, the caret after it, unless it is there
// already.
func (c *chatDialog) setText(text string) {
	if text == c.field.Text() {
		return
	}
	typed := c.field.OnChanged
	c.field.OnChanged = nil
	c.field.SetText(text)
	c.field.OnChanged = typed
	c.field.SetCursor(math.MaxInt32, math.MaxInt32)
	c.choose(uidoc.Mark{})
}

// refresh shows what the conversation says about itself.
func (c *chatDialog) refresh() {
	shown := c.transcript.shown
	c.title.SetText(shown.Title)
	c.showAttached(c.transcript.attached)
	c.provider.SetText(shown.Provider)
	c.spinner.SetSpinning(shown.Answering)
	c.spinner.SetVisible(shown.Answering)
	c.icon.SetVisible(!shown.Answering)
	c.sendIcon.SetVisible(!shown.Answering)
	c.stopIcon.SetVisible(shown.Answering)
	does := "launcher-action-send"
	if shown.Answering {
		does = "launcher-action-stop"
	}
	c.send.SetAccessibleName(shelllocale.T(does))
	c.send.SetTooltip(shelllocale.T(does))
	c.context.SetText(contextWords(shown.Context))
	c.context.SetClass("exceeded", shown.Context.Exceeded())
	c.editing.SetVisible(shown.Editing != (conversation.ID{}))
	c.emptyText.SetText(shelllocale.T("launcher-ai-empty-text", i18n.Str("provider", shown.Provider)))
	loaded := c.transcript.Follows() && shown.Provider != ""
	c.empty.SetVisible(loaded && len(shown.Items) == 0)
	c.page.SetVisible(!c.empty.Visible())
	if _, ok := c.transcript.itemAt(c.mark.Section); c.mark.Section != "" && !ok {
		c.choose(uidoc.Mark{})
	}
	if p := c.p(); p != nil && p.frame.Chat != nil {
		p.v.setFooter(p)
	}
}

func contextWords(c conversation.Context) string {
	if c.Used == 0 {
		return ""
	}
	key := "launcher-ai-context"
	if c.Exceeded() {
		key = "launcher-ai-context-exceeded"
	}
	words := shelllocale.T(key, i18n.Int("used", int64(c.Used)), i18n.Int("budget", int64(c.Budget)))
	if c.Trimmed > 0 {
		words += " · " + shelllocale.T("launcher-ai-context-summarized", i18n.Int("count", int64(c.Trimmed)))
	}
	return words
}
