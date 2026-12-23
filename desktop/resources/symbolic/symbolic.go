// Package symbolic names the icons that desktop/resources bundles: Lucide's
// by their own names, the logos of Simple Icons as Logo and the brand, and
// lys's own as Lys and the icon. It links none of the drawings.
package symbolic

// The icons that stand for the same thing wherever they show.
const (
	// Delete deletes something, or puts it into the trash.
	Delete = Trash2
	// Close takes away what shows and deletes nothing: a window, a notice, a
	// filter, a choice.
	Close = X
	// NoApp is an app without an icon of its own.
	NoApp = AppWindow
	// Open opens something in the app that is for it.
	Open = ExternalLink
	// Failed is what went wrong.
	Failed = AlertTriangle
	// Reveal shows a hidden text such as a password, and Conceal hides it.
	Reveal  = Eye
	Conceal = EyeOff
)
