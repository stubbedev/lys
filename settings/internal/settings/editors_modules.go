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
	identity: &identityField{key: "name", label: "settings-tray-override-name", fill: true, editor: func(k *kit, s slot) identityControl {
		return newLiveText(k, s, locale.T().Get("settings-tray-name-placeholder"))
	}},
	fields: []cardField{
		{key: "icon", label: "settings-tray-override-icon", editor: func(k *kit, s slot) control { return newIconEditor(k, s) }},
		{key: "color", label: "settings-tray-override-color", editor: optionalColor},
	},
	blank: func() map[string]any { return map[string]any{"name": ""} },
	keep:  func(item map[string]any) bool { name, _ := item["name"].(string); return name != "" },
	clean: func(item map[string]any) map[string]any {
		if icon, _ := item["icon"].(string); icon == "" {
			delete(item, "icon")
		}
		return item
	},
})

var calendarList = cardRow(cardSpec{
	identity: &identityField{key: "path", label: "settings-calendar-path", editor: func(k *kit, s slot) identityControl { return newFolderEditor(k, s) }},
	fields:   []cardField{{key: "color", label: "settings-calendar-color", editor: optionalColor}},
	blank:    func() map[string]any { return map[string]any{"path": ""} },
	keep:     func(item map[string]any) bool { path, _ := item["path"].(string); return path != "" },
})

var mailAccountList = cardRow(cardSpec{
	identity: &identityField{key: "id", label: "settings-mail-account-id", fill: true, editor: func(k *kit, s slot) identityControl {
		return newLiveText(k, s, "id")
	}},
	fields: []cardField{
		{key: "folders", label: "settings-mail-account-folders", fill: true, editor: func(k *kit, s slot) control {
			return newNameChips(k, s, mailFolderChips)
		}},
		{key: "provider", label: "settings-mail-account-provider", editor: func(k *kit, s slot) control {
			return enumEditor(k, s, config.MetaOf[config.MailProvider]())
		}},
		{key: "icon", label: "settings-mail-account-icon", editor: func(k *kit, s slot) control { return newIconEditor(k, s) }},
	},
	blank: func() map[string]any {
		return map[string]any{"id": "", "folders": []any{mailapi.Inbox}}
	},
	keep: func(item map[string]any) bool { id, _ := item["id"].(string); return id != "" },
	clean: func(item map[string]any) map[string]any {
		if icon, _ := item["icon"].(string); icon == "" {
			delete(item, "icon")
		}
		return item
	},
})

func presetBlank(preset any) func() map[string]any {
	return func() map[string]any {
		m, _ := config.Encode(preset).(map[string]any)
		return m
	}
}

func presetNamed(item map[string]any) bool { name, _ := item["name"].(string); return name != "" }

func presetName() *identityField {
	return &identityField{key: "name", label: "settings-generator-preset-name", fill: true, editor: func(k *kit, s slot) identityControl {
		return newLiveText(k, s, "name")
	}}
}

func presetSpin(meta config.FieldMeta) func(k *kit, s slot) control {
	return func(k *kit, s slot) control { return newNumber(k, s, wholeSpin(meta.Min, meta.Max)) }
}

func presetToggle(k *kit, s slot) control { return newToggle(k, s) }

var passwordPresetList = cardRow(cardSpec{
	identity: presetName(),
	fields: []cardField{
		{key: "length", label: "settings-generator-preset-length", editor: presetSpin(config.MetaOf[config.PasswordLength]())},
		{key: "charsets", label: "settings-generator-preset-charsets", fill: true, editor: func(k *kit, s slot) control {
			return newEnumChips(k, s, config.MetaOf[config.PasswordCharset](), 1)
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
		{key: "separator", label: "settings-generator-preset-separator", editor: func(k *kit, s slot) control {
			return newLiveText(k, s, "-")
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
	identity: &identityField{key: "id", label: "settings-toast-preset-id", fill: true, unique: true, editor: func(k *kit, s slot) identityControl { return newLiveText(k, s, "id") }},
	fields: []cardField{
		{key: "label", label: "settings-toast-preset-label", editor: func(k *kit, s slot) control { return newLiveText(k, s, "label") }},
		{key: "icon", label: "settings-toast-preset-icon", editor: func(k *kit, s slot) control { return newIconEditor(k, s) }},
		{label: "settings-toast-preset-try", item: func(k *kit, field func(key string) slot) control { return newPresetTry(k, field("id")) }},
	},
	blank: func() map[string]any { return map[string]any{"id": ""} },
	keep:  func(m map[string]any) bool { id, _ := m["id"].(string); return id != "" },
	clean: func(m map[string]any) map[string]any {
		for _, key := range []string{"label", "icon"} {
			if s, _ := m[key].(string); s == "" {
				delete(m, key)
			}
		}
		return m
	},
})
