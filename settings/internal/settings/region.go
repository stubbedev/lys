package settings

import (
	"cmp"
	"context"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/lib/glibclocale"
	"github.com/stubbedev/lys/lib/locale1"
	"github.com/stubbedev/lys/lib/posixlocale"
	"github.com/stubbedev/lys/settings/internal/locale"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

const (
	regionID      = "region"
	localeName    = locale1.BusName
	localePath    = locale1.Path
	previewNumber = 123456789
	previewPrice  = 123450
	previewScale  = 2
)

var regionLinks = []pageLink{{"wm-keyboard", "settings-region-link-keyboard-detail"}}

var userFormats = []string{posixlocale.Time, posixlocale.Numeric, posixlocale.Monetary, posixlocale.Measurement, posixlocale.Paper}

func regionPage(*config.Config) pageSpec {
	return pageSpec{
		id: regionID, navKey: "settings-nav-region", icon: symbolic.Globe,
		header:  "settings-page-region",
		footer:  regionFooter,
		related: linksTo(regionLinks...),
		panel: []panelSetting{
			{"region.lc-time", "settings-region-lc-time", "settings-section-region-formats"},
			{"region.lc-numeric", "settings-region-lc-numeric", "settings-section-region-formats"},
			{"region.lc-monetary", "settings-region-lc-monetary", "settings-section-region-formats"},
			{"region.lc-measurement", "settings-region-lc-measurement", "settings-section-region-formats"},
			{"region.lc-paper", "settings-region-lc-paper", "settings-section-region-formats"},
			{"region.language", "settings-region-language", "settings-section-region-system"},
			{"region.keymap", "settings-region-keymap", "settings-section-region-system"},
			{"region.keyboard-layout", "settings-region-layout", "settings-section-region-system"},
		},
	}
}

func fixedChoices(items []choice) lister {
	return func() []choice { return slices.Clone(items) }
}

func listLocales(src glibclocale.Source) ([]string, error) {
	names, err := src.List()
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(names, func(name string) bool {
		return name == "C" || name == "POSIX" || strings.HasPrefix(name, "C.")
	}), nil
}

type formatsPreview struct{ date, number, price, units string }

type formatLocales struct{ time, numeric, monetary, measurement, paper string }

type paperSize struct {
	width, height uint32
	name          string
}

var paperSizes = []paperSize{
	{210, 297, "A4"},
	{297, 420, "A3"},
	{148, 210, "A5"},
	{216, 279, "settings-region-paper-letter"},
	{216, 356, "settings-region-paper-legal"},
}

func paperName(w, h uint32) string {
	t := locale.T()
	i := slices.IndexFunc(paperSizes, func(s paperSize) bool { return s.width == w && s.height == h })
	switch {
	case i < 0:
		return t.Get("settings-region-paper-millimetres", i18n.Str("width", strconv.FormatUint(uint64(w), 10)), i18n.Str("height", strconv.FormatUint(uint64(h), 10)))
	case strings.HasPrefix(paperSizes[i].name, "settings-"):
		return t.Get(paperSizes[i].name)
	}
	return paperSizes[i].name
}

func measurementName(m glibclocale.Measurement) string {
	if m == glibclocale.USCustomary {
		return locale.T().Get("settings-region-measurement-us")
	}
	return locale.T().Get("settings-region-measurement-metric")
}

func previewUnits(src glibclocale.Source, measurementLocale, paperLocale string) (string, error) {
	m, err := src.Measurement(measurementLocale)
	if err != nil {
		return "", err
	}
	p, err := src.Paper(paperLocale)
	if err != nil {
		return "", err
	}
	return locale.T().Get("settings-region-preview-units", i18n.Str("measurement", measurementName(m)), i18n.Str("paper", paperName(p.Millimetres()))), nil
}

func previewFormats(src glibclocale.Source, l formatLocales, at time.Time) (formatsPreview, error) {
	lt, err := src.Time(l.time)
	if err != nil {
		return formatsPreview{}, err
	}
	date, err := lt.Format("%c", at)
	if err != nil {
		return formatsPreview{}, err
	}
	numeric, err := src.Numeric(l.numeric)
	if err != nil {
		return formatsPreview{}, err
	}
	monetary, err := src.Monetary(l.monetary)
	if err != nil {
		return formatsPreview{}, err
	}
	units, err := previewUnits(src, l.measurement, l.paper)
	if err != nil {
		return formatsPreview{}, err
	}
	return formatsPreview{date: date, number: numeric.Format(previewNumber, previewScale), price: monetary.Format(previewPrice, previewScale, numeric), units: units}, nil
}

func regionFormats(k *kit, lang func() string) (widget.Widget, func()) {
	t := locale.T()
	state := k.cardState()
	conf, err := k.host.localeConf()
	if err != nil {
		state.Unavailable(symbolic.Globe, t.Get("settings-region-formats-unreadable"), err)
		return state.lone(), func() {}
	}
	preview := k.note("")
	units := k.note("")
	formatsProblem := k.inlineState()
	head := widget.NewBox(widget.Column, widget.Current().Spacing/2, 0)
	head.Append(preview, false)
	head.Append(units, false)
	head.Append(formatsProblem.widget(), false)
	formats := widget.NewItemGroup(newInsetRow(head).widget(), state.widget())
	formats.SetLazy(true)
	showPreview := func() {
		values, _, err := conf.read()
		if err != nil {
			head.SetVisible(false)
			state.Unavailable(symbolic.Globe, t.Get("settings-region-formats-unreadable"), err)
			return
		}
		pick := func(key string) string { return cmp.Or(values[key], lang(), "C") }
		pv, err := previewFormats(k.host.locales, formatLocales{pick(posixlocale.Time), pick(posixlocale.Numeric), pick(posixlocale.Monetary), pick(posixlocale.Measurement), pick(posixlocale.Paper)}, k.clock.Now())
		head.SetVisible(err == nil)
		if err != nil {
			state.Error(t.Get("settings-region-preview-failed"), err, nil)
			return
		}
		state.Clear()
		preview.SetText(t.Get("settings-region-preview", i18n.Str("date", pv.date), i18n.Str("number", pv.number), i18n.Str("price", pv.price)))
		units.SetText(pv.units)
	}
	async(k, func() localesListing {
		locales, err := k.locales().get()
		return localesListing{locales, err}
	}, func(l localesListing) {
		if l.err != nil {
			state.Unavailable(symbolic.Globe, t.Get("settings-region-locales-unreadable"), l.err)
			return
		}
		values, _, err := conf.read()
		if err != nil {
			state.Unavailable(symbolic.Globe, t.Get("settings-region-formats-unreadable"), err)
		}
		labels := append([]string{t.Get("settings-region-same")}, l.locales.labels...)
		for _, key := range userFormats {
			dd := newDropdownPick(k, labels, l.locales.index(values[key])+1)
			dd.SetAccessibleName(key)
			dd.OnSelect = func(i int) {
				value := ""
				if i > 0 {
					value = l.locales.names[i-1]
				}
				formatsProblem.Result(t.Get("settings-region-format-not-saved"), conf.write(key, value))
				showPreview()
			}
			formats.AppendDeferred(func() widget.Widget {
				return k.row(t.Get("settings-region-"+strings.ToLower(strings.ReplaceAll(key, "_", "-"))), "").withControl(dd)
			})
		}
		showPreview()
	})
	return formats, showPreview
}

func regionFooter(k *kit) widget.Widget {
	t := locale.T()
	p := newSysPanel(k, localeName, localePath, symbolic.Globe)
	lang := func() string {
		for _, kv := range sysProp[[]string](p, "Locale") {
			if v, ok := strings.CutPrefix(kv, posixlocale.LangEnv+"="); ok {
				return v
			}
		}
		return ""
	}
	formats, showPreview := regionFormats(k, lang)
	openSysPanel(p, func(context.Context, sysService) (regionLists, error) {
		locales, err := k.locales().get()
		return regionLists{locales: locales, keymaps: k.host.consoleKeymaps()}, err
	}, func(lists regionLists) {
		locales, keymaps := lists.locales, lists.keymaps
		language := newDropdownPick(k, locales.labels, max(locales.index(lang()), 0))
		language.SetAccessibleName(t.Get("settings-region-language"))
		language.OnSelect = func(i int) {
			if i >= 0 && i < len(locales.names) {
				p.do("SetLocale", []string{posixlocale.LangEnv + "=" + locales.names[i]}, interactive)
			}
		}
		keymap := newChoiceEditor(k, keptSlot(func() string { return sysProp[string](p, "VConsoleKeymap") }, func(keymap string) {
			p.do("SetVConsoleKeyboard", keymap, "", false, interactive)
		}), choiceSpec{list: fixedChoices(keymaps), known: func(current string, items []choice) bool { return hasValue(items, current) }})
		layout := k.label("", css.Caption, css.DimLabel)
		copyLayout := k.secondaryButton(t.Get("settings-region-copy-layout"), func() {
			kb := wmKeyboard(k)
			p.do("SetX11Keyboard", kb.layout, kb.model, kb.variant, kb.options, false, interactive)
		})
		copyLayout.SetEnabled(k.parts.wm)
		rows := widget.NewItemGroup()
		rows.Append(k.keyRow("settings-region-language").withControl(language))
		rows.Append(k.keyRow("settings-region-keymap").withControl(keymap.widget()))
		rows.Append(k.keyRow("settings-region-layout").withActions(layout).withControl(copyLayout))
		refresh := func() {
			if i := locales.index(lang()); i >= 0 && language.Selected() != i {
				language.show(i)
			}
			keymap.refresh()
			layout.SetText(i18n.Detail(sysProp[string](p, "X11Layout"), sysProp[string](p, "X11Variant"), sysProp[string](p, "X11Options")))
			showPreview()
		}
		p.refresh = refresh
		refresh()
		p.body.Append(rows, false)
	})
	content := sectionStack()
	content.Append(newSection(k, "settings-section-region-formats", formats), false)
	content.Append(newSection(k, "settings-section-region-system", p.widget()), false)
	return closingOver(content, p.close).widget()
}

type regionLists struct {
	locales installedLocales
	keymaps []choice
}

type localesListing struct {
	locales installedLocales
	err     error
}

type keyboardNames struct{ layout, model, variant, options string }

func wmKeyboard(k *kit) keyboardNames {
	w, err := k.wmBackend()
	if err != nil {
		return keyboardNames{}
	}
	get := func(key string) string { return slotAt[string](w, "input.keyboard."+key).shown() }
	return keyboardNames{layout: get("layout"), model: get("model"), variant: get("variant"), options: get("options")}
}
