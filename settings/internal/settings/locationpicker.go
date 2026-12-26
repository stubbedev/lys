package settings

import (
	"fmt"
	"math"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/geo"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/settings/internal/locale"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

const (
	locationDigits = 4
	locationStep   = 0.0001
)

type locationChoice int

const (
	pinnedOnly locationChoice = iota
	automaticOrPinned
)

func locationRow(choice locationChoice) rowOpt {
	return func(r *rowSpec) {
		r.fullWidth = true
		r.editor = func(k *kit, s valuePlace, _ config.FieldMeta) control {
			return newLocationPicker(k, slotOf[config.AutoPlace](s), choice, k.host.zonePlaces)
		}
	}
}

type locationPicker struct {
	onBox
	k         *kit
	slot      slot[config.AutoPlace]
	choice    locationChoice
	automatic *widget.Switch
	syncing   bool
	choosing  bool
	manual    *widget.Box
	city      *widget.Button
	cityText  *widget.ButtonContent
	cityLabel string
	latitude  *number
	longitude *number
	notice    *inlineState
	problem   *inlineState
	places    []zonePlace
	picker    *searchPicker
}

func newLocationPicker(k *kit, s slot[config.AutoPlace], choice locationChoice, places func() ([]zonePlace, error)) *locationPicker {
	t := locale.T()
	p := &locationPicker{k: k, slot: s, choice: choice}
	p.root = rootBox{gapBox(widget.Column), owned{p}}
	p.root.AddClass("location-picker")
	if choice == automaticOrPinned {
		p.automatic = widget.NewSwitch(false)
		p.automatic.SetAccessibleName(t.Get("settings-location-automatic"))
		p.automatic.OnChanged = p.switched
		p.root.Append(widget.NewItemGroup(k.keyRow("settings-location-automatic").withControl(p.automatic)), false)
	}
	p.city, p.cityText = k.contentButton(rolePicker, symbolic.Globe, "", p.openCities)
	p.city.SetAccessibleName(t.Get("settings-location-city"))
	p.city.SetEnabled(false)
	p.latitude = newNumber(k, p.coordinate(latitudeAxis), latitudeAxis.span)
	p.latitude.root.SetAccessibleName(t.Get("settings-location-latitude"))
	p.longitude = newNumber(k, p.coordinate(longitudeAxis), longitudeAxis.span)
	p.longitude.root.SetAccessibleName(t.Get("settings-location-longitude"))
	coords := newReflow(widget.Current().Spacing)
	for _, part := range []struct {
		key string
		n   *number
	}{{"settings-location-latitude", p.latitude}, {"settings-location-longitude", p.longitude}} {
		pair := gapBox(widget.Row)
		pair.AppendAligned(k.label(t.Get(part.key), css.DimLabel), false, widget.AlignCenter)
		pair.AppendAligned(part.n.widget(), false, widget.AlignCenter)
		coords.add(pair, false, widget.AlignCenter)
	}
	p.manual = gapBox(widget.Column)
	p.manual.Append(p.city, false)
	p.manual.Append(coords, false)
	p.root.Append(p.manual, false)
	p.notice = k.inlineState()
	p.root.Append(p.notice.widget(), false)
	p.problem = k.inlineState()
	p.root.Append(p.problem.widget(), false)
	async(k, func() placesResult { list, err := places(); return placesResult{list, err} }, p.listed)
	p.refresh()
	return p
}

type placesResult struct {
	list []zonePlace
	err  error
}

func (p *locationPicker) listed(r placesResult) {
	p.places = r.list
	p.city.SetEnabled(len(r.list) > 0)
	if r.err != nil {
		p.notice.Unavailable(symbolic.Globe, locale.T().Get("settings-location-no-cities"), r.err)
		return
	}
	p.notice.Clear()
}

func (p *locationPicker) current() (geo.Place, bool, error) {
	a, err := p.slot.get()
	place, pinned := a.Pinned()
	return place, pinned, err
}

func (p *locationPicker) refresh() {
	place, pinned, err := p.current()
	if err != nil {
		p.slot.unread(err)
		return
	}
	p.problem.Clear()
	if pinned {
		p.choosing = false
	}
	if p.automatic != nil {
		p.syncing = true
		p.automatic.SetOn(!pinned)
		p.syncing = false
	}
	p.manual.SetVisible(pinned || p.choosing)
	p.showCity(placeLabel(place, pinned))
	p.latitude.refresh()
	p.longitude.refresh()
}

func (p *locationPicker) showCity(text string) {
	p.cityLabel = text
	p.cityText.SetLabel(text)
}

func placeLabel(place geo.Place, pinned bool) string {
	t := locale.T()
	switch {
	case !pinned:
		return t.Get("settings-location-choose")
	case place.Name() != "":
		return place.Name()
	}
	at := place.Coordinates()
	return t.Get("settings-location-unnamed", i18n.Float("latitude", at.Latitude()), i18n.Float("longitude", at.Longitude()))
}

func (p *locationPicker) switched(on bool) {
	if p.syncing {
		return
	}
	if on {
		p.choosing = false
		if err := p.slot.set(config.AutoPlace{}); err != nil {
			p.fail(err)
		}
		p.refresh()
		return
	}
	p.choosing = true
	p.refresh()
	p.openCities()
}

func (p *locationPicker) openCities() {
	if p.k.pickers == nil || len(p.places) == 0 {
		return
	}
	opts := make([]choice, len(p.places))
	for i, z := range p.places {
		opts[i] = choice{value: z.zone, label: z.place.Name()}
	}
	p.picker = openChoicePicker(p.k, p.city, opts, p.pickZone)
}

func (p *locationPicker) pickZone(zone string) {
	for _, z := range p.places {
		if z.zone == zone {
			p.pin(z.place)
			return
		}
	}
	p.fail(fmt.Errorf("no city for the zone %q", zone))
}

func (p *locationPicker) pin(place geo.Place) {
	at := place.Coordinates()
	rounded, err := geo.NewCoordinates(roundDegrees(at.Latitude()), roundDegrees(at.Longitude()))
	if err != nil {
		p.fail(err)
		return
	}
	if err := p.slot.set(config.PinPlace(geo.NewPlace(place.Name(), rounded))); err != nil {
		p.fail(err)
		return
	}
	p.refresh()
}

func roundDegrees(v float64) float64 {
	scale := math.Pow10(locationDigits)
	return math.Round(v*scale) / scale
}

func (p *locationPicker) fail(err error) {
	p.problem.Error(locale.T().Get("settings-location-not-saved"), err, nil)
}

// coordinateAxis is one of a place's coordinates: its spin's span, its
// degrees in a place, and a place's coordinates with it moved.
type coordinateAxis struct {
	span spinRange
	of   func(geo.Coordinates) float64
	with func(at geo.Coordinates, degrees float64) (lat, lon float64)
}

var (
	latitudeAxis = coordinateAxis{
		span: spinRange{lo: -90, hi: 90, step: locationStep, digits: locationDigits},
		of:   geo.Coordinates.Latitude,
		with: func(at geo.Coordinates, degrees float64) (float64, float64) { return degrees, at.Longitude() },
	}
	longitudeAxis = coordinateAxis{
		span: spinRange{lo: -180, hi: 180, step: locationStep, digits: locationDigits},
		of:   geo.Coordinates.Longitude,
		with: func(at geo.Coordinates, degrees float64) (float64, float64) { return at.Latitude(), degrees },
	}
)

func (p *locationPicker) coordinate(axis coordinateAxis) slot[float64] {
	return slot[float64]{
		read: func() (float64, bool, error) {
			place, pinned, err := p.current()
			if err != nil || !pinned {
				return 0, err == nil, err
			}
			return axis.of(place.Coordinates()), true, nil
		},
		write: func(degrees float64) error {
			place, _, err := p.current()
			if err != nil {
				return err
			}
			at, err := geo.NewCoordinates(axis.with(place.Coordinates(), degrees))
			if err != nil {
				p.fail(err)
				return err
			}
			if err := p.slot.set(config.PinPlace(geo.NewPlace("", at))); err != nil {
				p.fail(err)
				return err
			}
			p.problem.Clear()
			p.showCity(placeLabel(geo.NewPlace("", at), true))
			return nil
		},
		drop: p.slot.unset,
		say:  p.slot.unread,
	}
}
