// Package statusnotifier names the D-Bus protocol of the tray,
// StatusNotifierItem, once for the bar that hosts the items and for the
// compositor that puts X tray icons on it.
package statusnotifier

const (
	// WatcherName is the bus name of the watcher, which knows the items and
	// the hosts.
	WatcherName = "org.kde.StatusNotifierWatcher"
	// WatcherPath is the object the watcher serves WatcherInterface at.
	WatcherPath = "/StatusNotifierWatcher"
	// WatcherInterface is what the watcher serves, named as its bus name.
	WatcherInterface = WatcherName
	// ItemInterface is what an item serves.
	ItemInterface = "org.kde.StatusNotifierItem"
	// ItemPath is where an item serves it, unless it registers with a path
	// of its own.
	ItemPath = "/StatusNotifierItem"
)
