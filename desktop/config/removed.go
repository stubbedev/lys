package config

import (
	"fmt"
	"maps"
	"path/filepath"
	"slices"

	"github.com/stubbedev/lys/desktop/configfile"
	"github.com/stubbedev/lys/lib/lazy"
)

// removedKey is a key a section no longer reads: what became of it, and
// where the setting lives now.
type removedKey struct {
	key, reason, hint string
}

// vaultMoved is why the vault's own settings left the shell.
const vaultMoved = "the Bitwarden vault moved to lys-secrets"

// dashboardRunsThePowerMenu is why the dashboard's own session commands left.
const dashboardRunsThePowerMenu = "the dashboard's session buttons run the power menu's commands"

const sharedThresholds = "one threshold set per resource serves its bar module and the dashboard"

// previewsAreLys is why the launcher's thumbnail command left.
const previewsAreLys = "removed: lys renders previews and thumbnails itself and runs no thumbnail command"

// textReadingIsLys is why the screenshot's OCR languages left.
const textReadingIsLys = "removed: lys reads screen text itself, matching the fonts it is drawn in, and takes no language list"

// microphoneIsItsOwnModule is why the microphone's settings left the
// audio module.
const microphoneIsItsOwnModule = "the microphone and the capture indicator moved from the audio module to the microphone module"

const offVPNDrawsNothing = "removed: an off VPN draws nothing"

// trayIsBarButtons is why the tray's container keys left: its entries
// are bar buttons, spaced and edge-padded like the bar's other modules.
const trayIsBarButtons = "removed: the tray's entries are bar buttons, spaced by bar.module-spacing and kept off the bar's ends by bar.padding-ends like every other module, with no container of their own"

// cavaDrawsNoContainer is why the visualizer's container keys left.
const cavaDrawsNoContainer = "removed: the visualizer draws its bars alone, with no container behind or around them"

const vpnMarksTheLink = "removed: a VPN draws a lock into the connection icon, put in its -vpn and -vpn-connecting states, instead of an icon beside it"

// denialsAreFlat is why the nested denials left the mcp section.
const denialsAreFlat = "what an assistant may not use is a list for each kind, straight under mcp"

// removedKeys are, by section path, the keys the section no longer
// reads. Setting one is an error diagnostic naming where it went, so a
// setting is never dropped without a word.
var removedKeys = lazy.Value[map[string][]removedKey]{Make: func() map[string][]removedKey {
	return map[string][]removedKey{
		"modules":      removedModuleSections(),
		"launcher":     {{"preview-cmd", previewsAreLys, "delete launcher.preview-cmd: pictures, documents and videos are thumbnailed by lys's own decoders"}},
		launcherSearch: {{formerContacts, "the contacts moved to lys-contacts, which adds launcher.search.contacts.folder as it starts", "delete launcher.search.contacts; Settings adds the CardDAV server of an address book as an account"}},
		MCPPath: {
			{"deny", denialsAreFlat, "mcp.deny-tools, with secret_* for the group secret; power denied session_* too, and network wifi_* and vpn_*"},
			{"mail", denialsAreFlat, "mcp.deny-mail-accounts and mcp.deny-mail-folders"},
			{"files", denialsAreFlat, "mcp.deny-paths"},
			{"apps", denialsAreFlat, "mcp.deny-apps"},
		},
		"modules.dashboard": {
			{"dropdown-lock-command", dashboardRunsThePowerMenu, "modules.power.lock-command"},
			{"dropdown-logout-command", dashboardRunsThePowerMenu, "modules.power.logout-command"},
			{"dropdown-reboot-command", dashboardRunsThePowerMenu, "modules.power.reboot-command"},
			{"dropdown-poweroff-command", dashboardRunsThePowerMenu, "modules.power.shutdown-command"},
			{"usage-warning", sharedThresholds, "thresholds.cpu, thresholds.ram and thresholds.storage"},
			{"usage-error", sharedThresholds, "thresholds.cpu, thresholds.ram and thresholds.storage"},
			{"battery-warning", sharedThresholds, "thresholds.battery"},
			{"battery-critical", sharedThresholds, "thresholds.battery"},
		},
		"modules.audio": {
			{"mic-icon", microphoneIsItsOwnModule, "modules.microphone.icon-live"},
			{"mic-icon-muted", microphoneIsItsOwnModule, "modules.microphone.icon-muted"},
			{"mic-hide-when-idle", microphoneIsItsOwnModule, "modules.microphone.hide-when-idle"},
			{"capture-camera-icon", microphoneIsItsOwnModule, "modules.microphone.capture-camera-icon"},
			{"capture-screen-icon", microphoneIsItsOwnModule, "modules.microphone.capture-screen-icon"},
			{"capture-color", microphoneIsItsOwnModule, "modules.microphone.capture-color"},
		},
		ClockPath:         {{formerCalendars, "the calendars moved to lys-calendar, which adds these folders as it starts", "delete modules.clock.calendars; lysctl calendar add adds a calendar"}},
		"modules.cpu":     {{"thresholds", sharedThresholds, "thresholds.cpu"}},
		"modules.ram":     {{"thresholds", sharedThresholds, "thresholds.ram"}},
		"modules.storage": {{"thresholds", sharedThresholds, "thresholds.storage"}},
		"modules.battery": {{"thresholds", sharedThresholds, "thresholds.battery"}},
		"modules.bitwarden": {
			{"lock-after", vaultMoved, "lys-secrets --vault-lock-after (services.lys-secrets.vault.lockAfter)"},
			{"sync-interval", vaultMoved, "lys-secrets --vault-sync-interval (services.lys-secrets.vault.syncInterval)"},
		},
		"modules.network": {
			{"vpn-disconnected-icon", offVPNDrawsNothing, "delete modules.network.vpn-disconnected-icon"},
			{"vpn-connected-icon", vpnMarksTheLink, "delete modules.network.vpn-connected-icon"},
			{"vpn-connecting-icon", vpnMarksTheLink, "delete modules.network.vpn-connecting-icon"},
		},
		"modules.systray": {
			{"internal-padding", trayIsBarButtons, "delete modules.systray.internal-padding; bar.module-spacing and bar.padding-ends space the tray"},
			{"border-show", trayIsBarButtons, "delete modules.systray.border-show"},
			{"border-color", trayIsBarButtons, "delete modules.systray.border-color"},
			{"button-bg-color", trayIsBarButtons, "delete modules.systray.button-bg-color"},
		},
		"modules.cava": {
			{"border-show", cavaDrawsNoContainer, "delete modules.cava.border-show"},
			{"border-color", cavaDrawsNoContainer, "delete modules.cava.border-color"},
			{"button-bg-color", cavaDrawsNoContainer, "delete modules.cava.button-bg-color"},
		},
		"modules.screenshot": {{"ocr-languages", textReadingIsLys, "delete modules.screenshot.ocr-languages: `lysctl capture text` reads Latin script in the UI's fonts and the installed sans-serif, serif and monospace ones"}},
	}
}}

// removedModuleSections are the modules sections of the removed bar
// modules, each pointing to its replacement's section.
func removedModuleSections() []removedKey {
	out := make([]removedKey, 0, len(removedModules))
	for _, name := range slices.Sorted(maps.Keys(removedModules)) {
		replacement := removedModules[name]
		reason := (&RemovedModuleError{Module: name, Replacement: replacement}).Error()
		out = append(out, removedKey{name, reason, "modules." + string(replacement)})
	}
	return out
}

// removedAt is what became of a key of the section at path, nil for one
// that was never there.
func removedAt(path, key string) *removedKey {
	keys := removedKeys.Get()[path]
	i := slices.IndexFunc(keys, func(r removedKey) bool { return r.key == key })
	if i < 0 {
		return nil
	}
	return &keys[i]
}

// diagnostic reports the key where it is still set, at path.
func (r *removedKey) diagnostic(path string) Diagnostic {
	d := Diagnostic{Kind: DiagnosticError, Title: "removed config key"}.
		field("Field", path).
		field("Reason", r.reason)
	d.Hint = r.hint
	return d
}

// setError is the error of setting the key, which path names, and nothing
// else.
func (r *removedKey) setError(path string) error {
	return fmt.Errorf("config: %s is no longer read: %s (%s)", path, r.reason, r.hint)
}

// RemovedValue is what the files in dir still set at path, a key that is no
// longer read, for the program that the setting moved to: runtime.yaml's value
// before the config file's, false for none. It writes nothing.
func RemovedValue(dir, path string) (any, bool, error) {
	overrides, err := readOverlay(RuntimeOverlayPath(filepath.Join(dir, configfile.Main)))
	if err != nil {
		return nil, false, err
	}
	if v, ok := PathValue(overrides.tree, path); ok {
		return v, true, nil
	}
	tree, err := readExistingTree(DiscoverMain(dir))
	if err != nil {
		return nil, false, err
	}
	v, ok := PathValue(tree, path)
	return v, ok, nil
}
