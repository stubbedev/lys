package onerender

import "testing"

func TestAHostScopeOutsideInt32IsNotTruncated(t *testing.T) {
	cases := []struct {
		value string
		scope int32
		set   bool
	}{
		{"7", 7, true},
		{"-2147483648", -2147483648, true},
		{"4294967303", 0, false},
		{"-2147483649", 0, false},
	}
	for _, c := range cases {
		t.Run(c.value, func(t *testing.T) {
			st := NewStyle()
			parsePaintStyle(st, func(n string) string {
				if n == hostScopeProperty {
					return c.value
				}
				return ""
			}, func(string) string { return "" }, 1)
			if st.Paint.HostScope != c.scope || st.Paint.HasHostScope != c.set {
				t.Errorf("--host-scope %s gives scope %d set %v, want %d set %v", c.value, st.Paint.HostScope, st.Paint.HasHostScope, c.scope, c.set)
			}
		})
	}
}

func TestALeaderOwnerOutsideInt32IsNotTruncated(t *testing.T) {
	cases := []struct {
		value string
		key   leaderKey
	}{
		{"12.3", leaderKey{12, 3}},
		{"4294967308.3", leaderKey{0, 3}},
	}
	for _, c := range cases {
		if got := parseLeaderKey(c.value); got != c.key {
			t.Errorf("parseLeaderKey(%q) = %v, want %v", c.value, got, c.key)
		}
	}
}

func TestAHexRuneKeepsEverySixDigitValue(t *testing.T) {
	cases := []struct {
		value string
		r     rune
		ok    bool
	}{
		{"10FFFF", 0x10FFFF, true},
		{"FFFFFF", 0xFFFFFF, true},
		{"1000000", 0, false},
	}
	for _, c := range cases {
		if r, ok := parseHexRune(c.value); r != c.r || ok != c.ok {
			t.Errorf("parseHexRune(%q) = %#x %v, want %#x %v", c.value, r, ok, c.r, c.ok)
		}
	}
}
