package settings

import (
	"slices"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/desktopentry"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/opener"
	"github.com/stubbedev/lys/desktop/spawn"
	"github.com/stubbedev/lys/settings/internal/locale"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

const (
	webEnginePath = "launcher.search.web-engine"
	webURLPath    = "launcher.search.web-url"
)

const webSearchSample = "lys desktop"

// openWithDefaultApp opens a URI in its default app as apps resolves
// it, started through sp.
func openWithDefaultApp(apps *opener.Index, sp *spawn.Spawner) func(uri string) error {
	return func(uri string) error {
		return apps.Wait().Open(uri, desktopentry.LaunchContext{Spawner: sp})
	}
}

type webEngine struct{ name, url string }

var webEngines = []webEngine{
	{"DuckDuckGo", "https://duckduckgo.com/?q={query}"},
	{"Google", "https://www.google.com/search?q={query}"},
	{"Bing", "https://www.bing.com/search?q={query}"},
	{"Brave Search", "https://search.brave.com/search?q={query}"},
	{"Startpage", "https://www.startpage.com/do/search?query={query}"},
	{"Ecosia", "https://www.ecosia.org/search?q={query}"},
	{"Kagi", "https://kagi.com/search?q={query}"},
	{"Qwant", "https://www.qwant.com/?q={query}"},
}

type webEngineEditor struct {
	onBox
	k       *kit
	name    slot[string]
	url     slot[string]
	pick    *widget.Dropdown
	custom  *widget.Box
	inputs  []*liveText
	tried   *widget.Label
	problem *inlineState
	chosen  bool
	syncing bool
}

var webEngineRow rowOpt = func(r *rowSpec) {
	r.also = []string{webURLPath}
	r.editor = func(k *kit, s valuePlace, _ config.FieldMeta) control {
		return newWebEngineEditor(k, slotOf[string](s), slotAt[string](k.store, webURLPath))
	}
}

func newWebEngineEditor(k *kit, name, url slot[string]) *webEngineEditor {
	t := locale.T()
	labels := make([]string, 0, len(webEngines)+1)
	for _, e := range webEngines {
		labels = append(labels, e.name)
	}
	labels = append(labels, t.Get("settings-web-engine-custom"))
	e := &webEngineEditor{k: k, name: name, url: url}
	e.root = rootBox{gapBox(widget.Column), owned{e}}
	e.root.AddClass("web-engine-editor")
	e.pick = widget.NewDropdown(widget.TextFace{Font: k.face, Px: k.textPx()}, labels, 0)
	e.pick.SetAccessibleName(t.Get("settings-web-engine-pick"))
	e.pick.OnSelect = e.choose
	e.custom = gapBox(widget.Column)
	for _, f := range []struct {
		s           slot[string]
		label, hint string
	}{{name, "settings-web-engine-name", "Searx"}, {url, "settings-web-engine-url", "https://example.org/search?q={query}"}} {
		in := newLiveText(k, f.s, f.hint)
		in.root.SetAccessibleName(t.Get(f.label))
		line := gapBox(widget.Row)
		line.AppendAligned(k.label(t.Get(f.label), cardFormClasses.label, css.Caption), false, widget.AlignCenter)
		line.Append(in.widget(), true)
		e.custom.Append(line, false)
		e.inputs = append(e.inputs, in)
	}
	e.tried = k.note("", "format-preview")
	e.tried.SetVisible(false)
	e.problem = k.inlineState()
	e.custom.AppendAligned(k.secondaryButton(t.Get("settings-web-engine-test"), e.test), false, widget.AlignStart)
	e.custom.Append(e.tried, false)
	e.custom.Append(e.problem.widget(), false)
	e.root.Append(e.pick, false)
	e.refresh()
	return e
}

// fit holds the engine's choice in the card's control column, beside
// the page's other choices.
func (e *webEngineEditor) fit() widget.ItemControlFit { return widget.ItemControlColumn }

// below is a custom engine's name, address and test, under the row's
// line.
func (e *webEngineEditor) below() widget.Widget { return e.custom }

func (e *webEngineEditor) known() int {
	cur := webEngine{e.name.shown(), e.url.shown()}
	return slices.Index(webEngines, cur)
}

func (e *webEngineEditor) choose(i int) {
	if e.syncing {
		return
	}
	if i >= len(webEngines) {
		e.chosen = true
		e.refresh()
		return
	}
	e.chosen = false
	if e.url.set(webEngines[i].url) == nil {
		e.name.commit(e, webEngines[i].name)
	}
	e.refresh()
}

func (e *webEngineEditor) refresh() {
	i := e.known()
	custom := i < 0 || e.chosen
	if custom {
		i = len(webEngines)
	}
	e.syncing = true
	e.pick.SetSelected(i)
	e.syncing = false
	e.custom.SetVisible(custom)
	for _, in := range e.inputs {
		in.refresh()
	}
}

func (e *webEngineEditor) test() {
	t := locale.T()
	e.problem.Clear()
	e.tried.SetVisible(true)
	target, ok := config.FillQueryURL(e.url.shown(), webSearchSample)
	if !ok {
		e.tried.SetText(t.Get("settings-web-engine-no-query", i18n.Str("token", config.QueryToken)))
		return
	}
	async(e.k, func() error { return e.k.openURI(target) }, func(err error) {
		e.tried.SetVisible(err == nil)
		e.tried.SetText(t.Get("settings-web-engine-tested", i18n.Str("query", webSearchSample), i18n.Str("url", target)))
		e.problem.Result(t.Get("settings-web-engine-test-failed"), err)
	})
}
