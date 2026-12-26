package settings

import (
	"math"
	"strconv"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/settings/internal/locale"
	"github.com/stubbedev/lys/ui/widget"
)

// Threshold bounds (threshold_list: MAX_THRESHOLD, THRESHOLD_FALLBACK).
const (
	maxThreshold      = 100_000
	thresholdFallback = 50
)

// thresholdList edits a list of thresholds: the bar over the metric's
// range above the cards with each threshold's colours.
var thresholdList = func(r *rowSpec) {
	r.fullWidth = true
	r.editor = func(k *kit, s valuePlace, _ config.FieldMeta) control {
		return newThresholdEditor(k, slotOf[[]map[string]any](s), nil)
	}
}

type thresholdEditor struct {
	onBox
	bar   *thresholdBar
	cards *cardList
}

func newThresholdEditor(k *kit, s slot[[]map[string]any], levels *levelBands) *thresholdEditor {
	e := &thresholdEditor{}
	e.root = rootBox{gapBox(widget.Column), owned{e}}
	e.bar = newThresholdBar(k, s.then(func() { e.cards.refresh() }), levels)
	e.cards = newCardList(k, s.then(func() { e.bar.refresh() }), thresholdCards)
	e.root.Append(e.bar, false)
	e.root.Append(e.cards.widget(), false)
	return e
}

func (e *thresholdEditor) refresh() {
	e.bar.refresh()
	e.cards.refresh()
}

// thresholdClasses are the threshold cards' classes: their own list,
// rows and labels.
var thresholdClasses = func() cardClasses {
	c := cardFormClasses
	c.list, c.row, c.label = "threshold-list", "threshold-row", "threshold-label"
	return c
}()

var thresholdCards = cardSpec{
	classes: []string{"threshold-editor"}, classed: &thresholdClasses,
	blank: func() map[string]any { return map[string]any{} },
	title: thresholdTitle,
	fields: []cardField{
		{key: "above", label: "settings-threshold-above", editor: thresholdBound},
		{key: "below", label: "settings-threshold-below", editor: thresholdBound},
		{key: "icon-color", label: "settings-threshold-icon-color", editor: optionalColorField},
		{key: "label-color", label: "settings-threshold-label-color", editor: optionalColorField},
		{key: "icon-bg-color", label: "settings-threshold-icon-bg-color", editor: optionalColorField},
		{key: "button-bg-color", label: "settings-threshold-button-bg-color", editor: optionalColorField},
		{key: "border-color", label: "settings-threshold-border-color", editor: optionalColorField},
	},
}

// thresholdBound is the override switch and spin over an optional
// bound (optional_number_f64_widget at whole numbers).
func thresholdBound(k *kit, s valuePlace) control {
	return newOptionalNumber(k, slotOf[float64](s), wholeSpin(0, maxThreshold), thresholdFallback)
}

// thresholdTitle is card_title: the range the entry covers, every
// value for an entry bound on neither side.
func thresholdTitle(item map[string]any, _ int) string {
	num := func(v any) (string, bool) {
		f, ok := numeric(v)
		if !ok {
			return "", false
		}
		if f == math.Trunc(f) {
			return strconv.FormatInt(int64(f), 10), true
		}
		return strconv.FormatFloat(f, 'f', -1, 64), true
	}
	above, hasAbove := num(item["above"])
	below, hasBelow := num(item["below"])
	switch {
	case hasAbove && hasBelow:
		return i18n.Range(above, below)
	case hasAbove:
		return "≥ " + above
	case hasBelow:
		return "≤ " + below
	}
	return locale.T().Get("settings-threshold-card-any")
}
