package bar

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/service/bluetooth"
	"github.com/stubbedev/lys/desktop/service/mpris"
	"github.com/stubbedev/lys/desktop/service/network"
	"github.com/stubbedev/lys/desktop/service/powersupply"
	"github.com/stubbedev/lys/desktop/service/powersupply/powersupplytest"
	"github.com/stubbedev/lys/desktop/service/pulse"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/lib/evdev"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/mail/mailapi"
	"github.com/stubbedev/lys/power/energy"
	"github.com/stubbedev/lys/power/pause"
	"github.com/stubbedev/lys/secrets/vault"
	"github.com/stubbedev/lys/shell/service/agenda"
	"github.com/stubbedev/lys/shell/service/agents"
	"github.com/stubbedev/lys/shell/service/backgroundapps"
	"github.com/stubbedev/lys/shell/service/mail"
	"github.com/stubbedev/lys/shell/service/privacy"
	"github.com/stubbedev/lys/shell/service/screenshare"
	"github.com/stubbedev/lys/shell/service/treeman"
	"github.com/stubbedev/lys/shell/service/weather"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

// tickedList is a list of a dropdown over a source a test changes.
type tickedList struct {
	ctx  ModuleContext
	root widget.Widget
	// again shows the source's state as a tick or a keystroke does.
	again   func()
	changes []listChange
}

// listChange is a change of the source, how many rows it costs, and
// text the list reads after it.
type listChange struct {
	name string
	do   func()
	rows int
	text string
}

type streamsPulse struct {
	*fakePulseSource
	playing []pulse.AudioStream
}

func (s *streamsPulse) PlaybackStreams() []pulse.AudioStream { return slices.Clone(s.playing) }
func (s *streamsPulse) SetStreamVolume(context.Context, pulse.StreamKey, pulse.Volume) error {
	return nil
}
func (s *streamsPulse) RecordingStreams() []pulse.AudioStream { return nil }

func appStreamAt(index uint32, app string, percent float64) pulse.AudioStream {
	return pulse.AudioStream{Key: pulse.StreamKey{Index: index, Type: pulse.StreamPlayback}, ApplicationName: app, Volume: pct(percent)}
}

// openStreams is the audio dropdown over src.
func openStreams(t *testing.T, playing ...pulse.AudioStream) (*audioView, *streamsPulse) {
	t.Helper()
	speakers := pulse.Device{Key: pulse.DeviceKey{Index: 1}, Description: "Speakers", Volume: pct(50)}
	src := &streamsPulse{fakePulseSource: &fakePulseSource{dev: speakers, ticks: make(chan struct{}), outputs: []pulse.OutputDevice{{Device: speakers}}}, playing: playing}
	ctx := newTestContext(t, config.Defaults())
	ctx.Pulse = src
	return openView(t, ctx, audioDropdown).(*audioView), src
}

type listedApps struct{ apps []backgroundapps.App }

func (l *listedApps) List() []backgroundapps.App           { return slices.Clone(l.apps) }
func (l *listedApps) Subscribe() (<-chan struct{}, func()) { return nil, func() {} }

func (l *listedApps) Stop(context.Context, backgroundapps.InstanceID) error { return nil }

var tickedLists = []struct {
	name string
	open func(t *testing.T) tickedList
}{
	{"vault items", func(t *testing.T) tickedList {
		src := unlockedVault()
		v, _ := bitwardenTestView(t, src, config.Defaults())
		return tickedList{v.ctx, v.list, v.rebuildList, []listChange{
			{"a new name", func() { src.entries[0].item.Name = "Post" }, 0, "Post"},
			{"a new field", func() { src.entries[1].item.Fields = append(src.entries[1].item.Fields, vault.FieldNotes) }, 1, "Bank"},
			{"a search one item matches", func() { v.search.SetText("post") }, 0, "Post"},
		}}
	}},
	{"treeman summary", func(t *testing.T) tickedList {
		ctx := newTestContext(t, config.Defaults())
		v := openView(t, ctx, treemanDropdown).(*treemanView)
		st := treemanFixture()
		return tickedList{ctx, v.summary, func() { v.apply(st) }, []listChange{
			{"a worktree more", func() {
				st.Repos[1].Worktrees = append(st.Repos[1].Worktrees, treeman.Worktree{Branch: "next", State: treeman.StateReady, Bucket: treeman.BucketStable, Path: "/w/next"})
			}, 0, "3 " + treemanTerm("bucket", treeman.BucketStable)},
		}}
	}},
	{"treeman worktrees", func(t *testing.T) tickedList {
		ctx := newTestContext(t, config.Defaults())
		v := openView(t, ctx, treemanDropdown).(*treemanView)
		st := treemanFixture()
		return tickedList{ctx, v.repos, func() { v.apply(st) }, []listChange{
			{"a state reported again", func() { st.Repos[0].Worktrees[0].StateChangedAt = time.Unix(1, 0) }, 0, "master"},
			{"a new state", func() { st.Repos[0].Worktrees[1].Bucket = treeman.BucketUp }, 1, "feat"},
		}}
	}},
	{"treeman detail", func(t *testing.T) tickedList {
		ctx := newTestContext(t, config.Defaults())
		v := openView(t, ctx, treemanDropdown).(*treemanView)
		st := treemanFixture()
		doOnLoopOf(ctx, func() {
			v.apply(st)
			v.openDetail("/w/feat")
		})
		return tickedList{ctx, v.details, func() { v.apply(st) }, []listChange{
			{"another worktree's state", func() { st.Repos[0].Worktrees[0].Bucket = treeman.BucketUp }, 0, "/w/feat"},
		}}
	}},
	{"wifi networks", func(t *testing.T) tickedList {
		wifi := &fakeWifiCtl{aps: []network.AccessPoint{netAP("cafe", 60, network.SecurityWPA2, "/ap/1"), netAP("home", 80, network.SecurityWPA2, "/ap/2")}}
		v, _, _ := newNetTestView(t, network.Snapshot{WifiEnabled: true}, netDeps{wifiCtl: wifi})
		settleNetReads(t, v)
		return tickedList{v.ctx, v.list, func() { v.apply(v.read(t.Context())) }, []listChange{
			{"a weaker signal", func() {
				wifi.setAPs(netAP("cafe", 40, network.SecurityWPA2, "/ap/1"), netAP("home", 80, network.SecurityWPA2, "/ap/2"))
			}, 0, "cafe"},
			{"a network more", func() {
				wifi.setAPs(netAP("cafe", 40, network.SecurityWPA2, "/ap/1"), netAP("home", 80, network.SecurityWPA2, "/ap/2"), netAP("work", 90, network.SecurityWPA2, "/ap/3"))
			}, 1, "work"},
		}}
	}},
	{"vpns", func(t *testing.T) tickedList {
		v, _ := newVPNTestView(t, nil, nil)
		settleNetReads(t, v)
		vpns := []network.VPN{{UUID: "a", Name: "office"}, {UUID: "b", Name: "lab"}}
		return tickedList{v.ctx, v.vpns.rows, func() { v.vpns.apply(vpns) }, []listChange{
			{"one connects", func() { vpns[0].State = network.VPNConnected }, 0, vpnRowCaption(network.VPN{State: network.VPNConnected})},
			{"one fails", func() { vpns[1].State, vpns[1].Detail = network.VPNFailed, "no route" }, 0, "No route"},
			{"one is new", func() { vpns = append(vpns, network.VPN{UUID: "c", Name: "home"}) }, 1, "home"},
		}}
	}},
	{"bluetooth devices", func(t *testing.T) tickedList {
		d, src := newTestBtDropdown(t, btWorld())
		device := func(i int, change func(*bluetooth.Device)) {
			st := src.State()
			st.Devices = slices.Clone(st.Devices)
			change(&st.Devices[i])
			src.setState(st)
		}
		return tickedList{d.ctx, d.myList, d.sync, []listChange{
			{"a lower battery", func() { device(1, func(b *bluetooth.Device) { b.BatteryPercentage = new(uint8(31)) }) }, 0, "Headphones"},
			{"a disconnection asked for", func() { d.pending[pathHeadset] = pendingDisconnecting }, 0, btText("dropdown-bluetooth-status-disconnecting")},
			{"the disconnection", func() { device(1, func(b *bluetooth.Device) { b.Connected = false }) }, 1, "Headset"},
		}}
	}},
	{"playing apps", func(t *testing.T) tickedList {
		v, src := openStreams(t, appStreamAt(1, "Firefox", 40), appStreamAt(2, "Zed", 60))
		return tickedList{v.ctx, v.apps, func() { v.apply(v.read(t.Context())) }, []listChange{
			{"a new volume", func() { src.playing[0].Volume = pct(45) }, 0, "45%"},
			{"a new name", func() { src.playing[0].ApplicationName = "Browser" }, 0, "Browser"},
			{"an app more", func() { src.playing = append(src.playing, appStreamAt(3, "Mpv", 70)) }, 1, "Mpv"},
		}}
	}},
	{"what captures", func(t *testing.T) tickedList {
		v, _ := openStreams(t)
		st := captureState{
			mics:    []privacy.MicUser{{Stream: pulse.StreamKey{Index: 1}, Name: "OBS", Source: "Mic"}},
			cameras: []privacy.CameraUser{{PID: 7, Name: "zoom", Device: "/dev/video0"}},
			shares:  []screenshare.Share{chromeShare},
		}
		return tickedList{v.ctx, v.capture, func() { v.capture.apply(st) }, []listChange{
			{"a muted microphone", func() {
				st.mics = []privacy.MicUser{{Stream: pulse.StreamKey{Index: 1}, Name: "OBS", Source: "Mic", Muted: true}}
			}, 0, "OBS"},
			{"a camera more", func() {
				st.cameras = append(st.cameras, privacy.CameraUser{PID: 8, Name: "cheese", Device: "/dev/video0"})
			}, 1, "cheese"},
		}}
	}},
	{"peripheral batteries", func(t *testing.T) tickedList {
		ctx := newTestContext(t, config.Defaults())
		v := openView(t, ctx, batteryDropdown).(*batteryView)
		at := func(name string, percent float64) powersupply.Peripheral {
			return powersupplytest.Peripheral(name, powersupply.KindMouse, "MX", percent, powersupply.WarningNone)
		}
		list := []powersupply.Peripheral{at("a", 80), at("a", 50)}
		return tickedList{ctx, v.devices, func() { v.applyPeripherals(list) }, []listChange{
			{"a lower charge", func() { list[0].Percentage = 79 }, 0, "79%"},
			{"a device more", func() { list = append(list, at("b", 20)) }, 1, "20%"},
		}}
	}},
	{"apps using energy", func(t *testing.T) tickedList {
		src := &fakeEnergy{}
		report := energy.Report{Covered: time.Minute, Apps: []energy.App{
			{Cgroup: firefoxScope, Command: "firefox", Impact: 0.5},
			{Cgroup: dockerScope, Command: "mysqld", Impact: 0.4},
		}}
		src.set(report, true)
		v := openBatteryEnergy(t, src)
		return tickedList{v.ctx, v.energy.list, func() { src.set(report, true); v.energy.apply() }, []listChange{
			{"a new share", func() { report.Apps[0].Impact = 0.46 }, 0, appEnergyUsage(report, energy.App{Impact: 0.46})},
			{"an app more", func() {
				report.Apps = append(report.Apps, energy.App{Cgroup: tmuxScope, Command: "make", Impact: 0.3})
			}, 1, "make"},
		}}
	}},
	{"paused units", func(t *testing.T) tickedList {
		docker, err := pause.System("docker.service")
		if err != nil {
			t.Fatal(err)
		}
		timer, err := pause.System("nix-gc.timer")
		if err != nil {
			t.Fatal(err)
		}
		src := &fakePaused{}
		st := pause.State{Entries: []pause.Entry{{Unit: docker, Status: pause.StatusPaused}}}
		src.set(st, true)
		ctx := newTestContext(t, config.Defaults())
		ctx.PausedUnits = src
		v := openView(t, ctx, batteryDropdown).(*batteryView)
		return tickedList{ctx, v.paused.list, func() { src.set(st, true); v.paused.apply() }, []listChange{
			{"a refused resume", func() { st.Entries[0].Status = pause.StatusResumeFailed }, 0, pausedUnitDetail(pause.Entry{Status: pause.StatusResumeFailed})},
			{"a unit more", func() { st.Entries = append(st.Entries, pause.Entry{Unit: timer, Status: pause.StatusPaused}) }, 1, "nix-gc.timer"},
		}}
	}},
	{"background apps", func(t *testing.T) tickedList {
		src := &listedApps{apps: []backgroundapps.App{{ID: "a", Name: "Fractal", Message: "Syncing"}}}
		ctx := newTestContext(t, config.Defaults())
		ctx.BackgroundApps = src
		v := openView(t, ctx, backgroundAppsDropdown).(*backgroundAppsView)
		return tickedList{ctx, v.list, v.rebuild, []listChange{
			{"a new status", func() { src.apps[0].Message = "Up to date" }, 0, "Up to date"},
			{"an app more", func() { src.apps = append(src.apps, backgroundapps.App{ID: "b", Name: "Radio"}) }, 1, "Radio"},
		}}
	}},
	{"media sources", func(t *testing.T) tickedList {
		src := newFakeMedia(mpris.Player{BusName: "a", Identity: "VLC"}, mpris.Player{BusName: "b", Identity: "mpv"})
		ctx := newTestContext(t, config.Defaults())
		ctx.Media = src
		v := openView(t, ctx, mediaDropdown).(*mediaView)
		return tickedList{ctx, v.sources, v.showPicker, []listChange{
			{"a player more", func() { src.players = append(src.players, mpris.Player{BusName: "c", Identity: "Spotify"}) }, 1, "Spotify"},
		}}
	}},
	{"weather", func(t *testing.T) tickedList {
		start := time.Date(2026, time.March, 10, 12, 0, 0, 0, time.UTC)
		clock := fakeWallAt(start)
		w := &weather.Weather{
			Zone: time.UTC, UpdatedAt: start,
			Current: weather.Current{Temperature: 11, Condition: weather.CondRain},
			Hourly:  make([]weather.Hourly, 8),
			Daily:   []weather.Daily{{Date: start, TempLow: 4, TempHigh: 12}},
		}
		ctx := newTestContext(t, config.Defaults())
		ctx.Clock, ctx.Weather = clock, fixedWeather(t, w, nil)
		t.Cleanup(ctx.Weather.Close)
		waitHeadless(t, ctx.loop, "the loaded status", func() bool { return ctx.Weather.Status().Kind == weather.Loaded })
		v := openView(t, ctx, weatherDropdown).(*weatherView)
		return tickedList{ctx, v.loaded, v.refresh, []listChange{
			{"a minute", func() { clock.Advance(time.Minute) }, 0, weatherUpdatedAgo(start, start.Add(time.Minute))},
			{"a new day", func() { w.Daily = []weather.Daily{{Date: start, TempLow: 3, TempHigh: 19}} }, 1, "19"},
		}}
	}},
	{"unread mail", func(t *testing.T) tickedList {
		ctx := newTestContext(t, config.Defaults())
		ctx.Mail = seededMail(t, ctx.Config.Mail, 0)
		v := openView(t, ctx, mailDropdown).(*mailView)
		s := onLoopOf(ctx, func() *mailSection { return v.sections[0] })
		now := ctx.Clock.Now().Unix()
		a := mail.AccountUnread{ID: "work", Name: "Work", Count: 2, Peek: []mailapi.Summary{peekMessage(1, now, "Ada", "Lunch", "At noon?"), peekMessage(2, now, "Cy", "Report", "")}}
		return tickedList{ctx, s.item, func() { s.show(a) }, []listChange{
			{"a new count", func() { a.Count = 7 }, 0, "7"},
			{"a new subject", func() { a.Peek[0].Subject = "Dinner" }, 0, "Dinner"},
			{"a message more", func() {
				a.Peek = append([]mailapi.Summary{peekMessage(3, now, "Dee", "Fresh", "")}, a.Peek...)
			}, 1, "Dee"},
			{"a message that was read", func() { a.Peek = a.Peek[1:] }, 0, "Cy"},
		}}
	}},
	{"agent sessions", func(t *testing.T) tickedList {
		ctx := newTestContext(t, config.Defaults())
		v := openView(t, ctx, agentsDropdown).(*agentsView)
		sessions := []agents.Session{{ID: "a", Title: "Water the beds", State: agentsapi.StateWorks}, {ID: "b", Title: "Draw the path", State: agentsapi.StateWorks}}
		return tickedList{ctx, v.working, func() { v.working.show(sessions, nil) }, []listChange{
			{"a step of its work", func() { sessions[0].Updated = march10 }, 0, "Water the beds"},
			{"a new title", func() { sessions[1].Title = "Draw the fence" }, 0, "Draw the fence"},
			{"the order", func() { slices.Reverse(sessions) }, 0, "Water the beds"},
		}}
	}},
	{"the calendar's day", func(t *testing.T) tickedList {
		d := openCalendarDay(t, nil)
		day := calendarDay{events: d.day(d.picked()), todos: marchTodos()[:2], near: -1, now: march10}
		var lists agenda.Todos
		return tickedList{d.ctx, d.agenda, func() { d.agenda.show(day, lists) }, []listChange{
			{"a call that is near", func() { day.near = 0 }, 0, "Standup"},
			{"a new name", func() { day.todos[0].Todo.Summary = "Send the bill" }, 0, "Send the bill"},
			{"a color", func() { lists = d.ctx.Calendar.Todos() }, 0, "Send the bill"},
			{"an event that is over", func() { day.events = day.events[1:]; day.near = -1 }, 0, "Review"},
		}}
	}},
	{"todos", func(t *testing.T) tickedList {
		ctx, v := openTodos(t, marchTodos())
		todos := todosShown(marchTodos()[:2], agenda.Todos{}, func(calendarapi.Task) todoTime { return todoTime{"Today", css.DimLabel} })
		return tickedList{ctx, v.today, func() { v.today.show(todos) }, []listChange{
			{"one that is late now", func() { todos[1].when = todoTime{"Late", css.Error} }, 0, "Late"},
			{"one that is done", func() { todos = todos[1:] }, 0, "Renew the domain"},
		}}
	}},
	{"the day on the wallpaper", func(t *testing.T) tickedList {
		ctx := calendarContext(t, marchStore(t))
		ctx.Clock = fakeWallAt(march10)
		d := todayOf(ctx)
		w := onLoopOf(ctx, func() *dayWidgets {
			w := newDayWidgets(ctx, []config.WallpaperWidget{config.WallpaperAgenda, config.WallpaperTodos}, func() today { return d })
			w.show(d)
			return w
		})
		return tickedList{ctx, w, func() { w.show(d) }, []listChange{
			{"a minute", func() { d.now = d.now.Add(time.Minute) }, 0, "Standup"},
			{"a call that is no longer near", func() { d.near = -1 }, 0, "Standup"},
			{"an event that is over", func() { d.events = d.events[1:] }, 0, "Review"},
		}}
	}},
}

// listItem is a row: an Item, or what is built on one.
type listItem interface {
	widget.Widget
	Title() string
	Description() string
}

// treeWidgets are root's widgets, in order.
func treeWidgets(root widget.Widget) []widget.Widget {
	var all []widget.Widget
	treetest.Walk(root, func(w widget.Widget) { all = append(all, w) })
	return all
}

// made counts the widgets of after that before lacks.
func made[W comparable](before, after []W) int {
	n := 0
	for _, w := range after {
		if !slices.Contains(before, w) {
			n++
		}
	}
	return n
}

// A dropdown's list shown again as it stands makes no widget and
// repaints nothing; a change costs the rows that cannot take it in
// place, and nothing else.
func TestADropdownListPaysOnlyForWhatChanged(t *testing.T) {
	for _, tc := range tickedLists {
		t.Run(tc.name, func(t *testing.T) {
			l := tc.open(t)
			settle := func() {
				widget.SizeWithin(l.root, widget.Size{W: 400, H: 800})
				l.root.Arrange(render.Rect{W: 400, H: 800})
				widget.CollectDamage(l.root)
			}
			doOnLoopOf(l.ctx, func() {
				l.again()
				settle()
			})
			unchanged := func(when string) {
				t.Helper()
				before := onLoopOf(l.ctx, func() []widget.Widget { return treeWidgets(l.root) })
				doOnLoopOf(l.ctx, l.again)
				if n := made(before, onLoopOf(l.ctx, func() []widget.Widget { return treeWidgets(l.root) })); n != 0 {
					t.Errorf("%s, the same state again made %d widgets", when, n)
				}
				if onLoopOf(l.ctx, func() bool { _, damaged := widget.CollectDamage(l.root); return damaged }) {
					t.Errorf("%s, the same state again repaints", when)
				}
			}
			unchanged("at first")
			items := func() []listItem {
				return onLoopOf(l.ctx, func() []listItem { return treetest.All[listItem](l.root) })
			}
			for _, c := range l.changes {
				before, all := items(), onLoopOf(l.ctx, func() []widget.Widget { return treeWidgets(l.root) })
				doOnLoopOf(l.ctx, func() {
					c.do()
					l.again()
				})
				if n := made(before, items()); n != c.rows {
					t.Errorf("%s made %d rows, want %d", c.name, n, c.rows)
				}
				if n := made(all, onLoopOf(l.ctx, func() []widget.Widget { return treeWidgets(l.root) })); c.rows == 0 && n != 0 {
					t.Errorf("%s made %d widgets, want it shown in place", c.name, n)
				}
				if labels := onLoopOf(l.ctx, func() []string { return treetest.Labels(l.root) }); !slices.ContainsFunc(labels, func(s string) bool { return strings.Contains(i18n.Unisolated(s), i18n.Unisolated(c.text)) }) {
					t.Errorf("%s: the list reads %q, want %q in it", c.name, labels, c.text)
				}
				doOnLoopOf(l.ctx, settle)
				unchanged("after " + c.name)
			}
		})
	}
}

// A forecast rebuilds the sections it changes and leaves the others.
func TestAForecastRebuildsTheSectionItChanges(t *testing.T) {
	w := &weather.Weather{Zone: time.UTC, Hourly: make([]weather.Hourly, 8)}
	ctx := newTestContext(t, config.Defaults())
	ctx.Weather = fixedWeather(t, w, nil)
	t.Cleanup(ctx.Weather.Close)
	waitHeadless(t, ctx.loop, "the loaded status", func() bool { return ctx.Weather.Status().Kind == weather.Loaded })
	v := openView(t, ctx, weatherDropdown).(*weatherView)
	doOnLoopOf(ctx, func() {
		before := slices.Clone(v.loaded.Children())
		w.Current.WindSpeed = 20
		v.refresh()
		if n := made(before, v.loaded.Children()); n != 1 {
			t.Errorf("a new wind made %d of %d sections, want the one of the stats", n, len(before))
		}
	})
}

// A slider held while another app starts to play goes on dragging.
func TestADraggedAppVolumeSurvivesATick(t *testing.T) {
	v, src := openStreams(t, appStreamAt(1, "Zed", 40))
	refresh := func() { v.apply(v.read(t.Context())) }
	doOnLoopOf(v.ctx, func() {
		refresh()
		widget.SizeWithin(v, widget.Size{W: 400, H: 800})
		v.Arrange(render.Rect{W: 400, H: 800})
		row := treetest.All[*appVolumeItem](v.apps)[0]
		b := row.slider.Knob.Bounds()
		at := widget.Point{X: b.X + b.W/4, Y: b.Y + b.H/2}
		router := &widget.Router{Root: v}
		router.Move(at)
		router.Press(evdev.BTNLeft, at, 0, widget.NoInputTime)
		held := row.slider.Value()

		src.playing = append(src.playing, appStreamAt(2, "Firefox", 70))
		src.playing[0].Volume = pct(90)
		refresh()
		rows := treetest.All[*appVolumeItem](v.apps)
		if len(rows) != 2 || rows[1] != row {
			t.Errorf("%d rows, the dragged one kept %v", len(rows), len(rows) == 2 && rows[1] == row)
			return
		}
		if got := row.slider.Value(); got != held {
			t.Errorf("a tick moved the held slider from %v to %v", held, got)
		}
		at.X += b.W / 4
		router.Move(at)
		if row.slider.Value() <= held {
			t.Errorf("the drag stopped at %v", row.slider.Value())
		}
		router.Release(evdev.BTNLeft, at, widget.NoInputTime)
	})
}

// A saved network's row keeps its Forget button out, under the pointer
// or the keyboard, while its signal drifts.
func TestARevealedNetworkSurvivesATick(t *testing.T) {
	for _, tc := range []struct {
		name   string
		reveal func(r *widget.Router, v *networkView, row *revealItem) error
	}{
		{"hover", func(r *widget.Router, _ *networkView, row *revealItem) error {
			b := row.Bounds()
			r.Move(widget.Point{X: b.X + b.W/4, Y: b.Y + b.H/2})
			return nil
		}},
		{"focus", func(r *widget.Router, v *networkView, row *revealItem) error { return tabUntil(r, v.list, row) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			wifi := &fakeWifiCtl{known: map[string]bool{"home": true}}
			v, _, _ := newNetTestView(t, network.Snapshot{WifiEnabled: true}, netDeps{wifiCtl: wifi})
			settleNetReads(t, v)
			refresh := func(strength uint8) {
				wifi.setAPs(netAP("home", strength, network.SecurityWPA2, "/ap/1"))
				v.apply(v.read(t.Context()))
			}
			checkOnLoopOf(t, v.ctx, func() error {
				refresh(80)
				layoutForKeys(v.list)
				row, slot, err := savedRow(v, "home")
				if err != nil {
					return err
				}
				router := &widget.Router{Root: v.list}
				if err := tc.reveal(router, v, row); err != nil {
					return err
				}
				if slot.Visible() != "actions" {
					return fmt.Errorf("the row shows %q before the tick, want its actions", slot.Visible())
				}
				refresh(50)
				now, slot, err := savedRow(v, "home")
				if err != nil {
					return err
				}
				if now != row || slot.Visible() != "actions" {
					t.Errorf("row kept %v and shows %q, want its actions", now == row, slot.Visible())
				}
				return nil
			})
		})
	}
}

// A menu whose app reports the layout it has keeps its rows.
func TestSystrayMenuKeepsItsRowsForAnEqualLayout(t *testing.T) {
	m, menu, key := startEchoTray(t, false)
	openTrayMenu(t, m, key)
	open := onHeadlessLoop(m.ctx.loop, func() *trayMenu { return m.menu })
	first := func() *widget.MenuItem {
		return onHeadlessLoop(m.ctx.loop, func() *widget.MenuItem { return &open.items[0] })
	}
	it := entryOf(t, m, key).item
	before := first()
	m.reread(open, it)
	if first() != before {
		t.Error("an equal layout rebuilt the menu's rows")
	}
	menu.rows.Store(3)
	m.reread(open, it)
	if got := onHeadlessLoop(m.ctx.loop, func() []string { return menuLabels(m) }); len(got) != 3 {
		t.Errorf("rows = %q, want the new layout's three", got)
	}
}
