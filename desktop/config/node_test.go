package config

import (
	"errors"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"
)

const gateway = `launcher:
  search:
    ai:
      providers:
        gateway:
          type: openai-compat
          base-url: https://gateway.example/v1
          headers:
            Authorization: Bearer hunter2
            X-From-Env: ${GATEWAY_KEY}
            X-Half: $GATEWAY_KEY-hunter2
`

func TestTheHeadersOfAnAIProviderAreMaskedWhereverTheyAreShown(t *testing.T) {
	const (
		provider = AIProvidersPath + ".gateway"
		headers  = provider + ".headers"
		bearer   = headers + ".Authorization"
	)
	svc := Load(t.TempDir(), DiscardDiagnostics)
	parsed, err := ParseYAML(gateway)
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.SetByPath("launcher", parsed["launcher"]); err != nil {
		t.Fatal(err)
	}
	shown := []string{"Authorization: (hidden)", "X-From-Env: ${GATEWAY_KEY}", "X-Half: (hidden)"}
	for path, want := range map[string][]string{
		"launcher":              append(shown, "https://gateway.example/v1"),
		AIProvidersPath:         append(shown, "https://gateway.example/v1"),
		provider:                append(shown, "https://gateway.example/v1"),
		headers:                 shown,
		bearer:                  {MaskedSecret},
		headers + ".X-From-Env": {"${GATEWAY_KEY}"},
	} {
		setting, err := svc.Setting(path)
		if err != nil {
			t.Fatal(err)
		}
		got := setting.Masked().String()
		if strings.Contains(got, "hunter2") {
			t.Errorf("%s shows a secret: %s", path, got)
		}
		for _, line := range want {
			if !strings.Contains(got, line) {
				t.Errorf("%s shows %s, want %q in it", path, got, line)
			}
		}
	}
	if got, err := svc.Setting(bearer); err != nil || got.String() != "Bearer hunter2" {
		t.Errorf("the header itself: got %s, %v", got, err)
	}
	if got := svc.Config().Launcher.Search.AI.Providers[0].Headers["Authorization"]; got != "Bearer hunter2" {
		t.Errorf("masking changed the header to %q", got)
	}
}

func TestADiagnosticShowsNoSecret(t *testing.T) {
	const providers = "launcher:\n  search:\n    ai:\n      providers:\n"
	for _, tc := range []struct{ yaml, field, wrong string }{
		{
			providers + "        gw: {type: openai, headers: {Authorization: hunter2}, timeout-seconds: soon}\n",
			AIProvidersPath + ".gw.timeout-seconds", "invalid type: string \"soon\", expected u32",
		},
		{
			providers + "        gw: {type: openai, headers: {Authorization: 271828}}\n",
			AIProvidersPath + ".gw.headers.Authorization", "invalid type: integer, expected a string",
		},
		{
			providers + "        gw: {type: openai, headers: \"Authorization: hunter2\"}\n",
			AIProvidersPath + ".gw.headers", "invalid type: string, expected a map",
		},
		{
			"modules:\n  weather:\n    visual-crossing-key: 271828\n",
			"modules.weather.visual-crossing-key", "invalid type: integer, expected a string",
		},
	} {
		_, err := LoadFile(writeConfig(t, tc.yaml))
		diags := diagnosticsTitled(err, "invalid config value")
		if len(diags) != 1 || diags[0].Field("Field") != tc.field || diags[0].Field("Error") != tc.wrong {
			t.Errorf("got %+v, want %s refused with %s", diags, tc.field, tc.wrong)
			continue
		}
		if shown := diags[0].Plain(); strings.Contains(shown, "hunter2") || strings.Contains(shown, "271828") || !strings.Contains(shown, MaskedSecret) {
			t.Errorf("%s: a secret is shown, or none is said to be there: %s", tc.field, shown)
		}
	}
}

func TestADiagnosticShowsNoValueOfAnUnknownKey(t *testing.T) {
	for _, tc := range []struct{ yaml, field, shown string }{
		{"launcher:\n  search:\n    ai:\n      providers:\n        gw: {type: openai, api-key: hunter2, base-url: https://gw.example}\n", AIProvidersPath + ".gw.api-key", "https://gw.example"},
		{"launcher:\n  search:\n    ai:\n      providers:\n        gw: {type: openai, auth: {token: hunter2}, base-url: https://gw.example}\n", AIProvidersPath + ".gw.auth", "token: (hidden)"},
		{"launcher:\n  search:\n    translate: {api_key: hunter2}\n", "launcher.search.translate.api_key", "api_key"},
		{"api-key: hunter2\n", "api-key", "api-key"},
	} {
		_, err := LoadFile(writeConfig(t, tc.yaml))
		d, ok := errors.AsType[Diagnostic](err)
		if !ok || d.Field("Field") != tc.field || !strings.Contains(d.Field("Error"), "unknown field") {
			t.Errorf("got %v, want an unknown field at %s", err, tc.field)
			continue
		}
		if shown := d.Plain(); strings.Contains(shown, "hunter2") || !strings.Contains(shown, tc.shown) {
			t.Errorf("%s: want %q and no value of the key: %s", tc.field, tc.shown, shown)
		}
	}
}

func TestOnlySecretsAreMaskedInTheConfigInEffect(t *testing.T) {
	svc := Load(t.TempDir(), DiscardDiagnostics)
	parsed, err := ParseYAML(aiConfigYAML)
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.SetByPath("launcher", parsed["launcher"]); err != nil {
		t.Fatal(err)
	}
	backends := map[string]any{"mine": map[string]any{"kind": "command", "command": "mine", "args": []any{"--stdio"}}}
	if err := svc.SetByPath("launcher.search.ai.backends", backends); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"X-Title", "HTTP-Referer"} {
		svc.Config().Launcher.Search.AI.Providers[0].Headers[name] = "$" + strings.ReplaceAll(name, "-", "_")
	}
	for _, all := range []Setting{DefaultSettings(), {value: encode(svc.Config())}} {
		if got, want := all.Masked().String(), all.String(); got != want {
			t.Errorf("a value that is no secret is hidden:\n%s", got)
		}
	}
}

func TestARefusedChangeQuotesNoSecret(t *testing.T) {
	svc := Load(t.TempDir(), DiscardDiagnostics)
	for path, value := range map[string]any{
		AIProvidersPath:                     []any{map[string]any{"name": "gw", "headers": map[string]any{"Authorization": int64(271828)}}},
		"launcher.search.translate.api-key": int64(271828),
	} {
		if err := svc.SetByPath(path, value); err == nil || strings.Contains(err.Error(), "271828") {
			t.Errorf("%s: got %v, want an error without the secret", path, err)
		}
	}
	if err := svc.SetByPath("launcher.terminal", int64(271828)); err == nil || !strings.Contains(err.Error(), "271828") {
		t.Errorf("got %v, want the value that is no secret in the error", err)
	}
}

func TestAMaskIsNoHeader(t *testing.T) {
	withHeader := func(value string) map[string]any {
		return map[string]any{"gw": map[string]any{"type": "openai", "headers": map[string]any{"Authorization": value}}}
	}
	svc := Load(t.TempDir(), DiscardDiagnostics)
	if err := svc.SetByPath(AIProvidersPath, withHeader("hunter2")); err != nil {
		t.Fatal(err)
	}
	err := svc.SetByPath(AIProvidersPath, withHeader(MaskedSecret))
	if !errors.Is(err, errMaskedSecret) || !strings.Contains(err.Error(), AIProvidersPath+".gw.headers.Authorization") {
		t.Errorf("got %v, want the header that holds the mask", err)
	}
	if got := svc.Config().Launcher.Search.AI.Providers[0].Headers["Authorization"]; got != "hunter2" {
		t.Errorf("the refused change left %q", got)
	}
	providers := withHeader("hunter3")
	providers[MaskedSecret] = map[string]any{"type": "ollama"}
	if err := svc.SetByPath(AIProvidersPath, providers); err != nil {
		t.Errorf("a provider named as the mask is: %v", err)
	}
}

func TestOnlyTheNameOfAVariableStaysReadable(t *testing.T) {
	secret := node{typ: stringType, secret: true}
	for value, want := range map[any]any{
		"":                "",
		"${KEY}":          "${KEY}",
		"${KEY:-hunter2}": MaskedSecret,
		"$KEY":            "$KEY",
		"$_key2":          "$_key2",
		"$":               MaskedSecret,
		"$2b$10$abc":      MaskedSecret,
		"$KEY suffix":     MaskedSecret,
		"$KEY\n":          MaskedSecret,
		"Bearer $KEY":     MaskedSecret,
		int64(5):          MaskedSecret,
		nil:               nil,
	} {
		if got := secret.masked(value); got != want {
			t.Errorf("%q is shown as %v, want %v", value, got, want)
		}
	}
	if got := (node{typ: stringType}).masked("hunter2"); got != "hunter2" {
		t.Errorf("a text that is no secret is shown as %v", got)
	}
}

// What is masked is told by the tag of a field. The name of one that is not
// told gives it away, and the walk over a value must reach the field.
func TestEveryFieldNamedForASecretIsToldByItsTag(t *testing.T) {
	named := regexp.MustCompile(`(^|-)(api-key|token|secret|password|headers)$|[a-z]-key$`)
	notSecret := []string{"left-key", "right-key"}
	seen, secrets := map[reflect.Type]bool{}, 0
	var walk func(typ reflect.Type)
	walk = func(typ reflect.Type) {
		switch typ.Kind() {
		case reflect.Pointer, reflect.Slice, reflect.Map:
			walk(typ.Elem())
		case reflect.Struct:
			if seen[typ] || !tagged(typ) {
				return
			}
			seen[typ] = true
			for _, f := range fieldsOf(typ) {
				if named.MatchString(f.key) && !slices.Contains(notSecret, f.key) && !f.secret {
					t.Errorf("%s.%s is not told to be a secret", typ, f.goName)
				}
				if f.secret {
					secrets++
					if closed(typ) {
						t.Errorf("%s hides the secret %s from the walk", typ, f.goName)
					}
				}
				walk(f.typ)
			}
		}
	}
	walk(typeOf[Config]())
	if secrets != 7 {
		t.Errorf("%d fields hold a secret, want 7", secrets)
	}
}
