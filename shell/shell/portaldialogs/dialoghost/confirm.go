package dialoghost

import (
	"context"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/lib/portaldialogs"
	"github.com/stubbedev/lys/shell/service/dialogqueueipc"
)

// Decide asks whether a tool may be used: this once, for the rest of the
// chat when r names one, or not. A dismissed dialog denies, and so does ctx
// ending, which takes it down.
func (h *Dialogs) Decide(ctx context.Context, c portaldialogs.Caller, r dialogqueueipc.Request) dialogqueueipc.Decision {
	access := portaldialogs.AccessRequest{
		Title:      shelllocale.T("portal-tool-title", i18n.Str("tool", r.Tool)),
		Body:       r.Body,
		GrantLabel: shelllocale.T("portal-allow"),
		DenyLabel:  shelllocale.T("portal-deny"),
	}
	if r.ChatID != "" {
		access.Choices = []portaldialogs.Choice{{
			ID:    "permission",
			Label: shelllocale.T("portal-permission"),
			Options: []portaldialogs.Option{
				{ID: string(dialogqueueipc.AllowOnce), Label: shelllocale.T("portal-allow-once")},
				{ID: string(dialogqueueipc.AllowChat), Label: shelllocale.T("portal-allow-chat")},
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
