package config

import (
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/logtest"
)

func TestAnUnsetSecretReferenceIsLoggedWithoutItsName(t *testing.T) {
	logs := logtest.Capture(t)

	const secret = "LYS_SHELL_TEST_sk_live_unset"
	if got, unset := ResolveSecret("$" + secret); unset != secret || got != "" {
		t.Fatalf("ResolveSecret = %q, %q unset, want an unresolved secret", got, unset)
	}
	if !strings.Contains(logs.String(), "environment variable is not set") {
		t.Errorf("logs %q lack the warning", logs.String())
	}
	if strings.Contains(logs.String(), secret) {
		t.Errorf("logs %q carry the referenced name", logs.String())
	}
}

func TestASecretThatOnlyBeginsWithADollarIsLiteral(t *testing.T) {
	t.Setenv("LYS_SHELL_TEST_KEY", "resolved")
	for value, want := range map[string]string{
		"$LYS_SHELL_TEST_KEY":          "resolved",
		"${LYS_SHELL_TEST_KEY}":        "resolved",
		"Bearer ${LYS_SHELL_TEST_KEY}": "Bearer resolved",
		"$2b$10$abc":                   "$2b$10$abc",
		"$":                            "$",
		"Bearer $LYS_SHELL_TEST_KEY":   "Bearer $LYS_SHELL_TEST_KEY",
		"$LYS_SHELL_TEST_KEY x":        "$LYS_SHELL_TEST_KEY x",
	} {
		if got, unset := ResolveSecret(value); unset != "" || got != want {
			t.Errorf("%q: got %q, %q unset, want %q", value, got, unset, want)
		}
	}
}
