package dialoghost

import (
	"context"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/lib/portaldialogs"
	"github.com/stubbedev/lys/shell/service/dialogqueueipc"
)

// Decide asks whether a tool may be used: this once, for the rest of the
// chat when r names one, or not. A dismissed dialog denies, and so does ctx
// ending, which takes it down.
func (h *Dialogs) Decide(ctx context.Context, c portaldialogs.Caller, r dialogqueueipc.Request) dialogqueueipc.Decision {
	access := portaldialogs.AccessRequest{
		Title:      i18n.T("portal-tool-title", i18n.Str("tool", r.Tool)),
		Body:       r.Body,
		GrantLabel: i18n.T("portal-allow"),
		DenyLabel:  i18n.T("portal-deny"),
	}
	if r.ChatID != "" {
		access.Choices = []portaldialogs.Choice{{
			ID:    "permission",
			Label: i18n.T("portal-permission"),
			Options: []portaldialogs.Option{
				{ID: string(dialogqueueipc.AllowOnce), Label: i18n.T("portal-allow-once")},
				{ID: string(dialogqueueipc.AllowChat), Label: i18n.T("portal-allow-chat")},
			},
			Initial: string(dialogqueueipc.AllowOnce),
		}}
	}
	granted, picked := h.access(ctx, c, access)
	switch {
	case !granted:
		return dialogqueueipc.Deny
	case len(picked) == 0:
		return dialogqueueipc.AllowOnce
	}
	return dialogqueueipc.Decision(picked[0].Value)
}
