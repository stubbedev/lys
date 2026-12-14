package sni

import "testing"

func TestAMenuRowReadsWithoutItsMnemonic(t *testing.T) {
	for label, want := range map[string]string{"_Quit": "Quit", "Quit": "Quit", "__Open": "Open", "Save_As": "Save_As", "": ""} {
		if got := (MenuItem{Label: label}).Text(); got != want {
			t.Errorf("%q reads %q, want %q", label, got, want)
		}
	}
}
