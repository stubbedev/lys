package dialoghost

import (
	"cmp"

	"github.com/stubbedev/lys/lib/portaldialogs"
	"github.com/stubbedev/lys/shell/shell/dialogqueue"
	"github.com/stubbedev/lys/ui/widget"
)

// Confirm asks the shell dialog queue to grant or deny r.
func (h *Dialogs) Confirm(r dialogqueue.ConfirmRequest) bool {
	ok, _ := h.ask(portaldialogs.Caller{}, func(answer func(bool, string)) *widget.Card {
		return h.confirm(answer, nil, consentText{
			title:   r.Title,
			body:    r.Body,
			decline: cmp.Or(r.DenyLabel, "Deny"),
			grant:   cmp.Or(r.GrantLabel, "Allow"),
		})
	})
	return ok
}
