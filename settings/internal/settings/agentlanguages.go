package settings

import (
	"maps"
	"slices"

	"github.com/stubbedev/lys/agents/programs"
	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/settings/internal/locale"
	"github.com/stubbedev/lys/ui/widget"
)

var (
	agentLanguageForm = formOf(config.AgentLanguageServer{})

	agentLanguagesRow = namedCardsRow(agentLanguageCards())
)

func agentLanguageCards() cardSpec {
	f := agentLanguageForm
	return cardSpec{
		identity: &identityField{key: itemNameKey, label: "settings-agents-server-name", unique: true, editor: newLanguageServerName},
		fields: []cardField{
			filled(f.with("command", programWordsEditor)),
			filled(f.with("languages", listOf(func(*kit) listSpec[pair] {
				return pairMapSpec("settings-agents-language-file", true, func(k *kit, id slot[string]) widget.Widget {
					return newChoiceEditor(k, id, choiceSpec{list: fixed(knownOf(func(s programs.LanguageServer) []string { return slices.Collect(maps.Values(s.Languages)) })...), free: true}).widget()
				})
			}))),
			filled(f.with("roots", listOf(func(*kit) listSpec[string] { return projectFileList }))),
			{keys: []string{"options", "settings"}, item: newLanguageRest},
		},
		blank: func() map[string]any { return map[string]any{itemNameKey: ""} },
		keep:  keyed(itemNameKey),
		clean: withoutBlank,
		check: checkedByName(func(named map[string]config.AgentLanguageServer) error {
			_, err := programs.LanguageServers(named)
			return err
		}),
		addKey:    "settings-agents-language-add",
		collapsed: true,
	}
}

// knownOf are the names that of gives of the language servers that lys knows.
func knownOf(of func(programs.LanguageServer) []string) []string {
	var out []string
	for _, s := range programs.KnownLanguageServers() {
		out = append(out, of(s)...)
	}
	slices.Sort(out)
	return slices.Compact(out)
}

func knownLanguageServers() []string {
	return knownOf(func(s programs.LanguageServer) []string { return []string{s.Name} })
}

// languageServerName is one of the servers that lys knows, or another.
type languageServerName struct{ *choiceEditor }

func newLanguageServerName(k *kit, at valuePlace) identityControl {
	n := languageServerName{newChoiceEditor(k, slotOf[string](at), choiceSpec{list: fixed(knownLanguageServers()...), free: true})}
	n.root.claim(n)
	return n
}

func (n languageServerName) marked() markable { return n.combo.Entry() }

// projectFileList is a list of files at the top of a project, those of the
// servers that lys knows to pick from.
var projectFileList = listSpec[string]{
	addKey: "settings-agents-root-add", rowClass: "string-list-row", blank: always(""),
	item: func(k *kit, name string, changed func() error) listItem[string] {
		item := &projectFile{name: name}
		item.choiceEditor = newChoiceEditor(k, stringSlot(&item.name, changed), choiceSpec{list: fixed(knownOf(func(s programs.LanguageServer) []string { return s.Roots })...), free: true})
		item.root.claim(item)
		item.entry.root.SetPlaceholder(locale.T().Get("settings-agents-root-name"))
		item.entry.root.SetAccessibleName(locale.T().Get(agentLanguageForm.label("roots")))
		return item
	},
	decode: decodeAs[[]string],
	encode: func(names []string) any {
		return plainOf(slices.DeleteFunc(slices.Clone(names), func(name string) bool { return name == "" }))
	},
}

type projectFile struct {
	*choiceEditor
	name string
}

func (f *projectFile) itemValue() string { return f.name }

// languageRest says what becomes of what a card leaves empty, and of what only
// the config file can hold.
type languageRest struct {
	onBox
	note *widget.Label
	name slot[string]
	held []slot[map[string]any]
}

func newLanguageRest(k *kit, field func(key string) valuePlace) control {
	r := &languageRest{
		note: k.note(""), name: slotOf[string](field(itemNameKey)),
		held: []slot[map[string]any]{slotOf[map[string]any](field("options")), slotOf[map[string]any](field("settings"))},
	}
	r.root = rootBox{gapBox(widget.Column), owned{r}}
	r.root.Append(r.note, false)
	r.refresh()
	return r
}

func (r *languageRest) refresh() {
	key := ""
	switch {
	case slices.ContainsFunc(r.held, func(s slot[map[string]any]) bool { return len(s.shown()) > 0 }):
		key = "settings-agents-language-kept"
	case slices.Contains(knownLanguageServers(), r.name.shown()):
		key = "settings-agents-language-known"
	}
	r.note.SetVisible(key != "")
	if key != "" {
		r.note.SetText(locale.T().Get(key))
	}
}
