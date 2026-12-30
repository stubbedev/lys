// Package config loads lys-shell's user configuration: file discovery,
// imports, key names, defaults, layering (defaults < config file <
// runtime overrides), and failure behavior. The schema is declared once
// on the Go types through `cfg` tags (see fields.go); loading, the
// runtime layer, the CLI's get/set/reset/default, and the JSON Schema
// all derive from it.
package config

//go:generate go run ./internal/schemadoc/cmd

import (
	"errors"
	"path/filepath"

	"github.com/stubbedev/lys/desktop/configfile"
	"github.com/stubbedev/lys/desktop/identity"
	"github.com/stubbedev/lys/lib/xdg"
)

// Config is the loaded user configuration.
//
// Main configuration structure for lys-shell.
//
// Represents the complete configuration schema that can be loaded
// from YAML files. All fields have sensible defaults.
type Config struct {
	// YAML files to import and merge before this config.
	//
	// Paths are relative to the config file.
	// Imported values are overridden by values in this file.
	//
	// ```yaml
	// imports: [themes.yaml, modules/clock.yaml]
	// ```
	Imports []string `cfg:"imports,nolayer"`
	// General lys-shell settings.
	General GeneralConfig `cfg:"general"`
	// Bar layout and module placement.
	Bar BarConfig `cfg:"bar"`
	// The standalone dock: pinned apps and open windows on a surface of its own.
	Dock DockConfig `cfg:"dock"`
	// Dropdown foldout panel sizing.
	Dropdowns DropdownsConfig `cfg:"dropdowns"`
	// Styling configuration (theme, fonts, scale).
	Styling StylingConfig `cfg:"styling"`
	// Module-specific configurations.
	ModulesConfig `cfg:"modules"`
	// Warning levels of CPU, RAM, disk and battery, shared by their bar
	// modules and the dashboard.
	Thresholds ThresholdsConfig `cfg:"thresholds"`
	// On-screen display settings.
	Osd OsdConfig `cfg:"osd"`
	// Login screen settings: the greeter and the lock screen.
	Login LoginConfig `cfg:"login"`
	// Screen-share picker settings.
	SharePicker SharePickerConfig `cfg:"share-picker"`
	// Application launcher (rofi replacement) settings.
	Launcher LauncherConfig `cfg:"launcher"`
	// Animation settings.
	Animations AnimationsConfig `cfg:"animations"`
	// Wallpaper service settings.
	Wallpaper WallpaperConfig `cfg:"wallpaper"`
	// Desktop-portal policy for sandboxed apps.
	Portal PortalConfig `cfg:"portal"`
	// The coding agents.
	Agents AgentsConfig `cfg:"agents"`
	// The Calendar application.
	Calendar CalendarConfig `cfg:"calendar"`
	// Clipboard history settings.
	Clipboard ClipboardConfig `cfg:"clipboard"`
	// Color picker settings.
	ColorPicker ColorPickerConfig `cfg:"colorpicker"`
	// Built-in idle policy: dim, lock, screens off and suspend.
	Idle IdleConfig `cfg:"idle"`
	// The Passwords page over the keyring.
	Passwords PasswordsConfig `cfg:"passwords"`
	// Removable drives: mounting them as they are plugged in.
	Drives DrivesConfig `cfg:"drives"`
	// The Notes application.
	Notes NotesConfig `cfg:"notes"`
	// MCP server access policy.
	MCP MCPConfig `cfg:"mcp"`
}

// Defaults returns the schema defaults for every section.
func Defaults() *Config {
	return &Config{
		Imports:       []string{},
		General:       DefaultsGeneral(),
		Bar:           DefaultsBar(),
		Dock:          DefaultsDock(),
		Dropdowns:     DropdownsConfig{},
		Styling:       DefaultsStyling(),
		ModulesConfig: DefaultsModules(),
		Thresholds:    DefaultsThresholds(),
		Osd:           DefaultsOsd(),
		Login:         DefaultsLogin(),
		SharePicker:   DefaultsSharePicker(),
		Launcher:      DefaultsLauncher(),
		Animations:    DefaultsAnimations(),
		Wallpaper:     DefaultsWallpaper(),
		Portal:        DefaultsPortal(),
		Agents:        DefaultsAgents(),
		Calendar:      DefaultsCalendar(),
		Clipboard:     DefaultsClipboard(),
		ColorPicker:   DefaultsColorPicker(),
		Idle:          DefaultsIdle(),
		Passwords:     DefaultsPasswords(),
		Drives:        DefaultsDrives(),
		MCP:           DefaultsMCP(),
	}
}

// Dir returns the lys-shell configuration directory:
// $XDG_CONFIG_HOME/lys-shell, or ~/.config/lys-shell when XDG_CONFIG_HOME is
// not an absolute path, both read through getenv. Neither being one is
// an error: there is nowhere to look.
func Dir(getenv func(string) string) (string, error) {
	dir, ok := xdg.Env(getenv).ConfigDir(identity.Name)
	if !ok {
		return "", errors.New("config: neither XDG_CONFIG_HOME nor HOME is an absolute path")
	}
	return dir, nil
}

// DiscoverMain resolves the user's main config file inside dir:
// config.yaml, else an existing config.yml. When neither exists yet,
// the config.yaml path is returned, so fresh installs and explicit
// missing-file handling agree on one path.
func DiscoverMain(dir string) string {
	main := filepath.Join(dir, configfile.Main)
	if yml := filepath.Join(dir, "config.yml"); !fileExists(main) && fileExists(yml) {
		return yml
	}
	return main
}

// LoadFile loads one main config file with its imports onto the
// defaults. A file-level failure (unreadable, unparseable, a broken
// import) returns the defaults with that error. A bad value in one field keeps
// that field's default and applies the rest; those field errors are
// returned joined, as diagnostics.
func LoadFile(path string) (*Config, error) {
	tree, err := loadTree(path)
	if err != nil {
		return Defaults(), err
	}
	tree = migrate(tree)
	cfg := Defaults()
	var diags []error
	apply := &layerApply{kind: configLayer, sink: func(d Diagnostic) { diags = append(diags, d) }}
	apply.applyContainer(valueOf(cfg), tree, "")
	return cfg, errors.Join(diags...)
}
