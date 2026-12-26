package settings

import (
	"reflect"
	"testing"

	"github.com/stubbedev/lys/desktop/resources/symbolic"
)

func TestAnIconMapPicksTheIconForEachPattern(t *testing.T) {
	for page, path := range map[string]string{
		"window-title": "modules.window-title.icon-mappings",
		"media":        "modules.media.player-icons",
	} {
		k := testKit(t, "")
		_ = k.store.set(path, map[string]any{"firefox*": symbolic.Globe})
		c, ok := partAt[*listEditor[pair]](fieldControl(k, k.store, pageRow(t, page, path)).widget())
		if !ok || len(c.items) != 1 {
			t.Fatalf("%s is not a pattern list: %T", path, fieldControl(k, k.store, pageRow(t, page, path)))
		}
		row := mustPartAt[*mapItem](c.items[0].widget())
		icon, ok := partAt[*iconEditor](row.editor)
		if !ok {
			t.Fatalf("%s: the value is a %T, not the icon picker", path, row.editor)
		}
		if err := icon.slot.set("ld-flame-symbolic"); err != nil {
			t.Fatal(err)
		}
		if got := k.store.value(path); !reflect.DeepEqual(got, map[string]any{"firefox*": "ld-flame-symbolic"}) {
			t.Errorf("%s: stored %v", path, got)
		}
		if err := k.store.set(path, map[string]any{"firefox*": 42}); err == nil {
			t.Errorf("%s: a value that is not an icon name was taken", path)
		}
		c.end.add.OnClick()
		_ = mustPartAt[*iconEditor](mustPartAt[*mapItem](c.items[1].widget()).editor).slot.set(symbolic.Close)
		if got, _ := k.store.value(path).(map[string]any); len(got) != 1 {
			t.Errorf("%s: an icon without a pattern was written: %v", path, got)
		}
	}
}
