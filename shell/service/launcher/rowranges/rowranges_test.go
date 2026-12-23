package rowranges

import (
	"slices"
	"testing"
)

func TestParse(t *testing.T) {
	for raw, want := range map[string][]uint32{
		"":                      nil,
		"0,2-4":                 {0, 2, 3, 4},
		"1,3-5,8":               {1, 3, 4, 5, 8},
		"x,5-3, 7":              {7},
		"4294967293-4294967295": {4294967293, 4294967294, 4294967295},
		"4294967295-4294967296": nil,
	} {
		if got := Parse(raw); !slices.Equal(got, want) {
			t.Errorf("Parse(%q) = %v, want %v", raw, got, want)
		}
	}
}
