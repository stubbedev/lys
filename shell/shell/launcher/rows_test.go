package launcher

import (
	"testing"

	"github.com/stubbedev/lys/desktop/mime"
	"github.com/stubbedev/lys/desktop/mime/mimetest"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/shell/launcherview"
	engine "github.com/stubbedev/lys/shell/service/launcher"
)

// A row's file icon is its type's glyph in the database the row is
// drawn with, until its thumbnail exists, and the plain file glyph for
// a type that database does not know; a named fallback stays its name
// and an image file stays a file.
func TestARowsIconIsFoundWhenTheRowIsDrawn(t *testing.T) {
	types := mime.Load([]string{mimetest.Dir(t, nil)})
	for _, c := range []struct {
		icon   engine.Icon
		want   launcherview.Icon
		source string
	}{
		{engine.FileThumbnail("/tmp/notes.txt"), launcherview.IconName(symbolic.FileText), symbolic.FileText},
		{engine.IconMime("/tmp/song.mp3"), launcherview.IconName(symbolic.FileMusic), symbolic.FileMusic},
		{engine.IconMime("/tmp/blob.thing"), launcherview.IconName(symbolic.File), symbolic.File},
		{engine.IconThumbnail{Path: "/tmp/a.png", Fallback: engine.IconName("ld-files-symbolic")}, launcherview.IconName("ld-files-symbolic"), "ld-files-symbolic"},
		{engine.IconFile("/tmp/a.png"), launcherview.IconFile("/tmp/a.png"), "/tmp/a.png"},
	} {
		if got := viewIcon(c.icon, types); got != c.want {
			t.Errorf("%#v shows as %#v, want %#v", c.icon, got, c.want)
		}
		if got := iconSource(c.icon, types); got != c.source {
			t.Errorf("%#v names %q in the search list, want %q", c.icon, got, c.source)
		}
	}
	if got := viewIcon(nil, types); got != nil {
		t.Errorf("no icon shows as %#v", got)
	}
	if got := iconSource(nil, types); got != "" {
		t.Errorf("no icon names %q in the search list", got)
	}
}
