package xwayland

import (
	"testing"

	"github.com/stubbedev/lys/lib/mediatype"
)

func TestMimesAndTargetsMapBothWays(t *testing.T) {
	for _, c := range []struct {
		atom, mime string
	}{
		{mediatype.X11UTF8Text, mediatype.UTF8Text},
		{"TEXT", mediatype.Text},
		{mediatype.PNG, mediatype.PNG},
		{mediatype.URIList, mediatype.URIList},
	} {
		if got, ok := mimeOf(c.atom); !ok || got != c.mime {
			t.Errorf("mimeOf(%s) = %q, %v", c.atom, got, ok)
		}
		if got, ok := atomOf(c.mime); !ok || got != c.atom {
			t.Errorf("atomOf(%s) = %q, %v", c.mime, got, ok)
		}
	}
	for _, atom := range []string{"TARGETS", "TIMESTAMP", "MULTIPLE", "STRING"} {
		if mime, ok := mimeOf(atom); ok {
			t.Errorf("X target %s offered to Wayland as %s", atom, mime)
		}
	}
	if name, ok := atomOf("SAVE_TARGETS"); ok {
		t.Errorf("a mime without a slash became the X target %s", name)
	}
}
