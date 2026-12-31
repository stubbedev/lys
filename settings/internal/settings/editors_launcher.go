package settings

import (
	"slices"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/settings/internal/locale"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

// launcherStylesRow is launcher.styles: a look per row, named as -style takes
// it, its CSS in a text area of its own.
var launcherStylesRow = listRow(func(*kit, config.FieldMeta) listSpec[pair] {
	return mapSpec(func(k *kit, p pair, changed func() error) listItem[pair] {
		t := locale.T()
		row := &mapItem{key: k.entry(), value: &p[1]}
		row.root = rootBox{gapBox(widget.Column), owned{row}}
		row.key.SetPlaceholder(t.Get("settings-launcher-style-name"))
		row.key.SetAccessibleName(t.Get("settings-launcher-style-name"))
		row.key.SetText(p[0])
		row.key.OnChanged = typed(row.key, changed)
		area := liveTextAreaOf(k, stringSlot(row.value, changed))
		area.root.SetWrap(false)
		area.root.AddClass(css.Monospace)
		area.root.SetPlaceholder(t.Get("settings-launcher-style-css"))
		area.root.SetAccessibleName(t.Get("settings-launcher-style-css"))
		row.editor = area.widget()
		row.root.Append(row.key, false)
		row.root.Append(area.widget(), false)
		return row
	}, func(key string) bool { return key != "" })
})

var (
	quicklinkForm    = formOf(config.LauncherQuicklink{})
	snippetForm      = formOf(config.LauncherSnippet{})
	focusProfileForm = formOf(config.LauncherFocusProfile{})
)

var negateCharRow = namedChoiceRow(
	namedValue{"-", "settings-negate-minus"},
	namedValue{"!", "settings-negate-bang"},
	namedValue{"~", "settings-negate-tilde"},
)

var quicklinkCards = cardSpec{
	identity: quicklinkForm.identity("name"),
	fields: []cardField{
		filled(quicklinkForm.field("url")),
		quicklinkForm.with("keyword", liveTextEditor),
		quicklinkForm.with("icon", iconEditorOf),
	},
	blank:      func() map[string]any { return map[string]any{"name": ""} },
	keep:       keyed("name"),
	addKey:     "settings-quicklink-add",
	searchable: true,
}

var snippetCards = cardSpec{
	identity: snippetForm.identity("name"),
	fields: []cardField{
		filled(snippetForm.with("text", newLiveTextArea)),
		snippetForm.with("keyword", liveTextEditor),
		snippetForm.with("folder", liveTextEditor),
	},
	blank:      func() map[string]any { return map[string]any{"name": ""} },
	keep:       keyed("name"),
	addKey:     "settings-snippet-add",
	searchable: true,
}

// focusBlockedSpec and focusAllowedSpec are a Focus profile's app lists:
// the apps it blocks and those whose notifications it lets through.
var (
	focusBlockedSpec = appStripSpec{class: "focus-blocked", none: "settings-focus-blocked-none", add: "settings-focus-block", offer: shownApps}
	focusAllowedSpec = appStripSpec{class: "focus-allowed", none: "settings-focus-allowed-none", add: "settings-focus-allow", offer: shownApps}
)

// focusPeopleSpec is the people whose messages a Focus profile lets
// through, each a name as chat apps put it in a notification's summary.
var focusPeopleSpec = nameChipsSpec{
	offered:     func(*kit) func() offeredNames { return func() offeredNames { return offeredNames{} } },
	placeholder: "settings-focus-person-placeholder",
	addKey:      "settings-focus-person-add",
	problem:     personProblem,
}

// personProblem is what keeps name off the list of people: none typed,
// or already listed.
func personProblem(name string, listed []string) string {
	switch {
	case name == "":
		return "settings-focus-person-empty"
	case slices.Contains(listed, name):
		return "settings-focus-person-listed"
	}
	return ""
}

// focusProfileRow edits a row as one of the configured Focus profiles, the first
// of them for none.
var focusProfileRow = withEditor(func(k *kit, s valuePlace, _ config.FieldMeta) control {
	c := &focusProfileChoice{k: k, choiceControl: newChoiceControl(k, slotOf[string](s), closedChoice{
		options: focusProfileChoices(k), unset: locale.T().Get("settings-focus-profile-first"), live: true,
	})}
	c.root.claim(c)
	return c
})

// focusProfileChoice offers the profiles as they are now each time its page is
// read again.
type focusProfileChoice struct {
	*choiceControl
	k *kit
}

func (c *focusProfileChoice) refresh() { c.setOptions(focusProfileChoices(c.k)) }

func focusProfileChoices(k *kit) []choice {
	profiles := k.store.config(focusProfilesPath).Launcher.Search.FocusProfiles
	out := make([]choice, len(profiles))
	for i, p := range profiles {
		out[i] = choice{value: p.Name, label: p.Name}
	}
	return out
}

var focusProfileCards = cardSpec{
	identity: focusProfileForm.identity("name"),
	fields: []cardField{
		filled(focusProfileForm.with("block-apps", appIDsEditor(focusBlockedSpec))),
		filled(focusProfileForm.with("allow-apps", appIDsEditor(focusAllowedSpec))),
		filled(focusProfileForm.with("allow-people", func(k *kit, s valuePlace, _ config.FieldMeta) control {
			return newNameChips(k, slotOf[[]string](s), focusPeopleSpec)
		})),
	},
	blank:  func() map[string]any { return map[string]any{"name": ""} },
	keep:   keyed("name"),
	addKey: "settings-focus-profile-add",
}
