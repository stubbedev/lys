package settings

import (
	"context"
	"log"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/desktopentry"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/settings/internal/locale"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

const (
	mcpPageID       = "mcp"
	mcpDenyGroups   = "mcp.deny.groups"
	mcpDenyTools    = "mcp.deny.tools"
	mcpMailAccounts = "mcp.mail.accounts.deny"
	mcpMailFolders  = "mcp.mail.folders.deny"
	mcpFilesPaths   = "mcp.files.paths.deny"
	mcpAppsDeny     = "mcp.apps.deny"
	mcpConfirmPath  = "mcp.confirm"
)

// mcpKnownTools are the groups and tools lys-mcp ships: the page lists
// them read-only and offers them to the deny and confirm pickers.
var mcpKnownTools = map[string][]string{
	"mail":         {"mail.accounts", "mail.folders", "mail.list", "mail.inboxes", "mail.unread", "mail.search", "mail.thread", "mail.envelope", "mail.body", "mail.attachment", "mail.mark_read", "mail.mark_unread", "mail.flag", "mail.archive", "mail.move", "mail.trash", "mail.delete", "mail.sync", "mail.identities", "mail.send", "mail.save_draft", "mail.draft", "mail.resume_draft", "mail.open", "mail.reply", "mail.reply_all", "mail.forward", "mail.compose", "mail.drafts"},
	"output":       {"output_list", "output_show", "output_focus", "output_power", "output_primary", "output_clear_primary", "output_mirror", "output_unmirror", "output_create", "output_remove", "output_zoom", "output_cast", "output_brightness", "output_resume_auto_brightness", "output_night_light", "output_preview_night_light"},
	"window":       {"window_list", "window_show", "window_icon", "window_focus", "window_close", "window_minimize", "window_restore", "window_summon", "window_float", "window_fullscreen", "window_maximize", "window_pin", "window_swallow", "window_move", "window_swap", "window_resize", "window_place", "window_move_to_workspace", "window_move_to_output", "window_move_to_scratchpad", "window_group", "window_regroup", "window_tab", "window_lock_tabs", "window_equalize", "window_consume", "window_expel", "window_center", "window_column_width", "window_column_layout", "window_set", "window_cast"},
	"workspace":    {"workspace_list", "workspace_focus", "workspace_move_to_output", "workspace_swap", "workspace_arrange", "workspace_layouts", "workspace_set_layout", "workspace_scratchpads", "workspace_scratchpad", "workspace_hide_scratchpad"},
	"wm":           {"wm_status", "wm_reload", "wm_problems", "wm_dismiss_notice", "wm_dispatch", "wm_binds", "wm_submap", "wm_layers", "wm_overview", "wm_show_desktop", "wm_cast", "wm_stop_cast"},
	"audio":        {"audio_status", "audio_volume", "audio_mute", "audio_list", "audio_use", "audio_apps", "audio_move", "audio_cards", "audio_profile"},
	"media":        {"media_list", "media_status", "media_play", "media_pause", "media_toggle", "media_stop", "media_next", "media_previous", "media_position", "media_shuffle", "media_loop", "media_use", "media_lyrics"},
	"notification": {"notification_list", "notification_show", "notification_status", "notification_create", "notification_ask", "notification_invoke", "notification_dismiss", "notification_clear", "notification_dnd"},
	"clipboard":    {"clipboard_list", "clipboard_status", "clipboard_get", "clipboard_copy", "clipboard_restore", "clipboard_pin", "clipboard_unpin", "clipboard_remove", "clipboard_clear"},
	"files":        {"files.search", "files.read", "files.write", "files.list", "files.move", "files.copy", "files.trash", "files.trash_list", "files.restore", "files.empty_trash", "files.reveal", "files.open", "files.drives", "files.mount", "files.unmount", "files.eject"},
	"apps":         {"apps.list", "apps.launch", "apps.run"},
	"power":        {"power_status", "power_profile", "power_limit", "power_full", "power_energy", "power_paused", "power_resume", "power_sleeps", "power_devices", "power_wakers"},
	"session":      {"session_lock", "session_logout", "session_suspend", "session_reboot", "session_shutdown"},
	"capture":      {"capture.output", "capture.region", "capture.window", "capture.ocr", "capture.qr", "capture.pick_color", "capture.record_start", "capture.record_stop", "capture.record_pause", "capture.record_resume", "capture.replay_start", "capture.replay_stop", "capture.replay_save"},
	"tray":         {"tray_list", "tray_activate", "tray_menu", "tray_choose"},
	"calendar":     {"calendar_list", "calendar_events", "calendar_show", "calendar_next", "calendar_join"},
	"displays":     {"displays.list", "displays.set_mode", "displays.set_scale", "displays.set_rotation", "displays.set_enabled"},
	"network":      {"network_status", "network_airplane", "network_list", "network_show", "network_connect", "network_disconnect", "network_autoconnect", "network_proxy", "network_forget"},
	"wifi":         {"wifi_status", "wifi_power", "wifi_list", "wifi_scan", "wifi_connect", "wifi_disconnect", "wifi_forget"},
	"vpn":          {"vpn_status", "vpn_list", "vpn_show", "vpn_connect", "vpn_disconnect"},
	"secrets":      {"secrets.collections", "secrets.list", "secrets.read", "secrets.store", "secrets.delete", "secrets.vault_status", "secrets.vault_items", "secrets.vault_field", "secrets.vault_lock", "secrets.vault_sync"},
	"settings":     {"settings.sections", "settings.get", "settings.default", "settings.set", "settings.reset", "settings.reset_all"},
	"system":       {"system_status", "system_cpu", "system_memory", "system_disks"},
	"launcher":     {"launcher.search", "launcher.run", "launcher.history", "launcher.clear_history"},
}

func mcpPage(*config.Config) pageSpec {
	return pageSpec{
		id: mcpPageID, navKey: "settings-nav-mcp", icon: symbolic.PlugZap,
		header: "settings-page-mcp",
		sections: []sectionSpec{
			{title: "settings-section-mcp-tools", preview: mcpToolsPreview},
			{title: "settings-section-mcp-deny", rows: []rowSpec{
				field(mcpDenyGroups, withKey("settings-mcp-deny-groups"), mcpGroupsRow, mcpPatternVet("group")),
				field(mcpDenyTools, withKey("settings-mcp-deny-tools"), mcpToolsRow, mcpPatternVet("tool")),
				field(mcpAppsDeny, withKey("settings-mcp-apps"), mcpAppsRow, mcpPatternVet("app")),
				field(mcpFilesPaths, withKey("settings-mcp-deny-paths"), mcpPathsRow, mcpPatternVet("path")),
			}},
			{title: "settings-section-mcp-mail", rows: []rowSpec{
				field(mcpMailAccounts, withKey("settings-mcp-deny-accounts"), mcpAccountsRow, mcpPatternVet("account")),
				field(mcpMailFolders, withKey("settings-mcp-deny-folders"), mcpFoldersRow, mcpPatternVet("folder")),
			}},
			{title: "settings-section-mcp-confirm", rows: []rowSpec{
				field(mcpConfirmPath, withKey("settings-mcp-confirm"), mcpConfirmRow, mcpPatternVet("confirm")),
			}},
		},
	}
}

// mcpListSpec configures one MCP deny/confirm list editor.
type mcpListSpec struct {
	placeholderKey string
	addKey         string
	pick           func(k *kit, anchor widget.Widget, pick func(string))
	item           func(k *kit, v any, changed func()) listItem
}

func mcpListRow(spec mcpListSpec) rowOpt {
	return func(r *rowSpec) {
		r.fullWidth = true
		r.editor = func(k *kit, s slot, _ config.FieldMeta) control {
			t := locale.T()
			placeholder := t.Get(spec.placeholderKey)
			ls := textListSpec(placeholder)
			ls.addKey = spec.addKey
			if spec.item != nil {
				ls.item = spec.item
			}
			if spec.pick != nil {
				ls.pick = func(anchor widget.Widget, choose func(any)) {
					spec.pick(k, anchor, func(v string) { choose(v) })
				}
			}
			ls.extra = func(k *kit, add func(any)) widget.Widget {
				e := k.entry()
				e.SetPlaceholder(placeholder)
				e.SetAccessibleName(placeholder)
				e.SetWidthChars(0, utf8.RuneCountInString(placeholder))
				e.OnActivate = func(text string) {
					if v := strings.TrimSpace(text); v != "" {
						e.SetText("")
						add(v)
					}
				}
				return e
			}
			return newListEditor(k, s, ls)
		}
	}
}

var mcpGroupsRow = mcpListRow(mcpListSpec{
	placeholderKey: "settings-mcp-group-placeholder",
	addKey:         "settings-mcp-add-group",
	pick: func(k *kit, anchor widget.Widget, pick func(string)) {
		openChoicePicker(k, anchor, mcpGroupChoices(), pick)
	},
})

var mcpToolsRow = mcpListRow(mcpListSpec{
	placeholderKey: "settings-mcp-tool-placeholder",
	addKey:         "settings-mcp-add-tool",
	pick: func(k *kit, anchor widget.Widget, pick func(string)) {
		openChoicePicker(k, anchor, mcpToolChoices(), pick)
	},
})

var mcpAppsRow = mcpListRow(mcpListSpec{
	placeholderKey: "settings-mcp-app-placeholder",
	addKey:         "settings-mcp-add-app",
	pick: func(k *kit, anchor widget.Widget, pick func(string)) {
		k.withInstalledApps(func(ix installedApps) {
			apps := slices.Clone(ix.shown)
			openAppPicker(k, anchor, apps, func(a desktopentry.App) { pick(a.AppID()) })
		})
	},
})

var mcpPathsRow = mcpListRow(mcpListSpec{
	placeholderKey: "settings-mcp-path-placeholder",
	addKey:         "settings-mcp-add-path",
	item: func(k *kit, v any, changed func()) listItem {
		path, _ := v.(string)
		return folderItem{newFolderEditor(k, stringSlot(&path, changed)), &path}
	},
	pick: func(k *kit, _ widget.Widget, pick func(string)) {
		if k.pickers != nil {
			k.pickers.openFolder(func(path string) { pick(path) })
		}
	},
})

var mcpAccountsRow = mcpListRow(mcpListSpec{
	placeholderKey: "settings-mcp-account-placeholder",
	addKey:         "settings-mcp-add-account",
	pick: func(k *kit, anchor widget.Widget, pick func(string)) {
		async(k, func() []choice {
			cs, err := withMail(k, func(c mailControl) ([]choice, error) {
				cfg, err := c.read()
				if err != nil {
					return nil, err
				}
				out := make([]choice, 0, len(cfg.Accounts))
				for _, a := range cfg.Accounts {
					out = append(out, choice{value: string(a.ID), label: a.Name})
				}
				return out, nil
			})
			if err != nil {
				log.Printf("settings: mcp: reading mail accounts: %v", err)
				return nil
			}
			return cs
		}, func(cs []choice) { openChoicePicker(k, anchor, cs, pick) })
	},
})

var mcpFoldersRow = mcpListRow(mcpListSpec{
	placeholderKey: "settings-mcp-folder-placeholder",
	addKey:         "settings-mcp-add-folder",
	pick: func(k *kit, anchor widget.Widget, pick func(string)) {
		async(k, func() []choice {
			names, err := withMail(k, func(c mailControl) ([]string, error) {
				ctx, cancel := context.WithTimeout(context.Background(), sysCallTimeout)
				defer cancel()
				return c.folders(ctx)
			})
			if err != nil {
				log.Printf("settings: mcp: reading mail folders: %v", err)
				return nil
			}
			out := make([]choice, len(names))
			for i, name := range names {
				out[i] = choice{value: name, label: name}
			}
			return out
		}, func(cs []choice) { openChoicePicker(k, anchor, cs, pick) })
	},
})

var mcpConfirmRow = mcpListRow(mcpListSpec{
	placeholderKey: "settings-mcp-confirm-placeholder",
	addKey:         "settings-mcp-add-confirm",
	pick: func(k *kit, anchor widget.Widget, pick func(string)) {
		openChoicePicker(k, anchor, mcpConfirmChoices(), pick)
	},
})

func mcpGroupChoices() []choice {
	keys := make([]string, 0, len(mcpKnownTools))
	for g := range mcpKnownTools {
		keys = append(keys, g)
	}
	slices.Sort(keys)
	out := make([]choice, len(keys))
	for i, g := range keys {
		out[i] = choice{value: g, label: g, group: locale.T().Get("settings-mcp-group")}
	}
	return out
}

func mcpToolChoices() []choice {
	var out []choice
	keys := make([]string, 0, len(mcpKnownTools))
	for g := range mcpKnownTools {
		keys = append(keys, g)
	}
	slices.Sort(keys)
	for _, g := range keys {
		for _, t := range mcpKnownTools[g] {
			out = append(out, choice{value: t, label: t, group: g})
		}
	}
	return out
}

// mcpAllOf is the pattern of every tool of group.
func mcpAllOf(group string) string {
	if noun := group + config.MCPNounSeparator; strings.HasPrefix(mcpKnownTools[group][0], noun) {
		return noun + "*"
	}
	return group + ".*"
}

func mcpConfirmChoices() []choice {
	t := locale.T()
	out := mcpToolChoices()
	for _, ch := range mcpGroupChoices() {
		all := mcpAllOf(ch.value)
		out = append(out, choice{value: all, label: all, group: t.Get("settings-mcp-confirm-group")})
	}
	out = append(out, choice{value: "*", label: "*", group: t.Get("settings-mcp-confirm-all")})
	return out
}

// mcpToolsPreview lists the groups and tools lys-mcp ships, read-only.
func mcpToolsPreview(k *kit) widget.Widget {
	t := locale.T()
	box := gapBox(widget.Column)
	box.AddClass("mcp-tools")
	title := k.label(t.Get("settings-mcp-tools-readonly"), css.Caption, css.DimLabel)
	box.Append(title, false)
	keys := make([]string, 0, len(mcpKnownTools))
	for g := range mcpKnownTools {
		keys = append(keys, g)
	}
	slices.Sort(keys)
	for _, g := range keys {
		group := widget.NewBox(widget.Column, 0, 0)
		group.AddClass("mcp-tool-group")
		name := k.label(g, "mcp-tool-group-name", css.Heading)
		group.Append(name, false)
		tools := k.note(strings.Join(mcpKnownTools[g], ", "), "mcp-tool-group-tools")
		tools.SetWrap(true)
		group.Append(tools, false)
		box.Append(group, false)
	}
	return box
}

func mcpPatternVet(kind string) rowOpt {
	return func(r *rowSpec) {
		r.vet = func(_ context.Context, _ *kit, v any) rowProblem {
			vals := mcpStoredStrings(v)
			for _, item := range vals {
				if err := config.ValidateMCPPattern(kind, item); err != nil {
					return rowProblem{
						summary: locale.T().Get("settings-mcp-invalid-entry", i18n.Str("entry", item)),
						err:     err,
					}
				}
			}
			return rowProblem{}
		}
	}
}

func mcpStoredStrings(v any) []string {
	switch x := v.(type) {
	case []string:
		return x
	case []any:
		out := make([]string, 0, len(x))
		for _, it := range x {
			if s, ok := it.(string); ok {
				out = append(out, s)
			}
		}
		return out
	}
	return nil
}
