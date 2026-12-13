package mail

import (
	"context"
	"log"
	"time"

	"github.com/stubbedev/lys/desktop/i18n"

	"github.com/stubbedev/lys/shell/internal/desktopnotify"
)

// DesktopNotifier fires mail notifications as lys-shell through the
// session's notification daemon.
type DesktopNotifier struct {
	Sender *desktopnotify.Sender
	// RunShell runs a clicked notification's command line.
	RunShell func(line string)
}

const notifyTimeout = 5 * time.Second

const clickWait = 30 * time.Minute

// Notify sends in the background and logs a failure, which must not fail
// the count.
func (d DesktopNotifier) Notify(summary, body, icon, click string) {
	go func() {
		source := i18n.T("notification-source-mail")
		if click == "" {
			ctx, cancel := context.WithTimeout(context.Background(), notifyTimeout)
			defer cancel()
			if _, err := d.Sender.Send(ctx, source, summary, body, icon); err != nil {
				log.Printf("mail: notify: %v", err)
			}
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), clickWait)
		defer cancel()
		actions := []desktopnotify.Action{{Key: "default", Label: i18n.T("mail-notification-open")}}
		key, ok, err := d.Sender.Ask(ctx, source, summary, body, icon, actions, 0)
		if err != nil {
			log.Printf("mail: notify: %v", err)
			return
		}
		if ok && key == "default" {
			d.RunShell(click)
		}
	}()
}
