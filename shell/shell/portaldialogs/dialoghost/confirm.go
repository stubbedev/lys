package dialoghost

import (
	"cmp"

	"github.com/stubbedev/lys/lib/portaldialogs"
	"github.com/stubbedev/lys/shell/service/dialogqueueipc"
)

// Decide asks whether a tool may be used: this once, for the rest of the
// chat when r names one, or not. A dismissed dialog denies.
func (h *Dialogs) Decide(r dialogqueueipc.Request) dialogqueueipc.Decision {
	access := portaldialogs.AccessRequest{
		Title:      r.Title,
		Body:       r.Body,
		GrantLabel: cmp.Or(r.GrantLabel, "Allow"),
		DenyLabel:  cmp.Or(r.DenyLabel, "Deny"),
	}
	if r.ChatID != "" {
		access.Choices = []portaldialogs.Choice{{
			ID:    "permission",
			Label: "Permission",
			Options: []portaldialogs.Option{
				{ID: string(dialogqueueipc.AllowOnce), Label: "Allow once"},
				{ID: string(dialogqueueipc.AllowChat), Label: cmp.Or(r.AllowChatLabel, "Always for this chat")},
			},
			Initial: string(dialogqueueipc.AllowOnce),
		}}
	}
	granted, picked := h.Access(portaldialogs.Caller{}, access)
	switch {
	case !granted:
		return dialogqueueipc.Deny
	case len(picked) == 0:
		return dialogqueueipc.AllowOnce
	}
	return dialogqueueipc.Decision(picked[0].Value)
}
