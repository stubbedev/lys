package config

import (
	"errors"
	"maps"
	"os"
	"strings"
	"testing"
)

// A key the vault took to lys-secrets is an error naming where it went,
// and the rest of the section still applies; a section without it has
// no such error.
func TestRemovedVaultKeysPointToLysSecrets(t *testing.T) {
	cfg, err := loadBitwarden(t, "    lock-after: 5\n    sync-interval: 10\n    email: ada@example.com\n")
	var diags []Diagnostic
	for _, e := range unwrapJoined(err) {
		if d, ok := errors.AsType[Diagnostic](e); ok && d.Title == "removed config key" {
			diags = append(diags, d)
		}
	}
	if len(diags) != 2 {
		t.Fatalf("removed-key diagnostics %+v from %v", diags, err)
	}
	for i, want := range []struct{ field, hint string }{
		{"modules.bitwarden.lock-after", "lys-secrets --vault-lock-after (services.lys-secrets.vault.lockAfter)"},
		{"modules.bitwarden.sync-interval", "lys-secrets --vault-sync-interval (services.lys-secrets.vault.syncInterval)"},
	} {
		d := diags[i]
		if d.Kind != DiagnosticError || d.Field("Field") != want.field || d.Hint != want.hint || d.Field("Reason") != vaultMoved {
			t.Errorf("diagnostic %d = %+v", i, d)
		}
	}
	if cfg.Bitwarden.Email != "ada@example.com" {
		t.Errorf("the section's other keys did not apply: email %q", cfg.Bitwarden.Email)
	}
	if _, err := loadBitwarden(t, "    email: ada@example.com\n"); err != nil {
		t.Errorf("a section without removed keys = %v", err)
	}
}

func unwrapJoined(err error) []error {
	if j, ok := err.(interface{ Unwrap() []error }); ok {
		return j.Unwrap()
	}
	if err == nil {
		return nil
	}
	return []error{err}
}

func TestRemovedDashboardCommandsPointToThePowerModule(t *testing.T) {
	cfg, err := LoadFile(writeFile(t, t.TempDir(), "config.yaml", "modules:\n  dashboard:\n    dropdown-reboot-command: reboot-now\n    temp-error: 90\n"))
	var diags []Diagnostic
	for _, e := range unwrapJoined(err) {
		if d, ok := errors.AsType[Diagnostic](e); ok && d.Title == "removed config key" {
			diags = append(diags, d)
		}
	}
	if len(diags) != 1 {
		t.Fatalf("removed-key diagnostics %+v from %v", diags, err)
	}
	if d := diags[0]; d.Kind != DiagnosticError || d.Field("Field") != "modules.dashboard.dropdown-reboot-command" || d.Hint != "modules.power.reboot-command" || d.Field("Reason") != dashboardRunsThePowerMenu {
		t.Errorf("diagnostic = %+v", d)
	}
	if cfg.Dashboard.TempError != 90 {
		t.Errorf("the section's other keys did not apply: temp-error %v", cfg.Dashboard.TempError)
	}
	if _, err := LoadFile(writeFile(t, t.TempDir(), "config.yaml", "modules:\n  dashboard:\n    temp-error: 90\n")); err != nil {
		t.Errorf("a dashboard section without removed keys = %v", err)
	}
}

func TestTheFormerPerModuleAndDashboardThresholdsNameTheSharedSet(t *testing.T) {
	cfg, err := LoadFile(writeFile(t, t.TempDir(), "config.yaml", `modules:
  cpu:
    format: "{{ percent }}"
    thresholds: [{above: 70, icon-color: red}]
  ram:
    thresholds: []
  storage:
    thresholds: []
  battery:
    thresholds: []
  dashboard:
    usage-warning: 50
    usage-error: 90
    battery-warning: 40
    battery-critical: 10
    temp-error: 95
`))
	got := map[string]string{}
	for _, e := range unwrapJoined(err) {
		d, ok := errors.AsType[Diagnostic](e)
		if !ok || d.Title != "removed config key" || d.Kind != DiagnosticError || d.Field("Reason") != sharedThresholds {
			t.Errorf("diagnostic %v", e)
			continue
		}
		got[d.Field("Field")] = d.Hint
	}
	usage := "thresholds.cpu, thresholds.ram and thresholds.storage"
	want := map[string]string{
		"modules.cpu.thresholds":             "thresholds.cpu",
		"modules.ram.thresholds":             "thresholds.ram",
		"modules.storage.thresholds":         "thresholds.storage",
		"modules.battery.thresholds":         "thresholds.battery",
		"modules.dashboard.usage-warning":    usage,
		"modules.dashboard.usage-error":      usage,
		"modules.dashboard.battery-warning":  "thresholds.battery",
		"modules.dashboard.battery-critical": "thresholds.battery",
	}
	if !maps.Equal(got, want) {
		t.Errorf("removed keys = %v, want %v", got, want)
	}
	if cfg.CPU.Format != "{{ percent }}" || cfg.Dashboard.TempError != 95 {
		t.Errorf("the sections' other keys did not apply: cpu %+v, dashboard %+v", cfg.CPU, cfg.Dashboard)
	}
	if len(cfg.Thresholds.CPU) != len(DefaultsThresholds().CPU) {
		t.Errorf("a removed key reached the shared set: %+v", cfg.Thresholds.CPU)
	}
}

func TestTheRemovedOCRLanguagesAreRefusedAndTheSectionStillApplies(t *testing.T) {
	cfg, err := LoadFile(writeFile(t, t.TempDir(), "config.yaml", "modules:\n  screenshot:\n    ocr-languages: [eng, deu]\n    thumbnail-ms: 1200\n"))
	var diags []Diagnostic
	for _, e := range unwrapJoined(err) {
		if d, ok := errors.AsType[Diagnostic](e); ok && d.Title == "removed config key" {
			diags = append(diags, d)
		}
	}
	if len(diags) != 1 {
		t.Fatalf("removed-key diagnostics %+v from %v", diags, err)
	}
	d := diags[0]
	if d.Kind != DiagnosticError || d.Field("Field") != "modules.screenshot.ocr-languages" || d.Field("Reason") != textReadingIsLys || !strings.HasPrefix(d.Hint, "delete modules.screenshot.ocr-languages: ") {
		t.Errorf("diagnostic = %+v", d)
	}
	if cfg.Screenshot.ThumbnailMs != 1200 {
		t.Errorf("the section's other keys did not apply: thumbnail-ms %v", cfg.Screenshot.ThumbnailMs)
	}
	if _, err := LoadFile(writeFile(t, t.TempDir(), "config.yaml", "modules:\n  screenshot:\n    thumbnail-ms: 1200\n")); err != nil {
		t.Errorf("a screenshot section without removed keys = %v", err)
	}
}

func TestTheRemovedVPNDisconnectedIconIsRefusedAndTheSectionStillApplies(t *testing.T) {
	cfg, err := LoadFile(writeFile(t, t.TempDir(), "config.yaml", "modules:\n  network:\n    vpn-disconnected-icon: ld-vpn-animated-symbolic\n    label: always\n"))
	var diags []Diagnostic
	for _, e := range unwrapJoined(err) {
		if d, ok := errors.AsType[Diagnostic](e); ok && d.Title == "removed config key" {
			diags = append(diags, d)
		}
	}
	if len(diags) != 1 {
		t.Fatalf("removed-key diagnostics %+v from %v", diags, err)
	}
	if d := diags[0]; d.Kind != DiagnosticError || d.Field("Field") != "modules.network.vpn-disconnected-icon" || d.Field("Reason") != offVPNDrawsNothing {
		t.Errorf("diagnostic = %+v", d)
	}
	if cfg.Network.Label != LabelAlways {
		t.Errorf("the section's other keys did not apply: label is %q", cfg.Network.Label)
	}
	if _, err := LoadFile(writeFile(t, t.TempDir(), "config.yaml", "modules:\n  network:\n    label: always\n")); err != nil {
		t.Errorf("a network section without removed keys = %v", err)
	}
}

func TestTheRemovedVPNIconsAreRefusedAndTheSectionStillApplies(t *testing.T) {
	cfg, err := LoadFile(writeFile(t, t.TempDir(), "config.yaml", "modules:\n  network:\n    vpn-connected-icon: ld-lock-symbolic\n    vpn-connecting-icon: ld-lock-open-symbolic\n    label: always\n"))
	got := map[string]string{}
	for _, e := range unwrapJoined(err) {
		if d, ok := errors.AsType[Diagnostic](e); ok && d.Title == "removed config key" {
			got[d.Field("Field")] = d.Field("Reason")
		}
	}
	want := map[string]string{
		"modules.network.vpn-connected-icon":  vpnMarksTheLink,
		"modules.network.vpn-connecting-icon": vpnMarksTheLink,
	}
	if !maps.Equal(got, want) {
		t.Errorf("removed-key diagnostics %v, want %v", got, want)
	}
	if cfg.Network.Label != LabelAlways {
		t.Errorf("the section's other keys did not apply: label is %q", cfg.Network.Label)
	}
}

func TestSettingARemovedKeySaysWhereItsSettingWent(t *testing.T) {
	const key, now = "modules.dashboard.dropdown-reboot-command", "modules.power.reboot-command"
	for _, tc := range []struct {
		name  string
		path  string
		value any
		icon  string
	}{
		{"alone", key, "reboot-now", ""},
		{"alone in a section", "modules.dashboard", map[string]any{"dropdown-reboot-command": "reboot-now"}, ""},
		{"beside another", "modules.dashboard", map[string]any{"dropdown-reboot-command": "reboot-now", "icon-override": "star"}, "star"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			sink, diags := collectDiags()
			svc := Load(t.TempDir(), sink)
			err := svc.SetByPath(tc.path, tc.value)
			if refused := tc.icon == ""; refused != (err != nil) || refused && (!strings.Contains(err.Error(), key) || !strings.Contains(err.Error(), now)) {
				t.Errorf("err = %v, want one naming %s and %s only where nothing else is set", err, key, now)
			}
			if d := diags(); len(d) != 1 || d[0].Field("Field") != key || d[0].Hint != now {
				t.Errorf("diagnostics %+v, want %s and where it went", d, key)
			}
			if got := svc.Config().Dashboard.IconOverride; got != tc.icon {
				t.Errorf("icon %q, want %q", got, tc.icon)
			}
		})
	}
}

func TestTheProgramASettingMovedToReadsWhatIsStillSet(t *testing.T) {
	const main, overlay = "modules:\n  clock:\n    calendars:\n      - {path: ~/work, color: blue}\n", "modules:\n  clock:\n    calendars:\n      - {path: /own}\n"
	for name, c := range map[string]struct{ main, overlay, want string }{
		"the config file":   {main: main, want: "~/work"},
		"an override of it": {main: main, overlay: overlay, want: "/own"},
		"an override alone": {overlay: overlay, want: "/own"},
		"another key":       {main: "modules:\n  clock:\n    format: \"%H\"\n"},
		"no configuration":  {},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			for file, text := range map[string]string{"config.yaml": c.main, "runtime.yaml": c.overlay} {
				if text != "" {
					writeFile(t, dir, file, text)
				}
			}
			v, ok, err := RemovedValue(dir, FormerCalendarsPath)
			if err != nil || ok != (c.want != "") {
				t.Fatalf("%v, %v, %v", v, ok, err)
			}
			if !ok {
				if left, err := os.ReadDir(dir); err != nil || c.main == "" && len(left) != 0 {
					t.Errorf("reading wrote %v, %v", left, err)
				}
				return
			}
			if path, _ := PathValue(v.([]any)[0], "path"); path != c.want {
				t.Errorf("the path is %v, want %s", path, c.want)
			}
		})
	}
}
