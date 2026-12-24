package wmschema

import "testing"

func TestAMatchNamesADescriptionOrAConnector(t *testing.T) {
	if got := MatchDescription("Dell Inc."); got != "desc:Dell Inc." {
		t.Errorf("Dell Inc. is written %q", got)
	}
	for match, want := range map[string]struct {
		description string
		ok          bool
	}{
		"desc:Dell Inc.": {"Dell Inc.", true},
		"desc:":          {"", true},
	} {
		if got, ok := MatchedDescription(match); got != want.description || ok != want.ok {
			t.Errorf("%q: %q, %v; want %q, %v", match, got, ok, want.description, want.ok)
		}
	}
	for _, match := range []string{"", "*", "DP-1", "Dell desc:"} {
		if got, ok := MatchedDescription(match); ok {
			t.Errorf("%q names the description %q, want a connector", match, got)
		}
	}
}
