package search

import (
	"context"
	"strconv"
	"strings"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/emoji"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/service/clipboard"
	"github.com/stubbedev/lys/shell/service/launcher"
	"github.com/stubbedev/lys/shell/service/launcher/charnames"
	"github.com/stubbedev/lys/shell/service/launcher/modes"
)

// Clipboard offers the clipboard history. Accepting a row puts it back
// under the mime it arrived with and pastes it into the window the panel
// leaves focused; the second action only puts it back.
type Clipboard struct {
	history  modes.ClipboardHistory
	flat     bool
	previews bool
	// send sends copied files by mail; nil offers no Send by Mail.
	send SendByMail
}

// NewClipboard builds the root's section of history; nil (a compositor
// without data-control) offers nothing.
func NewClipboard(history modes.ClipboardHistory, previews bool) *Clipboard {
	return &Clipboard{history: history, previews: previews}
}

// Spec implements Provider.
func (c *Clipboard) Spec() Spec {
	if c.flat {
		return Spec{Section: SectionNone}
	}
	return Spec{Section: SectionClipboard, MinQuery: 3, Weight: -16}
}

// Concealed implements Concealed.
func (*Clipboard) Concealed() {}

// Load implements Provider.
func (c *Clipboard) Load(_ context.Context, publish func([]Entry)) {
	if c.history == nil {
		return
	}
	publish(c.read())
}

func (c *Clipboard) read() []Entry {
	snap := c.history.Entries()
	defer snap.Release()
	all := snap.Entries()
	entries := make([]Entry, len(all))
	for i, e := range all {
		// The label folds a text's lines into one, so the title is what is searched.
		entries[i] = Entry{
			ID: "clipboard:" + strconv.FormatUint(e.ID, 10), Title: modes.EntryLabel(shelllocale.Desktop(), e, clipboard.LineMax), Icon: launcher.IconName(modes.KindIcon(e.Kind())), Data: clipboardData{id: e.ID, kind: e.Kind(), paths: e.Paths(), pinned: e.Pinned},
		}
		if e.Pinned {
			entries[i].Hint = shelllocale.T("launcher-clipboard-pinned")
		}
		if text, whole := e.Text(); whole {
			entries[i].LargeType = largeType(text)
		}
		if c.previews {
			entries[i].Preview = modes.EntryPreview(c.history, e)
		}
	}
	return entries
}

type clipboardData struct {
	id     uint64
	kind   clipboard.Kind
	paths  []string
	pinned bool
}

// Actions implements Provider.
func (c *Clipboard) Actions(e Entry) []Action {
	d, ok := e.Data.(clipboardData)
	if !ok || c.history == nil {
		return nil
	}
	actions := []Action{
		restoreAction(shelllocale.T("launcher-action-paste"), symbolic.Clipboard, func() bool { return c.history.CopyForPaste(d.id) }, Paste{}),
		restoreAction(shelllocale.T("launcher-action-copy"), symbolic.Copy, func() bool { return c.history.Copy(d.id) }, Close{}),
	}
	if len(d.paths) > 0 {
		actions = append(actions, copyAction(shelllocale.T("launcher-action-copy-path"), strings.Join(d.paths, "\n")))
		if c.send != nil {
			actions = append(actions, c.send(d.paths))
		}
	}
	if c.history.CanPin() {
		actions = append(actions, c.pinAction(d))
	}
	return append(actions,
		Action{Title: shelllocale.T("launcher-action-forget"), Icon: symbolic.Delete, Key: ActionKeyDelete, Run: func(context.Context) Outcome {
			c.history.Forget(d.id)
			return Reload{}
		}},
		Action{Title: shelllocale.T("launcher-action-clear-unpinned"), Icon: symbolic.Delete, Run: func(context.Context) Outcome {
			c.history.ClearUnpinned()
			return Reload{}
		}},
	)
}

// restoreAction puts an entry back with restore and then does then; an
// entry that left the history says so in the footer.
func restoreAction(title, icon string, restore func() bool, then Outcome) Action {
	return Action{Title: title, Icon: icon, Run: func(context.Context) Outcome {
		if !restore() {
			return Stay{Message: shelllocale.T("launcher-clipboard-gone")}
		}
		return then
	}}
}

// pinAction pins the entry, or unpins a pinned one; a refused pin (the
// pinned budget is full) is said in the footer.
func (c *Clipboard) pinAction(d clipboardData) Action {
	if d.pinned {
		return Action{Title: shelllocale.T("launcher-action-unpin"), Icon: symbolic.Close, Run: func(context.Context) Outcome {
			if err := c.history.Unpin(d.id); err != nil {
				return Failed{Summary: modes.UnpinFailure(err), Err: err}
			}
			return Reload{}
		}}
	}
	return Action{Title: shelllocale.T("launcher-action-pin"), Icon: symbolic.Bookmark, Run: func(context.Context) Outcome {
		if err := c.history.Pin(d.id); err != nil {
			return Failed{Summary: modes.PinFailure(err), Err: err}
		}
		return Reload{}
	}}
}

// KeepSkinTone keeps tone as the new default and hands saved, on any
// goroutine, the error that kept it from the config, or nil once it is
// saved.
type KeepSkinTone func(tone emoji.SkinTone, saved func(error))

// Emoji offers the emoji table.
type Emoji struct {
	load    func() []emoji.Emoji
	tone    emoji.SkinTone
	setTone KeepSkinTone
	flat    bool
}

// NewEmoji offers load's emoji (emoji.Table) in skin tone tone.
// Typing a tone picked from an emoji's actions hands it to setTone, which
// keeps it as the new default; the emoji is typed once the tone is saved,
// and a tone that is not saved says why instead. Load decompresses a
// table, so it runs only on the provider's goroutine.
func NewEmoji(load func() []emoji.Emoji, tone emoji.SkinTone, setTone KeepSkinTone) *Emoji {
	return &Emoji{load: load, tone: tone, setTone: setTone}
}

// Spec implements Provider.
func (e *Emoji) Spec() Spec {
	if e.flat {
		return Spec{Section: SectionNone}
	}
	return Spec{Section: SectionEmoji, MinQuery: 2, Weight: -24}
}

// Whole implements Whole.
func (*Emoji) Whole() {}

// Load implements Provider.
func (e *Emoji) Load(_ context.Context, publish func([]Entry)) {
	table := e.load()
	const idPrefix = "emoji:"
	size := 0
	for _, em := range table {
		size += len(idPrefix) + len(em.Glyph)
		for _, k := range em.Keywords {
			size += len(k) + 1
		}
	}
	text := make([]byte, 0, size)
	ends := make([][2]int, len(table))
	for i, em := range table {
		text = append(append(text, idPrefix...), em.Glyph...)
		ends[i][0] = len(text)
		for j, k := range em.Keywords {
			if j > 0 {
				text = append(text, ' ')
			}
			text = append(text, k...)
		}
		ends[i][1] = len(text)
	}
	all := string(text)
	entries := make([]Entry, len(table))
	from := 0
	for i := range table {
		em := &table[i]
		id, keywords := all[from:ends[i][0]], all[ends[i][0]:ends[i][1]]
		from = ends[i][1]
		entries[i] = Entry{ID: id, Learn: id, Title: em.Name, Keywords: keywords, Glyph: em.WithTone(e.tone), Data: em}
	}
	publish(entries)
}

var skinTones = [...]struct {
	name config.LauncherSkinTone
	key  string
}{
	emoji.ToneNone:        {config.SkinToneNone, ""},
	emoji.ToneLight:       {config.SkinToneLight, "launcher-skin-tone-light"},
	emoji.ToneMediumLight: {config.SkinToneMediumLight, "launcher-skin-tone-medium-light"},
	emoji.ToneMedium:      {config.SkinToneMedium, "launcher-skin-tone-medium"},
	emoji.ToneMediumDark:  {config.SkinToneMediumDark, "launcher-skin-tone-medium-dark"},
	emoji.ToneDark:        {config.SkinToneDark, "launcher-skin-tone-dark"},
}

// SkinToneOf is the config's skin tone as emoji take it.
func SkinToneOf(name config.LauncherSkinTone) emoji.SkinTone {
	for tone, t := range skinTones {
		if t.name == name {
			return emoji.SkinTone(tone)
		}
	}
	panic("launcher: skin tone " + string(name) + " has no emoji modifier")
}

// SkinToneName is tone as the config spells it.
func SkinToneName(tone emoji.SkinTone) config.LauncherSkinTone { return skinTones[tone].name }

// Actions implements Provider: type and copy in the current tone, then,
// for an emoji that takes one, each of the five tones.
func (e *Emoji) Actions(entry Entry) []Action {
	em, ok := entry.Data.(*emoji.Emoji)
	if !ok {
		return nil
	}
	glyph := em.WithTone(e.tone)
	actions := []Action{
		{Title: shelllocale.T("launcher-action-type"), Icon: symbolic.Keyboard, Run: func(context.Context) Outcome { return Type{Text: glyph} }},
		copyAction(shelllocale.T("launcher-action-copy"), glyph),
		copyAction(shelllocale.T("launcher-action-copy-name"), em.Name),
	}
	if !em.Toneable() {
		return actions
	}
	for _, tone := range emoji.SkinTones {
		variant := em.WithTone(tone)
		actions = append(actions, Action{
			Title: shelllocale.T("launcher-action-type-skin-tone", i18n.Str("emoji", variant), i18n.Str("tone", shelllocale.T(skinTones[tone].key))),
			Icon:  symbolic.Smile,
			Run:   func(ctx context.Context) Outcome { return e.typeKeeping(ctx, tone, variant) },
		})
	}
	return actions
}

func (e *Emoji) typeKeeping(ctx context.Context, tone emoji.SkinTone, variant string) Outcome {
	if e.setTone == nil {
		return Type{Text: variant}
	}
	saved := make(chan error, 1)
	e.setTone(tone, func(err error) { saved <- err })
	select {
	case err := <-saved:
		if err != nil {
			return Failed{Summary: shelllocale.T("launcher-skin-tone-not-saved"), Err: err}
		}
		return Type{Text: variant}
	case <-ctx.Done():
		return nil
	}
}

// EmojiLevel lists every emoji, as the Emoji Picker row opens it.
func EmojiLevel(load func() []emoji.Emoji, tone emoji.SkinTone, setTone KeepSkinTone) *Level {
	return &Level{Title: shelllocale.T("launcher-picker-emoji"), Placeholder: shelllocale.T("launcher-placeholder-filter"), Providers: []Provider{&Emoji{load: load, tone: tone, setTone: setTone, flat: true}}}
}

// CharactersLevel searches every named character, as the Unicode
// Characters row and `-show unicode` open it.
func CharactersLevel(table func() (*charnames.Table, error)) *Level {
	return &Level{Title: shelllocale.T("launcher-picker-characters"), Placeholder: shelllocale.T("launcher-placeholder-characters"), Providers: []Provider{&Characters{table: table, flat: true}}}
}

// Pickers are root rows that open a whole list of their own: the full
// clipboard history, every emoji, the vault, every bookmark, the most
// visited pages, the running processes.
type Pickers struct {
	items []picker
}

type picker struct {
	id, title, keywords, icon string
	level                     func() *Level
}

// PickerLevels are the levels of the pickers with nothing to configure;
// a nil one leaves its row out.
type PickerLevels struct {
	Emoji, Characters, Vault, Bookmarks, Visited, Processes, Calculations func() *Level
}

// NewPickers builds the rows for what is available: the Clipboard
// History row lists clipboard's history whole. A nil clipboard, or one
// without a history, leaves its row out, as does a nil level.
func NewPickers(clipboard *Clipboard, levels PickerLevels) *Pickers {
	p := &Pickers{}
	if clipboard != nil && clipboard.history != nil {
		title := shelllocale.T("launcher-picker-clipboard")
		flat := *clipboard
		flat.flat = true
		p.items = append(p.items, picker{"clipboard", title, "cliphist paste history", symbolic.Clipboard, func() *Level {
			return &Level{Title: title, Placeholder: shelllocale.T("launcher-placeholder-filter"), Providers: []Provider{&flat}}
		}})
	}
	if levels.Emoji != nil {
		p.items = append(p.items, picker{"emoji", shelllocale.T("launcher-picker-emoji"), "emoji smiley picker symbols", symbolic.Smile, levels.Emoji})
	}
	if levels.Characters != nil {
		p.items = append(p.items, picker{"characters", shelllocale.T("launcher-picker-characters"), "unicode character map symbols arrows maths glyphs", symbolic.ALargeSmall, levels.Characters})
	}
	if levels.Vault != nil {
		p.items = append(p.items, picker{"vault", shelllocale.T("launcher-picker-vault"), "bitwarden bw password vault secrets", symbolic.ShieldCheck, levels.Vault})
	}
	if levels.Bookmarks != nil {
		p.items = append(p.items, picker{"bookmarks", shelllocale.T("launcher-picker-bookmarks"), "browser firefox chrome favorites", symbolic.Bookmark, levels.Bookmarks})
	}
	if levels.Visited != nil {
		p.items = append(p.items, picker{"visited", shelllocale.T("launcher-picker-visited"), "browser firefox chrome history frequent top sites", symbolic.History, levels.Visited})
	}
	if levels.Processes != nil {
		p.items = append(p.items, picker{"processes", shelllocale.T("launcher-picker-processes"), "end task terminate force quit stop", symbolic.Activity, levels.Processes})
	}
	if levels.Calculations != nil {
		p.items = append(p.items, picker{"calculations", shelllocale.T("launcher-picker-calculator-history"), "calculator calculations answers results history maths", symbolic.History, levels.Calculations})
	}
	return p
}

// Spec implements Provider.
func (*Pickers) Spec() Spec { return Spec{Section: SectionCommands, MinQuery: 2} }

// Load implements Provider.
func (p *Pickers) Load(_ context.Context, publish func([]Entry)) {
	entries := make([]Entry, len(p.items))
	for i, it := range p.items {
		id := "picker:" + it.id
		entries[i] = Entry{ID: id, Learn: id, Title: it.title, Keywords: it.keywords, Icon: launcher.IconName(it.icon), Data: it}
	}
	publish(entries)
}

// Actions implements Provider.
func (*Pickers) Actions(e Entry) []Action {
	it, ok := e.Data.(picker)
	if !ok {
		return nil
	}
	return []Action{{Title: shelllocale.T("launcher-action-open"), Icon: it.icon, Run: func(context.Context) Outcome {
		return Push{Level: it.level()}
	}}}
}
