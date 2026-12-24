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
