package settings

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/service/recorder/devicechoice"
	"github.com/stubbedev/lys/lib/xdg"
	"github.com/stubbedev/lys/settings/internal/wmconfig"
)

const wmTestPage = "wm-test"

// queuedLoop holds the work a kit sends off the loop and the results it
// hands back to it, each run only when the test says.
type queuedLoop struct{ off, back []func() }

func (q *queuedLoop) attach(k *kit) {
	k.background = func(fn func()) { q.off = append(q.off, fn) }
	k.invoke = func(fn func()) { q.back = append(q.back, fn) }
}

func (q *queuedLoop) runOff() {
	for len(q.off) > 0 {
		fn := q.off[0]
		q.off = q.off[1:]
		fn()
	}
}

func (q *queuedLoop) runBack() {
	for len(q.back) > 0 {
		fn := q.back[0]
		q.back = q.back[1:]
		fn()
	}
}

// countingWM is a runner of lys-wm's programs that counts its calls,
// answering as run does.
type countingWM struct {
	run   wmconfig.Runner
	calls int
}

func (c *countingWM) runner(ctx context.Context, argv ...string) ([]byte, error) {
	c.calls++
	return c.run(ctx, argv...)
}

// wmOpenWindow is a window whose kit opens lys-wm's config through run,
// its work off the loop held in the queue returned, with a lys-wm page
// of one row listed.
func wmOpenWindow(t *testing.T, run wmconfig.Runner) (*window, *fakeAfter, *countingWM, *queuedLoop) {
	t.Helper()
	t.Setenv(xdg.ConfigHomeEnv, t.TempDir())
	k := testKit(t, "")
	c := &countingWM{run: run}
	k.wmConfigured.Run = c.runner
	q := &queuedLoop{}
	q.attach(k)
	f := &fakeAfter{}
	w := newWindow(k, k.store.svc.Config(), f.after)
	t.Cleanup(func() {
		for _, p := range w.pages {
			p.root.close()
		}
	})
	w.sections = append(w.sections, navSection{key: "wm-test", pages: []pageSpec{
		wmPage(wmTestPage, symbolic.Monitor, sectionSpec{title: "wm-section-gaps", rows: []rowSpec{wmField("gaps.inner")}}),
	}})
	return w, f, c, q
}

// Hovering a lys-wm page's sidebar row built it ahead on the loop, and the
// build ran lys-wm --config-schema and --default-config there (#764): the
// two programs now run once, off the loop, the page built meanwhile waits
// for them, and the one built once they landed holds the rows.
func TestHoveringALysWMPageRunsLysWMOffTheLoopOnce(t *testing.T) {
	w, f, c, q := wmOpenWindow(t, (&fakeWM{}).run)
	w.highlight(wmTestPage, true)
	f.run()
	waiting := w.pages[wmTestPage]
	if c.calls != 0 {
		t.Fatalf("building the hovered lys-wm page ahead ran lys-wm %d times on the loop, want none", c.calls)
	}
	if waiting == nil || !waiting.root.awaitsWM || len(waiting.root.rows) != 0 {
		t.Fatalf("the page built ahead before lys-wm's config landed is %+v, want one waiting for it", waiting)
	}
	q.runOff()
	if c.calls != 2 {
		t.Fatalf("opening lys-wm's config ran lys-wm %d times, want 2", c.calls)
	}
	q.runBack()
	if w.pages[wmTestPage] != nil {
		t.Fatal("the page built while lys-wm's config was opening is still kept once it landed")
	}
	w.highlight(wmTestPage, true)
	f.run()
	q.runOff()
	q.runBack()
	built := w.pages[wmTestPage]
	if built == nil || built.root.awaitsWM || len(built.root.rows) != 1 {
		t.Fatalf("the page built after lys-wm's config landed is %+v, want its one row", built)
	}
	if c.calls != 2 {
		t.Fatalf("building the lys-wm page again ran lys-wm %d times in all, want the 2 of the one opening", c.calls)
	}
}

// The open page built while lys-wm's config was opening is built again in
// place once it lands; when lys-wm cannot be asked, it says it cannot read
// lys-wm's settings, and nothing asks again.
func TestTheOpenLysWMPageIsBuiltAgainOnceItsConfigLands(t *testing.T) {
	for _, tc := range []struct {
		name string
		run  wmconfig.Runner
		rows int
	}{
		{"read", (&fakeWM{}).run, 1},
		{"unreadable", func(context.Context, ...string) ([]byte, error) { return nil, errors.New("no lys-wm") }, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w, _, c, q := wmOpenWindow(t, tc.run)
			w.openPage(wmTestPage)
			if !w.page.awaitsWM {
				t.Fatal("the lys-wm page opened before its config landed does not wait for it")
			}
			q.runOff()
			q.runBack()
			if w.page.awaitsWM || len(w.page.rows) != tc.rows || w.stack.Page(wmTestPage) != w.pages[wmTestPage].widget() {
				t.Fatalf("the open page after lys-wm's config landed waits %v with %d rows, want %d rows in the stack", w.page.awaitsWM, len(w.page.rows), tc.rows)
			}
			calls := c.calls
			w.rebuildOpen()
			q.runOff()
			if c.calls != calls || w.page.awaitsWM {
				t.Fatalf("building the page again asked lys-wm %d more times, waiting %v", c.calls-calls, w.page.awaitsWM)
			}
		})
	}
}

// A change to lys-wm's settings was written off the loop, and the files
// read again on it once the write landed: the read now runs with the write,
// so what the rows show is the files right after it.
func TestALysWMChangeReadsTheFilesOffTheLoop(t *testing.T) {
	k, w, _, files := wmKit(t, "gaps:\n  inner: 4\n")
	q := &queuedLoop{}
	q.attach(k)
	w.edit(wmconfig.Edit{Path: wmPath("gaps.inner"), Value: 8})
	parses := w.parses
	q.runOff()
	writeFile(t, files.runtime, "gaps:\n  inner: 16\n")
	q.runBack()
	if got := fmt.Sprint(w.value("gaps.inner")); got != "8" {
		t.Fatalf("gaps.inner reads %v once the write landed, want the 8 the files held right after it", got)
	}
	if w.parses != parses+1 {
		t.Fatalf("the write landing parsed the files %d times, want once", w.parses-parses)
	}
}

// The Recorder page's camera list opened every /dev/video node while the
// page was built on the loop (#764): it lists automatic alone until the
// probe off the loop lands.
func TestTheCameraListIsProbedOffTheLoop(t *testing.T) {
	k := testKit(t, "")
	probes := 0
	k.cameraChoices = func() ([]devicechoice.DeviceChoice, error) {
		probes++
		return []devicechoice.DeviceChoice{{ID: "", Label: "Automatic"}, {ID: "/dev/video0", Label: "Integrated"}}, nil
	}
	q := &queuedLoop{}
	q.attach(k)
	cam := mustPartAt[*choiceControl](fieldControl(k, k.store, field("modules.recorder.webcam-device", webcamDevice)).widget())
	if probes != 0 || len(cam.pick.Items()) != len(devicechoice.NoCameras()) {
		t.Fatalf("building the camera list probed %d times and lists %q, want no probe and automatic alone", probes, cam.pick.Items())
	}
	q.runOff()
	q.runBack()
	if probes != 1 || len(cam.pick.Items()) != 2 {
		t.Fatalf("after the probe landed: %d probes, %q listed, want 1 probe and both cameras", probes, cam.pick.Items())
	}
}

// A launch naming a lys-wm setting before lys-wm's config landed opened
// its page with no row to reveal: it is opened again once the config
// lands, and reveals the row; one naming a page alone is not replayed.
func TestALaunchOntoAWaitingLysWMPageRevealsItsRowOnceTheConfigLands(t *testing.T) {
	w, _, _, q := wmOpenWindow(t, (&fakeWM{}).run)
	w.sections = w.sections[len(w.sections)-1:]
	w.index = settingIndex(w.sections)
	w.open(launch{setting: wmSettingPrefix + "gaps.inner"})
	if w.pageID != wmTestPage || w.page.revealing != nil || w.replay == (launch{}) {
		t.Fatalf("the launch opened %q revealing %v, replay %+v, want the waiting lys-wm page kept for a replay", w.pageID, w.page.revealing, w.replay)
	}
	q.runOff()
	q.runBack()
	if w.page.revealing == nil || w.page.revealing.path != "gaps.inner" || w.replay != (launch{}) {
		t.Fatalf("once lys-wm's config landed the page reveals %v, replay %+v, want the gaps.inner row and no replay left", w.page.revealing, w.replay)
	}
	w.open(launch{page: wmTestPage})
	if w.replay != (launch{}) {
		t.Fatalf("a launch onto a page that waits for nothing left the replay %+v", w.replay)
	}
}
