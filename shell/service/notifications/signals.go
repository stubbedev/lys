package notifications

import (
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/fdnotify"
)

// InlineReply is what NotificationReplied carries: the notification and
// the text the user typed into it.
type InlineReply struct {
	ID   uint32 `dbus:"id"`
	Text string `dbus:"text"`
}

// NotificationReplied is the KDE inline-reply extension's signal, sent
// from fdnotify.Path beside the specification's signals.
var NotificationReplied = dbusx.NewSignal[InlineReply](fdnotify.Interface, "NotificationReplied")
