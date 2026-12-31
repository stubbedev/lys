package config

import (
	"reflect"
	"strings"

	"github.com/stubbedev/lys/lib/lazy"
)

// i18nPrefixes are the settings label prefixes, by schema name. A
// field's label key is its struct's prefix, a dash and its canonical
// key, the key the settings domain's FTL carries.
var i18nPrefixes = lazy.Value[map[string]string]{Make: func() map[string]string {
	return map[string]string{
		"AgentHook":                 "settings-agents-hook",
		"AgentLanguageServer":       "settings-agents-language-server",
		"AgentMCPOAuth":             "settings-agents-mcp-oauth",
		"AgentMCPServer":            "settings-agents-mcp-server",
		"AgentSearchConfig":         "settings-agents-search",
		"AgentsConfig":              "settings-agents",
		"AnimationsConfig":          "settings-animations",
		"AgentsModuleConfig":        "settings-modules-agents",
		"AudioConfig":               "settings-modules-audio",
		"BarConfig":                 "settings-bar",
		"BackgroundAppsConfig":      "settings-modules-background-apps",
		"BatteryConfig":             "settings-modules-battery",
		"BitwardenConfig":           "settings-modules-bitwarden",
		"BluetoothConfig":           "settings-modules-bluetooth",
		"BrightnessConfig":          "settings-modules-brightness",
		"CalendarConfig":            "settings-calendar",
		"CavaConfig":                "settings-modules-cava",
		"ClockConfig":               "settings-modules-clock",
		"ControlCenterConfig":       "settings-modules-control-center",
		"CpuConfig":                 "settings-modules-cpu",
		"CustomModuleDefinition":    "settings-modules-custom",
		"DashboardConfig":           "settings-modules-dashboard",
		"DockConfig":                "settings-dock",
		"DropdownsConfig":           "settings-dropdowns",
		"GeneralConfig":             "settings-general",
		"NightlightConfig":          "settings-modules-nightlight",
		"FocusConfig":               "settings-modules-focus",
		"IdleConfig":                "settings-idle",
		"IdleInhibitConfig":         "settings-modules-idle-inhibit",
		"IdleTimeouts":              "settings-idle-timeouts",
		"NotesConfig":               "settings-notes",
		"PasswordsConfig":           "settings-passwords",
		"KeybindModeConfig":         "settings-modules-keybind-mode",
		"KeyboardInputConfig":       "settings-modules-keyboard-input",
		"MicrophoneConfig":          "settings-modules-microphone",
		"MinimizedWindowsConfig":    "settings-modules-minimized-windows",
		"LauncherCombiConfig":       "settings-launcher-combi",
		"LauncherConfig":            "settings-launcher",
		"LauncherDrunConfig":        "settings-launcher-drun",
		"LauncherEmojiConfig":       "settings-launcher-emoji",
		"LauncherFilebrowserConfig": "settings-launcher-filebrowser",
		"LauncherHistoryConfig":     "settings-launcher-history",
		"LauncherRunConfig":         "settings-launcher-run",
		"LockdownConfig":            "settings-portal-lockdown",
		"DynamicLauncherConfig":     "settings-portal-dynamic-launcher",
		"ClipboardConfig":           "settings-clipboard",
		"ColorPickerConfig":         "settings-colorpicker",
		"DrivesConfig":              "settings-drives",
		"LauncherSearchConfig":      "settings-launcher-search",
		"LauncherQuicklink":         "settings-launcher-quicklink",
		"LauncherSnippet":           "settings-launcher-snippet",
		"LauncherTranslateConfig":   "settings-launcher-translate",
		"LauncherAICommand":         "settings-launcher-ai-command",
		"LauncherAIModel":           "settings-launcher-ai-model",
		"LauncherFocusProfile":      "settings-launcher-focus-profile",
		"LauncherAlias":             "settings-launcher-alias",
		"LauncherHotkey":            "settings-launcher-hotkey",
		"LauncherSshConfig":         "settings-launcher-ssh",
		"LauncherWindowConfig":      "settings-launcher-window",
		"LoginConfig":               "settings-login",
		"LoginGreeterConfig":        "settings-login-greeter",
		"LoginLockConfig":           "settings-login-lock",
		"MCPConfig":                 "settings-mcp",
		"MailConfig":                "settings-modules-mail",
		"MediaConfig":               "settings-modules-media",
		"NetstatConfig":             "settings-modules-netstat",
		"NetworkConfig":             "settings-modules-network",
		"NotificationConfig":        "settings-modules-notifications",
		"NotificationDndConfig":     "settings-modules-notifications-dnd",
		"OsdConfig":                 "settings-osd",
		"ThresholdsConfig":          "settings-thresholds",
		"PaletteConfig":             "settings-palette",
		"PortalScreenCastConfig":    "settings-portal-screen-cast",
		"PowerConfig":               "settings-modules-power",
		"PowerProfilesConfig":       "settings-modules-power-profiles",
		"RamConfig":                 "settings-modules-ram",
		"RecorderConfig":            "settings-modules-recorder",
		"RecorderReplayConfig":      "settings-modules-recorder-replay",
		"ScreenshotConfig":          "settings-modules-screenshot",
		"SeparatorConfig":           "settings-modules-separator",
		"SharePickerConfig":         "settings-share-picker",
		"StorageConfig":             "settings-modules-storage",
		"StylingConfig":             "settings-styling",
		"SystrayConfig":             "settings-modules-systray",
		"TodosConfig":               "settings-modules-todos",
		"TreemanConfig":             "settings-modules-treeman",
		"UserSessionConfig":         "settings-modules-dashboard-user-session",
		"WallpaperConfig":           "settings-wallpaper",
		"WallpaperWidgetsConfig":    "settings-wallpaper-widgets",
		"WorkspacesConfig":          "settings-modules-workspaces",
		"WeatherConfig":             "settings-modules-weather",
		"WindowTitleConfig":         "settings-modules-window-title",
		"WorldClockConfig":          "settings-modules-world-clock",
	}
}}

// I18nKey is the settings label key of the field at a dot path, false
// for a path that names no field, a container, or a field of a struct
// without a prefix.
func I18nKey(path string) (string, bool) {
	t, f, ok := fieldAtPath(typeOf[Config](), path)
	if !ok || isContainer(f.typ) || f.noI18n {
		return "", false
	}
	prefix, ok := i18nPrefixes.Get()[schemaName(t)]
	if !ok {
		return "", false
	}
	return prefix + "-" + f.key, true
}

// fieldAtPath finds the field a dot path names (canonical keys or
// aliases) and the struct type holding it.
func fieldAtPath(t reflect.Type, path string) (reflect.Type, fieldInfo, bool) {
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	if t.Kind() != reflect.Struct {
		return nil, fieldInfo{}, false
	}
	segment, rest, more := strings.Cut(path, ".")
	for _, f := range fieldsOf(t) {
		for _, key := range f.lookupKeys() {
			if key != segment {
				continue
			}
			if !more {
				return t, f, true
			}
			if !isContainer(f.typ) {
				return nil, fieldInfo{}, false
			}
			return fieldAtPath(f.typ, rest)
		}
	}
	return nil, fieldInfo{}, false
}
