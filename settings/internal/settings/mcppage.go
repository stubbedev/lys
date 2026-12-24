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
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/mcp/toollist"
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
				ctx, cancel := context.WithTimeout(context.Background(), dbusx.AnswerTimeout)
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
	groups := toollist.Groups()
	out := make([]choice, len(groups))
	for i, g := range groups {
		out[i] = choice{value: g.Name, label: g.Name, group: locale.T().Get("settings-mcp-group")}
	}
	return out
}

func mcpToolChoices() []choice {
	var out []choice
	for _, g := range toollist.Groups() {
		for _, t := range g.Tools {
			out = append(out, choice{value: t, label: t, group: g.Name})
		}
	}
	return out
}

func mcpConfirmChoices() []choice {
	t := locale.T()
	out := mcpToolChoices()
	for _, ch := range mcpGroupChoices() {
		all := ch.value + config.MCPNounSeparator + "*"
		out = append(out, choice{value: all, label: all, group: t.Get("settings-mcp-confirm-group")})
	}
	out = append(out, choice{value: "*", label: "*", group: t.Get("settings-mcp-confirm-all")})
	return out
}

// mcpToolsPreview lists the groups and tools lys-mcp serves, read-only.
func mcpToolsPreview(k *kit) widget.Widget {
	t := locale.T()
	box := gapBox(widget.Column)
	box.AddClass("mcp-tools")
	title := k.label(t.Get("settings-mcp-tools-readonly"), css.Caption, css.DimLabel)
	box.Append(title, false)
	for _, g := range toollist.Groups() {
		group := widget.NewBox(widget.Column, 0, 0)
		group.AddClass("mcp-tool-group")
		name := k.label(g.Name, "mcp-tool-group-name", css.Heading)
		group.Append(name, false)
		tools := k.note(strings.Join(g.Tools, ", "), "mcp-tool-group-tools")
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
