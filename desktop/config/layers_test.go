package config

import (
	"slices"
	"strings"
	"testing"
)

func TestAnUnknownConfigFileKeyIsAWarningAtItsPath(t *testing.T) {
	cfg, err := LoadFile(writeConfig(t, "bar:\n  locaton: top\n  location: bottom\nmodules:\n  clok: {}\nstyle: {}\n"))
	diags := diagnosticsTitled(err, "unknown config key")
	var fields []string
	for _, d := range diags {
		if d.Kind != DiagnosticWarning {
			t.Errorf("diagnostic %+v, want a warning", d)
		}
		fields = append(fields, d.Field("Field"))
	}
	want := []string{"style", "bar.locaton", "modules.clok"}
	if !slices.Equal(fields, want) {
		t.Fatalf("unknown-key warnings at %v from %v, want %v", fields, err, want)
	}
	if got := diags[1].Field("Error"); !strings.HasPrefix(got, "unknown field, expected one of `layout`") || !strings.Contains(got, "`location`") {
		t.Errorf("error %q, want the section's keys listed", got)
	}
	if cfg.Bar.Location != LocationBottom {
		t.Errorf("bar location = %v, want the known sibling applied", cfg.Bar.Location)
	}
}

func TestKnownAliasedRemovedAndUnappliedKeysAreNotUnknown(t *testing.T) {
	body := "imports: []\nbar:\n  location: top\nmodules:\n  hyprsunset: {}\n  dashboard:\n    dropdown-reboot-command: reboot-now\n"
	_, err := LoadFile(writeConfig(t, body))
	if diags := diagnosticsTitled(err, "unknown config key"); len(diags) != 0 {
		t.Errorf("unknown-key warnings %+v, want none", diags)
	}
	if diags := diagnosticsTitled(err, "removed config key"); len(diags) != 1 {
		t.Errorf("removed-key diagnostics %+v from %v, want the removed key named once", diags, err)
	}
}

func TestAnUnknownKeyOfTheRuntimeFileIsAWarningAndOfAChangeItsError(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "runtime.yaml", "bar:\n  locaton: top\n")
	sink, diags := collectDiags()
	svc := Load(dir, sink)
	if d := diags(); len(d) != 1 || d[0].Kind != DiagnosticWarning || d[0].Title != "unknown config key" || d[0].Field("Field") != "bar.locaton" {
		t.Errorf("loading runtime.yaml reported %+v, want a warning at bar.locaton", d)
	}
	if err := svc.SetByPath("bar.locaton", "top"); err == nil || !strings.Contains(err.Error(), "bar.locaton names no config field") {
		t.Errorf("the change says %v, want its path named", err)
	}
	if d := diags(); len(d) != 1 {
		t.Errorf("the change reported %+v beside its error", d[1:])
	}
}
