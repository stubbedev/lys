package wmipc

import "testing"

func TestParseMode(t *testing.T) {
	for text, want := range map[string]Mode{
		"1920x1080":         {Width: 1920, Height: 1080},
		"2560x1440@143.912": {Width: 2560, Height: 1440, RefreshMHz: 143912},
		"800x600@60":        {Width: 800, Height: 600, RefreshMHz: 60000},
	} {
		if got, err := ParseMode(text); err != nil || got != want {
			t.Errorf("%s parsed to %+v, %v", text, got, err)
		}
	}
	for _, text := range []string{"", "1920", "1920x", "x1080", "0x1080", "1920x-1", "1920x1080@", "1920x1080@0", "1920x1080@fast", "1920x1080@3000000"} {
		if got, err := ParseMode(text); err == nil {
			t.Errorf("%q parsed to %+v", text, got)
		}
	}
}
