// Package shellbus is where lys-shell serves its D-Bus interfaces: every
// one on the session bus under Name, each at an object of its own. The
// package of an interface holds the rest of its contract. Name without an
// owner is a shell that is not running, an object it does not serve a
// feature that is off.
package shellbus

import dbus "github.com/stubbedev/lys/lib/third_party/godbus"

// Name is the shell's bus name. The shell takes it once every interface
// is served, so a call the bus starts the shell for finds them all.
const Name = "dev.stubbe.lys.Shell1"

// AppID is the shell's application id: its windows and shortcuts carry it,
// and the shell that owns it on the bus is the only one of the session.
const AppID = "dev.stubbe.lys.shell"

const root dbus.ObjectPath = "/dev/stubbe/lys/"

// The objects, one for each interface.
const (
	AudioPath         = root + "Audio"
	BarPath           = root + "Bar"
	BrightnessPath    = root + "Brightness"
	CalendarPath      = root + "Calendar"
	ClipboardPath     = root + "Clipboard"
	ContactsPath      = root + "Contacts"
	DialogQueuePath   = root + "DialogQueue"
	FileChooserPath   = root + "FileChooser"
	FocusPath         = root + "Focus"
	IdleInhibitPath   = root + "IdleInhibit"
	LauncherPath      = root + "Launcher"
	MediaPath         = root + "Media"
	MTPPath           = root + "MTP"
	NightlightPath    = root + "Nightlight"
	NotesPath         = root + "Notes"
	NotificationsPath = root + "Notifications"
	PortalDialogsPath = root + "PortalDialogs"
	PrintPath         = root + "Print"
	RecorderPath      = root + "Recorder"
	ScreenshotPath    = root + "Screenshot"
	SharePickerPath   = root + "SharePicker"
	ShellPath         = root + "Shell"
	TrayPath          = root + "Tray"
	VPNPath           = root + "Vpn"
	WallpaperPath     = root + "Wallpaper"
	WidgetPath        = root + "Widget"
)
