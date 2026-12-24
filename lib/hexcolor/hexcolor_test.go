package hexcolor

import "testing"

func TestParse(t *testing.T) {
	for s, want := range map[string]RGBA{
		"#f80":      {0xff, 0x88, 0x00, 0xff},
		"#F808":     {0xff, 0x88, 0x00, 0x88},
		"#e0947a":   {0xe0, 0x94, 0x7a, 0xff},
		"#1E1e2e80": {0x1e, 0x1e, 0x2e, 0x80},
	} {
		if got, ok := Parse(s); !ok || got != want {
			t.Errorf("%s: got %v, %v; want %v", s, got, ok, want)
		}
	}
	for _, s := range []string{"", "#", "f80", "#12", "#12345", "#1234567", "#123456789", "#gg0000", "#12 345", " #123456", "#ééé"} {
		if got, ok := Parse(s); ok || got != (RGBA{}) {
			t.Errorf("%q: got %v, %v; want it refused", s, got, ok)
		}
	}
}

func TestStringIsTheLongFormThatParseReads(t *testing.T) {
	for _, s := range []string{"#e0947a", "#ffffff80", "#00000000"} {
		if c, ok := Parse(s); !ok || c.String() != s {
			t.Errorf("%s: got %s, %v", s, c, ok)
		}
	}
}

func TestRGBIsOpaque(t *testing.T) {
	if c := RGB(0xe0, 0x94, 0x7a); c.String() != "#e0947a" || c[3] != 0xff {
		t.Errorf("got %v, written %s", c, c)
	}
}
