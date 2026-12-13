package theme

import (
	"fmt"
	"image"
	"math"
	"strconv"
	"strings"

	"github.com/stubbedev/lys/desktop/splashframe"
	"github.com/stubbedev/lys/desktop/tokens"
	"github.com/stubbedev/lys/lib/inter"
	"github.com/stubbedev/lys/lib/render"

	"github.com/stubbedev/lys/splash/internal/kms"
)

// Frames is how many steps one turn of the throbber takes.
const Frames = 36

// PromptKind is what a prompt asks for.
type PromptKind uint8

// The prompt kinds.
const (
	NoPrompt PromptKind = iota
	PasswordPrompt
	QuestionPrompt
)

type promptTraits struct {
	name   string
	asks   bool
	secret bool
}

var promptKinds = [...]promptTraits{
	NoPrompt:       {name: "none"},
	PasswordPrompt: {name: "password", asks: true, secret: true},
	QuestionPrompt: {name: "question", asks: true},
}

// String names the kind as the log shows it.
func (k PromptKind) String() string {
	if int(k) < len(promptKinds) {
		return promptKinds[k].name
	}
	return "PromptKind(" + strconv.Itoa(int(k)) + ")"
}

// Asks says a prompt of kind k shows and waits for an answer.
func (k PromptKind) Asks() bool {
	return promptKinds[k].asks
}

// Secret says the answer to a prompt of kind k is a secret: one bullet per
// character on screen, never echoed as text, and cached for the next disk.
func (k PromptKind) Secret() bool {
	return promptKinds[k].secret
}

// Prompt is the question on screen and what is shown of the answer typed so
// far: one bullet per character for a password, the text for a question.
type Prompt struct {
	Kind  PromptKind
	Text  string
	Shown string
	Retry bool
}

// State is what the splash shows.
type State struct {
	Hidden   bool
	Message  string
	Status   string
	Prompt   Prompt
	Ask      Ask
	Hints    Hints
	Updating bool
	Progress Progress
	Phase    int
	Leaving  bool
	Fade     Fade
}

type Hints struct {
	CapsLock bool
	Keymap   string
}

const (
	CapsLockHint = "Caps Lock is on"
	EscHint      = "Esc: boot messages"
	UpdateHint   = "Do not turn off"
	hintGap      = " · "
	keymapLabel  = "Keymap: "
)

func (s State) CapsLockShown() string {
	if !s.Prompt.Kind.Asks() || !s.Hints.CapsLock {
		return ""
	}
	return CapsLockHint
}

func (s State) KeymapShown() string {
	if !s.Prompt.Kind.Asks() {
		return ""
	}
	return s.Hints.Keymap
}

func (s State) hintsShown() [3]string {
	if !s.Prompt.Kind.Asks() {
		return [3]string{}
	}
	return [3]string{s.CapsLockShown(), s.KeymapShown(), EscHint}
}

func hintsLine(h [3]string) string {
	parts := make([]string, 0, len(h))
	for i, part := range h {
		switch {
		case part == "":
		case i == 1:
			parts = append(parts, keymapLabel+part)
		default:
			parts = append(parts, part)
		}
	}
	return strings.Join(parts, hintGap)
}

// Renderer draws frames from states with one theme. It is not safe for
// concurrent use.
type Renderer struct {
	theme   Theme
	face    *render.Typeface
	bgrt    *splashframe.BGRT
	logos   map[logoKey]*render.Icon
	steps   map[throbberStep]*render.Canvas
	cv      render.Canvas
	scratch []byte
}

type logoKey struct {
	scale int
	color render.Color
}

type throbberStep struct {
	scale int
	step  int
}

// NewRenderer prepares drawing with t; bgrt is the firmware's logo, nil
// when it left none.
func NewRenderer(t Theme, bgrt *splashframe.BGRT) (*Renderer, error) {
	face, err := render.LoadFont(inter.Regular)
	if err != nil {
		return nil, fmt.Errorf("theme: load the embedded font: %w", err)
	}
	if t.Logo == LysLogo {
		bgrt = nil
	}
	return &Renderer{theme: t, face: face, bgrt: bgrt, logos: map[logoKey]*render.Icon{}, steps: map[throbberStep]*render.Canvas{}}, nil
}

type layout struct {
	splashframe.Grid
}

type target struct {
	cv *render.Canvas
	l  layout
}

type textSlot struct {
	box   image.Rectangle
	px    float64
	align render.Alignment
}

func (l layout) hints() textSlot {
	return textSlot{l.Hints, textPx(tokens.Caption, l.Scale), render.AlignCenter}
}

func (l layout) percentSlot() textSlot {
	return textSlot{l.percent(), textPx(tokens.Caption, l.Scale), render.AlignStart}
}

const dotCount = 3

func textPx(t tokens.TextSize, scale int) float64 {
	return t.Px(tokens.RemPx, float64(scale))
}

func (r *Renderer) Logo(size image.Point, scale int) image.Rectangle {
	if r.bgrt != nil {
		return r.bgrt.Rect(size)
	}
	return splashframe.LysLogo(size, scale)
}

func (r *Renderer) layout(size image.Point, scale int) layout {
	return layout{splashframe.Layout(size, scale, r.Logo(size, scale))}
}

// Draw brings frame f, shown at scale, from prev to cur and returns the
// rectangles it changed. With prev nil the whole frame is drawn; otherwise only
// the pixels whose state differs are redrawn: the entry for a key typed, the
// text's extent for a message, the columns between two fills of a bar, and
// while a fade runs the status group and the logo when it fades too.
func (r *Renderer) Draw(f kms.Frame, scale int, prev *State, cur State) (kms.Damage, error) {
	if scale < 1 {
		return kms.Damage{}, fmt.Errorf("theme: scale %d is not positive", scale)
	}
	tg := target{r.cv.Reset(f.Pix, f.Stride, f.Size.X, f.Size.Y, render.DeviceScale{Num: 1, Denom: 1}), r.layout(f.Size, scale)}
	full := image.Rectangle{Max: f.Size}
	if prev == nil || prev.Hidden != cur.Hidden {
		r.clear(tg.cv, full)
		if cur.Hidden {
			return kms.DamageOf(full), nil
		}
		if err := r.whole(tg, cur); err != nil {
			return kms.Damage{}, err
		}
		return kms.DamageOf(full), nil
	}
	if cur.Hidden {
		return kms.Damage{}, nil
	}
	if prev.Fading() || cur.Fading() || prev.Leaving != cur.Leaving {
		return r.fade(f, tg, *prev, cur)
	}
	if cur.Leaving {
		return kms.Damage{}, nil
	}
	var damage kms.Damage
	r.redrawIndicator(tg, *prev, cur, &damage)
	from, to := r.textRows(tg.l, *prev), r.textRows(tg.l, cur)
	for i := range to {
		if from[i].text != to[i].text {
			damage.Add(r.redrawLine(tg.cv, to[i].slot, from[i].text, to[i].text))
		}
	}
	r.redrawField(tg, *prev, cur, &damage)
	if h, g := prev.hintsShown(), cur.hintsShown(); h != g {
		damage.Add(r.redrawLine(tg.cv, tg.l.hints(), r.hintsText(h), r.hintsText(g)))
	}
	damage.Intersect(full)
	return damage, nil
}

func (r *Renderer) whole(tg target, s State) error {
	img, err := r.logoImage(tg.l.Scale)
	if err != nil {
		return err
	}
	blank := s.Fading() && s.Fade.Kind == FadeIn
	if !blank || !s.Fade.Logo {
		splashframe.Mark{Image: img, At: tg.l.Logo}.Draw(tg.cv)
	}
	if !blank {
		r.group(tg, s)
	}
	return nil
}

func (r *Renderer) group(tg target, s State) {
	if s.Leaving {
		return
	}
	r.indicator(tg, s)
	for _, row := range r.textRows(tg.l, s) {
		r.line(tg.cv, row.slot, row.text)
	}
	r.field(tg, s)
	r.line(tg.cv, tg.l.hints(), r.hintsText(s.hintsShown()))
}

type rowText struct {
	text string
	col  render.Color
}

type textRow struct {
	slot textSlot
	text rowText
}

func (r *Renderer) textRows(l layout, s State) [3]textRow {
	title := textSlot{l.Title, textPx(tokens.Title, l.Scale), render.AlignCenter}
	secondary := textSlot{l.Secondary, textPx(tokens.Caption, l.Scale), render.AlignCenter}
	notice := textSlot{l.Notice, secondary.px, render.AlignCenter}
	if !s.Prompt.Kind.Asks() {
		status := s.Status
		if s.Updating {
			status = UpdateHint
		}
		return [3]textRow{
			{title, rowText{s.Message, r.theme.Foreground}},
			{secondary, rowText{status, r.theme.Secondary}},
			{notice, rowText{}},
		}
	}
	w := wordsOf(s.Prompt)
	said := rowText{s.Message, r.theme.Secondary}
	if s.Prompt.Retry {
		said = rowText{w.refused, r.theme.Error}
	}
	return [3]textRow{
		{title, rowText{w.title, r.theme.Foreground}},
		{secondary, rowText{w.device, r.theme.Secondary}},
		{notice, said},
	}
}

func (r *Renderer) hintsText(h [3]string) rowText {
	return rowText{hintsLine(h), r.theme.Secondary}
}

// moveBar brings a bar from one fill to another and returns the columns that
// changed: those between the two ends and the rounded end of the shorter fill,
// or from the track's start when that fill is too short to have a straight
// middle, since then its left end changes shape too.
func (r *Renderer) moveBar(cv *render.Canvas, track image.Rectangle, from, to Fill) image.Rectangle {
	a, b := fillEnd(track, from), fillEnd(track, to)
	if a > b {
		a, b = b, a
	}
	if a == b {
		return image.Rectangle{}
	}
	radius := track.Dy() / 2
	start := a - radius
	if a-track.Min.X < 2*radius {
		start = track.Min.X
	}
	band := image.Rect(start, track.Min.Y, b, track.Max.Y)
	r.clear(cv, band)
	clip := cv.PushClip(rect(band))
	r.bar(cv, track, to)
	cv.PopClip(clip)
	return band
}

func (r *Renderer) fit(at textSlot, s string) string {
	return r.face.Ellipsize(s, float64(at.box.Dx()), at.px)
}

func (r *Renderer) textExtent(at textSlot, s string) image.Rectangle {
	if s == "" {
		return image.Rectangle{}
	}
	box := at.box
	width := int(math.Ceil(r.face.Shape(s, at.px).Advance())) + int(at.px)
	if at.align == render.AlignStart {
		return image.Rect(box.Min.X, box.Min.Y, box.Min.X+width, box.Max.Y).Intersect(box)
	}
	mid := (box.Min.X + box.Max.X) / 2
	return image.Rect(mid-width/2, box.Min.Y, mid+width/2, box.Max.Y).Intersect(box)
}

func (r *Renderer) redrawLine(cv *render.Canvas, at textSlot, from, to rowText) image.Rectangle {
	extent := r.textExtent(at, r.fit(at, from.text)).Union(r.textExtent(at, r.fit(at, to.text)))
	r.clear(cv, extent)
	r.line(cv, at, to)
	return extent
}

func (r *Renderer) line(cv *render.Canvas, at textSlot, t rowText) {
	if t.text == "" {
		return
	}
	clip := cv.PushClip(rect(at.box))
	r.face.DrawAligned(cv, r.fit(at, t.text), rect(at.box), at.px, t.col, at.align)
	cv.PopClip(clip)
}

func rect(r image.Rectangle) render.Rect {
	return render.Rect{X: r.Min.X, Y: r.Min.Y, W: r.Dx(), H: r.Dy()}
}

func (r *Renderer) clear(cv *render.Canvas, at image.Rectangle) {
	cv.ClearDevice(rect(at), r.theme.Background)
}

func (r *Renderer) logoImage(scale int) (image.Image, error) {
	if r.bgrt != nil {
		return r.bgrt.Image, nil
	}
	icon, ok := r.logos[r.logoKey(scale)]
	if !ok {
		logo, err := RasterizeLogo(scale, r.LogoColor())
		if err != nil {
			return nil, err
		}
		r.AddLogo(logo)
		icon = logo.icon
	}
	return icon.Still(), nil
}

func (r *Renderer) logo(tg target) error {
	img, err := r.logoImage(tg.l.Scale)
	if err != nil {
		return err
	}
	splashframe.Mark{Image: img, At: tg.l.Logo}.Draw(tg.cv)
	return nil
}

// LogoRaster is the lys logo rasterized for a scale in a colour.
type LogoRaster struct {
	key  logoKey
	icon *render.Icon
}

// RasterizeLogo draws the lys logo at scale in c, milliseconds of work that
// does not belong on the frame loop and needs no Renderer.
func RasterizeLogo(scale int, c render.Color) (*LogoRaster, error) {
	icon, err := splashframe.RasterizeLogo(scale, c)
	if err != nil {
		return nil, fmt.Errorf("theme: %w", err)
	}
	return &LogoRaster{key: logoKey{scale: scale, color: c}, icon: icon}, nil
}

// LogoColor is the colour the renderer draws the lys logo in: the theme's
// accent, the throbber's and the bar's.
func (r *Renderer) LogoColor() render.Color {
	return r.theme.Accent
}

func (r *Renderer) logoKey(scale int) logoKey {
	return logoKey{scale: scale, color: r.LogoColor()}
}

// NeedsLogo says a first frame at scale would rasterize the logo.
func (r *Renderer) NeedsLogo(scale int) bool {
	if r.bgrt != nil {
		return false
	}
	_, ok := r.logos[r.logoKey(scale)]
	return !ok
}

// AddLogo keeps a logo for the frames at its scale; one in a colour other
// than LogoColor, rasterized for a theme since replaced, is never drawn.
func (r *Renderer) AddLogo(l *LogoRaster) {
	r.logos[l.key] = l.icon
}

func (r *Renderer) LastFrame(outputs []splashframe.Output) splashframe.LastFrame {
	logo := splashframe.LogoLys
	if r.bgrt != nil {
		logo = splashframe.LogoFirmware
	}
	return splashframe.LastFrame{Background: r.theme.Background, Logo: logo, LogoColor: r.LogoColor(), ReducedMotion: r.theme.ReducedMotion, Outputs: outputs}
}

func mix(a, b render.Color, num, denom uint32) render.Color {
	ch := func(x, y uint8) uint8 {
		return uint8((uint32(x)*(denom-num) + uint32(y)*num + denom/2) / denom) //nolint:gosec // a weighted mean of two bytes is a byte
	}
	return render.RGB(ch(a.R(), b.R()), ch(a.G(), b.G()), ch(a.B(), b.B()))
}

func (r *Renderer) dim() render.Color {
	return mix(r.theme.Background, r.theme.Accent, 1, 4)
}

func (r *Renderer) fieldFill() render.Color {
	return mix(r.theme.Background, r.theme.Foreground, uint32(tokens.FieldFill), 100)
}

func (r *Renderer) fieldBorder() render.Color {
	return mix(r.fieldFill(), r.theme.Foreground, uint32(tokens.FieldBorder), 100)
}

func (l layout) bar() image.Rectangle {
	h := splashframe.Space(tokens.SpaceSM, l.Scale)
	y := (l.Busy.Min.Y + l.Busy.Max.Y - h) / 2
	return image.Rect(l.Entry.Min.X, y, l.Entry.Max.X, y+h)
}

func (l layout) percent() image.Rectangle {
	return image.Rect(l.bar().Max.X+splashframe.Space(tokens.SpaceSM, l.Scale), l.Busy.Min.Y, l.Busy.Max.X, l.Busy.Max.Y)
}

type indicator interface {
	draw(r *Renderer, tg target, s State)
	redraw(r *Renderer, tg target, prev, cur State) kms.Damage
	phasesToNextPicture(r *Renderer, s State, size image.Point, scale int) int
}

type (
	throbberIndicator struct{}
	barIndicator      struct{}
	lockIndicator     struct{}
)

func indicatorOf(s State) indicator {
	switch {
	case s.Prompt.Kind.Asks():
		return lockIndicator{}
	case s.Progress.Known:
		return barIndicator{}
	}
	return throbberIndicator{}
}

func (s State) percentShown() rowText {
	if !s.Updating || indicatorOf(s) != indicator(barIndicator{}) {
		return rowText{}
	}
	return rowText{text: strconv.Itoa(int(s.Progress.Percent())) + "%"}
}

func (r *Renderer) indicator(tg target, s State) {
	indicatorOf(s).draw(r, tg, s)
}

func (lockIndicator) draw(r *Renderer, tg target, s State) {
	r.lock(tg, s.Ask)
}

func (barIndicator) draw(r *Renderer, tg target, s State) {
	r.bar(tg.cv, tg.l.bar(), s.Progress.Shown())
	r.line(tg.cv, tg.l.percentSlot(), r.percentText(s))
}

func (throbberIndicator) draw(r *Renderer, tg target, s State) {
	r.throbber(tg, s.Phase)
}

func (r *Renderer) percentText(s State) rowText {
	t := s.percentShown()
	t.col = r.theme.Secondary
	return t
}

func (r *Renderer) redrawIndicator(tg target, prev, cur State, damage *kms.Damage) {
	from, to := indicatorOf(prev), indicatorOf(cur)
	if from != to {
		r.clear(tg.cv, tg.l.Busy)
		r.indicator(tg, cur)
		damage.Add(tg.l.Busy)
		return
	}
	changed := to.redraw(r, tg, prev, cur)
	damage.Merge(&changed)
}

func (barIndicator) redraw(r *Renderer, tg target, prev, cur State) kms.Damage {
	var damage kms.Damage
	if a, b := prev.Progress.Shown(), cur.Progress.Shown(); a != b {
		damage.Add(r.moveBar(tg.cv, tg.l.bar(), a, b))
	}
	if prev.Updating != cur.Updating || prev.Progress.Percent() != cur.Progress.Percent() {
		damage.Add(r.redrawLine(tg.cv, tg.l.percentSlot(), r.percentText(prev), r.percentText(cur)))
	}
	return damage
}

func (throbberIndicator) redraw(r *Renderer, tg target, prev, cur State) kms.Damage {
	if r.step(prev.Phase) == r.step(cur.Phase) {
		return kms.Damage{}
	}
	return r.theme.Throbber.style().advance(r, tg, prev.Phase, cur.Phase)
}

func (lockIndicator) redraw(r *Renderer, tg target, prev, cur State) kms.Damage {
	if prev.Ask.breath() == cur.Ask.breath() {
		return kms.Damage{}
	}
	r.clear(tg.cv, tg.l.Throb)
	r.lock(tg, cur.Ask)
	return kms.DamageOf(tg.l.Throb)
}

func (r *Renderer) PhasesToNextPicture(s State, size image.Point, scale int) int {
	if s.Hidden {
		return 0
	}
	return indicatorOf(s).phasesToNextPicture(r, s, size, scale)
}

func (lockIndicator) phasesToNextPicture(_ *Renderer, s State, _ image.Point, _ int) int {
	return s.Ask.phasesToNextPicture()
}

func (barIndicator) phasesToNextPicture(r *Renderer, s State, size image.Point, scale int) int {
	return s.Progress.phasesToNextPicture(r.layout(size, scale).bar())
}

func (throbberIndicator) phasesToNextPicture(r *Renderer, s State, _ image.Point, _ int) int {
	return r.theme.Throbber.style().phasesToNextPicture(s.Phase)
}

// throbberStyle is how a Throbber animates: which of its distinct
// pictures a phase shows, how many phases until the next, how one
// picture becomes the next, and how a picture is painted. Each picture
// is computed per pixel once and copied from then on, since a boot
// repeats the same few dozen for as long as it lasts.
type throbberStyle interface {
	step(phase int) int
	phasesToNextPicture(phase int) int
	// advance brings the throbber from one phase to another, returning
	// what changed.
	advance(r *Renderer, tg target, from, to int) kms.Damage
	draw(r *Renderer, tg target, step int)
}

var throbberStyles = [...]throbberStyle{Spinner: spinnerStyle{}, Dots: dotsStyle{}}

func (t Throbber) style() throbberStyle { return throbberStyles[t] }

// step is which of the throbber's distinct pictures phase shows.
func (r *Renderer) step(phase int) int { return r.theme.Throbber.style().step(phase) }

type spinnerStyle struct{}

func (spinnerStyle) step(phase int) int { return phase % Frames }

func (spinnerStyle) phasesToNextPicture(int) int { return 1 }

// advance repaints the whole spinner.
func (spinnerStyle) advance(r *Renderer, tg target, _, to int) kms.Damage {
	r.throbber(tg, to)
	return kms.DamageOf(tg.l.Throb)
}

func (spinnerStyle) draw(r *Renderer, tg target, step int) {
	dim := r.dim()
	c := tg.l.Throb.Min.Add(tg.l.Throb.Max).Div(2)
	size := float64(splashframe.IndicatorPx * tg.l.Scale)
	width := float64(size / 8)
	radius := float64(size/2) - width
	cx, cy := float64(c.X), float64(c.Y)
	tg.cv.Arc(cx, cy, radius, width, 0, 2*math.Pi, dim)
	head := 2 * math.Pi * float64(step) / Frames
	segment := tailSweep / tailSegments
	for i := range uint32(tailSegments) {
		start := head - tailSweep + float64(float64(i)*segment)
		w := width * float64(i+2) / (tailSegments + 1)
		tg.cv.Arc(cx, cy, radius, w, start, segment, mix(dim, r.theme.Accent, i+1, tailSegments))
	}
}

type dotsStyle struct{}

func (dotsStyle) step(phase int) int { return phase % Frames * dotCount / Frames }

func (dotsStyle) phasesToNextPicture(phase int) int {
	phase %= Frames
	return ((phase*dotCount/Frames+1)*Frames+dotCount-1)/dotCount - phase
}

// advance repaints the two dots that swap.
func (s dotsStyle) advance(r *Renderer, tg target, from, to int) kms.Damage {
	var damage kms.Damage
	for i := range dotCount {
		if r.dotColor(i, s.step(from)) == r.dotColor(i, s.step(to)) {
			continue
		}
		dot := tg.l.dot(i)
		clip := tg.cv.PushClip(rect(dot))
		r.throbber(tg, to)
		tg.cv.PopClip(clip)
		damage.Add(dot)
	}
	return damage
}

func (dotsStyle) draw(r *Renderer, tg target, step int) {
	d := tg.l.dotSize()
	for i := range dotCount {
		tg.cv.RoundedRect(rect(tg.l.dot(i)), d/2, r.dotColor(i, step))
	}
}

func (r *Renderer) dotColor(i, step int) render.Color {
	switch i {
	case step:
		return r.theme.Accent
	case (step + dotCount - 1) % dotCount:
		return mix(r.dim(), r.theme.Accent, 1, 2)
	}
	return r.dim()
}

func (l layout) dotSize() int {
	return splashframe.IndicatorPx * l.Scale / 4
}

// dot is where the throbber's dot i lies.
func (l layout) dot(i int) image.Rectangle {
	c := l.Throb.Min.Add(l.Throb.Max).Div(2)
	d := l.dotSize()
	x := c.X + (i-1)*d*3/2 - d/2
	return image.Rect(x, c.Y-d/2, x+d, c.Y-d/2+d)
}

// throbber paints the throbber at phase over its square, background
// included, from a picture of the step drawn once per scale in the square's
// own coordinates, so every screen shows a step in the same pixels.
func (r *Renderer) throbber(tg target, phase int) {
	tg.cv.DrawCanvasDevice(r.throbberStep(tg.l, r.step(phase)), tg.l.Throb.Min.X, tg.l.Throb.Min.Y)
}

func (r *Renderer) throbberStep(l layout, step int) *render.Canvas {
	key := throbberStep{l.Scale, step}
	if pic, ok := r.steps[key]; ok {
		return pic
	}
	size := l.Throb.Size()
	pic := render.New(make([]byte, render.Stride(size.X)*size.Y), render.Stride(size.X), size.X, size.Y)
	square := l
	square.Throb = image.Rectangle{Max: size}
	pic.ClearDevice(rect(square.Throb), r.theme.Background)
	r.theme.Throbber.style().draw(r, target{pic, square}, step)
	r.steps[key] = pic
	return pic
}

const (
	tailSegments = 8
	tailSweep    = 3 * math.Pi / 4
)

func (r *Renderer) bar(cv *render.Canvas, track image.Rectangle, p Fill) {
	radius := track.Dy() / 2
	cv.RoundedRect(rect(track), radius, r.dim())
	fill := track
	fill.Max.X = fillEnd(track, p)
	if fill.Dx() > 0 {
		cv.RoundedRect(rect(fill), radius, r.theme.Accent)
	}
}

func (r *Renderer) lock(tg target, a Ask) {
	col := mix(r.theme.Background, r.theme.Accent, breathLevels[a.breath()], 100)
	u := tg.l.Scale
	at := func(x, y, w, h int) render.Rect {
		return render.Rect{X: tg.l.Throb.Min.X + x*u, Y: tg.l.Throb.Min.Y + y*u, W: w * u, H: h * u}
	}
	cx, cy := float64(tg.l.Throb.Min.X+20*u), float64(tg.l.Throb.Min.Y+15*u)
	tg.cv.Arc(cx, cy, float64(7*u), float64(4*u), math.Pi, math.Pi, col)
	tg.cv.FillRectDevice(at(11, 15, 4, 4), col)
	tg.cv.FillRectDevice(at(25, 15, 4, 4), col)
	tg.cv.RoundedRect(at(8, 19, 24, 17), splashframe.Space(tokens.RadiusSM, u), col)
	tg.cv.RoundedRect(at(18, 25, 4, 6), 2*u, r.theme.Background)
}

func (l layout) shakeAmplitude() int {
	return splashframe.Space(tokens.SpaceSM, l.Scale)
}

func (l layout) shakeSpan() image.Rectangle {
	a := l.shakeAmplitude()
	return image.Rect(l.Entry.Min.X-a, l.Entry.Min.Y, l.Entry.Max.X+a, l.Entry.Max.Y).Intersect(l.Field)
}

func (l layout) entryAt(a Ask) image.Rectangle {
	return l.Entry.Add(image.Pt(a.shakeOffset(l.shakeAmplitude()), 0))
}

func inside(entry image.Rectangle) image.Rectangle {
	h := entry.Dy()
	return image.Rect(entry.Min.X+h/2, entry.Min.Y+h/4, entry.Max.X-h/2, entry.Max.Y-h/4)
}

func (r *Renderer) field(tg target, s State) {
	if !s.Prompt.Kind.Asks() {
		return
	}
	at := tg.l.entryAt(s.Ask)
	pill := min(tokens.RadiusFullPx, at.Dy()/2)
	ring := r.fieldBorder()
	if s.Prompt.Retry {
		ring = r.theme.Error
	}
	tg.cv.RoundedRect(rect(at), pill, r.fieldFill())
	tg.cv.RoundedBorder(rect(at), render.UniformCorners(pill), render.UniformInsets(tg.l.Scale), ring)
	r.entryText(tg, inside(at), s)
}

func (r *Renderer) redrawField(tg target, prev, cur State, damage *kms.Damage) {
	was, is := prev.Prompt.Kind.Asks(), cur.Prompt.Kind.Asks()
	if !was && !is {
		return
	}
	if was != is || prev.Prompt.Retry != cur.Prompt.Retry || tg.l.entryAt(prev.Ask) != tg.l.entryAt(cur.Ask) {
		span := tg.l.shakeSpan()
		r.clear(tg.cv, span)
		r.field(tg, cur)
		damage.Add(span)
		return
	}
	inner := inside(tg.l.entryAt(cur.Ask))
	if prev.Prompt.Kind != cur.Prompt.Kind || prev.Prompt.Shown != cur.Prompt.Shown {
		tg.cv.ClearDevice(rect(inner), r.fieldFill())
		r.entryText(tg, inner, cur)
		damage.Add(inner)
		return
	}
	if prev.Ask.caretShown() != cur.Ask.caretShown() {
		c := r.caret(tg.l, inner, cur.Prompt)
		tg.cv.ClearDevice(rect(c), r.fieldFill())
		r.drawCaret(tg.cv, c, cur.Ask)
		damage.Add(c)
	}
}

func (r *Renderer) typedWidth(l layout, p Prompt) int {
	if p.Shown == "" {
		return 0
	}
	if p.Kind.Secret() {
		return p.typed()*l.dotPitch() - splashframe.Space(tokens.SpaceXS, l.Scale)
	}
	return int(math.Ceil(r.face.Shape(p.Shown, textPx(tokens.Body, l.Scale)).Advance()))
}

func (l layout) dotPitch() int {
	return splashframe.Space(tokens.SpaceSM, l.Scale) + splashframe.Space(tokens.SpaceXS, l.Scale)
}

func (r *Renderer) caret(l layout, inner image.Rectangle, p Prompt) image.Rectangle {
	w := splashframe.Space(tokens.Space2XS, l.Scale)
	x := inner.Min.X
	if typed := r.typedWidth(l, p); typed > 0 {
		x = min(inner.Min.X+typed+splashframe.Space(tokens.SpaceXS, l.Scale), inner.Max.X-w)
	}
	return image.Rect(x, inner.Min.Y, x+w, inner.Max.Y)
}

func (r *Renderer) drawCaret(cv *render.Canvas, c image.Rectangle, a Ask) {
	if a.caretShown() {
		cv.FillRectDevice(rect(c), r.theme.Foreground)
	}
}

func (r *Renderer) entryText(tg target, inner image.Rectangle, s State) {
	c := r.caret(tg.l, inner, s.Prompt)
	r.drawCaret(tg.cv, c, s.Ask)
	prev := tg.cv.PushClip(rect(inner))
	defer tg.cv.PopClip(prev)
	gap := splashframe.Space(tokens.SpaceXS, tg.l.Scale)
	if s.Prompt.Shown == "" {
		px := textPx(tokens.Body, tg.l.Scale)
		r.face.DrawAligned(tg.cv, wordsOf(s.Prompt).placeholder, rect(image.Rect(c.Max.X+gap, inner.Min.Y, inner.Max.X, inner.Max.Y)), px, r.theme.Secondary, render.AlignStart)
		return
	}
	x := c.Min.X - gap - r.typedWidth(tg.l, s.Prompt)
	if !s.Prompt.Kind.Secret() {
		shaped := r.face.Shape(s.Prompt.Shown, textPx(tokens.Body, tg.l.Scale))
		baseline := inner.Min.Y + (inner.Dy()+int(shaped.Ascent()-shaped.Descent()))/2
		shaped.Draw(tg.cv, x, baseline, r.theme.Foreground)
		return
	}
	d := splashframe.Space(tokens.SpaceSM, tg.l.Scale)
	y := (inner.Min.Y + inner.Max.Y - d) / 2
	for i := range s.Prompt.typed() {
		at := x + i*tg.l.dotPitch()
		if at+d <= inner.Min.X {
			continue
		}
		tg.cv.RoundedRect(render.Rect{X: at, Y: y, W: d, H: d}, d/2, r.theme.Foreground)
	}
}
