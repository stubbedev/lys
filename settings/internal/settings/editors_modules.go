package settings

import (
	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/mail/mailapi"
	"github.com/stubbedev/lys/settings/internal/locale"
)

// The module pages' own card lists (the tray overrides, the calendars,
// the mail accounts, the toast presets).

// trayOverrideList edits the tray overrides: a card per override, its item
// name or pattern in the header, the icon picked and the color chosen; a
// nameless override is not written, and an empty icon is unset.
var trayOverrideList = cardRow(cardSpec{
	identity: &identityField{key: "name", label: "settings-tray-override-name", fill: true, editor: func(k *kit, s valuePlace) identityControl {
		return newLiveText(k, slotOf[string](s), locale.T().Get("settings-tray-name-placeholder"))
	}},
	fields: []cardField{
		{key: "icon", label: "settings-tray-override-icon", editor: func(k *kit, s valuePlace) control { return newIconEditor(k, slotOf[string](s)) }},
		{key: "color", label: "settings-tray-override-color", editor: optionalColorField},
	},
	blank: func() map[string]any { return map[string]any{"name": ""} },
	keep:  keyed("name"),
	clean: withoutEmpty("icon"),
})

var calendarList = cardRow(cardSpec{
	identity: &identityField{key: "path", label: "settings-calendar-path", editor: func(k *kit, s valuePlace) identityControl { return newFolderEditor(k, slotOf[string](s)) }},
	fields:   []cardField{{key: "color", label: "settings-calendar-color", editor: optionalColorField}},
	blank:    func() map[string]any { return map[string]any{"path": ""} },
	keep:     keyed("path"),
})

var mailAccountList = cardRow(cardSpec{
	identity: &identityField{key: "id", label: "settings-mail-account-id", fill: true, editor: func(k *kit, s valuePlace) identityControl {
		return newLiveText(k, slotOf[string](s), "id")
	}},
	fields: []cardField{
		{key: "folders", label: "settings-mail-account-folders", fill: true, editor: func(k *kit, s valuePlace) control {
			return newNameChips(k, slotOf[[]string](s), mailFolderChips)
		}},
		{key: "provider", label: "settings-mail-account-provider", editor: func(k *kit, s valuePlace) control {
			return enumEditor(k, s, config.MetaOf[config.MailProvider]())
		}},
		{key: "icon", label: "settings-mail-account-icon", editor: func(k *kit, s valuePlace) control { return newIconEditor(k, slotOf[string](s)) }},
	},
	blank: func() map[string]any {
		return map[string]any{"id": "", "folders": []any{mailapi.Inbox}}
	},
	keep:  keyed("id"),
	clean: withoutEmpty("icon"),
})

func presetBlank(preset any) func() map[string]any {
	return func() map[string]any { return encodedFields(preset) }
}

var presetNamed = keyed("name")

// withoutEmpty drops keys from an item that hold no text: none is what
// their absence says.
func withoutEmpty(keys ...string) func(map[string]any) map[string]any {
	return func(item map[string]any) map[string]any {
		for _, key := range keys {
			if valueText(item[key]) == "" {
				delete(item, key)
			}
		}
		return item
	}
}

func presetName() *identityField {
	return &identityField{key: "name", label: "settings-generator-preset-name", fill: true, editor: func(k *kit, s valuePlace) identityControl {
		return newLiveText(k, slotOf[string](s), "name")
	}}
}

func presetSpin(meta config.FieldMeta) func(k *kit, s valuePlace) control {
	return func(k *kit, s valuePlace) control {
		return newNumber(k, numberSlot(s, meta.Kind), wholeSpin(meta.Min, meta.Max))
	}
}

func presetToggle(k *kit, s valuePlace) control { return newToggle(k, slotOf[bool](s)) }

var passwordPresetList = cardRow(cardSpec{
	identity: presetName(),
	fields: []cardField{
		{key: "length", label: "settings-generator-preset-length", editor: presetSpin(config.MetaOf[config.PasswordLength]())},
		{key: "charsets", label: "settings-generator-preset-charsets", fill: true, editor: func(k *kit, s valuePlace) control {
			return newEnumChips(k, slotOf[[]string](s), config.MetaOf[config.PasswordCharset](), 1)
		}},
		{key: "avoid-ambiguous", label: "settings-generator-preset-avoid-ambiguous", editor: presetToggle},
		generatorSampleField(passwordRules),
	},
	blank: presetBlank(config.DefaultsBitwardenPasswordPreset()),
	keep:  presetNamed,
})

var passphrasePresetList = cardRow(cardSpec{
	identity: presetName(),
	fields: []cardField{
		{key: "words", label: "settings-generator-preset-words", editor: presetSpin(config.MetaOf[config.PassphraseWords]())},
		{key: "separator", label: "settings-generator-preset-separator", editor: func(k *kit, s valuePlace) control {
			return newLiveText(k, slotOf[string](s), "-")
		}},
		{key: "capitalize", label: "settings-generator-preset-capitalize", editor: presetToggle},
		{key: "number", label: "settings-generator-preset-number", editor: presetToggle},
		generatorSampleField(passphraseRules),
	},
	blank: presetBlank(config.DefaultsBitwardenPassphrasePreset()),
	keep:  presetNamed,
})

// toastPresetList is toast_preset_list: a card per preset with its id
// in the header (a duplicate one flagged), the label and the icon; a
// preset without an id is not stored, an empty label or icon is none.
var toastPresetList = cardRow(cardSpec{
	identity: &identityField{key: "id", label: "settings-toast-preset-id", fill: true, unique: true, editor: func(k *kit, s valuePlace) identityControl { return newLiveText(k, slotOf[string](s), "id") }},
	fields: []cardField{
		{key: "label", label: "settings-toast-preset-label", editor: func(k *kit, s valuePlace) control { return newLiveText(k, slotOf[string](s), "label") }},
		{key: "icon", label: "settings-toast-preset-icon", editor: func(k *kit, s valuePlace) control { return newIconEditor(k, slotOf[string](s)) }},
		{label: "settings-toast-preset-try", item: func(k *kit, field func(key string) valuePlace) control {
			return newPresetTry(k, slotOf[string](field("id")))
		}},
	},
	blank: func() map[string]any { return map[string]any{"id": ""} },
	keep:  keyed("id"),
	clean: withoutEmpty("label", "icon"),
})
