package launcher

import (
	"log"
	"math"
	"slices"
	"strings"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/emoji"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/launchermatch"
	"github.com/stubbedev/lys/desktop/shell/launcherview"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/shell/service/launcher/search"
	"github.com/stubbedev/lys/shell/service/launcheripc"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/widget"
)

// The grid's measures, in logical pixels at scale 1.
const (
	emojiColumns = 10
	emojiLines   = 6
	emojiCell    = 52
	emojiGlyphPx = 30
)

func wantsEmojiGrid(o launcheripc.SessionOptions) bool {
	return !o.Dmenu && o.ErrorMessage == nil && o.Mode != nil && *o.Mode == config.LauncherModeEmoji
}

// emojiGrid is one emoji grid session on the UI loop: every emoji in the
// configured skin tone, filtered by name and keyword, arrows moving in two
// dimensions, the selected one's name in the footer.
type emojiGrid struct {
	s      *Surface
	sess   *launcheripc.Session
	win    Window
	frame  *panelFrame
	chrome *launcherview.Chrome
	grid   *widget.GridView
	emojis []emoji.Emoji
	hay    [][]rune
	// shown are the indexes of the emojis in the grid.
	shown   *widget.KeyedRows[int, int]
	tone    emoji.SkinTone
	query   *launchermatch.FuzzyQuery
	glyphPx float64
	closing bool
	// afterClose runs once the surface has gone and the keyboard with it.
	afterClose func()
}

// openEmojiGrid starts an emoji grid session.
func (s *Surface) openEmojiGrid(sess *launcheripc.Session) {
	cfg := s.d.Config()
	g := &emojiGrid{s: s, sess: sess, emojis: s.d.Emoji(), tone: search.SkinToneOf(cfg.Launcher.Emoji.SkinTone), query: launchermatch.NewFuzzyQuery("")}
	g.hay = make([][]rune, len(g.emojis))
	for i, e := range g.emojis {
		g.hay[i] = launchermatch.Haystack(e.Name + " " + strings.Join(e.Keywords, " "))
	}
	g.build(cfg)
	s.emojiGrid = g
	win, err := s.d.Open(g.frame.layer(s.outputFor(cfg.Launcher.Monitor), cfg.Styling.Translucent(), panelInput{keys: g.keyCaptured, outside: g.dismiss, closed: func() {
		if s.emojiGrid == g {
			g.win = nil
			g.dismiss()
		}
	}}))
	if err != nil {
		log.Printf("launcher: cannot map the surface: %v", err)
		g.dismiss()
		return
	}
	g.win = win
	if err := win.SetFocus(g.chrome.Entry); err != nil {
		log.Printf("launcher: cannot focus the entry: %v", err)
		g.dismiss()
		return
	}
	if sess.Options.Filter != nil {
		g.chrome.Entry.SetText(*sess.Options.Filter)
	}
	g.filter(g.chrome.Entry.Text())
	g.frame.motion.open(cfg.Animations)
}

func (g *emojiGrid) build(cfg *config.Config) {
	px := launcherview.ScaledPx(cfg)
	cell := px(emojiCell)
	g.glyphPx = math.Round(emojiGlyphPx * float64(cfg.Styling.Scale))
	g.chrome = launcherview.NewChrome(g.s.d.Font, g.s.d.Variants, cfg, g.filter)
	g.chrome.Entry.SetPlaceholder(shelllocale.T("launcher-placeholder-filter"))
	g.chrome.SetChip(shelllocale.T("launcher-picker-emoji"))
	g.shown, g.grid = widget.NewKeyedGrid(itself, g.cell, cell, cell)
	g.grid.SetMinColumns(emojiColumns)
	g.grid.SetMaxColumns(emojiColumns)
	g.grid.SetMaxHeight(emojiLines * cell)
	g.grid.AddClass("launcher-emoji-grid")
	g.grid.OnSelect = g.selected
	g.grid.OnActivate = func(int) { g.typeSelected() }
	g.chrome.ShowHints(
		launcherview.FooterHint{Key: "Enter", Does: shelllocale.T("launcher-action-type")},
		launcherview.FooterHint{Key: "Ctrl+Enter", Does: shelllocale.T("launcher-action-copy")},
		launcherview.CloseHint())
	g.chrome.Footer.SetVisible(true)
	content := widget.NewBox(widget.Column, 0, 0)
	content.Append(g.chrome.Input, false)
	content.Append(g.chrome.Message, false)
	content.Append(g.grid, true)
	content.Append(g.chrome.Footer, false)
	width := emojiColumns*cell + px(2*launcherview.RowEdgeGap)
	height := px(launcherview.InputRowHeight) + emojiLines*cell + px(launcherview.FooterHeight)
	g.frame = newPanelFrame(g.s.d.Sheet, content, widget.Size{W: width, H: height}, func() Window { return g.win })
	g.frame.target = func(out render.Rect) (int, int) { return launcherview.WidthIn(out, width), height }
	g.frame.place = func(out render.Rect, w, h int) render.Rect {
		return launcherview.Place(out, w, h, launcherview.Placement{Location: config.LauncherCenter})
	}
}

// filter narrows the grid to the emoji whose name or keywords match text.
func (g *emojiGrid) filter(text string) {
	if g.closing {
		return
	}
	g.query.Set(text)
	found := foundBy(g.query, len(g.emojis), func(i int) []rune { return g.hay[i] })
	same := slices.Equal(found, g.shown.All())
	g.shown.Become(found)
	switch {
	case len(g.emojis) == 0:
		g.chrome.SetMessage(shelllocale.T("launcher-emoji-none"))
	case len(found) == 0:
		g.chrome.SetMessage(shelllocale.T("launcher-emoji-no-match"))
	default:
		g.chrome.SetMessage("")
	}
	switch {
	case len(found) == 0:
		g.chrome.Notice.SetText("")
	case !same:
		g.grid.Select(0)
		g.grid.Reveal(0)
		g.selected(0)
	}
}

// emoji is the emoji at grid position pos.
func (g *emojiGrid) emoji(pos int) (emoji.Emoji, bool) {
	i, ok := g.shown.At(pos)
	if !ok {
		return emoji.Emoji{}, false
	}
	return g.emojis[i], true
}

// selected names the selection in the footer.
func (g *emojiGrid) selected(pos int) {
	if e, ok := g.emoji(pos); ok {
		g.chrome.Notice.SetText(e.Name)
	}
}

// typeSelected types the selection, in the grid's skin tone, into the
// window the grid leaves focused.
func (g *emojiGrid) typeSelected() {
	if e, ok := g.emoji(g.grid.Selected()); ok {
		g.typeIn(e.WithTone(g.tone))
	}
}

// copySelected copies the selection in the grid's skin tone.
func (g *emojiGrid) copySelected() {
	if e, ok := g.emoji(g.grid.Selected()); ok {
		g.copyGlyph(e.WithTone(g.tone))
	}
}

func (g *emojiGrid) keyCaptured(press app.Accel) bool {
	if g.closing {
		return false
	}
	return pickerKeyCaptured(press, g.grid, pickerCommits{commit: g.typeSelected, commitAll: g.copySelected, cancel: g.dismiss})
}

// close starts the grid's ending, false when it is ending already.
func (g *emojiGrid) close() bool {
	if g.closing {
		return false
	}
	g.closing = true
	return true
}

// dismiss ends the session cancelled.
func (g *emojiGrid) dismiss() {
	if !g.close() {
		return
	}
	g.teardown()
	g.sess.Reply(launcheripc.Cancelled())
}

// typeIn ends the session on glyph, typed into the window the grid
// leaves focused once it is gone.
func (g *emojiGrid) typeIn(glyph string) {
	if !g.close() {
		return
	}
	g.afterClose = func() { g.s.typeOnceClosed(glyph, 0) }
	g.teardown()
	g.sess.Reply(chosenFrame(glyph))
}

// copyGlyph ends the session on glyph, copied.
func (g *emojiGrid) copyGlyph(glyph string) {
	if !g.close() {
		return
	}
	g.s.copyPick(glyph)
	g.teardown()
	g.sess.Reply(chosenFrame(glyph))
}

// release ends the session for a client that went away.
func (g *emojiGrid) release() {
	if !g.close() {
		return
	}
	g.teardown()
	g.sess.Release()
}

func (g *emojiGrid) session() *launcheripc.Session { return g.sess }

func (*emojiGrid) wants(o launcheripc.SessionOptions) bool { return wantsEmojiGrid(o) }

func (g *emojiGrid) teardown() {
	if g.s.emojiGrid == g {
		g.s.emojiGrid = nil
	}
	if g.win == nil {
		return
	}
	win := g.win
	g.frame.motion.close(g.s.d.Config().Animations, func() {
		win.Close()
		if g.afterClose != nil {
			g.afterClose()
		}
	})
}

// cell is emoji i's cell in the grid, its glyph.
func (g *emojiGrid) cell(i int) widget.Widget {
	label := widget.NewLabel(widget.TextFace{Font: g.s.d.Font, Px: g.glyphPx}, g.emojis[i].WithTone(g.tone), 0)
	label.SetAlignment(render.AlignCenter)
	label.AddClass("launcher-emoji-cell")
	return label
}
