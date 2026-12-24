package onehtml

import (
	"strings"
	"testing"
)

func TestABorderImageShorthandSetsItsLonghandsOrNothing(t *testing.T) {
	longhands := []string{"border-image-source", "border-image-slice", "border-image-width", "border-image-outset", "border-image-repeat"}
	const none = "none|100%|1|0|stretch"
	for declaration, want := range map[string]string{
		"border-image:url(a.png)":                                  `url("a.png")|100%|1|0|stretch`,
		"border-image:url(a.png) 30":                               `url("a.png")|30|1|0|stretch`,
		"border-image:30 url(a.png)":                               `url("a.png")|30|1|0|stretch`,
		"border-image:round 30 url(a.png)":                         `url("a.png")|30|1|0|round`,
		"border-image:url(a.png) 1 2 3 4 fill round space":         `url("a.png")|1 2 3 4 fill|1|0|round space`,
		"border-image:url(a.png) fill 10% 20":                      `url("a.png")|10% 20 fill|1|0|stretch`,
		"border-image:url(a.png) 30/2em auto":                      `url("a.png")|30|32px auto|0|stretch`,
		"border-image:url(a.png) 30 / 2 / 3px 1 repeat":            `url("a.png")|30|2|3px 1|repeat`,
		"border-image:url(a.png) 30 / / 3px":                       `url("a.png")|30|1|3px|stretch`,
		"border-image:linear-gradient(red,blue) 1":                 `linear-gradient(red, blue)|1|1|0|stretch`,
		"border-image:none 30":                                     "none|30|1|0|stretch",
		"border-image:url(a.png) 30;border-image-width:3":          `url("a.png")|30|3|0|stretch`,
		"border-image-width:3;border-image:url(a.png) 30":          `url("a.png")|30|1|0|stretch`,
		"border-image:url(a.png) 30;border:1px solid red":          none,
		"border:1px solid red;border-image:url(a.png) 30":          `url("a.png")|30|1|0|stretch`,
		"--s:30;border-image:url(a.png) var(--s) / 5px":            `url("a.png")|30|5px|0|stretch`,
		"border-image:url(b.png) 5;border-image:url(a.png) 30 foo": `url("b.png")|5|1|0|stretch`,

		"border-image:url(a.png) 30 url(b.png)":     none,
		"border-image:url(a.png) 30 40 round 50":    none,
		"border-image:url(a.png) / 3px":             none,
		"border-image:url(a.png) 30 /":              none,
		"border-image:url(a.png) 30 / 3px /":        none,
		"border-image:url(a.png) 30 / 1 / 2 / 3":    none,
		"border-image:url(a.png) 30px":              none,
		"border-image:url(a.png) -30":               none,
		"border-image:url(a.png) 30 / -3px":         none,
		"border-image:url(a.png) 30 / 1 / 5%":       none,
		"border-image:url(a.png) 30 / 1 / auto":     none,
		"border-image:url(a.png) 1 2 3 4 5":         none,
		"border-image:url(a.png) fill":              none,
		"border-image:url(a.png) round space round": none,
		"border-image-slice:3px":                    none,
		"border-image-width:1 1 1 1 1":              none,
		"border-image-outset:auto":                  none,
		"border-image-repeat:tile":                  none,
	} {
		s := styled(t, `<div id=x style="`+declaration+`">`)
		got := make([]string, len(longhands))
		for i, l := range longhands {
			got[i] = computed(t, s, "x", l)
		}
		if all := strings.Join(got, "|"); all != want {
			t.Errorf("%s computes to %s, want %s", declaration, all, want)
		}
	}
}
