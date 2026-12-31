package config

import (
	"slices"
	"testing"
)

// The names below stand in people's config files and in the commands they
// run, so a constant may not change its spelling.
func TestTheNamesAConfigSpells(t *testing.T) {
	for _, tc := range []struct{ got, want string }{
		{AIProvidersPath, "launcher.search.ai.providers"},
		{LauncherHotkeysPath, "launcher.search.hotkeys"},
		{RecorderWebcamXPath, "modules.recorder.webcam-x"},
		{RecorderWebcamYPath, "modules.recorder.webcam-y"},
		{ModuleNightlight.Path(), "modules.nightlight"},
		{DropdownControlCenter.SizePath(), "dropdowns.control-center"},
		{LauncherCustomActionPrefix, "custom-"},
		{Automatic, "auto"},
		{PrimaryMonitor, "primary"},
		{IdleNever, "never"},
		{ColorValue{Kind: ColorAuto}.String(), "auto"},
		{ColorValue{Kind: ColorTransparent}.String(), "transparent"},
	} {
		if tc.got != tc.want {
			t.Errorf("%q, want %q", tc.got, tc.want)
		}
	}
	dropdowns := names(DropdownAgents, DropdownAudio, DropdownBackgroundApps, DropdownBattery, DropdownBitwarden, DropdownBluetooth, DropdownBrightness, DropdownCalendar, DropdownControlCenter, DropdownDashboard, DropdownMail, DropdownMedia, DropdownNetwork, DropdownNotification, DropdownRecorder, DropdownTodos, DropdownTreeman, DropdownWeather)
	if want := []string{"agents", "audio", "background-apps", "battery", "bitwarden", "bluetooth", "brightness", "calendar", "control-center", "dashboard", "mail", "media", "network", "notification", "recorder", "todos", "treeman", "weather"}; !slices.Equal(dropdowns, want) {
		t.Errorf("the dropdowns are %q, want %q", dropdowns, want)
	}
	if want := []string{"drun", "run", "window", "windowcd", "ssh", "filebrowser", "recursivebrowser", "files", "keys", "calc", "clipboard", "emoji", "vault", "combi"}; !slices.Equal(LauncherBuiltinModes, want) {
		t.Errorf("the launcher's modes are %q, want %q", LauncherBuiltinModes, want)
	}
	if got, want := names(LauncherProviderTypes()...), []string{"anthropic", "openai", "gemini", "bedrock", "azure", "vertex", "openai-compat", "ollama", "lmstudio", "llamacpp", "litellm", "omlx"}; !slices.Equal(got, want) {
		t.Errorf("the provider types are %q, want %q", got, want)
	}
}

func TestEverySizedDropdownHasItsOwnSize(t *testing.T) {
	sized := SizedDropdowns()
	for i, name := range sized {
		cfg, err := LoadFile(writeConfig(t, "dropdowns:\n  "+string(name)+":\n    width: 480px\n"))
		if err != nil {
			t.Fatal(err)
		}
		for j, other := range sized {
			if got, ok := cfg.Dropdowns.Size(other); !ok || (got.Width != nil) != (i == j) {
				t.Errorf("with a width at %s, the size of %s is %+v, %v", name, other, got, ok)
			}
		}
	}
	for _, name := range []Dropdown{DropdownRecorder, DropdownBackgroundApps, "nope"} {
		if got, ok := (DropdownsConfig{}).Size(name); ok {
			t.Errorf("%s has a size, %+v", name, got)
		}
	}
}

func TestAProviderKnowsItsServiceAndItsKey(t *testing.T) {
	for _, tc := range []struct {
		provider LauncherAIProvider
		want     LauncherProviderType
		url      string
		key      KeyUse
	}{
		{LauncherAIProvider{Type: " Anthropic "}, ProviderAnthropic, "https://api.anthropic.com", KeyRequired},
		{LauncherAIProvider{Type: "OpenAI"}, ProviderOpenAI, "https://api.openai.com/v1", KeyRequired},
		{LauncherAIProvider{Type: ProviderGemini}, ProviderGemini, "https://generativelanguage.googleapis.com/v1", KeyRequired},
		{LauncherAIProvider{Type: ProviderBedrock}, ProviderBedrock, "", KeyRequired},
		{LauncherAIProvider{Type: ProviderOpenAICompat}, ProviderOpenAICompat, "", KeyRequired},
		{LauncherAIProvider{Type: ProviderOpenAICompat, BaseURL: "http://127.0.0.1:9000/v1"}, ProviderOpenAICompat, "", KeyOptional},
		{LauncherAIProvider{Type: ProviderAzure}, ProviderAzure, "", KeyRequired},
		{LauncherAIProvider{Type: ProviderVertex}, ProviderVertex, "", KeyAmbient},
		{LauncherAIProvider{Type: ProviderLMStudio}, ProviderLMStudio, "http://127.0.0.1:1234/v1", KeyOptional},
		{LauncherAIProvider{Type: ProviderLlamaCpp}, ProviderLlamaCpp, "http://127.0.0.1:8080/v1", KeyOptional},
		{LauncherAIProvider{Type: ProviderLiteLLM}, ProviderLiteLLM, "http://127.0.0.1:4000/v1", KeyOptional},
		{LauncherAIProvider{Type: ProviderOMLX}, ProviderOMLX, "http://127.0.0.1:8000/v1", KeyOptional},
		{LauncherAIProvider{Type: ProviderOllama}, ProviderOllama, "http://127.0.0.1:11434", KeyNone},
		{LauncherAIProvider{Type: "none such"}, "none such", "", KeyNone},
	} {
		got := tc.provider.Protocol()
		if got != tc.want || got.DefaultBaseURL() != tc.url || tc.provider.KeyUse() != tc.key {
			t.Errorf("%+v speaks %q at %q, key %v; want %q at %q, key %v", tc.provider, got, got.DefaultBaseURL(), tc.provider.KeyUse(), tc.want, tc.url, tc.key)
		}
	}
}
