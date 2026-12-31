package popups

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/shell/notifyview"
	"github.com/stubbedev/lys/shell/service/notifications"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/widget"
)

type fakeWindow struct{ closed bool }

func (w *fakeWindow) Close() { w.closed = true }

// mappedPopups maps its surfaces through a fake, recording each.
func mappedPopups(t *testing.T) (*Popups, func() []app.LayerConfig, func() []*fakeWindow) {
	t.Helper()
	p, _ := newTestPopups(t, config.DefaultsNotification())
	p.cfg.Animations.Enabled = false
	p.outputs = func() []*app.Output { return []*app.Output{{Name: "DP-1"}} }
	var opened []app.LayerConfig
	var wins []*fakeWindow
	p.open = func(c app.LayerConfig) (window, error) {
		w := &fakeWindow{}
		opened, wins = append(opened, c), append(wins, w)
		return w, nil
	}
	return p, func() []app.LayerConfig { return opened }, func() []*fakeWindow { return wins }
}

func TestAPopupAfterTheLastWentMapsOverTheKeptTree(t *testing.T) {
	p, opened, wins := mappedPopups(t)
	id := p.svc.Receive(notifications.Request{AppName: "app", Summary: "One"})
	p.sync()
	st := p.stacks[0]
	p.svc.DismissPopup(id)
	p.sync()
	if len(wins()) != 1 || !wins()[0].closed {
		t.Fatal("the surface must close with the last card")
	}
	if n := len(p.list.Children()); n != 0 {
		t.Errorf("the kept list holds %d stacks, want none", n)
	}
	p.svc.Receive(notifications.Request{AppName: "other", Summary: "Two"})
	p.sync()
	if len(opened()) != 2 {
		t.Fatalf("%d surfaces, want a new one for the new card", len(opened()))
	}
	if opened()[1].Root != opened()[0].Root {
		t.Error("the new surface built its tree again")
	}
	if len(p.stacks) != 1 || p.stacks[0] != st {
		t.Error("the new stack was built again rather than taken from the idle ones")
	}
	if p.stacks[0].key != "other" || len(p.stacks[0].cards) != 1 {
		t.Errorf("the reused stack is %q with %d cards, want the new app's one", p.stacks[0].key, len(p.stacks[0].cards))
	}
	if n := len(p.list.Children()); n != 1 {
		t.Errorf("the list shows %d stacks, want 1", n)
	}
}

// TestASurfaceMapsWithItsStacksInIt pins that the window opens at the
// popups' size: the stack is already in the tree the surface maps with,
// so a popup appears whole rather than the surface growing into it.
func TestASurfaceMapsWithItsStacksInIt(t *testing.T) {
	p, _, _ := mappedPopups(t)
	var inTree bool
	var width int
	p.open = func(c app.LayerConfig) (window, error) {
		inTree = within(c.Root, p.stacks[0].root)
		width = widget.SizeWithin(c.Root, widget.Size{W: 1920, H: 1080}).W
		return &fakeWindow{}, nil
	}
	p.svc.Receive(notifications.Request{AppName: "app", Summary: "One"})
	p.sync()
	if !inTree {
		t.Error("the surface mapped without its stack: it opens empty and grows into the popup")
	}
	if card := notifyview.Width(float64(p.cfg.Styling.Scale)); width < card {
		t.Errorf("the surface maps %dpx wide, narrower than the card's %d: the card grows into place", width, card)
	}
}

func TestAReloadDropsTheKeptTree(t *testing.T) {
	p, opened, _ := mappedPopups(t)
	id := p.svc.Receive(notifications.Request{AppName: "app", Summary: "One"})
	p.sync()
	p.svc.DismissPopup(id)
	p.sync()
	next := config.Defaults()
	next.Animations.Enabled = false
	p.SetConfig(next, config.ChangesOf(""))
	p.svc.Receive(notifications.Request{AppName: "app", Summary: "Two"})
	p.sync()
	if len(opened()) != 2 || opened()[1].Root == opened()[0].Root {
		t.Error("a tree built for the old config showed under the new one")
	}
	if len(p.idle) != 0 {
		t.Error("idle stacks of the old config were kept")
	}
}

func TestADetachedOutputClosesTheOldSurfaceBeforeTheTreeMovesOn(t *testing.T) {
	p, opened, wins := mappedPopups(t)
	p.svc.Receive(notifications.Request{AppName: "app", Summary: "One"})
	p.sync()
	outs := []*app.Output{{Name: "HDMI-A-1"}}
	p.outputs = func() []*app.Output { return outs }
	var closedFirst bool
	p.open = func(c app.LayerConfig) (window, error) {
		closedFirst = wins()[0].closed
		return &fakeWindow{}, nil
	}
	p.DetachOutput("DP-1")
	if !closedFirst {
		t.Error("the tree mapped on a new surface while the old one still showed it")
	}
	if len(opened()) != 1 {
		t.Errorf("opened %d", len(opened()))
	}
}

// A reload that changes nothing the popups are built from leaves them on the
// screen as they are, with the new config for what they do from then on.
func TestAReloadOfWhatThePopupsDoNotShowLeavesThem(t *testing.T) {
	p, opened, _ := mappedPopups(t)
	id := p.svc.Receive(notifications.Request{AppName: "app", Summary: "One"})
	p.sync()
	shown := cardOf(t, p, id)
	for path, rebuilt := range map[string]bool{
		"modules.clock.format": false, "dock.edge": false, "modules.recorder.microphone": false,
		"modules.notifications.popup-gap": true,
	} {
		next := config.Defaults()
		p.SetConfig(next, config.ChangesOf(path))
		now := cardOf(t, p, id)
		if (now != shown) != rebuilt || p.cfg != next {
			t.Errorf("a change of %s made the card again: %v, want %v, and it is of the new config: %v", path, now != shown, rebuilt, p.cfg == next)
		}
		shown = now
	}
	if got := len(opened()); got != 2 {
		t.Errorf("%d surfaces opened, want one more for what they show", got)
	}
}

// The sections of the config that the popups and their cards read are what
// they are rebuilt for, and nothing they are rebuilt for is no section.
func TestThePopupsAreRebuiltForEverySectionTheyRead(t *testing.T) {
	sections := map[string]string{}
	var collect func(of reflect.Type, above string)
	collect = func(of reflect.Type, above string) {
		for field := range of.Fields() {
			key, options, _ := strings.Cut(field.Tag.Get("cfg"), ",")
			if key == "modules" || options == "inline" {
				collect(field.Type, strings.TrimPrefix(above+"."+key, "."))
				continue
			}
			sections[field.Name] = strings.Trim(above+"."+key, ".")
		}
	}
	collect(reflect.TypeFor[config.Config](), "")
	var read []string
	for _, dir := range []string{".", "../../../desktop/shell/notifyview"} {
		files, err := filepath.Glob(filepath.Join(dir, "*.go"))
		if err != nil {
			t.Fatal(err)
		}
		for _, file := range files {
			if strings.HasSuffix(file, "_test.go") {
				continue
			}
			parsed, err := parser.ParseFile(token.NewFileSet(), file, nil, parser.SkipObjectResolution)
			if err != nil {
				t.Fatal(err)
			}
			ast.Inspect(parsed, func(n ast.Node) bool {
				sel, ok := n.(*ast.SelectorExpr)
				if !ok || sections[sel.Sel.Name] == "" {
					return true
				}
				of := ""
				switch x := sel.X.(type) {
				case *ast.Ident:
					of = x.Name
				case *ast.SelectorExpr:
					of = x.Sel.Name
				}
				if section := sections[sel.Sel.Name]; (of == "cfg" || of == "Config") && !slices.Contains(read, section) {
					read = append(read, section)
				}
				return true
			})
		}
	}
	slices.Sort(read)
	if want := slices.Sorted(slices.Values(settings)); !slices.Equal(read, want) {
		t.Errorf("the popups read %v and are rebuilt for %v", read, want)
	}
}
