package launcher

import (
	"slices"

	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/shell/launcherview"
	"github.com/stubbedev/lys/desktop/shell/preview"
	"github.com/stubbedev/lys/lib/xkb"
	engine "github.com/stubbedev/lys/shell/service/launcher"
	"github.com/stubbedev/lys/shell/service/launcher/conversation"
	"github.com/stubbedev/lys/ui/app"
	uidoc "github.com/stubbedev/lys/ui/document"
	"github.com/stubbedev/lys/ui/widget"
)

// chatKeys is what each key does in a chat. One that reports false leaves
// its press to the field.
var chatKeys = func() map[app.Accel]func(*chatDialog) bool {
	always := func(do func(*chatDialog)) func(*chatDialog) bool {
		return func(c *chatDialog) bool {
			do(c)
			return true
		}
	}
	up := func(c *chatDialog) bool {
		if !c.chosen() && !c.field.OnFirstRow() {
			return false
		}
		c.move(-1)
		return true
	}
	down := func(c *chatDialog) bool {
		if !c.chosen() {
			return false
		}
		c.move(1)
		return true
	}
	whileChosen := func(do func(*chatDialog)) func(*chatDialog) bool {
		return func(c *chatDialog) bool {
			if !c.chosen() {
				return false
			}
			do(c)
			return true
		}
	}
	enter := always((*chatDialog).enter)
	out := map[app.Accel]func(*chatDialog) bool{}
	for spec, do := range map[string]func(*chatDialog) bool{
		"Up": up, "Control+p": up,
		"Down": down, "Control+n": down,
		"Tab":            always(func(c *chatDialog) { c.movePart(1) }),
		"Shift+Tab":      always(func(c *chatDialog) { c.movePart(-1) }),
		"Page_Up":        always(func(c *chatDialog) { c.transcript.view.PageUp() }),
		"Page_Down":      always(func(c *chatDialog) { c.transcript.view.PageDown() }),
		"Control+Home":   always(func(c *chatDialog) { c.transcript.view.Home() }),
		"Control+End":    always(func(c *chatDialog) { c.transcript.view.End() }),
		"Home":           whileChosen(func(c *chatDialog) { c.chooseItem(0) }),
		"End":            whileChosen(func(c *chatDialog) { c.chooseItem(len(c.transcript.shown.Items) - 1) }),
		"Return":         enter,
		"KP_Enter":       enter,
		"Control+Return": whileChosen(func(c *chatDialog) { c.act(c.target(), 1) }),
		"Shift+Return":   always(func(c *chatDialog) { c.field.Insert("\n") }),
		"Control+c":      (*chatDialog).copy,
		"Control+k":      always(func(c *chatDialog) { c.menu() }),
		"Control+period": always(func(c *chatDialog) { c.chat.Stop() }),
		"Control+o":      always((*chatDialog).choosePicture),
		"BackSpace":      (*chatDialog).detachLast,
		"space":          (*chatDialog).look,
		"Escape":         always((*chatDialog).escape),
	} {
		out[mustAccel(spec)] = do
	}
	for _, accel := range contextMenuKeys {
		out[accel] = always(func(c *chatDialog) { c.menu() })
	}
	return out
}()

// shiftHeld are the modifiers of a key pressed with Shift.
var shiftHeld = mustAccel("Shift+a").Mods

// key takes press, and reports false for one that is the field's.
func (c *chatDialog) key(press app.Accel) bool {
	if do, ok := chatKeys[press]; ok && do(c) {
		return true
	}
	if c.chosen() && (press.Mods == 0 || press.Mods == shiftHeld) && !xkb.KeysymIsModifier(press.Sym) {
		c.choose(uidoc.Mark{})
	}
	return false
}

// chosen reports a message, or a part of one, selected.
func (c *chatDialog) chosen() bool { return c.mark.Section != "" }

// choose selects what m marks, the zero Mark nothing.
func (c *chatDialog) choose(m uidoc.Mark) {
	c.mark = m
	c.transcript.view.Mark(m)
	if m.Section != "" {
		c.transcript.view.Reveal(m)
	}
	if p := c.p(); p != nil && p.frame.Chat != nil {
		p.v.setFooter(p)
	}
}

func (c *chatDialog) chooseItem(i int) {
	c.choose(uidoc.Mark{Section: c.transcript.shown.Items[i].ID.String(), Part: uidoc.WholeSection})
}

// move selects the message dir away, scrolling through a tall one first.
// Up from the field selects the last message, and down from the last
// message goes back to the field.
func (c *chatDialog) move(dir int) {
	n := len(c.transcript.shown.Items)
	if n == 0 {
		return
	}
	if !c.chosen() {
		c.chooseItem(n - 1)
		return
	}
	if c.scrollWithin(dir) {
		return
	}
	switch next := c.transcript.indexOf(c.mark.Section) + dir; {
	case next < 0:
	case next >= n:
		c.choose(uidoc.Mark{})
		c.transcript.view.End()
	default:
		c.chooseItem(next)
	}
}

// scrollWithin scrolls the selected message a step toward its end that
// lies past the view in dir, and reports whether there was one.
func (c *chatDialog) scrollWithin(dir int) bool {
	at, ok := c.transcript.view.Span(c.mark.Section)
	switch {
	case !ok:
		return false
	case dir > 0 && at.Bottom > at.View:
		return c.transcript.view.ScrollBy(min(c.step, at.Bottom-at.View))
	case dir < 0 && at.Top < 0:
		return c.transcript.view.ScrollBy(max(-c.step, at.Top))
	}
	return false
}

// movePart selects the code, picture or link dir away from what is
// selected; from the field, the last message's first with Tab and the
// last of all with Shift+Tab.
func (c *chatDialog) movePart(dir int) {
	parts := c.transcript.view.Document().PartMarks()
	if len(parts) == 0 {
		return
	}
	last := parts[len(parts)-1]
	if !c.chosen() {
		if dir > 0 {
			last = parts[slices.IndexFunc(parts, func(m uidoc.Mark) bool { return m.Section == last.Section })]
		}
		c.choose(last)
		return
	}
	place := func(m uidoc.Mark) [2]int { return [2]int{c.transcript.indexOf(m.Section), m.Part} }
	here := place(c.mark)
	if dir < 0 {
		slices.Reverse(parts)
	}
	for _, m := range parts {
		if at := place(m); dir*slices.Compare(at[:], here[:]) > 0 {
			c.choose(m)
			return
		}
	}
}

func (c *chatDialog) target() conversation.Target { return c.transcript.target(c.mark) }

// chosenCall is the tool call selected, false for anything else.
func (c *chatDialog) chosenCall() (conversation.ID, bool) {
	it, ok := c.transcript.itemAt(c.mark.Section)
	return it.ID, ok && c.mark.Part == uidoc.WholeSection && isCall(it)
}

// enter sends what is written, or does the default action of what is
// selected.
func (c *chatDialog) enter() {
	if id, ok := c.chosenCall(); ok {
		c.transcript.toggle(id)
		return
	}
	if c.chosen() {
		c.act(c.target(), 0)
		return
	}
	c.submit()
}

func (c *chatDialog) act(t conversation.Target, action int) { c.p().eng.ActOnChat(t, action) }

// submit sends what is written, and shows the end of the conversation,
// where it lands.
func (c *chatDialog) submit() {
	c.transcript.view.End()
	c.p().eng.Submit(c.field.Text())
}

func (c *chatDialog) sendOrStop() {
	if c.transcript.shown.Answering {
		c.chat.Stop()
		return
	}
	c.submit()
}

// choosePicture enters the level a picture file to attach is picked in.
func (c *chatDialog) choosePicture() { c.p().eng.ChoosePicture() }

// menu enters the actions panel of what is selected, the conversation
// itself with nothing selected.
func (c *chatDialog) menu() { c.p().eng.ShowChatActions(c.target()) }

func (c *chatDialog) menuAt(at widget.Point) {
	if m := c.transcript.view.SectionAt(at); m.Section != "" {
		c.choose(m)
	}
	c.menu()
}

// clicked selects what was clicked, or nothing when it was selected; a
// tool call opens or closes.
func (c *chatDialog) clicked(m uidoc.Mark) {
	if m == c.mark {
		m = uidoc.Mark{}
	}
	if it, ok := c.transcript.itemAt(m.Section); ok && isCall(it) && m.Part == uidoc.WholeSection {
		c.transcript.toggle(it.ID)
	}
	c.choose(m)
}

// copy copies the text selected with the pointer, or what is selected.
// Text selected in the field is the field's to copy.
func (c *chatDialog) copy() bool {
	if _, ok := c.field.SelectedText(); ok {
		return false
	}
	text, ok := c.transcript.view.SelectedText()
	if !ok && c.chosen() {
		text = c.transcript.shown.Copied(c.target())
	}
	if text == "" {
		return false
	}
	c.copied(text)
	return true
}

func (c *chatDialog) copied(text string) {
	p := c.p()
	p.s.copyPick(text)
	p.confirm(shelllocale.T("launcher-ai-copied"))
}

// look shows the picture selected in Quick Look.
func (c *chatDialog) look() bool {
	shown, ok := c.lookable()
	p := c.p()
	return ok && p.v.ql.show(p.ctx, c.mark, shown, p.preview.sources)
}

// lookable is the picture selected as Quick Look shows it.
func (c *chatDialog) lookable() (engine.Preview, bool) {
	picture, ok := c.target().Part.(conversation.Picture)
	if !ok {
		return engine.Preview{}, false
	}
	if data, ok := preview.DataPicture(picture.Address); ok {
		return engine.Preview{Load: func() ([]byte, error) { return data, nil }}, true
	}
	return engine.Preview{Path: picture.Address}, true
}

// escape lets go of what is selected, then of the message being edited,
// then of the chat.
func (c *chatDialog) escape() {
	switch {
	case c.chosen():
		c.choose(uidoc.Mark{})
	case c.transcript.shown.Editing != (conversation.ID{}):
		c.chat.EndEdit()
		c.field.SetText("")
	default:
		c.p().eng.Back()
	}
}

// hints are the footer's: what the keys do with what is selected, or in
// the field.
func (c *chatDialog) hints(hints []launcherview.FooterHint) []launcherview.FooterHint {
	add := func(key, does string) { hints = append(hints, launcherview.FooterHint{Key: key, Does: does}) }
	hasParts := len(c.transcript.view.Document().PartMarks()) > 0
	if c.chosen() {
		if _, ok := c.chosenCall(); ok {
			add("Enter", shelllocale.T("launcher-footer-details"))
		} else if actions := c.chat.Offer(c.target()).Actions; len(actions) > 0 {
			add("Enter", actions[0].Title)
		}
		if _, ok := c.lookable(); ok {
			add("Space", shelllocale.T("launcher-footer-quick-look"))
		}
		add("Ctrl+C", shelllocale.T("launcher-action-copy"))
		if hasParts {
			add("Tab", shelllocale.T("launcher-footer-parts"))
		}
	} else {
		if c.transcript.shown.Answering {
			add("Ctrl+.", shelllocale.T("launcher-action-stop"))
		} else {
			add("Enter", shelllocale.T("launcher-action-send"))
		}
		add("Shift+Enter", shelllocale.T("launcher-footer-newline"))
		add("Ctrl+O", shelllocale.T("launcher-ai-attach"))
		if len(c.transcript.shown.Items) > 0 {
			add("↑", shelllocale.T("launcher-footer-select-message"))
		}
	}
	add("Ctrl+K", shelllocale.T("launcher-footer-actions"))
	add("Esc", shelllocale.T("launcher-footer-back"))
	return hints
}
