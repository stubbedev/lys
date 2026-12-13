package buildinfo

import (
	"runtime/debug"
	"testing"
)

func TestAStampedVersionWins(t *testing.T) {
	recorded := &debug.BuildInfo{Main: debug.Module{Version: "v0.4.0"}}
	if got := versionOf("0.5.0", recorded); got != "0.5.0" {
		t.Fatalf("version with stamp 0.5.0 over module v0.4.0 = %q, want 0.5.0", got)
	}
	if got := versionOf("", recorded); got != "0.4.0" {
		t.Fatalf("version without a stamp over module v0.4.0 = %q, want 0.4.0", got)
	}
	if got := versionOf("", nil); got != Dev {
		t.Fatalf("version without a stamp or build info = %q, want %q", got, Dev)
	}
}

func TestTheModuleVersionLosesItsV(t *testing.T) {
	for in, want := range map[string]string{
		"v0.5.0":                             "0.5.0",
		"v0.5.1-0.20261115120000-abcdef1234": "0.5.1-0.20261115120000-abcdef1234",
		"(devel)":                            Dev,
		"":                                   Dev,
	} {
		if got := fromModule(in); got != want {
			t.Errorf("fromModule(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestATestBinaryIsADevBuild(t *testing.T) {
	if version != "" {
		t.Skip("stamped")
	}
	if got := Version(); got != Dev {
		t.Fatalf("Version() = %q in a test binary, want %q", got, Dev)
	}
}
