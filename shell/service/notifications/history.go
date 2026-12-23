package notifications

import "github.com/stubbedev/lys/shell/service/notificationsipc"

// Key is the notification's place in the history, the store's
// (timestamp, id) index.
func (n *Notification) Key() notificationsipc.Key {
	return notificationsipc.Key{Stamp: n.Added.UnixMilli(), ID: n.ID}
}
