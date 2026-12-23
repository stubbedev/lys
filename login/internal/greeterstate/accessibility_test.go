package greeterstate

import (
	"testing"
)

func TestARememberedFileWithAnUnknownNameIsAnError(t *testing.T) {
	if _, err := parseAccessibility("f", "large-text\nzoom\n"); err == nil {
		t.Error("an unknown option parsed")
	}
	a, err := parseAccessibility("f", "sticky-keys\n\nslow-keys\n")
	if err != nil || a != (Accessibility{StickyKeys: true, SlowKeys: true}) {
		t.Errorf("parsed %v, %v", a, err)
	}
	if got := a.WMConfig(); got != "    sticky_keys: true\n    slow_keys: 300\n" {
		t.Errorf("kiosk lines %q", got)
	}
}
