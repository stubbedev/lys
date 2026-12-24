package posixlocale_test

import (
	"testing"

	"github.com/stubbedev/lys/lib/posixlocale"
)

func TestNameTakesTheFirstVariableThatIsSet(t *testing.T) {
	for name, c := range map[string]struct {
		env  map[string]string
		want string
	}{
		"nothing":           {nil, ""},
		"another category":  {map[string]string{"LC_PAPER": "da_DK"}, ""},
		"LANG":              {map[string]string{"LANG": "en_US", "LC_PAPER": "da_DK"}, "en_US"},
		"its own variable":  {map[string]string{"LANG": "en_US", "LC_TIME": "da_DK"}, "da_DK"},
		"LC_ALL before all": {map[string]string{"LANG": "en_US", "LC_TIME": "da_DK", "LC_ALL": "C"}, "C"},
		"an empty LC_ALL":   {map[string]string{"LC_TIME": "da_DK", "LC_ALL": ""}, "da_DK"},
	} {
		if got := posixlocale.Name(func(n string) string { return c.env[n] }, posixlocale.Time); got != c.want {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
	}
}
