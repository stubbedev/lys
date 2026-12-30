package settings

import (
	"context"
	"log"

	"github.com/stubbedev/lys/accounts/accountsapi"
	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/mcp/toollist"
	"github.com/stubbedev/lys/settings/internal/locale"
)

const (
	mcpPageID       = config.MCPPath
	mcpDenyTools    = "mcp.deny-tools"
	mcpDenyApps     = "mcp.deny-apps"
	mcpDenyPaths    = "mcp.deny-paths"
	mcpDenyAccounts = "mcp.deny-mail-accounts"
	mcpDenyFolders  = "mcp.deny-mail-folders"
	mcpConfirmPath  = "mcp.confirm"
)

func mcpPage(*config.Config) pageSpec {
	return pageSpec{
		id: mcpPageID, navKey: "settings-nav-mcp", icon: symbolic.PlugZap,
		header: "settings-page-mcp",
		sections: []sectionSpec{
			{title: "settings-section-mcp-deny", rows: []rowSpec{
				field(mcpDenyTools, mcpToolsRow),
				field(mcpDenyApps, mcpAppsRow),
				field(mcpDenyPaths, folderList, mcpPathVet),
			}},
			{title: "settings-section-mcp-mail", rows: []rowSpec{
				field(mcpDenyAccounts, choiceListRow(mcpAccounts, unorderedChoices)),
				field(mcpDenyFolders, choiceListRow(mcpFolders, unorderedChoices)),
			}},
			{title: "settings-section-mcp-confirm", rows: []rowSpec{field(mcpConfirmPath, mcpToolsRow)}},
		},
	}
}

var (
	mcpToolsRow = choiceListRow(func(*kit) lister { return mcpToolChoices }, unorderedChoices)

	mcpAppsRow rowOpt = func(r *rowSpec) {
		r.fullWidth = true
		r.editor = appIDsEditor(appStripSpec{class: "mcp-denied", none: "settings-mcp-apps-none", add: "settings-mcp-add-app", offer: shownApps})
	}
)

// mcpToolChoices is every tool, all those of a noun, and all there are.
func mcpToolChoices() []choice {
	t := locale.T()
	out := []choice{{value: "*", label: t.Get("settings-mcp-every-tool")}}
	for _, g := range toollist.Groups() {
		out = append(out, choice{
			value: g.Name + config.MCPNounSeparator + "*",
			label: t.Get("settings-mcp-tools-of", i18n.Str("noun", g.Name)), group: g.Name,
		})
		for _, tool := range g.Tools {
			out = append(out, choice{value: tool, label: tool, group: g.Name})
		}
	}
	return out
}

func mcpAccounts(k *kit) lister {
	return mcpFromMail(k, func(ctx context.Context, c mailControl) ([]choice, error) {
		all, err := c.Accounts(ctx)
		var out []choice
		for _, a := range accountsapi.Using(all, accountsapi.ServiceMail) {
			out = append(out, choice{value: string(a.ID), label: a.Name})
		}
		return out, err
	})
}

func mcpFolders(k *kit) lister {
	return mcpFromMail(k, func(ctx context.Context, c mailControl) ([]choice, error) {
		names, err := c.folders(ctx)
		out := make([]choice, len(names))
		for i, name := range names {
			out[i] = choice{value: name, label: name}
		}
		return out, err
	})
}

func mcpFromMail(k *kit, read func(context.Context, mailControl) ([]choice, error)) lister {
	return func() []choice {
		found, err := withMail(k, read)
		if err != nil {
			log.Printf("settings: mcp: ask lys-maild what can be denied: %v", err)
		}
		return found
	}
}

// mcpPathVet refuses a folder that no rule can name.
func mcpPathVet(r *rowSpec) {
	r.vet = func(_ context.Context, _ *kit, v any) rowProblem {
		paths, _ := v.([]any)
		for _, path := range paths {
			name, _ := path.(string)
			if err := config.MCPFile.Check(name); err != nil {
				return rowProblem{summary: locale.T().Get("settings-mcp-invalid-entry", i18n.Str("entry", name)), err: err}
			}
		}
		return rowProblem{}
	}
}
