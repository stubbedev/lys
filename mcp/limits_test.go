package mcp

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/ctl/dial"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/ctl/ops"
)

// withoutLimits is every tool whose arguments or result name an account, a
// folder, an app or a file while its operation keeps to no limits, and why
// the rules have nothing to keep off there.
var withoutLimits = map[string]string{
	"audio_apps":          "a stream gives the name of its app, which is no id",
	"audio_move":          "a stream gives the name of its app, which is no id",
	"audio_mute":          "a stream gives the name of its app, which is no id",
	"audio_volume":        "a stream gives the name of its app, which is no id",
	"capture_output":      "the file is the picture it took",
	"capture_save_replay": "the file is the one it wrote",
	"capture_screen":      "the file is the picture it took",
	"capture_start":       "the file is the one it writes",
	"capture_status":      "the file is the one that is written",
	"capture_stop":        "the file is the one it wrote",
	"capture_window":      "the file is the picture it took",
	"config_default":      "the path is one of the settings",
	"config_get":          "the path is one of the settings",
	"config_list":         "the path is one of the settings",
	"config_reset":        "the path is one of the settings",
	"config_sections":     "the path is one of the settings",
	"config_set":          "the path is one of the settings",
	"icon_export":         "the directory is the one it is given, which is a file",
	"icon_import":         "the path is a file, which is checked",
	"icon_open":           "the directory is the one of the icons",
	"icon_setup":          "the directory is the one of the icons",
	"idle_holds":          "an app gives its own name, which is no id",
	"idle_status":         "an app gives its own name, which is no id",
	"media_list":          "a player is told of by what it plays, whichever app it is",
	"media_status":        "a player is told of by what it plays, whichever app it is",
	"media_use":           "a player is told of by what it plays, whichever app it is",
	"notification_ask":    "the app is the one it is sent as",
	"notification_create": "the app is the one it is sent as",
	"notification_list":   "an app gives its own name, which is no id",
	"notification_show":   "an app gives its own name, which is no id",
	"power_energy":        "it measures by the names of programs",
	"power_status":        "it measures by the names of programs",
	"secret_collections":  "the path is one on the bus",
	"secret_list":         "the path is one on the bus",
	"vault_list":          "the folder is one of the vault",
	"wallpaper_cycle":     "the directory is a file, which is checked",
	"wallpaper_set":       "the file is checked",
	"wallpaper_status":    "it is what the screen shows",
}

func jsonNames(typ reflect.Type) []string {
	seen := map[reflect.Type]bool{}
	var names []string
	var walk func(reflect.Type)
	walk = func(typ reflect.Type) {
		for slices.Contains([]reflect.Kind{reflect.Pointer, reflect.Slice, reflect.Array, reflect.Map}, typ.Kind()) {
			typ = typ.Elem()
		}
		if typ.Kind() != reflect.Struct || seen[typ] {
			return
		}
		seen[typ] = true
		for field := range typ.Fields() {
			if field.IsExported() {
				name, _, _ := strings.Cut(field.Tag.Get("json"), ",")
				names = append(names, name)
				walk(field.Type)
			}
		}
	}
	walk(typ)
	return names
}

// TestEveryOperationThatNamesWhatARuleKeepsOffHasLimits looks for the names
// that such things go by.
func TestEveryOperationThatNamesWhatARuleKeepsOffHasLimits(t *testing.T) {
	scoped := regexp.MustCompile(`^(accounts?|folders?|apps?|app_id|desktop_entry|paths?|files?|directory|location|target)$`)
	unused := map[string]bool{}
	for name := range withoutLimits {
		unused[name] = true
	}
	for _, noun := range ops.Nouns(dial.New()) {
		for _, operation := range noun.Operations() {
			name := toolName(operation)
			if operation.Streams || isLeftOut(name) {
				continue
			}
			names := jsonNames(operation.Returns)
			for _, p := range operation.Call().Params {
				names = append(names, p.Property())
			}
			names = slices.DeleteFunc(names, func(name string) bool { return !scoped.MatchString(name) })
			excused := withoutLimits[name] != ""
			delete(unused, name)
			if named := len(names) > 0; !operation.Limited && named != excused {
				t.Errorf("%s names %q and keeps to no limits, excused: %t", name, names, excused)
			}
			if operation.Limited && excused {
				t.Errorf("%s keeps to the limits and needs no excuse", name)
			}
		}
	}
	for name := range unused {
		t.Errorf("%s is excused and is no tool", name)
	}
}

func TestTheRulesAreTheLimitsOfAnOperation(t *testing.T) {
	home := t.TempDir()
	if err := os.MkdirAll(filepath.Join(home, "taxes", "2025"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(home, "taxes"), filepath.Join(home, "link")); err != nil {
		t.Fatal(err)
	}
	var settings Settings
	settings.Mail.Accounts.Deny = []string{"private"}
	settings.Mail.Folders.Deny = []string{"Spam"}
	settings.Apps.Deny = []string{"org.gnome.*"}
	settings.Files.Paths.Deny = []string{"~/taxes"}
	limits := Policy{Settings: settings, Home: home}.Limits()
	everything := settings
	everything.Files.Paths.Deny = []string{"/"}
	for _, tc := range []struct {
		scope  op.Scope
		name   string
		allows bool
	}{
		{op.Account, "private", false},
		{op.Account, "work", true},
		{op.Folder, "Spam", false},
		{op.Folder, "private", true},
		{op.App, "org.Gnome.Terminal", false},
		{op.App, "Spam", true},
		{op.Path, filepath.Join(home, "taxes", "2025"), false},
		{op.Path, filepath.Join(home, "link", "2025"), false},
		{op.Path, filepath.Join(home, "taxes2"), true},
		{op.Path, home, true},
		{op.Tree, home, false},
		{op.Tree, filepath.Join(home, "taxes", "2025"), false},
		{op.Tree, filepath.Join(home, "other"), true},
		{op.Scope("another"), "work", false},
	} {
		if got := limits(tc.scope, tc.name); got != tc.allows {
			t.Errorf("%s %s is allowed: %t, want %t", tc.scope, tc.name, got, tc.allows)
		}
	}
	if (Policy{Settings: everything, Home: home}).Limits()(op.Path, home) {
		t.Error("a rule for / keeps nothing off")
	}
}

func TestAnOperationRunsWithinTheRulesOfItsCall(t *testing.T) {
	var limited []bool
	on := op.Within(op.Service[[]string]{Name: "the shelf", Dial: func(context.Context) ([]string, error) { return []string{"foot", "browser"}, nil }},
		func(apps []string, limits op.Limits) []string {
			limited = append(limited, true)
			return slices.DeleteFunc(apps, func(app string) bool { return !limits(op.App, app) })
		})
	noun := op.Noun{Name: "shelf", Declare: func() []op.Operation {
		return []op.Operation{op.New(on, op.Spec[[]string, op.None, []string]{
			Verb: "list", Effect: op.Read, Summary: "List",
			Run:  func(_ context.Context, apps []string, _ op.None) ([]string, error) { return apps, nil },
			View: func([]string) op.Document { return nil },
		})}
	}}
	reg := NewRegistry(NounGroups([]op.Noun{noun}), confirming(), nil, nil)
	for _, tc := range []struct {
		deny    []string
		want    string
		limited int
	}{
		{nil, `{"items":["foot","browser"]}`, 0},
		{[]string{"FOOT"}, `{"items":["browser"]}`, 1},
	} {
		limited = nil
		settings := confirming()
		settings.Apps.Deny = tc.deny
		result, _, err := reg.Call(WithPolicy(t.Context(), Policy{Settings: settings}), "shelf_list", nil)
		text, jsonErr := op.JSON(result.Data)
		if err != nil || jsonErr != nil || string(text) != tc.want || len(limited) != tc.limited {
			t.Errorf("without %q: %s, %v %v, narrowed %d times; want %s, narrowed %d times", tc.deny, text, err, jsonErr, len(limited), tc.want, tc.limited)
		}
	}
}
