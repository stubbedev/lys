package widget

import (
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/render"
)

func TestInitialIconStateIsTheDecodedIconsDeclaredState(t *testing.T) {
	for _, tc := range []struct {
		name, svg, want string
	}{
		{"named", testStatefulSVG, "off"},
		{"second named", strings.Replace(testStatefulSVG, "gpa:state='off'", "gpa:state='on'", 1), "on"},
		{"numbered past the names", strings.Replace(testStatefulSVG, "gpa:state='off'", "gpa:state='5'", 1), "5"},
		{"undeclared", strings.Replace(testStatefulSVG, "gpa:state='off'", "", 1), "off"},
	} {
		w := NewSVGIcon([]byte(tc.svg), 16)
		if got := w.InitialIconState(); got != "" {
			t.Fatalf("%s: initial state before the decode = %q, want none", tc.name, got)
		}
		paintIcon(w, 16, render.DeviceScale{Num: 1, Denom: 1})
		if w.Err() != nil {
			t.Fatalf("%s: decode: %v", tc.name, w.Err())
		}
		if got := w.InitialIconState(); got != tc.want {
			t.Errorf("%s: initial state = %q, want %q", tc.name, got, tc.want)
		}
	}
	plain := NewSVGIcon([]byte(testBlueSVG), 16)
	paintIcon(plain, 16, render.DeviceScale{Num: 1, Denom: 1})
	if got := plain.InitialIconState(); got != "" {
		t.Errorf("a plain icon's initial state = %q, want none", got)
	}
}
