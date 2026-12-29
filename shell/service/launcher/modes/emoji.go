package modes

import (
	"context"
	"strings"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/emoji"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/shell/service/launcher"
)

// emojiItem is the row for one emoji: the glyph and name shown, the
// keywords invisible but matchable, and the glyph alone as its info so
// an accept enters the emoji and not its name.
func emojiItem(e emoji.Emoji, tone emoji.SkinTone) launcher.Item {
	glyph := e.WithTone(tone)
	return launcher.Item{
		Display:   glyph + "  " + e.Name,
		MatchText: e.Name + " " + strings.Join(e.Keywords, " "),
		Info:      &glyph,
	}
}

// EmojiMode picks an emoji by name; accept enters it in the focused window.
type EmojiMode struct {
	emojis []emoji.Emoji
	tone   emoji.SkinTone
}

// NewEmoji picks from table; emoji that take a skin tone show and enter
// it in tone.
func NewEmoji(table func() []emoji.Emoji, tone emoji.SkinTone) *EmojiMode {
	return &EmojiMode{emojis: table(), tone: tone}
}

// Name is "emoji".
func (*EmojiMode) Name() string { return config.LauncherModeEmoji }

// Load lists every emoji.
func (m *EmojiMode) Load(context.Context) launcher.ModeState {
	items := make([]launcher.Item, len(m.emojis))
	for i, e := range m.emojis {
		items[i] = emojiItem(e, m.tone)
	}
	return launcher.ModeState{Items: items, Prompt: config.LauncherModeEmoji}
}

// Activate enters the glyph.
func (m *EmojiMode) Activate(_ context.Context, target launcher.Target, _ launcher.ActivateKind, _ string) launcher.Action {
	i, ok := target.Row()
	if !ok || int(i) >= len(m.emojis) {
		return launcher.ActionNothing{}
	}
	return launcher.ActionType{Text: m.emojis[i].WithTone(m.tone)}
}

// AllowsCustom is false: typed text matching no emoji is not an emoji.
func (*EmojiMode) AllowsCustom() bool { return false }

// RowActions enter the row's emoji.
func (m *EmojiMode) RowActions(index uint32) []launcher.RowAction {
	if int(index) >= len(m.emojis) {
		return nil
	}
	return []launcher.RowAction{{Label: shelllocale.T("launcher-action-type"), Verb: launcher.ActivateDefault{}}}
}
