package permissions

import (
	"slices"
	"testing"
)

// A requester's permissions read as open-uri.c's parse_permissions
// reads them, and a remembered handler is written as its repeated-pick
// path settles: the count at the requester's threshold.
func TestUsedAppsEntriesReadAndWriteAsTheFrontendDoes(t *testing.T) {
	for _, tc := range []struct {
		perms []string
		want  choice
		ok    bool
	}{
		{[]string{"org.a.App", "1", "3"}, choice{"org.a.App", 1, 3}, true},
		{[]string{"org.a.App", "2"}, choice{"org.a.App", 2, defaultThreshold}, true},
		{[]string{"org.a.App", "2", "  "}, choice{"org.a.App", 2, defaultThreshold}, true},
		{[]string{"org.a.App", " 7x", "2147483647"}, choice{"org.a.App", 7, 2147483647}, true},
		{[]string{"org.a.App", "many", "5"}, choice{"org.a.App", 0, 5}, true},
		{[]string{"org.a.App"}, choice{}, false},
		{nil, choice{}, false},
	} {
		got, ok := parseChoice(tc.perms)
		if got != tc.want || ok != tc.ok {
			t.Errorf("parseChoice(%q) = %+v, %v; want %+v, %v", tc.perms, got, ok, tc.want, tc.ok)
		}
	}
	for _, tc := range []struct {
		prior []string
		want  []string
	}{
		{nil, []string{"org.b.App", "3", "3"}},
		{[]string{"org.a.App", "1", "3"}, []string{"org.b.App", "3", "3"}},
		{[]string{"org.a.App", "1", "5"}, []string{"org.b.App", "5", "5"}},
		{[]string{"org.a.App", "1", "2147483647"}, []string{"org.b.App", "2147483647", "2147483647"}},
		{[]string{"org.a.App"}, []string{"org.b.App", "3", "3"}},
	} {
		if got := remembered("org.b.App", tc.prior).permissions(); !slices.Equal(got, tc.want) {
			t.Errorf("remembered after %q = %q, want %q", tc.prior, got, tc.want)
		}
	}
}
