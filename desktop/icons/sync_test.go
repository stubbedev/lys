package icons

import (
	"bytes"
	"context"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/desktop/icons/icontest"
	"github.com/stubbedev/lys/desktop/resources"
)

func iconsIn(text string) []string {
	found := map[string]bool{}
	ScanStrings(text, found)
	return slices.Sorted(maps.Keys(found))
}

func TestScanStrings(t *testing.T) {
	for text, want := range map[string][]string{
		"use ld-bell-symbolic and tb-alert-triangle-symbolic together": {"ld-bell-symbolic", "tb-alert-triangle-symbolic"},
		"ld-alert-triangle-symbolic":                                   {"ld-alert-triangle-symbolic"},
		"tbf-circle-symbolic":                                          {"tbf-circle-symbolic"},
		"lys-circle-skip-forward-symbolic":                             {"lys-circle-skip-forward-symbolic"},
		"cm-offline-symbolic,si-gmail-symbolic;md-home_app-symbolic":   {"cm-offline-symbolic", "md-home_app-symbolic", "si-gmail-symbolic"},
		"xy-foo-symbolic":                                              nil, // unknown prefix
		"ld-bell ld-home":                                              nil, // no -symbolic
		"ld--symbolic":                                                 nil, // empty slug
		"ld-symbolic":                                                  nil,
		"foo.ld-bell-symbolic.svg":                                     {"ld-bell-symbolic"},
	} {
		if got := iconsIn(text); !slices.Equal(got, want) {
			t.Errorf("ScanStrings(%q) = %v, want %v", text, got, want)
		}
	}
}

func TestScanValueWalksNestedTables(t *testing.T) {
	v := map[string]any{
		"modules": map[string]any{
			"notification": map[string]any{"icon-name": "ld-bell-symbolic", "count": int64(3)},
			"power":        map[string]any{"icon-name": "ld-power-symbolic"},
		},
		"bar": map[string]any{"layout": []any{map[string]any{"right": []any{"tb-x-symbolic", true}}}},
	}
	found := map[string]bool{}
	ScanValue(v, found)
	if got, want := slices.Sorted(maps.Keys(found)), []string{"ld-bell-symbolic", "ld-power-symbolic", "tb-x-symbolic"}; !slices.Equal(got, want) {
		t.Errorf("ScanValue = %v, want %v", got, want)
	}
}

func TestFindMissing(t *testing.T) {
	referenced := map[string]bool{
		"ld-bell-symbolic": true, "tb-alert-triangle-symbolic": true, "ld-power-symbolic": true,
		"cm-offline-symbolic": true, "ld-arrow-left-symbolic": true,
		"ld-wifi-animated-symbolic": true, "ld-not-bundled-symbolic": true,
		"xy-foo-symbolic": true, "ld-bell": true,
		"lys-circle-skip-forward-symbolic": true, "lys-not-bundled-symbolic": true,
	}
	installed := map[string]bool{"ld-bell-symbolic": true}
	got := FindMissing(referenced, installed)
	want := []MissingIcon{
		{Name: "cm-offline-symbolic", From: FromImport, Slug: "offline"},
		{Name: "ld-arrow-left-symbolic", From: FromBundle, Slug: "arrow-left"},
		{Name: "ld-not-bundled-symbolic", From: FromCDN, Source: "lucide", Slug: "not-bundled"},
		{Name: "ld-power-symbolic", From: FromBundle, Slug: "power"},
		{Name: "ld-wifi-animated-symbolic", From: FromBundle, Slug: "wifi-animated"},
		{Name: "lys-circle-skip-forward-symbolic", From: FromBundle, Slug: "circle-skip-forward"},
		{Name: "lys-not-bundled-symbolic", From: FromBundle, Slug: "not-bundled"},
		{Name: "tb-alert-triangle-symbolic", From: FromCDN, Source: "tabler", Slug: "alert-triangle"},
	}
	if !slices.Equal(got, want) {
		t.Errorf("FindMissing =\n%+v\nwant\n%+v", got, want)
	}
}

func TestInstallMissingCopiesBundledIconsOffline(t *testing.T) {
	cdn := icontest.NewCDN(nil)
	m := newTestManager(t, cdn)
	missing := []MissingIcon{
		{Name: "ld-wifi-animated-symbolic", From: FromBundle, Slug: "wifi-animated"},
		{Name: "cm-offline-symbolic", From: FromImport, Slug: "offline"},
	}
	summary := InstallMissing(context.Background(), missing, m)
	if !slices.Equal(summary.Installed, []string{"ld-wifi-animated-symbolic"}) || !slices.Equal(summary.Skipped, []string{"cm-offline-symbolic"}) || len(summary.Failed) != 0 {
		t.Fatalf("summary = %+v", summary)
	}
	want, err := fs.ReadFile(resources.Icons, path.Join(resources.IconsDir, "ld-wifi-animated-symbolic.svg"))
	if err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(m.Registry().IconsDir(), "ld-wifi-animated-symbolic.svg"))
	if err != nil || !bytes.Equal(got, want) {
		t.Fatalf("installed icon differs from the bundle (err %v)", err)
	}
	if n := len(cdn.Requested()); n != 0 {
		t.Fatalf("a bundled icon made %d CDN requests", n)
	}
}

func TestInstallBundledRejectsAnUnbundledName(t *testing.T) {
	m := newTestManager(t, icontest.NewCDN(nil))
	if err := m.InstallBundled("ld-not-bundled-symbolic"); err == nil || !strings.Contains(err.Error(), "ld-not-bundled-symbolic") {
		t.Fatalf("err = %v, want the unbundled name refused", err)
	}
}

func TestInstallMissingTakesLysOwnIconsFromTheBundleOnly(t *testing.T) {
	cdn := icontest.NewCDN(nil)
	m := newTestManager(t, cdn)
	missing := FindMissing(map[string]bool{"lys-circle-skip-forward-symbolic": true, "lys-not-bundled-symbolic": true}, nil)
	summary := InstallMissing(context.Background(), missing, m)
	if !slices.Equal(summary.Installed, []string{"lys-circle-skip-forward-symbolic"}) || len(summary.Failed) != 1 || summary.Failed[0].Name != "bundle/not-bundled" {
		t.Fatalf("summary = %+v, want the bundled lys- icon installed and the unbundled one failed", summary)
	}
	if n := len(cdn.Requested()); n != 0 {
		t.Fatalf("lys's own icons made %d CDN requests", n)
	}
}
