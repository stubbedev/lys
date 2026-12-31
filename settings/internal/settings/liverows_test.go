package settings

import (
	"slices"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/portal/permissions"
	"github.com/stubbedev/lys/desktop/service/network"
	"github.com/stubbedev/lys/desktop/service/outputs"
	"github.com/stubbedev/lys/desktop/shell/launcherview"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/lib/pulse/native"
	"github.com/stubbedev/lys/lib/wmipc"
	"github.com/stubbedev/lys/settings/internal/locale"
	"github.com/stubbedev/lys/settings/internal/wmstate/wmstatetest"
	"github.com/stubbedev/lys/shell/service/privacy"
	"github.com/stubbedev/lys/shell/service/screenshare"
	"github.com/stubbedev/lys/ui/widget"
)

func widgetsUnder(root widget.Widget) []widget.Widget {
	var out []widget.Widget
	treetest.Walk(root, func(w widget.Widget) { out = append(out, w) })
	return out
}

// goneAfter are the widgets root held before fn ran and holds no more.
func goneAfter(root widget.Widget, fn func()) []widget.Widget {
	held := widgetsUnder(root)
	fn()
	now := map[widget.Widget]bool{}
	for _, w := range widgetsUnder(root) {
		now[w] = true
	}
	return slices.DeleteFunc(held, func(w widget.Widget) bool { return now[w] })
}

// livePart is a part of a page a service feeds: again has it take the
// service's answer, and change makes that answer another, which reads want.
type livePart struct {
	root          widget.Widget
	again, change func()
	want          string
}

var liveParts = map[string]func(t *testing.T) livePart{
	"the networks": func(t *testing.T) livePart {
		f := homeNets()
		_, p := netPanel(t, f)
		return livePart{p.widget(), p.reload, func() {
			f.state.aps = append(slices.Clone(f.state.aps), ap("Library", 20, network.SecurityNone))
			f.state.aps[0].Strength = 95
		}, "Library"}
	},
	"the battery": func(t *testing.T) livePart {
		f := laptop()
		p := powerPanelOf(t, f)
		return livePart{p.widget(), p.reload, func() { f.state.battery.Percentage, f.state.battery.TimeToEmpty = 61, time.Hour }, percentText(61)}
	},
	"the Bluetooth devices": func(t *testing.T) livePart {
		f := homeBT()
		p := btPanel(t, f)
		return livePart{p.widget(), p.refresh, func() {
			f.st.Devices = slices.Clone(f.st.Devices)
			f.st.Devices[0].BatteryPercentage = new(uint8(15))
			f.st.Devices = append(f.st.Devices, btDevice("/org/bluez/hci0/dev_9", "Keyboard", true, false))
		}, "Keyboard"}
	},
	"the units paused": func(t *testing.T) livePart {
		f := &fakePausing{}
		f.st.Picks = append(f.st.Picks, sysUnit(t, "docker.service"))
		s := pausingOf(t, f)
		return livePart{s.widget(), s.load, func() { f.st.Picks = append(slices.Clone(f.st.Picks), usrUnit(t, me(), "syncthing.service")) }, "syncthing.service"}
	},
	"the grants": func(t *testing.T) livePart {
		k := testKit(t, "")
		f := &fakeGrants{apps: twoApps()}
		serveGrants(t, k, f)
		l := grantsByAppFooter(k)
		return livePart{l.widget(), l.reload, func() {
			f.apps = append(slices.Clone(f.apps), permissions.App{ID: "org.other", Grants: []permissions.Grant{{Table: permissions.Devices, ID: "camera", Value: "yes"}}})
		}, "org.other"}
	},
	"the agents' projects": func(t *testing.T) livePart {
		k := testKit(t, "")
		f := someProjects()
		k.agents = func() (agentsControl, error) { return f, nil }
		p := partsIn[*agentProjects](laidOutPageOf(k, agentsPageID, windowWidth).page)[0]
		return livePart{p.widget(), p.load, func() { f.projects[1].Trusted = true }, "unknown"}
	},
	"the machine's users": func(t *testing.T) livePart {
		k := testKit(t, "")
		p := &usersPanel{k: k, admin: gapBox(widget.Column)}
		p.people = p.newPeopleList()
		f := serveAccounts(k, alice, bob)
		p.loadAdmin()
		return livePart{p.people.rows, p.loadAdmin, func() { f.edit(bob.name, func(a *fakeAccount) { a.full = "Robert" }) }, "Robert"}
	},
	"the keyring's items": func(t *testing.T) livePart {
		r := startPasswords(t, 3)
		return livePart{r.p.widget(), r.p.showItems, func() {
			r.p.items = slices.Clone(r.p.items)
			r.p.items[1].Label = "renamed"
		}, "renamed"}
	},
	"what is in use": func(t *testing.T) livePart {
		r := startInUse(t, []privacy.CameraUser{{PID: 42, Name: "cheese", Device: "/dev/video0"}},
			[]screenshare.Share{{Session: "/s/1", App: "com.obsproject.Studio", Kind: screenshare.KindScreenCast}})
		s := mustPartAt[*grantsList](grantsFooter(r.k)).inUse
		r.l.until("the recorder listed", func() bool { return shows(s.widget(), "Recorder") })
		return livePart{s.widget(), s.render, func() {
			r.cameras.users = append(slices.Clone(r.cameras.users), privacy.CameraUser{PID: 43, Name: "guvcview", Device: "/dev/video0"})
		}, "guvcview"}
	},
	"the displays": func(t *testing.T) livePart {
		k := testKit(t, "")
		heads := []outputs.Head{head("DP-1", 0), head("HDMI-A-1", 1920)}
		fakeHeads(k, heads, nil)
		p := mustPartAt[*displaysPanel](displaysLead(k))
		t.Cleanup(p.close)
		return livePart{p.widget(), func() { p.showHeads(slices.Clone(heads)) }, func() {
			off := head("DP-2", 3840)
			off.Enabled = false
			heads = append(heads, off)
		}, "DP-2"}
	},
	"the fingers enrolled": func(t *testing.T) livePart {
		s := newFingerprintSection(testKit(t, ""), fingerReader{stages: 5, enrolled: []string{"right-index-finger"}}, func(err error) { t.Error(err) })
		return livePart{s.widget(), s.show, func() { s.enrolled = append(slices.Clone(s.enrolled), "left-thumb") }, fingerName("left-thumb")}
	},
	"the login items": func(t *testing.T) livePart {
		page, run := heldLoginPage(t)
		t.Cleanup(page.close)
		run()
		l := firstPart[*loginItems](t, page)
		units := []userUnit{{name: "a.service", active: "active", fileState: "enabled"}, {name: "b.service", active: "active", fileState: "enabled"}}
		again := func() { l.showServices(unitsListing{units: slices.Clone(units)}) }
		again()
		return livePart{l.services, again, func() { units[1].description = "The other one" }, "The other one"}
	},
	"the tray's items": func(t *testing.T) livePart {
		listing := trayListing{items: slices.Clone(discordAndSteam.items)}
		_, c := trayItemsWith(t, "", listing)
		again := func() { c.show(trayListing{items: slices.Clone(listing.items)}) }
		return livePart{c.widget(), again, func() { listing.items = append(listing.items, trayItem{id: "zoom", title: "Zoom", icon: "zoom"}) }, "Zoom"}
	},
	"the sound streams": func(t *testing.T) livePart {
		r := startSound(t)
		r.l.until("the server's devices", func() bool { return r.p.svc != nil && shows(r.p.widget(), "Firefox") })
		return livePart{r.p.widget(), r.p.render, func() {
			r.srv.PutSinkInput(appStream[native.SinkInputIndex, native.SinkIndex](41, 1))
			r.l.until("the second stream", func() bool { return len(r.p.svc.PlaybackStreams()) == 2 })
		}, "Firefox"}
	},
	"the input devices": func(t *testing.T) livePart {
		k := deviceKit(t, "", `[{"name":"Das Keyboard","capabilities":["keyboard"],"class":"none"}]`)
		c := devicesOf(t, k, wmKeyboardPage())
		return livePart{c.widget(), c.refresh, func() {
			k.lysWM = wmstatetest.Results{wmipc.KindDevices: `[{"name":"Das Keyboard","capabilities":["keyboard"],"class":"none"},{"name":"Other Keyboard","capabilities":["keyboard"],"class":"none"}]`}
			c.load()
		}, "Other Keyboard"}
	},
}

// An answer that says what the last one did costs the page nothing; another
// one shows, and takes no widget away that shows what it still says.
func TestAServicesAnswerRedrawsOnlyWhatItChanged(t *testing.T) {
	for name, start := range liveParts {
		t.Run(name, func(t *testing.T) {
			p := start(t)
			layOutAt(p.root, windowWidth)
			p.again()
			layOutAt(p.root, windowWidth)
			if cost := costOf(p.root, p.again); cost != "" {
				t.Errorf("the same answer cost %s", cost)
			}
			if gone := goneAfter(p.root, func() { p.change(); p.again() }); len(gone) != 0 {
				t.Errorf("another answer dropped %d widgets, the first a %T", len(gone), gone[0])
			}
			layOutAt(p.root, windowWidth)
			if !shows(p.root, p.want) {
				t.Errorf("another answer shows no %q among %q", p.want, treetest.Labels(p.root))
			}
		})
	}
}

// A password being typed outlives the scan that finds other networks.
func TestTheNetworksKeepThePasswordBeingTyped(t *testing.T) {
	f := homeNets()
	_, p := netPanel(t, f)
	clickText(t, p.nets, locale.T().Get("settings-wifi-connect"), 1)
	typed := p.password
	typed.SetText("hunt")
	f.state.aps = append(slices.Clone(f.state.aps), ap("Library", 20, network.SecurityNone))
	p.reload()
	if p.password != typed || typed.Text() != "hunt" || !slices.Contains(widgetsUnder(p.nets), widget.Widget(typed)) {
		t.Error("another scan dropped the password being typed")
	}
	f.state.aps = slices.DeleteFunc(slices.Clone(f.state.aps), func(a network.AccessPoint) bool { return a.Name() == "Cafe" })
	p.reload()
	if slices.Contains(widgetsUnder(p.nets), widget.Widget(typed)) {
		t.Error("the password of a network no longer there still shows")
	}
}

// editedPart is an editor and the edit a user makes in it, which adds to
// what it shows or moves it.
type editedPart struct {
	root widget.Widget
	edit func()
	want string
}

var editedParts = map[string]func(t *testing.T) editedPart{
	"a list": func(t *testing.T) editedPart {
		stored := any([]any{"a", "b", "c"})
		c := newListEditor(testKit(t, ""), slotOf[[]string](memoryPlace(&stored, nil)), stringListSpec())
		return editedPart{c.widget(), c.end.add.OnClick, ""}
	},
	"a list's order": func(t *testing.T) editedPart {
		stored := any([]any{"a", "b", "c"})
		c := newListEditor(testKit(t, ""), slotOf[[]string](memoryPlace(&stored, nil)), stringListSpec())
		return editedPart{c.widget(), c.items[2].up.OnClick, ""}
	},
	"an enum's set": func(t *testing.T) editedPart {
		stored := any([]any{"maximize", "close"})
		c := newEnumSet(testKit(t, ""), slotOf[[]string](memoryPlace(&stored, nil)), windowButtons)
		return editedPart{c.widget(), func() { c.move("close", -1) }, ""}
	},
	"cards": func(t *testing.T) editedPart {
		stored := any([]any{map[string]any{"above": int64(5)}, map[string]any{"above": int64(9)}})
		c := newCardList(testKit(t, ""), slotOf[[]map[string]any](memoryPlace(&stored, nil)), thresholdCards)
		return editedPart{c.widget(), func() { c.appendItem(map[string]any{"above": int64(12)}) }, ""}
	},
	"a strip of apps": func(t *testing.T) editedPart {
		k := testKit(t, "")
		c := newAppStrip(k, pinnedSpec, []string{"one", "two"}, func([]string) {})
		return editedPart{c.widget(), func() { c.show([]string{"one", "two", "three"}) }, ""}
	},
	"the modes of the shortcuts": func(t *testing.T) editedPart {
		tb, _, _, _ := shortcutTableOf(t, modesConfig)
		return editedPart{tb.widget(), func() { tb.main.appendItem(map[string]any{chordKey: "SUPER + Z", actionKey: "kill"}) }, ""}
	},
	"the palette": func(t *testing.T) editedPart {
		k, w, _, _ := wmKit(t, "")
		p := mustPartAt[*paletteGrid](fieldControl(k, w, wmPaletteRow()).widget())
		return editedPart{p.widget(), func() { p.name.SetText("mine"); p.add() }, wmColorLabel("mine")}
	},
	"the bar's layout": func(t *testing.T) editedPart {
		k, c := newTestLayout(t)
		return editedPart{c.body, func() {
			layouts := slices.Clone(storedLayouts(k))
			layouts[0].Left = append(slices.Clone(layouts[0].Left), config.BarItem{Module: "clock"})
			if err := c.slot.set(layouts); err != nil {
				t.Fatal(err)
			}
			c.refresh()
		}, ""}
	},
}

// An edit leaves the parts it is not of: each widget that shows what was
// there before is the one that showed it.
func TestAnEditKeepsTheRowsItDoesNotTouch(t *testing.T) {
	for name, start := range editedParts {
		t.Run(name, func(t *testing.T) {
			p := start(t)
			layOutAt(p.root, windowWidth)
			if gone := goneAfter(p.root, p.edit); len(gone) != 0 {
				t.Errorf("the edit dropped %d widgets, the first a %T", len(gone), gone[0])
			}
			layOutAt(p.root, windowWidth)
			if p.want != "" && !shows(p.root, p.want) {
				t.Errorf("the edit shows no %q among %q", p.want, treetest.Labels(p.root))
			}
		})
	}
}

// A query takes away the rows it no longer finds alone.
func TestAQueryKeepsTheLauncherPreviewsRowsItStillFinds(t *testing.T) {
	p := buildPage(testKit(t, ""), launcherPage(nil))
	panel, _ := previewedLauncher(t, p)
	rowOfSample := func(name string) *launcherview.RowView {
		for _, row := range treetest.All[*launcherview.RowView](panel) {
			if slices.Contains(treetest.Labels(row), name) {
				return row
			}
		}
		return nil
	}
	last := sampleName(launcherSamples[len(launcherRowTexts(t, panel))-1].key)
	was := rowOfSample(last)
	previewQuery(t, p).SetText(last)
	previewedLauncher(t, p)
	if now := rowOfSample(last); was == nil || now != was {
		t.Errorf("the query %q shows it in another row", last)
	}
	previewQuery(t, p).SetText("no such app anywhere")
	previewedLauncher(t, p)
	if rowOfSample(last) != nil {
		t.Errorf("a query nothing matches still shows %q", last)
	}
}

// The terminal's tile follows a change of the config made elsewhere.
func TestTheTerminalsTileFollowsTheConfig(t *testing.T) {
	defaultAppsFixture(t)
	w, _ := defaultAppsWindow(t, "")
	name := locale.T().Get("settings-default-terminal")
	tile := tileNamed(t, w.page, name)
	if err := w.k.store.svc.SetByPath(terminalPath, "kitty"); err != nil {
		t.Fatal(err)
	}
	if gone := goneAfter(w.page, w.page.refresh); len(gone) != 0 {
		t.Errorf("another terminal dropped %d widgets, the first a %T", len(gone), gone[0])
	}
	if got := tileNamed(t, w.page, name); got != tile || got.app.Text() != "kitty" {
		t.Errorf("after the config names kitty the tile reads %q", got.app.Text())
	}
}

// A query whose first hit moves between two pages builds each once.
func TestASearchGoingBackAndForthBuildsNoPageTwice(t *testing.T) {
	win := styledWindowOf(testKit(t, ""))
	win.show("launcher")
	pages := map[string]*builtPage{}
	for _, query := range []string{"borders", "bluetooth", "borders", "bluetooth"} {
		win.search.SetText(query)
		win.filter(query)
		hit, ok := win.results.first()
		if !ok {
			t.Fatalf("nothing found for %q", query)
		}
		page := win.pages[hit.page]
		if was := pages[hit.page]; page == nil || was != nil && was != page {
			t.Errorf("%q built %s again", query, hit.page)
		}
		pages[hit.page] = page
	}
	if len(pages) != 2 {
		t.Fatalf("the queries lead to %d pages, want two", len(pages))
	}
}
