package settings

import (
	"log"
	"math"
	"strings"
	"unicode"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/service/wallpaper/wallpapermode"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/widget"
)

const (
	choiceCardW   = 114
	choicePicH    = 56
	choiceCardGap = 8
	choiceRing    = 2
)

type picture struct {
	draw func(cv *render.Canvas, r render.Rect, bd screenBackdrop)
	icon string
}

func drawn(f func(cv *render.Canvas, r render.Rect)) picture {
	return picture{draw: func(cv *render.Canvas, r render.Rect, _ screenBackdrop) { f(cv, r) }}
}

func onBackdrop(f func(cv *render.Canvas, r render.Rect, bd screenBackdrop)) picture {
	return picture{draw: f}
}

type choiceCards struct {
	onFlow
	slot    slot[string]
	cards   []*choiceCard
	current string
}

type choiceCard struct {
	tile
	k     *kit
	owner *choiceCards
	value string
	label string
	pic   picture
	icon  *widget.Icon
}

func newChoiceCards(k *kit, s slot[string], meta config.FieldMeta, pictures map[string]picture) *choiceCards {
	return newCards(k, s, cardChoices{values: meta.Variants, labels: enumLabels(meta), pictures: pictures})
}

// cardChoices are the values cards offer, each value's label at its
// index and its picture by the value.
type cardChoices struct {
	values, labels []string
	pictures       map[string]picture
}

func newCards(k *kit, s slot[string], choices cardChoices) *choiceCards {
	values, labels, pictures := choices.values, choices.labels, choices.pictures
	c := &choiceCards{slot: s}
	c.root = rootFlow{widget.NewWrapBox(choiceCardGap, choiceCardGap, widget.JustifyStart), owned{c}}
	c.root.SetMaxChildrenPerLineFor(c.perLine)
	c.root.AddClass("choice-cards")
	for i, v := range values {
		card := &choiceCard{k: k, owner: c, value: v, label: labels[i], pic: pictures[v]}
		card.tile = newTile(card, func() { c.choose(v) })
		card.SetInkBounds(render.Insets{})
		card.SetAccessibleName(labels[i])
		if name := pictures[v].icon; name != "" {
			card.icon = widget.NewThemeIcon(name, choicePicH/2)
			widget.SetParents(card, card.icon)
		}
		c.cards = append(c.cards, card)
		c.root.Append(card)
	}
	c.refresh()
	return c
}

// stacked takes the row's width under its text (controlFit), wherever a
// row holds the cards: they flow across the card, not in the control
// column.
func (c *choiceCards) stacked() {}

// perLine is the cards a line of width holds, balanced so that no line
// holds a single card while another holds several (balancedColumns).
func (c *choiceCards) perLine(width int) int {
	fit := 0
	if width >= choiceCardW {
		fit = 1 + (width-choiceCardW)/(choiceCardW+choiceCardGap)
	}
	return balancedColumns(len(c.cards), fit)
}

// balancedColumns is how many of n cards a line holds when fit fit on
// one: all of them where they fit, else as many as fit unless that
// leaves one card alone on the last line, then the most that leave it
// two or more, else one a line. Full lines so end on the control edge,
// and two grids of one page hold as many cards to a line.
func balancedColumns(n, fit int) int {
	if fit >= n {
		return max(n, 1)
	}
	for cols := fit; cols >= 2; cols-- {
		if n%cols != 1 {
			return cols
		}
	}
	return 1
}

func (c *choiceCards) refresh() {
	current := c.slot.shown()
	if current == c.current {
		return
	}
	c.current = current
	for _, card := range c.cards {
		card.Invalidate()
	}
}

func (c *choiceCards) choiceItems() []widget.MenuItem {
	items := make([]widget.MenuItem, len(c.cards))
	for i, card := range c.cards {
		items[i] = widget.MenuItem{Label: card.label, Kind: widget.ItemRadio, Checked: card.value == c.current, OnClick: card.activate}
	}
	return items
}

func (c *choiceCards) choose(value string) {
	c.slot.commit(c, value)
	c.refresh()
}

func (c *choiceCard) Measure(axis widget.Axis, _ int) widget.Sizes {
	if axis == widget.Row {
		return widget.FixedSizes(choiceCardW)
	}
	return widget.FixedSizes(c.k.choiceCardH())
}

// cardLineH is the height of one line of a card's name: the line the
// face draws, so a box of it always holds the line.
func (k *kit) cardLineH() int {
	return int(math.Ceil(k.textPx() * k.face.Metrics().LineHeight))
}

// choiceCardH is a card's height: its picture, two lines of name, and
// half the picture's inset below them, clear of the selection ring.
func (k *kit) choiceCardH() int {
	return choicePicH + cardNameLines*k.cardLineH() + choiceCardGap/2
}

func (c *choiceCard) picRect() render.Rect {
	b := c.Bounds()
	return render.Rect{X: b.X + choiceCardGap, Y: b.Y + choiceCardGap, W: b.W - 2*choiceCardGap, H: choicePicH - choiceCardGap}
}

// labelRect is where the card's name is set: under its picture, inset
// as the picture is at the sides, and half of that at the bottom, so that
// its words and their descenders stay clear of the selection ring.
func (c *choiceCard) labelRect() render.Rect {
	b := c.Bounds()
	return render.Rect{X: b.X + choiceCardGap, Y: b.Y + choicePicH, W: b.W - 2*choiceCardGap, H: b.H - choicePicH - choiceCardGap/2}
}

// cardLine is one line of a card's name and the box it is set in.
type cardLine struct {
	text string
	box  render.Rect
}

// cardNameLines is how many lines a card's name is set on at most.
const cardNameLines = 2

// labelLines are the card's name set in labelRect: one line or two,
// each a full line's height, starting where a two-line name starts, so
// the first lines of a row of cards share one baseline.
func (c *choiceCard) labelLines() []cardLine {
	text := c.labelRect()
	lines := cardLabelLines(c.k.face, c.label, text.W, c.k.textPx())
	lh := c.k.cardLineH()
	y := text.Y + (text.H-lh*cardNameLines)/2
	out := make([]cardLine, len(lines))
	for i, line := range lines {
		out[i] = cardLine{text: line, box: render.Rect{X: text.X, Y: y, W: text.W, H: lh}}
		y += lh
	}
	return out
}

func (c *choiceCard) Children() []widget.Widget { return c.AppendChildren(nil) }

func (c *choiceCard) AppendChildren(buf []widget.Widget) []widget.Widget {
	if c.icon == nil {
		return buf
	}
	return append(buf, c.icon)
}

func (c *choiceCard) Arrange(r render.Rect) {
	c.ArrangeSelf(r)
	if c.icon != nil {
		pic, size := c.picRect(), choicePicH/2
		widget.ArrangeOwn(c.icon, render.Rect{X: pic.X + (pic.W-size)/2, Y: pic.Y + (pic.H-size)/2, W: size, H: size})
	}
}

func (c *choiceCard) Paint(cv *render.Canvas) {
	th := widget.Current()
	b := c.Bounds()
	corners := render.UniformCorners(tileRadius)
	cv.RoundedRect(b, tileRadius, th.CardColor())
	if c.pic.draw != nil {
		pic := c.picRect()
		prev := cv.PushClip(pic)
		c.pic.draw(cv, pic, c.k.backdropFor(c))
		cv.PopClip(prev)
	}
	if c.icon != nil {
		widget.PaintChild(cv, c.icon)
	}
	selected := c.value == c.owner.current
	switch {
	case selected:
		cv.RoundedBorder(b, corners, render.UniformInsets(choiceRing), accentOf(th, c))
	case widget.FocusVisible(c):
		cv.RoundedBorder(b, corners, render.UniformInsets(focusRing), th.Text)
	default:
		cv.RoundedBorder(b, corners, render.UniformInsets(1), th.Border)
	}
	px := c.k.textPx()
	ink := th.Text
	if !widget.IsEnabled(c) {
		ink = c.k.disabledInk()
	}
	for _, line := range c.labelLines() {
		c.k.face.DrawAligned(cv, line.text, line.box, px, ink, render.AlignCenter)
	}
}

// cardLabelLines is a card's name on one line where it fits, else broken
// between words onto two, the second cut with an ellipsis where it still
// runs past w; a first word wider than w leaves the name one cut line.
func cardLabelLines(face render.Font, label string, w int, px float64) []string {
	fits := func(s string) bool { return face.Shape(s, px).Advance() <= float64(w) }
	if fits(label) {
		return []string{label}
	}
	words := strings.Fields(label)
	n := 0
	for n < len(words) && fits(strings.Join(words[:n+1], " ")) {
		n++
	}
	switch n {
	case 0:
		return []string{fitLabel(face, label, w, px)}
	case len(words):
		return []string{strings.Join(words, " ")}
	}
	return []string{strings.Join(words[:n], " "), fitLabel(face, strings.Join(words[n:], " "), w, px)}
}

func pictureChoice(pictures map[string]picture) rowOpt {
	return func(r *rowSpec) {
		r.editor = func(k *kit, s valuePlace, meta config.FieldMeta) control {
			for _, v := range meta.Variants {
				if _, ok := pictures[v]; !ok {
					log.Panicf("settings: the picture choice for %v has no picture for %s", meta.Variants, v)
				}
			}
			return newChoiceCards(k, slotOf[string](s), meta, pictures)
		}
	}
}

var (
	previewLight    = render.RGB(0xf4, 0xf4, 0xf6)
	previewLightInk = render.RGB(0xc8, 0xc8, 0xd2)
	previewDark     = render.RGB(0x22, 0x22, 0x2a)
	previewDarkInk  = render.RGB(0x4a, 0x4a, 0x56)
)

func miniWindow(cv *render.Canvas, r render.Rect, bg, ink render.Color) {
	cv.RoundedRect(r, tileRadius/2, bg)
	windowLines(cv, r, ink)
}

func windowLines(cv *render.Canvas, r render.Rect, ink render.Color) {
	pad := max(3, r.H/8)
	bar := render.Rect{X: r.X + pad, Y: r.Y + pad, W: r.W - 2*pad, H: max(3, r.H/7)}
	cv.RoundedRect(bar, bar.H/2, ink)
	for i := range 2 {
		line := render.Rect{X: r.X + pad, Y: bar.Y + bar.H + pad*(i+1) + bar.H*i, W: (r.W - 2*pad) * (3 - i) / 4, H: max(2, bar.H*2/3)}
		cv.RoundedRect(line, line.H/2, ink)
	}
}

var appearancePictures = map[string]picture{
	string(config.AppearanceLight): drawn(func(cv *render.Canvas, r render.Rect) { miniWindow(cv, r, previewLight, previewLightInk) }),
	string(config.AppearanceDark):  drawn(func(cv *render.Canvas, r render.Rect) { miniWindow(cv, r, previewDark, previewDarkInk) }),
	string(config.AppearanceAuto): drawn(func(cv *render.Canvas, r render.Rect) {
		left := render.Rect{X: r.X, Y: r.Y, W: r.W / 2, H: r.H}
		right := render.Rect{X: r.X + r.W/2, Y: r.Y, W: r.W - r.W/2, H: r.H}
		prev := cv.PushClip(left)
		miniWindow(cv, r, previewLight, previewLightInk)
		cv.PopClip(prev)
		prev = cv.PushClip(right)
		miniWindow(cv, r, previewDark, previewDarkInk)
		cv.PopClip(prev)
	}),
}

// screenFrame is a small screen in r, its muted face under what inner
// paints, masked to its rounded corners.
func screenFrame(cv *render.Canvas, r render.Rect, inner func(cv *render.Canvas, screen render.Rect)) {
	maskedScreen(cv, r, render.UniformCorners(tileRadius/2), func(cv *render.Canvas) {
		cv.FillRect(r, widget.Current().MutedColor())
		inner(cv, r)
	})
}

// backdropScreen is screenFrame with the backdrop filling the screen
// under what inner paints.
func backdropScreen(cv *render.Canvas, r render.Rect, bd screenBackdrop, inner func(cv *render.Canvas, screen render.Rect)) {
	screenFrame(cv, r, func(cv *render.Canvas, s render.Rect) {
		bd.paint(cv, s)
		inner(cv, s)
	})
}

func fitPicture(fit wallpapermode.FitMode) picture {
	return onBackdrop(func(cv *render.Canvas, r render.Rect, bd screenBackdrop) {
		screenFrame(cv, r, func(cv *render.Canvas, s render.Rect) { bd.paintFit(cv, s, fit) })
	})
}

var fitPictures = map[string]picture{
	string(wallpapermode.FitFill):    fitPicture(wallpapermode.FitFill),
	string(wallpapermode.FitFit):     fitPicture(wallpapermode.FitFit),
	string(wallpapermode.FitCenter):  fitPicture(wallpapermode.FitCenter),
	string(wallpapermode.FitStretch): fitPicture(wallpapermode.FitStretch),
}

var themeProviderPictures = map[string]picture{
	string(config.ThemeProviderLysShell):  {icon: symbolic.Palette},
	string(config.ThemeProviderMatugen):   {icon: symbolic.Droplets},
	string(config.ThemeProviderPywal):     {icon: symbolic.Droplet},
	string(config.ThemeProviderWallust):   {icon: symbolic.SunMoon},
	string(config.ThemeProviderWallpaper): {icon: symbolic.Image},
}

// titlebarSide is the side of a titlebar its buttons sit on, as lys-wm's
// titlebars.side names it.
type titlebarSide string

const (
	buttonsLeft  titlebarSide = "left"
	buttonsRight titlebarSide = "right"
)

func titlebarMock(cv *render.Canvas, r render.Rect, side titlebarSide) {
	th := widget.Current()
	cv.RoundedRect(r, tileRadius/2, th.MutedColor())
	bar := render.Rect{X: r.X, Y: r.Y, W: r.W, H: max(8, r.H/4)}
	cv.RoundedRect(bar, tileRadius/2, th.Border)
	titlebarDots(cv, bar, side, []render.Color{th.Text, th.Text, th.Text})
}

func titlebarDots(cv *render.Canvas, bar render.Rect, side titlebarSide, dots []render.Color) {
	dot := bar.H / 2
	gap := dot / 2
	x := bar.X + bar.W - gap - len(dots)*dot - (len(dots)-1)*gap
	if side == buttonsLeft {
		x = bar.X + gap
	}
	for _, c := range dots {
		cv.RoundedRect(render.Rect{X: x, Y: bar.Y + (bar.H-dot)/2, W: dot, H: dot}, dot/2, c)
		x += dot + gap
	}
}

var titlebarSidePictures = map[string]picture{
	string(buttonsLeft):  drawn(func(cv *render.Canvas, r render.Rect) { titlebarMock(cv, r, buttonsLeft) }),
	string(buttonsRight): drawn(func(cv *render.Canvas, r render.Rect) { titlebarMock(cv, r, buttonsRight) }),
}

func popupMock(cv *render.Canvas, r render.Rect, behind int) {
	th := widget.Current()
	step := max(2, r.H/8)
	h := r.H - behind*step
	for i := behind; i > 0; i-- {
		cv.RoundedRect(render.Rect{X: r.X + i*step, Y: r.Y + i*step, W: r.W - 2*i*step, H: h}, tileRadius/2, th.Border)
	}
	front := render.Rect{X: r.X, Y: r.Y, W: r.W, H: h}
	miniWindow(cv, front, th.CardColor(), th.Border)
}

func popupColumn(cv *render.Canvas, r render.Rect, stacks, behind int) {
	gap := max(2, r.H/12)
	h := (r.H - (stacks-1)*gap) / stacks
	for i := range stacks {
		popupMock(cv, render.Rect{X: r.X, Y: r.Y + i*(h+gap), W: r.W, H: h}, behind)
	}
}

var popupStackPictures = map[string]picture{
	string(config.PopupStackPerApp): drawn(func(cv *render.Canvas, r render.Rect) { popupColumn(cv, r, 2, 2) }),
	string(config.PopupStackAll):    drawn(func(cv *render.Canvas, r render.Rect) { popupColumn(cv, r, 1, 2) }),
	string(config.PopupStackOff):    drawn(func(cv *render.Canvas, r render.Rect) { popupColumn(cv, r, 3, 0) }),
}

func alignedBars(cv *render.Canvas, r render.Rect, align config.OsdTextAlign) {
	th := widget.Current()
	cv.RoundedRect(r, tileRadius/2, th.CardColor())
	pad := max(3, r.H/6)
	h := max(3, r.H/8)
	for i, frac := range []int{3, 2, 3} {
		w := (r.W - 2*pad) * frac / 4
		x := r.X + pad
		switch align {
		case config.OsdTextAlignCenter:
			x = r.X + (r.W-w)/2
		case config.OsdTextAlignEnd:
			x = r.X + r.W - pad - w
		}
		cv.RoundedRect(render.Rect{X: x, Y: r.Y + pad + i*(h+pad), W: w, H: h}, h/2, th.Text)
	}
}

func windowGrid(cv *render.Canvas, r render.Rect) {
	th := widget.Current()
	gap := max(2, r.H/10)
	w, h := (r.W-gap)/2, (r.H-gap)/2
	for i := range 4 {
		miniWindow(cv, render.Rect{X: r.X + (i%2)*(w+gap), Y: r.Y + (i/2)*(h+gap), W: w, H: h}, th.CardColor(), th.Border)
	}
}

func twoScreens(cv *render.Canvas, r render.Rect, bd screenBackdrop) {
	gap := max(2, r.W/12)
	w := (r.W - gap) / 2
	h := w * 2 / 3
	y := r.Y + (r.H-h)/2
	for i := range 2 {
		backdropScreen(cv, render.Rect{X: r.X + i*(w+gap), Y: y, W: w, H: h}, bd, func(*render.Canvas, render.Rect) {})
	}
}

func screenRegion(cv *render.Canvas, r render.Rect, bd screenBackdrop) {
	backdropScreen(cv, r, bd, func(cv *render.Canvas, s render.Rect) {
		region := render.Rect{X: s.X + s.W/4, Y: s.Y + s.H/4, W: s.W / 2, H: s.H / 2}
		cv.RoundedBorder(region, render.UniformCorners(tileRadius/4), render.UniformInsets(max(1, r.H/40)), widget.Current().Accent)
	})
}

var sharePickerPagePictures = map[string]picture{
	string(config.SharePickerWindows): drawn(windowGrid),
	string(config.SharePickerOutputs): onBackdrop(twoScreens),
	string(config.SharePickerRegion):  onBackdrop(screenRegion),
}

var textAlignPictures = map[string]picture{
	string(config.OsdTextAlignStart):  drawn(func(cv *render.Canvas, r render.Rect) { alignedBars(cv, r, config.OsdTextAlignStart) }),
	string(config.OsdTextAlignCenter): drawn(func(cv *render.Canvas, r render.Rect) { alignedBars(cv, r, config.OsdTextAlignCenter) }),
	string(config.OsdTextAlignEnd):    drawn(func(cv *render.Canvas, r render.Rect) { alignedBars(cv, r, config.OsdTextAlignEnd) }),
}

// fitLabel is label cut to width w at px with an ellipsis, whole when
// it fits.
func fitLabel(face render.Font, label string, w int, px float64) string {
	fits := func(s string) bool { return face.Shape(s, px).Advance() <= float64(w) }
	if fits(label) {
		return label
	}
	runes := []rune(label)
	for n := len(runes) - 1; n > 0; n-- {
		if cut := strings.TrimRightFunc(string(runes[:n]), unicode.IsSpace) + "…"; fits(cut) {
			return cut
		}
	}
	return "…"
}
