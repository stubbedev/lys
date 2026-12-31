package config

import (
	"encoding/json"
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func setAsText(t *testing.T, svc *Service, path, text string) {
	t.Helper()
	if err := svc.SetByPath(path, ParseSetting(path, text)); err != nil {
		t.Errorf("%s does not take %q back: %v", path, text, err)
	}
}

func TestEverySettingReadsBackFromItsText(t *testing.T) {
	paths := LeafPaths()
	for _, section := range Sections() {
		paths = append(paths, section.Path)
	}
	svc := Load(t.TempDir(), DiscardDiagnostics)
	read := 0
	for _, path := range paths {
		want, err := DefaultValue(path)
		if err != nil {
			continue
		}
		read++
		shown, err := DefaultSetting(path)
		if err != nil {
			t.Fatal(err)
		}
		setAsText(t, svc, path, shown.String())
		if got, err := svc.GetByPath(path); err != nil || !reflect.DeepEqual(got, want) {
			t.Errorf("%s: %q reads back as %v, %v; want %v", path, shown, got, err, want)
		}
	}
	if read < 1000 {
		t.Errorf("only %d settings had a default", read)
	}
}

func TestASettingsText(t *testing.T) {
	for _, tc := range []struct {
		path, set, want string
	}{
		{"bar.padding", "0.35", "0.35"},
		{"bar.location", "bottom", "bottom"},
		{"modules.battery.format", "true", "true"},
		{"modules.battery.format", "'{{ percent }}' # of it", "'{{ percent }}' # of it"},
		{"modules.battery.format", "Now: playing", "Now: playing"},
		{"bar.bg", "#abc", "#abc"},
		{"modules.battery.icon-show", "false", "false"},
		{"modules.window-title.icon-mappings", "a: b\nc: d", "a: b\nc: d"},
		{"modules.window-title.icon-mappings", "{}", "{}"},
		{"modules.battery.level-icons", "[one, 'two, three']", `[one, 'two, three']`},
	} {
		svc := Load(t.TempDir(), DiscardDiagnostics)
		setAsText(t, svc, tc.path, tc.set)
		if got, err := svc.Setting(tc.path); err != nil || got.String() != tc.want || got.Path() != tc.path {
			t.Errorf("%s set to %q: got %q, %v; want %q", tc.path, tc.set, got, err, tc.want)
		}
	}
}

func TestASettingsJSONHasTheDigitsItsFieldHolds(t *testing.T) {
	setting, err := DefaultSetting("bar.padding")
	if err != nil {
		t.Fatal(err)
	}
	if got, err := json.Marshal(setting); err != nil || string(got) != "0.35" {
		t.Errorf("got %s, %v; want 0.35", got, err)
	}
	if section, err := DefaultSetting("dropdowns"); err != nil {
		t.Error(err)
	} else if got, err := json.Marshal(section); err != nil || !strings.HasPrefix(string(got), `{"agents":{},"audio":{}`) {
		t.Errorf("got %s, %v; want an object", got, err)
	}
	if _, err := DefaultSetting("bar.nope"); err == nil {
		t.Error("a setting there is not was read")
	}
	unset, err := DefaultSetting("modules.weather.weatherapi-key")
	if got, marshalErr := json.Marshal(unset); err != nil || marshalErr != nil || unset.IsSet() || unset.String() != "" || string(got) != "null" {
		t.Errorf("an optional setting without a value: got %q and %s, %v, %v", unset, got, err, marshalErr)
	}
}

func TestSectionsHoldEverySetting(t *testing.T) {
	sections := Sections()
	for _, section := range sections {
		if section.Summary == "" || strings.Contains(section.Summary, "\n") {
			t.Errorf("%s is summed up as %q, want one line", section.Path, section.Summary)
		}
	}
	for _, path := range LeafPaths() {
		if !slices.ContainsFunc(sections, func(s Section) bool { return path == s.Path || strings.HasPrefix(path, s.Path+".") }) {
			t.Errorf("%s is in no section", path)
		}
	}
}

func TestAnOverrideIsSavedAndDropped(t *testing.T) {
	dir := t.TempDir()
	saved := func() string {
		value, err := Load(dir, DiscardDiagnostics).Setting("bar.location")
		if err != nil {
			t.Fatal(err)
		}
		return value.String()
	}
	if err := Load(dir, DiscardDiagnostics).Override("bar.location", "bottom"); err != nil || saved() != "bottom" {
		t.Errorf("override: got %v and %s", err, saved())
	}
	if err := Load(dir, DiscardDiagnostics).Override("bar.location", "middle"); err == nil || saved() != "bottom" {
		t.Errorf("a refused override: got %v and %s", err, saved())
	}
	for _, want := range []bool{true, false} {
		if cleared, err := Load(dir, DiscardDiagnostics).DropOverride("bar.location"); err != nil || cleared != want || saved() != "top" {
			t.Errorf("drop: got %v, %v and %s; want %v", cleared, err, saved(), want)
		}
	}
}

func TestASecretIsMaskedWhereverItIsShown(t *testing.T) {
	const key, secret = "modules.weather.visual-crossing-key", "hunter2"
	for value, shown := range map[string]string{secret: MaskedSecret, "$WEATHER_KEY": "$WEATHER_KEY"} {
		svc := Load(t.TempDir(), DiscardDiagnostics)
		if err := svc.SetByPath(key, value); err != nil {
			t.Fatal(err)
		}
		for _, path := range []string{key, "modules.weather", "modules"} {
			setting, err := svc.Setting(path)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(setting.String(), value) {
				t.Errorf("%s does not hold %s", path, value)
			}
			if got := setting.Masked().String(); !strings.Contains(got, shown) || strings.Contains(got, secret) {
				t.Errorf("%s shows %s where %s was to be seen", path, got, shown)
			}
		}
		if got, err := svc.Setting(key); err != nil || got.String() != value {
			t.Errorf("masking changed the setting to %s, %v", got, err)
		}
	}
	if location, err := DefaultSetting("bar.location"); err != nil || location.Masked().String() != "top" {
		t.Errorf("got %s, %v; want a setting that is no secret as it is", location.Masked(), err)
	}
}

func TestAMaskNeverTakesThePlaceOfItsSecret(t *testing.T) {
	const key, secret = "modules.weather.visual-crossing-key", "hunter2"
	svc := Load(t.TempDir(), DiscardDiagnostics)
	if err := svc.SetByPath(key, secret); err != nil {
		t.Fatal(err)
	}
	for path, value := range map[string]any{key: MaskedSecret, "modules.weather": map[string]any{"visual-crossing-key": MaskedSecret, "format": "{temp}"}} {
		err := svc.SetByPath(path, value)
		held, getErr := svc.GetByPath(key)
		if !errors.Is(err, errMaskedSecret) || getErr != nil || held != secret {
			t.Errorf("%s set to %v: got %v and left %v, %v", path, value, err, held, getErr)
		}
	}
	if err := svc.SetByPath("modules.weather.format", MaskedSecret); err != nil {
		t.Errorf("a setting that is no secret: %v", err)
	}
}
