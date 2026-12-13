package daemon

import "testing"

func TestEachModeParsesFromItsNameAndSaysWhatItShows(t *testing.T) {
	t.Parallel()
	tests := []struct {
		mode     Mode
		name     string
		boots    bool
		stopping bool
		updates  bool
	}{
		{Boot, "boot", true, false, false},
		{Shutdown, "shutdown", false, true, false},
		{Reboot, "reboot", false, true, false},
		{Kexec, "kexec", false, true, false},
		{Updates, "updates", false, false, true},
	}
	if len(tests) != len(modes) {
		t.Fatalf("%d modes tested, %d defined", len(tests), len(modes))
	}
	for _, tc := range tests {
		if m, err := ParseMode(tc.name); err != nil || m != tc.mode {
			t.Errorf("ParseMode(%q) = %v, %v; want %v", tc.name, m, err, tc.mode)
		}
		if got := tc.mode.String(); got != tc.name {
			t.Errorf("mode %d is named %q, want %q", tc.mode, got, tc.name)
		}
		if got := tc.mode.boots(); got != tc.boots {
			t.Errorf("%v boots: %v, want %v", tc.mode, got, tc.boots)
		}
		if got := tc.mode.Stopping(); got != tc.stopping {
			t.Errorf("%v stops: %v, want %v", tc.mode, got, tc.stopping)
		}
		if got := tc.mode.updates(); got != tc.updates {
			t.Errorf("%v updates: %v, want %v", tc.mode, got, tc.updates)
		}
	}
	if _, err := ParseMode("halt"); err == nil || err.Error() != `daemon: mode "halt" is none of boot, shutdown, reboot, kexec, updates` {
		t.Errorf("ParseMode(halt) = %v", err)
	}
	if got := Mode(len(modes)).String(); got != "Mode(5)" {
		t.Errorf("an unknown mode is named %q", got)
	}
}
