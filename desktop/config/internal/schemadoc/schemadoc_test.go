package schemadoc

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stubbedev/lys/desktop/identity"
)

func extract(t *testing.T, source string) (map[string]string, error) {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "enum.go"), []byte(source), 0o600); err != nil {
		t.Fatal(err)
	}
	docs := map[string]string{}
	return docs, extractPackage(dir, docs)
}

const enumOfAnImportedConstant = `package enum

import "github.com/stubbedev/lys/desktop/identity"

type Provider string

const (
	// Built in.
	Own Provider = identity.%s
	// Another.
	Other Provider = "other"
)
`

func TestAnEnumValueMayBeAConstantOfAnotherPackage(t *testing.T) {
	docs, err := extract(t, strings.ReplaceAll(enumOfAnImportedConstant, "%s", "Name"))
	if err != nil || docs["Provider="+identity.Name] != "Built in." || docs["Provider=other"] != "Another." {
		t.Errorf("docs %q, %v", docs, err)
	}
}

func TestAnEnumValueNoPackageDeclaresIsAnError(t *testing.T) {
	if docs, err := extract(t, strings.ReplaceAll(enumOfAnImportedConstant, "%s", "Missing")); err == nil || !strings.Contains(err.Error(), "identity.Missing") {
		t.Errorf("docs %q, %v, want an error naming identity.Missing", docs, err)
	}
}
