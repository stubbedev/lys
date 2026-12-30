package config

import "reflect"

// ModulesConfig is the `modules` mapping, one section per bar module.
// Config embeds it, so cfg.Battery reads cfg.ModulesConfig.Battery.
//
// Configuration for all available lys-shell modules.
type ModulesConfig struct {
	// Audio module: the speaker.
	Audio AudioConfig `cfg:"audio"`
	// Background apps indicator module.
	BackgroundApps BackgroundAppsConfig `cfg:"background-apps"`
	// Battery status module.
	Battery BatteryConfig `cfg:"battery"`
	// Bluetooth connection module.
	Bluetooth BluetoothConfig `cfg:"bluetooth"`
	// Backlight brightness module.
	Brightness BrightnessConfig `cfg:"brightness"`
	// Cava audio visualizer module.
	Cava CavaConfig `cfg:"cava"`
	// Clock display module.
	Clock ClockConfig `cfg:"clock"`
	// Control center module.
	ControlCenter ControlCenterConfig `cfg:"control-center"`
	// CPU usage module.
	CPU CpuConfig `cfg:"cpu"`
	// Dashboard module.
	Dashboard DashboardConfig `cfg:"dashboard"`
	// Focus session module.
	Focus FocusConfig `cfg:"focus"`
	// Night light (blue light filter) module.
	Nightlight NightlightConfig `cfg:"nightlight,deprecated=hyprsunset"`
	// Idle inhibitor module.
	IdleInhibit IdleInhibitConfig `cfg:"idle-inhibit"`
	// Keybind mode indicator module.
	KeybindMode KeybindModeConfig `cfg:"keybind-mode"`
	// Keyboard input module.
	KeyboardInput KeyboardInputConfig `cfg:"keyboard-input"`
	// Bitwarden vault module.
	Bitwarden BitwardenConfig `cfg:"bitwarden"`
	// Unread mail count module.
	Mail MailConfig `cfg:"mail"`
	// Media player module.
	Media MediaConfig `cfg:"media"`
	// Microphone module: the microphone and the capture indicator.
	Microphone MicrophoneConfig `cfg:"microphone"`
	// Minimized windows module.
	MinimizedWindows MinimizedWindowsConfig `cfg:"minimized-windows"`
	// Network connection module.
	Network NetworkConfig `cfg:"network"`
	// Network traffic statistics module.
	Netstat NetstatConfig `cfg:"netstat"`
	// Notification center module.
	Notification NotificationConfig `cfg:"notifications,deprecated=notification"`
	// Power menu module.
	Power PowerConfig `cfg:"power"`
	// Power profile indicator/switcher module.
	PowerProfiles PowerProfilesConfig `cfg:"power-profiles"`
	// RAM usage module.
	RAM RamConfig `cfg:"ram"`
	// Screen recorder module.
	Recorder RecorderConfig `cfg:"recorder"`
	// Screenshot capture module.
	Screenshot ScreenshotConfig `cfg:"screenshot"`
	// Storage usage module.
	Storage StorageConfig `cfg:"storage"`
	// Separator module.
	Separator SeparatorConfig `cfg:"separator"`
	// System tray module.
	Systray SystrayConfig `cfg:"systray"`
	// Sessions of the agents module.
	AgentsModule AgentsModuleConfig `cfg:"agents"`
	// Todos of Calendar module.
	Todos TodosConfig `cfg:"todos"`
	// treeman worktree health module.
	Treeman TreemanConfig `cfg:"treeman"`
	// Weather display module.
	Weather WeatherConfig `cfg:"weather"`
	// Workspace switcher module, on whichever compositor runs.
	Workspaces WorkspacesConfig `cfg:"workspaces"`
	// Window title module.
	WindowTitle WindowTitleConfig `cfg:"window-title"`
	// World clock module.
	WorldClock WorldClockConfig `cfg:"world-clock"`
	// Custom user-defined modules, each backed by a shell command. Reference
	// them in a layout with `custom-<id>`.
	//
	// ## Example
	//
	// ```yaml
	// modules:
	//   custom:
	//     - id: gpu-temp
	//       command: nvidia-smi --query-gpu=temperature.gpu --format=csv,noheader
	//       interval-ms: 5000
	//       icon-name: ld-thermometer-symbolic
	//     - id: weather
	//       command: curl -s wttr.in/?format=%t
	//       interval-ms: 600000
	// ```
	Custom []CustomModuleDefinition `cfg:"custom"`
}

// clicker is a module section with the five bar_button bindings.
type clicker interface {
	Clicks() ClickConfig
}

// ModuleClicks returns the bindings of the [modules.<name>] section
// named by its schema key; ok is false for a module without bindings
// (or without a section).
func (m *ModulesConfig) ModuleClicks(name BarModule) (ClickConfig, bool) {
	v := valueOf(m)
	for _, f := range fieldsOf(v.Type()) {
		if f.key != string(name) {
			continue
		}
		c, ok := reflect.TypeAssert[clicker](v.FieldByIndex(f.index))
		if !ok {
			return ClickConfig{}, false
		}
		return c.Clicks(), true
	}
	return ClickConfig{}, false
}

// DefaultsModules returns every module's schema defaults.
func DefaultsModules() ModulesConfig {
	return ModulesConfig{
		Audio:            DefaultsAudio(),
		BackgroundApps:   DefaultsBackgroundApps(),
		Battery:          DefaultsBattery(),
		Bitwarden:        DefaultsBitwarden(),
		Bluetooth:        DefaultsBluetooth(),
		Brightness:       DefaultsBrightness(),
		Cava:             DefaultsCava(),
		Clock:            DefaultsClock(),
		ControlCenter:    DefaultsControlCenter(),
		CPU:              DefaultsCpu(),
		Dashboard:        DefaultsDashboard(),
		Focus:            DefaultsFocus(),
		Nightlight:       DefaultsNightlight(),
		IdleInhibit:      DefaultsIdleInhibit(),
		KeybindMode:      DefaultsKeybindMode(),
		KeyboardInput:    DefaultsKeyboardInput(),
		Mail:             DefaultsMail(),
		Media:            DefaultsMedia(),
		Microphone:       DefaultsMicrophone(),
		MinimizedWindows: DefaultsMinimizedWindows(),
		Network:          DefaultsNetwork(),
		Netstat:          DefaultsNetstat(),
		Notification:     DefaultsNotification(),
		Power:            DefaultsPower(),
		PowerProfiles:    DefaultsPowerProfiles(),
		RAM:              DefaultsRam(),
		Recorder:         DefaultsRecorder(),
		Screenshot:       DefaultsScreenshot(),
		Storage:          DefaultsStorage(),
		Separator:        DefaultsSeparator(),
		Systray:          DefaultsSystray(),
		AgentsModule:     DefaultsAgentsModule(),
		Todos:            DefaultsTodos(),
		Treeman:          DefaultsTreeman(),
		Weather:          DefaultsWeather(),
		WindowTitle:      DefaultsWindowTitle(),
		Workspaces:       DefaultsWorkspaces(),
		WorldClock:       DefaultsWorldClock(),
		Custom:           []CustomModuleDefinition{},
	}
}
