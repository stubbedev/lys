package config

// The config paths that several packages read or write by name.
const (
	// AIProvidersPath holds the AI providers, keyed by provider id.
	AIProvidersPath = "launcher.search.ai.providers"
	// LauncherHotkeysPath holds the launcher rows a key runs.
	LauncherHotkeysPath = "launcher.search.hotkeys"
	// RecorderWebcamXPath and RecorderWebcamYPath place the webcam on a
	// recording.
	RecorderWebcamXPath = "modules.recorder.webcam-x"
	RecorderWebcamYPath = "modules.recorder.webcam-y"
)

// ClockPath is the settings of the clock.
const ClockPath = "modules.clock"

const formerCalendars = "calendars"

// FormerCalendarsPath held the calendars the shell read itself. It is
// removed, and lys-calendar reads what is still set there with
// RemovedValue.
const FormerCalendarsPath = ClockPath + "." + formerCalendars

const (
	launcherSearch = "launcher.search"
	formerContacts = "contacts"
)

// FormerContactsFolderPath held the folder of contacts that the launcher read
// itself. It is removed, and lys-contacts reads what is still set there with
// RemovedValue.
const FormerContactsFolderPath = launcherSearch + "." + formerContacts + ".folder"
