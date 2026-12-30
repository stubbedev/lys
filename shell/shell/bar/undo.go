package bar

import (
	"log"
	"time"

	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/shell/osdview"
	"github.com/stubbedev/lys/shell/service/undoing"
	"github.com/stubbedev/lys/ui/app"
)

// undoOffer offers the undo of a change in a toast that show flashes, and says
// in another why one failed.
func undoOffer(ctx ModuleContext, show func(osdview.Event)) undoing.Offer {
	return func(done string, undo undoing.Undo) {
		show(undoToast(done, symbolic.Check).WithUndo(func() {
			ctx.Go(func() {
				if err := boundedWrite(ctx, undo); err != nil {
					log.Printf("undo: %v", err)
					show(undoToast(undoing.Failure(err), symbolic.Failed))
				}
			})
		}))
	}
}

func undoToast(text, icon string) osdview.Event {
	return osdview.Toast(text, icon).WithDuration(uint32(app.ToastLife / time.Millisecond)).Owed()
}
