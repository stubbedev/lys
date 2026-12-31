package settings

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/model"
	"github.com/stubbedev/lys/agents/model/access"
	"github.com/stubbedev/lys/agents/model/catalogue"
	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/settings/internal/locale"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

const (
	launcherAIPageID       = "launcher-ai"
	launcherSourcesPageID  = "launcher-sources"
	launcherAIPath         = "launcher.search.ai"
	launcherAIProviderPath = "launcher.search.ai.provider"

	launcherAIBackendPath     = "launcher.search.ai.backend"
	launcherAIDefaultModel    = "launcher.search.ai.default-model"
	launcherAIRecentModels    = "launcher.search.ai.recent-models"
	launcherAITimeoutPath     = "launcher.search.ai.timeout-seconds"
	launcherAICommandsPath    = "launcher.search.ai.commands"
	launcherAIModelUseLimit   = 12
	aiProviderKeyInputTimeout = 20 * time.Second
)

func launcherAIPage(*config.Config) pageSpec {
	return pageSpec{
		id: launcherAIPageID, navKey: "settings-nav-launcher-ai-page", icon: symbolic.MessageCircle,
		header: "settings-page-launcher-ai",
		sections: []sectionSpec{
			{title: "settings-section-launcher-ai-providers", rows: []rowSpec{
				launcherAIProvidersRow(),
				field(launcherAIProviderPath, withKey("settings-launcher-ai-default-provider"), hinted(func() string {
					return locale.T().Get("settings-launcher-ai-default-provider-placeholder")
				})),
				field(launcherAIBackendPath, withKey("settings-launcher-ai-default-backend"), hinted(func() string {
					return locale.T().Get("settings-launcher-ai-default-backend-placeholder")
				})),
				field(launcherAIDefaultModel, withKey("settings-launcher-ai-default-model"), hinted(func() string {
					return locale.T().Get("settings-launcher-ai-default-model-placeholder")
				})),
				field(launcherAIRecentModels, withKey("settings-launcher-ai-recent-models"), hintedList("settings-launcher-ai-model-ref-placeholder")),
				field(launcherAITimeoutPath, withKey("settings-launcher-ai-timeout")),
			}},
			{title: "settings-section-launcher-ai-commands", rows: []rowSpec{
				field(launcherAICommandsPath, withKey("settings-launcher-ai-commands"), cardRow(aiCommandCards)),
			}},
		},
		related: linksTo(
			pageLink{"launcher-modes", "settings-launcher-link-modes"},
			pageLink{launcherSourcesPageID, "settings-launcher-link-sources"},
		),
	}
}

func launcherAIProvidersRow() rowSpec {
	return field(config.AIProvidersPath, withKey("settings-launcher-ai-providers"), func(r *rowSpec) {
		r.fullWidth, r.action = true, true
		r.editor = func(k *kit, s valuePlace, _ config.FieldMeta) control {
			return newAIProviders(k, aiProvidersSlot(k.store, s))
		}
	})
}

var aiCommandForm = formOf(config.LauncherAICommand{})

var aiCommandCards = cardSpec{
	identity: aiCommandForm.identity("name"),
	fields: []cardField{
		filled(aiCommandForm.with("prompt", newLiveTextArea)),
		aiCommandForm.with("keyword", liveTextEditor),
	},
	blank:      func() map[string]any { return map[string]any{"name": ""} },
	keep:       keyed("name"),
	addKey:     "settings-launcher-ai-command-add",
	searchable: true,
}

// aiProviders is the provider registry editor: one row per provider, with
// add, edit, test and remove.
type aiProviders struct {
	onBox
	k       *kit
	slot    slot[map[string]config.LauncherAIProvider]
	rows    *widget.ItemGroup
	shown   map[string]config.LauncherAIProvider
	state   *cardState
	add     *widget.Button
	outcome *inlineState
}

func newAIProviders(k *kit, s slot[map[string]config.LauncherAIProvider]) *aiProviders {
	a := &aiProviders{k: k, slot: s, rows: widget.NewItemGroup(), state: k.cardState(), outcome: k.inlineState()}
	a.root = rootBox{gapBox(widget.Column), owned{a}}
	a.root.AddClass("ai-providers")
	a.add = k.listAddButton("settings-launcher-ai-provider-add", func() { a.openForm("", nil) })
	a.root.Append(a.rows, false)
	a.root.Append(a.outcome.widget(), false)
	a.root.AppendAligned(a.add, false, widget.AlignStart)
	a.draw(a.slot.shown())
	return a
}

func (a *aiProviders) refresh() {
	if providers := a.slot.shown(); !reflect.DeepEqual(providers, a.shown) {
		a.draw(providers)
	}
}

// aiProvidersSlot is the provider registry, at at in s.
func aiProvidersSlot(s store, at valuePlace) slot[map[string]config.LauncherAIProvider] {
	return slot[map[string]config.LauncherAIProvider]{
		at: at,
		read: func() (map[string]config.LauncherAIProvider, bool, error) {
			return maps.Clone(s.config(config.AIProvidersPath).Launcher.Search.AI.ProviderMap()), true, nil
		},
		write: func(providers map[string]config.LauncherAIProvider) error { return at.set(config.Encode(providers)) },
	}
}

func (a *aiProviders) draw(providers map[string]config.LauncherAIProvider) {
	t := locale.T()
	a.shown = providers
	a.rows.Clear()
	if len(providers) == 0 {
		a.rows.Append(a.state.widget())
		a.state.Empty(symbolic.MessageCircle, t.Get("settings-launcher-ai-providers-empty"))
		return
	}
	for _, id := range slices.Sorted(maps.Keys(providers)) {
		a.rows.Append(a.providerRow(id, providers[id]))
	}
}

func (a *aiProviders) providerRow(id string, p config.LauncherAIProvider) *settingRow {
	t := locale.T()
	row := a.k.row(id, i18n.Detail(string(p.Type), p.BaseURLOrDefault(), p.DefaultModelID()))
	row.AddClass("ai-provider")
	row.SetMedia(a.k.icon(symbolic.MessageCircle), widget.MediaTile)
	row.withActions(
		a.k.secondaryButton(t.Get("settings-launcher-ai-test"), func() { a.test(id, p) }),
		a.k.iconButton(symbolic.Pencil, "settings-launcher-ai-provider-edit", func() { a.openForm(id, &p) }),
	)
	row.withControl(a.k.removeButton("settings-launcher-ai-provider-remove", func() { a.askRemove(id) }))
	return row
}

func (a *aiProviders) openForm(editing string, p *config.LauncherAIProvider) {
	t := locale.T()
	f := newAIProviderForm(a, editing, p)
	title := t.Get("settings-launcher-ai-provider-add-title")
	if editing != "" {
		title = t.Get("settings-launcher-ai-provider-edit-title", i18n.Str("name", editing))
	}
	_, err := a.k.openDialog("set up an AI provider", dialogSpec{
		title:    title,
		width:    passwordDialogWidth + 80,
		content:  f.widget(),
		focus:    f.id,
		apply:    t.Get("settings-launcher-ai-provider-save"),
		submit:   func(closeDialog func()) { f.submit(closeDialog) },
		onClosed: f.closed,
	})
	if err != nil {
		a.outcome.Error(t.Get("settings-launcher-ai-save-failed"), err, nil)
	}
}

func (a *aiProviders) askRemove(id string) {
	err := a.k.confirm("remove an AI provider", "settings-launcher-ai-provider-remove", func() { a.remove(id) }, i18n.Str("name", id))
	if err != nil {
		a.outcome.Error(locale.T().Get("settings-launcher-ai-provider-remove-failed"), err, nil)
	}
}

func (a *aiProviders) remove(id string) {
	providers := a.slot.shown()
	delete(providers, id)
	if err := a.slot.set(providers); err != nil {
		a.outcome.Error(locale.T().Get("settings-launcher-ai-provider-remove-failed"), err, nil)
		return
	}
	a.outcome.Clear()
	a.refresh()
	a.forget(id)
}

// forget removes what the provider with id was asked with.
func (a *aiProviders) forget(id string) {
	async(a.k, func() error {
		return a.k.changeAccess(func(ctx context.Context, to *access.Access) error { return to.Forget(ctx, id) })
	}, func(err error) {
		if err != nil {
			a.outcome.Error(locale.T().Get("settings-launcher-ai-key-remove-failed"), err, nil)
		}
	})
}

func (a *aiProviders) test(id string, p config.LauncherAIProvider) {
	if err := usableAIProvider(id, p); err != nil {
		a.outcome.Error(locale.T().Get("settings-launcher-ai-provider-invalid"), err, nil)
		return
	}
	a.outcome.Loading(locale.T().Get("settings-launcher-ai-testing"))
	timeout := a.k.aiProviderTimeout(p)
	async(a.k, func() aiModelsResult { return aiProviderModels(p, a.k.accessTo(id, p), timeout) }, func(r aiModelsResult) {
		if r.err != nil {
			a.outcome.Error(locale.T().Get("settings-launcher-ai-test-failed"), r.err, nil)
			return
		}
		a.outcome.Empty("", locale.T().Get("settings-launcher-ai-test-ok", i18n.Int("count", int64(len(r.models)))))
	})
}

func (a *aiProviders) commitProvider(oldID, id string, p config.LauncherAIProvider, closeDialog func()) error {
	providers := a.slot.shown()
	old, hadOld := providers[oldID]
	if oldID != "" && oldID != id {
		delete(providers, oldID)
	}
	providers[id] = p
	if err := a.slot.set(providers); err != nil {
		return err
	}
	var unrecorded error
	if p.DefaultModel != "" && (!hadOld || oldID != id || old.DefaultModel != p.DefaultModel) {
		unrecorded = a.k.recordAIModelUse(id, p.DefaultModel)
	}
	a.outcome.Result(locale.T().Get("settings-launcher-ai-model-not-recorded"), unrecorded)
	a.refresh()
	if closeDialog != nil {
		closeDialog()
	}
	return nil
}

type aiModelsResult struct {
	models []string
	err    error
}

func (k *kit) aiProviderTimeout(p config.LauncherAIProvider) time.Duration {
	if p.TimeoutSeconds > 0 {
		return time.Duration(p.TimeoutSeconds) * time.Second
	}
	cfg := k.store.svc.Config()
	if cfg.Launcher.Search.AI.TimeoutSeconds > 0 {
		return time.Duration(cfg.Launcher.Search.AI.TimeoutSeconds) * time.Second
	}
	return 60 * time.Second
}

// recordAIModelUse puts provider/model first in the recently used models,
// keeping at most launcherAIModelUseLimit, and fills the default model
// when it is empty.
func (k *kit) recordAIModelUse(providerID, modelID string) error {
	ref := config.AIModelRef(providerID, modelID)
	if ref == "" {
		return nil
	}
	recentModels, defaultModel := slotAt[[]string](k.store, launcherAIRecentModels), slotAt[string](k.store, launcherAIDefaultModel)
	recent, recentErr := recentModels.get()
	cur, curErr := defaultModel.get()
	if err := errors.Join(recentErr, curErr); err != nil {
		return err
	}
	recent = slices.DeleteFunc(recent, func(s string) bool { return s == ref })
	recent = append([]string{ref}, recent...)
	if len(recent) > launcherAIModelUseLimit {
		recent = recent[:launcherAIModelUseLimit]
	}
	if err := recentModels.set(recent); err != nil {
		return err
	}
	cur = strings.TrimSpace(cur)
	_, curModel, split := config.SplitAIModelRef(cur)
	if cur == "" || (split && strings.HasPrefix(cur, providerID+"/") && curModel != "") {
		return defaultModel.set(ref)
	}
	return nil
}

// aiModelEntry is one model row of the provider form.
type aiModelEntry struct {
	row                       *widget.Box
	id, context, capabilities *widget.Entry
	price                     [len(aiPriceKeys)]*widget.Entry
}

// aiPriceKeys are the labels of the rates of a price: what is read, written,
// read from the cache and put there.
var aiPriceKeys = [...]string{
	"settings-launcher-ai-model-price-input", "settings-launcher-ai-model-price-output",
	"settings-launcher-ai-model-price-cache-read", "settings-launcher-ai-model-price-cache-write",
}

func formatRate(dollars float64) string { return strconv.FormatFloat(dollars, 'f', -1, 64) }

// showKnown has the empty fields of e say what is known of its model.
func (e *aiModelEntry) showKnown(known model.Info) {
	t := locale.T()
	context := t.Get("settings-launcher-ai-model-context-limit")
	if known.Window > 0 {
		context = strconv.Itoa(known.Window)
	}
	e.context.SetPlaceholder(context)
	var rates [len(aiPriceKeys)]string
	if p := known.Price; p != nil {
		for i, m := range []agentsapi.Money{p.Input, p.Output, p.CacheRead, p.CacheWrite} {
			rates[i] = formatRate(m.Dollars())
		}
	}
	for i, entry := range e.price {
		entry.SetPlaceholder(rates[i])
	}
}

// showPrice fills in what the config says that the model costs.
func (e *aiModelEntry) showPrice(p config.LauncherAIModelPrice) {
	for i, rate := range []*float64{&p.Input, &p.Output, p.CacheRead, p.CacheWrite} {
		if rate != nil {
			e.price[i].SetText(formatRate(*rate))
		}
	}
}

// priced is the price that e has, nil when it has none.
func (e *aiModelEntry) priced() (*config.LauncherAIModelPrice, error) {
	var rates [len(aiPriceKeys)]*float64
	none := true
	for i, entry := range e.price {
		text := strings.TrimSpace(entry.Text())
		if text == "" {
			continue
		}
		rate, err := strconv.ParseFloat(strings.Replace(text, ",", ".", 1), 64)
		if err != nil {
			return nil, fmt.Errorf("the price %q is not a number", text)
		}
		rates[i], none = &rate, false
	}
	if none {
		return nil, nil
	}
	if rates[0] == nil || rates[1] == nil {
		return nil, errors.New("the price of input or output is missing")
	}
	return &config.LauncherAIModelPrice{Input: *rates[0], Output: *rates[1], CacheRead: rates[2], CacheWrite: rates[3]}, nil
}

// aiProviderForm edits one provider: id, type, base URL, headers, model
// discovery, its models and the picked default model, timeout and API key.
type aiProviderForm struct {
	onBox
	owner    *aiProviders
	k        *kit
	editing  string
	id       *widget.Entry
	kind     *choicePick
	kinds    []config.LauncherProviderType
	region   *choicePick
	inRegion *settingRow
	// own are the entries that only the providers of one type have.
	own      []aiOwnEntry
	version  *widget.Entry
	project  *widget.Entry
	location *widget.Entry
	signing  *aiSignIn
	// saved is the id that the provider was saved with, "" for not saved.
	saved    string
	baseURL  *widget.Entry
	headers  *widget.TextArea
	discover *widget.Switch
	http1    *widget.Switch
	models   *widget.Box
	entries  []*aiModelEntry
	pick     *choicePick
	defaultM string
	recent   *widget.Entry
	timeout  *widget.Entry
	key      *widget.Entry
	keyRow   *settingRow
	addBtn   *widget.Button
	testBtn  *widget.Button
	messages *inlineState
	busy     bool
}

func newAIProviderForm(owner *aiProviders, editing string, p *config.LauncherAIProvider) *aiProviderForm {
	t := locale.T()
	k := owner.k
	f := &aiProviderForm{
		owner: owner, k: k, editing: editing,
		kinds: config.LauncherProviderTypes(),
	}
	f.root = rootBox{gapBox(widget.Column), owned{f}}
	f.root.AddClass("ai-provider-form")
	rows := widget.NewItemGroup()
	field := func(labelKey, value string) (*widget.Entry, *settingRow) {
		e := k.entry()
		e.SetAccessibleName(t.Get(labelKey))
		e.SetText(value)
		row := dialogField(k.row(t.Get(labelKey), ""), e)
		rows.Append(row)
		return e, row
	}
	text := func(labelKey, value string) *widget.Entry {
		e, _ := field(labelKey, value)
		return e
	}
	if p == nil {
		rows.Append(f.readyRow())
	}
	f.id = text("settings-launcher-ai-provider-id", editing)
	if editing != "" {
		f.id.SetPlaceholder(editing)
	}
	kindLabels := make([]string, len(f.kinds))
	for i, typ := range f.kinds {
		kindLabels[i] = t.Get(config.EnumLabelKey("LauncherProviderType", string(typ)))
	}
	selected := 0
	if p != nil {
		if i := slices.Index(f.kinds, p.Type); i >= 0 {
			selected = i
		}
	}
	f.kind = newDropdownPick(k, kindLabels, selected)
	f.kind.SetAccessibleName(t.Get("settings-launcher-ai-provider-type"))
	rows.Append(dialogField(k.row(t.Get("settings-launcher-ai-provider-type"), ""), f.kind))

	regions := []string{t.Get("settings-launcher-ai-region-none")}
	for _, r := range config.BedrockRegions() {
		regions = append(regions, string(r))
	}
	selected = 0
	if p != nil {
		selected = max(0, slices.Index(regions, string(p.Region)))
	}
	f.region = newDropdownPick(k, regions, selected)
	f.region.SetAccessibleName(t.Get("settings-launcher-ai-region"))
	f.inRegion = dialogField(k.row(t.Get("settings-launcher-ai-region"), ""), f.region)
	rows.Append(f.inRegion)

	was := config.LauncherAIProvider{}
	if p != nil {
		was = *p
	}
	ownText := func(of config.LauncherProviderType, labelKey, value string) *widget.Entry {
		e, row := field(labelKey, value)
		f.own = append(f.own, aiOwnEntry{of: of, entry: e, row: row})
		return e
	}
	f.version = ownText(config.ProviderAzure, "settings-launcher-ai-api-version", was.APIVersion)
	f.project = ownText(config.ProviderVertex, "settings-launcher-ai-project", was.Project)
	f.location = ownText(config.ProviderVertex, "settings-launcher-ai-location", was.Location)
	f.location.SetPlaceholder("global")

	base := was.BaseURL
	f.baseURL = text("settings-launcher-ai-base-url", base)
	f.baseURL.SetPlaceholder(t.Get("settings-launcher-ai-base-url-placeholder"))

	f.headers = widget.NewTextArea(widget.TextFace{Font: k.face, Px: k.textPx()}, 0)
	f.headers.SetWrap(false)
	f.headers.AddClass(css.Monospace)
	f.headers.SetAccessibleName(t.Get("settings-launcher-ai-headers"))
	f.headers.SetPlaceholder(t.Get("settings-launcher-ai-headers-placeholder"))
	if p != nil {
		f.headers.SetText(formatAIHeaders(p.Headers))
	}
	rows.Append(dialogField(k.row(t.Get("settings-launcher-ai-headers"), ""), f.headers))

	toggle := func(labelKey string, on func(config.LauncherAIProvider) bool) *widget.Switch {
		s := widget.NewSwitch(p != nil && on(*p))
		s.SetAccessibleName(t.Get(labelKey))
		rows.Append(dialogField(k.row(t.Get(labelKey), t.Attr(labelKey, "description")), s))
		return s
	}
	f.discover = toggle("settings-launcher-ai-discover-models", func(p config.LauncherAIProvider) bool { return p.DiscoverModels })
	f.http1 = toggle("settings-launcher-ai-http1-only", func(p config.LauncherAIProvider) bool { return p.HTTP1Only })

	f.models = gapBox(widget.Column)
	f.models.AddClass("ai-provider-models")
	modelHead := gapBox(widget.Row)
	modelHead.AppendAligned(k.label(t.Get("settings-launcher-ai-models"), itemTitle), true, widget.AlignCenter)
	f.addBtn = k.secondaryButton(t.Get("settings-launcher-ai-model-add"), f.offerModels)
	modelHead.AppendAligned(f.addBtn, false, widget.AlignCenter)
	f.root.Append(rows, false)
	f.root.Append(modelHead, false)
	f.root.Append(f.models, false)

	defaultRow := widget.NewItemGroup()
	f.pick = newDropdownPick(k, []string{t.Get("settings-launcher-ai-default-model-first")}, 0)
	f.pick.SetAccessibleName(t.Get("settings-launcher-ai-default-model"))
	f.pick.OnSelect = func(i int) {
		items := f.pick.Items()
		if i <= 0 || i >= len(items) {
			f.defaultM = ""
		} else {
			f.defaultM = items[i]
		}
	}
	defaultRow.Append(dialogField(k.row(t.Get("settings-launcher-ai-default-model"), ""), f.pick))
	f.root.Append(defaultRow, false)

	recent := ""
	if p != nil {
		recent = strings.Join(p.RecentModels, ", ")
	}
	f.recent = text("settings-launcher-ai-recent-models", recent)

	timeout := ""
	if p != nil && p.TimeoutSeconds > 0 {
		timeout = strconv.FormatUint(uint64(p.TimeoutSeconds), 10)
	}
	f.timeout = text("settings-launcher-ai-timeout", timeout)
	f.timeout.SetPlaceholder("60")

	rows2 := widget.NewItemGroup()
	f.key, f.keyRow = k.apiKeyField()
	if editing != "" {
		f.key.SetPlaceholder(t.Get("settings-launcher-ai-api-key-kept"))
	}
	rows2.Append(f.keyRow)
	f.signing = newAISignIn(f)
	rows2.Append(f.signing.row)
	f.root.Append(rows2, false)

	f.testBtn = k.secondaryButton(t.Get("settings-launcher-ai-test"), f.test)
	actions := gapBox(widget.Row)
	actions.AppendAligned(f.testBtn, false, widget.AlignCenter)
	f.root.Append(actions, false)
	f.messages = k.inlineState()
	f.root.Append(f.messages.widget(), false)

	if p != nil {
		f.defaultM = p.DefaultModel
		for _, m := range p.Models {
			f.appendModel(m)
		}
	}
	f.syncDefaultChoices()
	f.showKind()
	f.kind.OnSelect = func(int) {
		f.showKind()
		f.showKnown()
	}
	f.region.OnSelect = func(int) { f.showKnown() }
	f.baseURL.OnChanged = func(string) {
		f.showKind()
		f.showKnown()
	}
	return f
}

// aiOwnEntry is an entry that only the providers of one type have.
type aiOwnEntry struct {
	of    config.LauncherProviderType
	entry *widget.Entry
	row   *settingRow
}

// ownText is what is written into e, "" for a provider of another type.
func (f *aiProviderForm) ownText(e *widget.Entry) string {
	for _, own := range f.own {
		if own.entry == e && own.of == f.kindValue() {
			return strings.TrimSpace(e.Text())
		}
	}
	return ""
}

// known is the provider as far as it says whose models are meant.
func (f *aiProviderForm) known() config.LauncherAIProvider {
	return config.LauncherAIProvider{
		Type: f.kindValue(), Region: f.regionValue(), BaseURL: strings.TrimSpace(f.baseURL.Text()),
		APIVersion: f.ownText(f.version), Project: f.ownText(f.project), Location: f.ownText(f.location),
	}
}

// showKind shows what only some types of provider are asked for.
func (f *aiProviderForm) showKind() {
	kind := f.kindValue()
	bedrock := kind == config.ProviderBedrock
	f.inRegion.SetVisible(bedrock)
	for _, own := range f.own {
		own.row.SetVisible(own.of == kind)
	}
	f.keyRow.SetVisible(access.TakesKey(f.known()))
	f.signing.show()
	hint := ""
	if bedrock {
		hint = locale.T().Get("settings-launcher-ai-api-key-bedrock")
	}
	f.keyRow.SetDescription(hint)
}

// regionValue is the region picked for a provider that has one.
func (f *aiProviderForm) regionValue() config.BedrockRegion {
	i := f.region.Selected() - 1
	if regions := config.BedrockRegions(); f.kindValue() == config.ProviderBedrock && i >= 0 && i < len(regions) {
		return regions[i]
	}
	return ""
}

// access is what the provider p with id is asked with: the key typed into the
// form, else what is kept for id.
func (f *aiProviderForm) access(id string, p config.LauncherAIProvider) model.CredentialSource {
	if typed := f.typedKey(p); typed != "" {
		return access.Typed(typed)
	}
	return f.k.accessTo(id, p)
}

// typedKey is the key typed into the form, "" for a provider that takes none.
func (f *aiProviderForm) typedKey(p config.LauncherAIProvider) string {
	if !access.TakesKey(p) {
		return ""
	}
	return f.key.Text()
}

func (f *aiProviderForm) showKnown() {
	for _, e := range f.entries {
		e.showKnown(model.Known(f.known(), strings.TrimSpace(e.id.Text())))
	}
}

// offerModels asks the provider for its models and has one of them added. Those
// that lys knows of are offered where the provider cannot be asked yet, or does
// not say.
func (f *aiProviderForm) offerModels() {
	if f.busy {
		return
	}
	p := f.known()
	known := catalogue.At(catalogue.AddressOf(p))
	if p.BaseURLOrDefault() == "" || access.Takes(p, agentsapi.SignInKey) && f.typedKey(p) == "" && f.keptAs() == "" {
		f.offer(known)
		return
	}
	headers, err := parseAIHeaders(f.headers.Text())
	if err != nil {
		f.showProblem("settings-launcher-ai-bad-headers", err)
		return
	}
	p.Headers, p.HTTP1Only = headers, f.http1.On()
	t := locale.T()
	f.wait(t.Get("settings-launcher-ai-models-asked"))
	source, timeout := f.access(f.keptAs(), p), f.k.aiProviderTimeout(p)
	async(f.k, func() aiModelsResult { return aiProviderModels(p, source, timeout) }, func(r aiModelsResult) {
		f.waited()
		if r.err != nil {
			f.messages.Error(t.Get("settings-launcher-ai-models-failed"), r.err, nil)
			f.offer(known)
			return
		}
		f.messages.Clear()
		f.offer(listedAIModels(r.models, known))
	})
}

// wait has the form take nothing up until waited, and say why.
func (f *aiProviderForm) wait(why string) {
	f.busy = true
	f.testBtn.SetEnabled(false)
	f.addBtn.SetEnabled(false)
	f.messages.Loading(why)
}

func (f *aiProviderForm) waited() {
	f.busy = false
	f.testBtn.SetEnabled(true)
	f.addBtn.SetEnabled(true)
}

// listedAIModels are the models that a provider lists, with what is known of
// them, and those that nothing is known of last.
func listedAIModels(ids []string, known []catalogue.Model) []catalogue.Model {
	var out, unknown []catalogue.Model
	for _, id := range ids {
		if i := slices.IndexFunc(known, func(m catalogue.Model) bool { return m.ID == id }); i >= 0 {
			out = append(out, known[i])
		} else {
			unknown = append(unknown, catalogue.Model{ID: id})
		}
	}
	return append(out, unknown...)
}

// offer has one of models added, or another, of which there is nothing to choose
// where there are none.
func (f *aiProviderForm) offer(models []catalogue.Model) {
	t := locale.T()
	offered := []choice{{label: t.Get("settings-launcher-ai-model-other")}}
	for _, m := range models {
		if !slices.ContainsFunc(f.entries, func(e *aiModelEntry) bool { return strings.TrimSpace(e.id.Text()) == m.ID }) {
			offered = append(offered, choice{value: m.ID, label: m.ID, group: aiModelFacts(m)})
		}
	}
	if len(offered) == 1 {
		f.addModel(config.LauncherAIModel{})
		return
	}
	openChoicePicker(f.k, f.addBtn, offered, func(id string) { f.addModel(config.LauncherAIModel{ID: id}) })
}

// aiModelFacts are how much a model reads and what it costs, as far as known.
func aiModelFacts(m catalogue.Model) string {
	t := locale.T()
	count, tokens := i18n.Int("count", int64(m.Window)), i18n.Str("tokens", t.Integer(int64(m.Window)))
	switch {
	case m.Window == 0:
		return ""
	case m.Price == nil || m.Price.Same(agentsapi.Price{}):
		return t.Get("settings-launcher-ai-model-window", count, tokens)
	default:
		return t.Get("settings-launcher-ai-model-facts", count, tokens,
			i18n.Str("input", t.Decimal(m.Price.Input.Dollars(), rateDigits)), i18n.Str("output", t.Decimal(m.Price.Output.Dollars(), rateDigits)))
	}
}

// rateDigits are how many digits a rate has after its point at most.
const rateDigits = 4

// closed forgets the key and a sign-in to a provider that was not saved, and
// gives up one that nobody finished.
func (f *aiProviderForm) closed() {
	f.key.SetText("")
	f.signing.leave()
	if as := f.signing.as; as != "" && as != f.saved {
		if _, kept := f.owner.slot.shown()[as]; !kept {
			f.owner.forget(as)
		}
	}
}

func (f *aiProviderForm) appendModel(m config.LauncherAIModel) {
	t := locale.T()
	e := &aiModelEntry{id: f.k.entry(), context: f.k.entry(), capabilities: f.k.entry()}
	e.id.SetAccessibleName(t.Get("settings-launcher-ai-model-id"))
	e.id.SetPlaceholder(t.Get("settings-launcher-ai-model-id"))
	e.id.SetText(m.ID)
	e.id.OnChanged = func(string) {
		f.syncDefaultChoices()
		f.showKnown()
	}
	e.context.SetAccessibleName(t.Get("settings-launcher-ai-model-context-limit"))
	if m.ContextLimit > 0 {
		e.context.SetText(strconv.FormatUint(uint64(m.ContextLimit), 10))
	}
	e.capabilities.SetAccessibleName(t.Get("settings-launcher-ai-model-capabilities"))
	e.capabilities.SetPlaceholder(t.Get("settings-launcher-ai-model-capabilities"))
	e.capabilities.SetText(strings.Join(m.Capabilities, ", "))
	row := gapBox(widget.Column)
	e.row = row
	row.AddClass("ai-provider-model")
	fields := widget.NewItemGroup()
	fields.Append(dialogField(f.k.row(t.Get("settings-launcher-ai-model-id"), ""), e.id))
	fields.Append(dialogField(f.k.row(t.Get("settings-launcher-ai-model-context-limit"), ""), e.context))
	fields.Append(dialogField(f.k.row(t.Get("settings-launcher-ai-model-capabilities"), ""), e.capabilities))
	row.Append(fields, false)
	rates := widget.NewItemGroup()
	for i, key := range aiPriceKeys {
		e.price[i] = f.k.entry()
		e.price[i].SetAccessibleName(t.Get(key))
		rates.Append(dialogField(f.k.row(t.Get(key), ""), e.price[i]))
	}
	pricing := gapBox(widget.Column)
	pricing.Append(f.k.note(t.Get("settings-launcher-ai-model-price-note")), false)
	pricing.Append(rates, false)
	price := widget.NewExpander(f.k.face, t.Get("settings-launcher-ai-model-price"), pricing)
	if m.Price != nil {
		e.showPrice(*m.Price)
		price.SetOpen(true)
	}
	row.Append(price, false)
	e.showKnown(model.Known(f.known(), m.ID))
	row.AppendAligned(f.k.removeButton("settings-launcher-ai-model-remove", func() { f.removeModel(e) }), false, widget.AlignEnd)
	f.entries = append(f.entries, e)
	f.models.Append(row, false)
}

func (f *aiProviderForm) addModel(m config.LauncherAIModel) {
	f.appendModel(m)
	f.syncDefaultChoices()
}

func (f *aiProviderForm) removeModel(target *aiModelEntry) {
	i := slices.Index(f.entries, target)
	if i < 0 {
		return
	}
	f.entries = slices.Delete(f.entries, i, i+1)
	f.models.Remove(target.row)
	f.syncDefaultChoices()
}

func (f *aiProviderForm) syncDefaultChoices() {
	labels := []string{locale.T().Get("settings-launcher-ai-default-model-first")}
	for _, e := range f.entries {
		if id := strings.TrimSpace(e.id.Text()); id != "" {
			labels = append(labels, id)
		}
	}
	selected := 0
	if f.defaultM != "" {
		if i := slices.Index(labels, f.defaultM); i >= 0 {
			selected = i
		}
	}
	f.pick.setLabels(labels, selected)
}

func (f *aiProviderForm) mergeModels(ids []string) {
	known := map[string]bool{}
	for _, e := range f.entries {
		known[strings.TrimSpace(e.id.Text())] = true
	}
	changed := false
	for _, id := range ids {
		id = strings.TrimSpace(id)
		if id == "" || known[id] {
			continue
		}
		known[id] = true
		f.appendModel(config.LauncherAIModel{ID: id})
		changed = true
	}
	if changed {
		f.syncDefaultChoices()
	}
}

func (f *aiProviderForm) kindValue() config.LauncherProviderType {
	i := f.kind.Selected()
	if i < 0 || i >= len(f.kinds) {
		return config.ProviderAnthropic
	}
	return f.kinds[i]
}

func (f *aiProviderForm) collectModels() ([]config.LauncherAIModel, formProblem, error) {
	out := make([]config.LauncherAIModel, 0, len(f.entries))
	for _, e := range f.entries {
		id := strings.TrimSpace(e.id.Text())
		contextText := strings.TrimSpace(e.context.Text())
		var contextLimit uint32
		if contextText != "" {
			n, err := strconv.ParseUint(contextText, 10, 32)
			if err != nil {
				return nil, "settings-launcher-ai-bad-context", fmt.Errorf("model %q: context limit %q is not a whole number", id, contextText)
			}
			contextLimit = uint32(n)
		}
		var caps []string
		for c := range strings.SplitSeq(e.capabilities.Text(), ",") {
			if c = strings.TrimSpace(c); c != "" {
				caps = append(caps, c)
			}
		}
		price, err := e.priced()
		if err != nil {
			return nil, "settings-launcher-ai-bad-price", fmt.Errorf("model %q: %w", id, err)
		}
		out = append(out, config.LauncherAIModel{ID: id, ContextLimit: contextLimit, Capabilities: caps, Price: price})
	}
	return out, "", nil
}

func (f *aiProviderForm) input() (string, config.LauncherAIProvider, formProblem, error) {
	id := strings.TrimSpace(f.id.Text())
	if id == "" {
		return "", config.LauncherAIProvider{}, "settings-launcher-ai-provider-no-id", nil
	}
	headers, err := parseAIHeaders(f.headers.Text())
	if err != nil {
		return "", config.LauncherAIProvider{}, "settings-launcher-ai-bad-headers", err
	}
	models, problem, err := f.collectModels()
	if problem != "" {
		return "", config.LauncherAIProvider{}, problem, err
	}
	var timeout uint32
	if s := strings.TrimSpace(f.timeout.Text()); s != "" {
		n, err := strconv.ParseUint(s, 10, 32)
		if err != nil {
			return "", config.LauncherAIProvider{}, "settings-launcher-ai-bad-timeout", fmt.Errorf("timeout %q is not a whole number of seconds", s)
		}
		timeout = uint32(n)
	}
	var recent []string
	for r := range strings.SplitSeq(f.recent.Text(), ",") {
		if r = strings.TrimSpace(r); r != "" {
			recent = append(recent, r)
		}
	}
	p := f.known()
	p.Headers, p.DiscoverModels, p.HTTP1Only = headers, f.discover.On(), f.http1.On()
	p.Models, p.DefaultModel, p.RecentModels, p.TimeoutSeconds = models, f.defaultM, recent, timeout
	if err := usableAIProvider(id, p); err != nil {
		return "", config.LauncherAIProvider{}, "settings-launcher-ai-provider-invalid", err
	}
	return id, p, "", nil
}

func (f *aiProviderForm) showProblem(problem formProblem, err error) {
	t := locale.T()
	if problem != "" {
		f.messages.Error(t.Get(string(problem)), err, nil)
		return
	}
	f.messages.Error(t.Get("settings-launcher-ai-provider-invalid"), err, nil)
}

func (f *aiProviderForm) test() {
	if f.busy {
		return
	}
	id, p, problem, err := f.input()
	if problem != "" || err != nil {
		f.showProblem(problem, err)
		return
	}
	t := locale.T()
	f.wait(t.Get("settings-launcher-ai-testing"))
	timeout := f.k.aiProviderTimeout(p)
	source := f.access(id, p)
	async(f.k, func() aiModelsResult { return aiProviderModels(p, source, timeout) }, func(r aiModelsResult) {
		f.waited()
		if r.err != nil {
			f.messages.Error(t.Get("settings-launcher-ai-test-failed"), r.err, nil)
			return
		}
		f.messages.Empty("", t.Get("settings-launcher-ai-test-ok", i18n.Int("count", int64(len(r.models)))))
		if p.DiscoverModels {
			f.mergeModels(r.models)
		}
	})
}

func (f *aiProviderForm) submit(closeDialog func()) {
	if f.busy {
		return
	}
	id, p, problem, err := f.input()
	if problem != "" || err != nil {
		f.showProblem(problem, err)
		return
	}
	t := locale.T()
	saved := func() {
		f.saved = id
		closeDialog()
	}
	key := f.typedKey(p)
	if key == "" {
		if err := f.owner.commitProvider(f.editing, id, p, saved); err != nil {
			f.messages.Error(t.Get("settings-launcher-ai-save-failed"), err, nil)
		}
		return
	}
	f.wait(t.Get("settings-launcher-ai-saving"))
	async(f.k, func() error {
		return f.k.changeAccess(func(ctx context.Context, to *access.Access) error { return to.KeepKey(ctx, id, key) })
	}, func(err error) {
		f.waited()
		if err != nil {
			f.messages.Error(t.Get("settings-launcher-ai-key-save-failed"), err, nil)
			return
		}
		f.key.SetText("")
		if err := f.owner.commitProvider(f.editing, id, p, saved); err != nil {
			f.messages.Error(t.Get("settings-launcher-ai-save-failed"), err, nil)
			return
		}
		f.messages.Clear()
	})
}

// parseAIHeaders reads "Name: value" lines.
func parseAIHeaders(text string) (map[string]string, error) {
	out := map[string]string{}
	scanner := bufio.NewScanner(strings.NewReader(text))
	line := 0
	for scanner.Scan() {
		line++
		raw := strings.TrimSpace(scanner.Text())
		if raw == "" || strings.HasPrefix(raw, "#") {
			continue
		}
		name, value, ok := strings.Cut(raw, ":")
		name = strings.TrimSpace(name)
		if !ok || name == "" {
			return nil, fmt.Errorf("line %d: expected Name: value", line)
		}
		out[name] = strings.TrimSpace(value)
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

// formatAIHeaders writes headers sorted, one "Name: value" a line.
func formatAIHeaders(headers map[string]string) string {
	var b strings.Builder
	for _, name := range slices.Sorted(maps.Keys(headers)) {
		b.WriteString(name)
		b.WriteString(": ")
		b.WriteString(headers[name])
		b.WriteByte('\n')
	}
	return strings.TrimRight(b.String(), "\n")
}

// aiProviderModels asks the provider for its model list, testing its address,
// headers and API key.
func aiProviderModels(p config.LauncherAIProvider, source model.CredentialSource, timeout time.Duration) aiModelsResult {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	models, err := model.Models(ctx, p, model.Options{Credential: source, Silence: timeout})
	return aiModelsResult{models: models, err: err}
}
