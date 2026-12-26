package settings

import (
	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/settings/internal/locale"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

type captureIcon struct{ key, label string }

type captureTile struct {
	title string
	icons []captureIcon
}

var microphoneCaptureTiles = []captureTile{
	{"settings-capture-microphone", []captureIcon{{"icon-live", "settings-capture-live"}, {"icon-muted", "settings-capture-muted"}}},
	{"settings-capture-camera", []captureIcon{{"capture-camera-icon", "settings-capture-in-use"}}},
	{"settings-capture-screen", []captureIcon{{"capture-screen-icon", "settings-capture-in-use"}}},
}

const (
	microphonePath = "modules.microphone"
	hideWhenIdle   = microphonePath + ".hide-when-idle"
	captureColor   = microphonePath + ".capture-color"
)

func captureTilesRow() rowSpec {
	var paths []string
	for _, tile := range microphoneCaptureTiles {
		for _, icon := range tile.icons {
			paths = append(paths, microphonePath+"."+icon.key)
		}
	}
	paths = append(paths, hideWhenIdle, captureColor)
	return field(paths[0], withKey("settings-capture-tiles"), func(r *rowSpec) {
		r.fullWidth = true
		r.also = paths[1:]
		r.composed = func(k *kit, be backend, _ config.FieldMeta) control { return newCaptureTiles(k, be) }
	})
}

// captureTiles are the capture indicators, a card per device of one
// size whatever it holds, each control under its caption.
type captureTiles struct {
	onBox
	icons  []*iconEditor
	hide   *choicePick
	hideAt slot[bool]
	color  *swatchPicker
}

func newCaptureTiles(k *kit, be backend) *captureTiles {
	t := locale.T()
	c := &captureTiles{hideAt: slotAt[bool](be, hideWhenIdle)}
	c.root = rootBox{gapBox(widget.Column), owned{c}}
	c.root.AddClass("capture-tiles")
	row := widget.NewWrapBox(choiceCardGap, choiceCardGap, widget.JustifyStart)
	size := widget.NewSizeGroup(widget.SizeGroupBoth)
	for i, tile := range microphoneCaptureTiles {
		card := gapBox(widget.Column)
		card.SetPadding(cardInsets())
		card.AddClass(css.Card, "capture-tile")
		card.Append(k.label(t.Get(tile.title)), false)
		icons := gapBox(widget.Row)
		for _, icon := range tile.icons {
			ed := newIconEditor(k, slotAt[string](be, microphonePath+"."+icon.key))
			icons.Append(k.captioned(t.Get(icon.label), ed.widget()), false)
			c.icons = append(c.icons, ed)
		}
		card.Append(icons, false)
		if i == 0 {
			c.hide = newChoicePick(k, []string{t.Get("settings-capture-mic-always"), t.Get("settings-capture-mic-recording")}, 0)
			c.hide.OnSelect = func(at int) { c.hideAt.commit(c, at == 1) }
			card.Append(k.captioned(t.Get("settings-capture-mic-shown"), c.hide), false)
		}
		row.Append(size.Add(card))
	}
	c.root.Append(row, false)
	label, _ := config.I18nKey(captureColor)
	c.color = newColorValueEditor(k, slotAt[string](be, captureColor))
	c.root.Append(k.captioned(t.Get(label), c.color.widget()), false)
	c.refresh()
	return c
}

func (c *captureTiles) refresh() {
	for _, ed := range c.icons {
		ed.refresh()
	}
	if c.hideAt.shown() {
		c.hide.show(1)
	} else {
		c.hide.show(0)
	}
	c.color.refresh()
}
