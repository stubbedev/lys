package settings

import (
	"math"
	"reflect"
	"strconv"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/settings/internal/locale"
	"github.com/stubbedev/lys/ui/widget"
)

const (
	levelIconPx  = 18
	levelRowH    = levelIconPx + 6
	levelGap     = 6
	levelPercent = 100.0
)

// levelScale names the keys a module draws its level icons from: the
// list dividing 0–100 % evenly, the icon shown muted instead of any
// level, and the floor the level never goes below; an empty path is a
// key the module does not have. levels are the module's level states:
// a list of one stateful icon divides 0–100 % among them instead, the
// icon put in each, as the module puts it; mutedState is the state the
// muted icon is put in.
type levelScale struct {
	icons, muted, floor string
	levels              []config.IconState
	mutedState          config.IconState
}

// levelBands is a level scale as the threshold bar draws it: each
// level icon above its share of 0–100 %, the muted icon at the left
// end and the region under the floor filled in the muted text colour,
// lighter than the trough so it reads as out of reach, never as a hole
// in it; the bands' boundaries are
// read under the track (marks), never drawn across it, so the bar's
// track reads as every threshold slider's does.
type levelBands struct {
	k     *kit
	scale levelScale
	shown levelLook
	icons []*widget.Icon
	muted *widget.Icon
	floor float64
}

// levelLook is what the bands are drawn from.
type levelLook struct {
	names []string
	bands []config.IconChoice
	muted string
	floor float64
}

func levelThresholdList(scale levelScale) rowOpt {
	return func(r *rowSpec) {
		r.fullWidth = true
		r.editor = func(k *kit, s valuePlace, _ config.FieldMeta) control {
			return newThresholdEditor(k, slotOf[[]map[string]any](s), &levelBands{k: k, scale: scale})
		}
	}
}

// refresh shows the module's icons and floor, and is whether they changed.
func (l *levelBands) refresh() bool {
	look := levelLook{names: slotAt[[]string](l.k.store, l.scale.icons).shown()}
	look.bands = l.bands(look.names)
	if l.scale.muted != "" {
		look.muted = slotAt[string](l.k.store, l.scale.muted).shown()
	}
	if l.scale.floor != "" {
		look.floor = slotAt[float64](l.k.store, l.scale.floor).shown()
	}
	if reflect.DeepEqual(look, l.shown) {
		return false
	}
	l.shown, l.floor = look, look.floor
	l.icons = l.icons[:0]
	for i, band := range look.bands {
		icon := widget.NewThemeIcon(band.Name, levelIconPx)
		icon.SetIconState(string(band.State))
		lo, hi := levelBand(i, len(look.names))
		if len(look.names) == 1 {
			lo, hi = levelBand(i, len(l.scale.levels))
		}
		icon.SetTooltip(locale.T().Get("settings-level-band", i18n.Int("from", int64(math.Round(lo))), i18n.Int("to", int64(math.Round(hi)))))
		l.icons = append(l.icons, icon)
	}
	l.muted = nil
	if l.scale.muted != "" {
		l.muted = widget.NewThemeIcon(look.muted, levelIconPx)
		l.muted.SetIconState(string(l.scale.mutedState))
		l.muted.SetTooltip(locale.T().Get("settings-level-muted"))
	}
	return true
}

// bands are the icons the level list divides 0–100 % among: each name
// in turn, or, for one stateful icon, that icon in each level state.
func (l *levelBands) bands(names []string) []config.IconChoice {
	if len(names) == 1 && statefulIconItemIn(l.k.iconCache)(names[0]) {
		out := make([]config.IconChoice, len(l.scale.levels))
		for i, level := range l.scale.levels {
			out[i] = config.IconChoice{Name: names[0], State: level}
		}
		return out
	}
	out := make([]config.IconChoice, len(names))
	for i, name := range names {
		out[i] = config.IconChoice{Name: name}
	}
	return out
}

func levelBand(i, n int) (lo, hi float64) {
	return levelPercent * float64(i) / float64(n), levelPercent * float64(i+1) / float64(n)
}

func (l *levelBands) appendWidgets(buf []widget.Widget) []widget.Widget {
	if l.muted != nil {
		buf = append(buf, l.muted)
	}
	return appendWidgets(buf, l.icons)
}

func (l *levelBands) leftPad() int {
	if l.muted == nil {
		return 0
	}
	return levelIconPx + levelGap
}

func (l *levelBands) arrange(b *thresholdBar) {
	t := b.track()
	top := b.Bounds().Y + (levelRowH-levelIconPx)/2
	if l.muted != nil {
		widget.ArrangeOwn(l.muted, render.Rect{X: t.X - l.leftPad() - thresholdStopR, Y: t.Y + (t.H-levelIconPx)/2, W: levelIconPx, H: levelIconPx})
	}
	for i, icon := range l.icons {
		lo, hi := levelBand(i, len(l.icons))
		mid := (b.xOf(lo) + b.xOf(hi)) / 2
		widget.ArrangeOwn(icon, render.Rect{X: mid - levelIconPx/2, Y: top, W: levelIconPx, H: levelIconPx})
	}
}

// levelMark is a value the bands mark under the track, and its text.
type levelMark struct {
	value float64
	text  string
}

// marks are the values the bands mark: the floor, then each boundary
// between two levels.
func (l *levelBands) marks() []levelMark {
	var out []levelMark
	if l.floor > 0 {
		out = append(out, levelMark{l.floor, locale.T().Get("settings-level-floor-mark", i18n.Str("n", strconv.FormatFloat(l.floor, 'f', -1, 64)))})
	}
	for i := 1; i < len(l.icons); i++ {
		lo, _ := levelBand(i, len(l.icons))
		out = append(out, levelMark{lo, strconv.FormatFloat(math.Round(lo), 'f', -1, 64)})
	}
	return out
}

func (l *levelBands) paint(b *thresholdBar, cv *render.Canvas) {
	th := widget.Current()
	t := b.track()
	if l.floor > 0 {
		x := b.xOf(min(l.floor, levelPercent))
		cv.RoundedRect(render.Rect{X: t.X, Y: t.Y, W: max(1, x-t.X), H: t.H}, t.H/2, th.DisabledText())
	}
	for _, w := range l.appendWidgets(nil) {
		widget.PaintChild(cv, w)
	}
}
