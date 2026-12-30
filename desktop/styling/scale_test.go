package styling

import (
	"io/fs"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/lazy"
)

var (
	declaration = lazy.Regexp{Pattern: `[a-z-]+:[^;{}]*;`}
	scaledSize  = lazy.Regexp{Pattern: `calc\([^()]*\* var\(--(global|bar)-scale\)\)`}
	fixedSize   = lazy.Regexp{Pattern: `\b[0-9.]+(px|rem|em)\b`}
)

// fixedSizes are the declarations of css with a size that the scale of the
// interface does not reach. A line of one pixel and the radius of a pill are
// the same at any.
func fixedSizes(css string) (found []string) {
	for _, d := range declaration.Get().FindAllString(css, -1) {
		for _, size := range fixedSize.Get().FindAllString(scaledSize.Get().ReplaceAllString(d, ""), -1) {
			if size != "1px" && size != "9999px" {
				found = append(found, d)
				break
			}
		}
	}
	return found
}

func TestTheWindowsOfTheAppsScaleTheirSizes(t *testing.T) {
	for _, app := range []string{"agents", "calendar", "contacts", "mail", "notes"} {
		files, err := fs.Glob(sheets, "css/components/"+app+"/*.css")
		if err != nil || len(files) == 0 {
			t.Fatalf("the sheets of %s: %q, %v", app, files, err)
		}
		for _, name := range files {
			css, err := fs.ReadFile(sheets, name)
			if err != nil {
				t.Fatal(err)
			}
			for _, d := range fixedSizes(string(css)) {
				t.Errorf("%s: %s does not scale", name, d)
			}
		}
	}
}

func TestFixedSizesAreFound(t *testing.T) {
	css := `.a { min-height: 30px; border: 1px solid red; border-radius: 9999px; }
.b { padding: var(--space-xs) calc(0.75rem * var(--global-scale)); margin: 0 calc(2px * var(--bar-scale)) 0.5rem; }`
	if got := strings.Join(fixedSizes(css), " "); got != "min-height: 30px; margin: 0 calc(2px * var(--bar-scale)) 0.5rem;" {
		t.Errorf("found %q", got)
	}
}
