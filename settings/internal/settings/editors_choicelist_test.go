package settings

import (
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/lib/xdg"
	"github.com/stubbedev/lys/settings/internal/locale"
	"github.com/stubbedev/lys/ui/widget"
)

func choiceList(t *testing.T, k *kit, page, path string) *choiceListEditor[string] {
	t.Helper()
	c, ok := partAt[*choiceListEditor[string]](fieldControl(k, k.store, pageRow(t, page, path)).widget())
	if !ok {
		t.Fatalf("%s is not picked from a list", path)
	}
	k.pickers = &fakePickers{}
	return c
}

func openAdd(t *testing.T, c *choiceListEditor[string]) *searchPicker {
	t.Helper()
	if !c.end.add.Visible() {
		t.Fatal("the list offers no add")
	}
	c.end.add.ClickAt(widget.Point{})
	if c.picker == nil {
		t.Fatal("add opened no list")
	}
	return c.picker
}

func TestAScriptModeNamesItsExecutableFile(t *testing.T) {
	k := testKit(t, "launcher:\n  scripts:\n    notes: ~/bin/notes\n")
	c, ok := partAt[*listEditor[pair]](fieldControl(k, k.store, pageRow(t, "launcher-modes", "launcher.scripts")).widget())
	if !ok || len(c.items) != 1 {
		t.Fatalf("the scripts are not a list of name and file: %T", fieldControl(k, k.store, pageRow(t, "launcher-modes", "launcher.scripts")))
	}
	file, ok := partAt[*fileEditor](mustPartAt[*mapItem](c.items[0].widget()).editor)
	if !ok {
		t.Fatalf("the executable is a %T, not a file picker", mustPartAt[*mapItem](c.items[0].widget()).editor)
	}
	file.entry.root.OnActivate("~/bin/notes2")
	if got := k.store.value("launcher.scripts"); !reflect.DeepEqual(got, map[string]any{"notes": "~/bin/notes2"}) {
		t.Errorf("stored %v", got)
	}
	c.end.add.OnClick()
	mustPartAt[*fileEditor](mustPartAt[*mapItem](c.items[1].widget()).editor).entry.root.OnActivate("~/bin/orphan")
	if got, _ := k.store.value("launcher.scripts").(map[string]any); len(got) != 1 {
		t.Errorf("a script without a mode name was written: %v", got)
	}
	if !slices.Contains(config.LauncherBuiltinModes, "drun") {
		t.Error("the built-in modes lost drun")
	}
}

func TestAppCategoriesArePickedFromTheMainOnesAndTheInstalledApps(t *testing.T) {
	dockAppsFixture(t)
	put(t, filepath.Join(os.Getenv(xdg.DataHomeEnv), "applications", "gimp.desktop"), "[Desktop Entry]\nType=Application\nExec=true\nName=GIMP\nCategories=Graphics;RasterGraphics;\n")
	k := testKit(t, "launcher:\n  drun:\n    categories: [Office, X-Unlisted]\n")
	c := choiceList(t, k, "launcher-modes", "launcher.drun.categories")
	if !containsLabel(c.widget(), locale.T().Get("settings-desktop-category-office")) {
		t.Error("a main category row shows its id, not its name")
	}
	if !containsLabel(c.widget(), locale.T().Get("settings-choice-unknown")) {
		t.Error("a category no app or list names is not marked as outside the list")
	}
	p := openAdd(t, c)
	if slices.Contains(p.all, "Office") || !slices.Contains(p.all, "Graphics") || !slices.Contains(p.all, "RasterGraphics") {
		t.Fatalf("offered %v", p.all)
	}
	if slices.Index(p.all, "Utility") > slices.Index(p.all, "RasterGraphics") {
		t.Errorf("an installed app's category comes before the main ones: %v", p.all)
	}
	pickName(t, p, "RasterGraphics")
	if got := k.store.value("launcher.drun.categories"); !reflect.DeepEqual(got, []any{"Office", "X-Unlisted", "RasterGraphics"}) {
		t.Errorf("stored %v", got)
	}
}

func TestAnEmptyListWithNothingToAddIsDisabled(t *testing.T) {
	for _, tc := range []struct {
		name    string
		offered []choice
		held    []any
		enabled bool
	}{
		{"nothing to choose", nil, nil, false},
		{"something to choose", []choice{{value: "a", label: "a"}}, nil, true},
		{"all chosen", []choice{{value: "a", label: "a"}}, []any{"a"}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			k := testKit(t, "")
			if tc.held != nil {
				if err := k.store.set(mcpDenyAccounts, tc.held); err != nil {
					t.Fatal(err)
				}
			}
			c := newChoiceListEditor(k, unorderedChoices.slot(k.store.place(mcpDenyAccounts)), func() []choice { return tc.offered }, unorderedChoices)
			if got := widget.IsEnabled(c.widget()); got != tc.enabled {
				t.Errorf("enabled is %t, want %t", got, tc.enabled)
			}
		})
	}
}
