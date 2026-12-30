package session

import (
	"fmt"
	"image"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"

	"github.com/stubbedev/lys/ctl/identity"
	"github.com/stubbedev/lys/desktop/desktopentry"
	"github.com/stubbedev/lys/desktop/service/lyswm/lyswmtest"
	"github.com/stubbedev/lys/lib/buildtest"
	"github.com/stubbedev/lys/lib/capture"
	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/srcroot"
	"github.com/stubbedev/lys/lib/threadprio"
	"github.com/stubbedev/lys/lib/vinput/vinputtest"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/lib/wmipc"
	"github.com/stubbedev/lys/lib/wmipc/wmclient"
	"github.com/stubbedev/lys/lib/xdg"
	"github.com/stubbedev/lys/ui/atspitest"
)

const (
	// shotsEnv names the directory the pictures of the windows go to.
	shotsEnv = "LYS_SESSION_SHOTS"
	// stillFrames is how often what a picture shows is the same in a row.
	stillFrames = 10
)

// desktop is the session the apps run in.
type desktop struct {
	t *testing.T
	// prefix is where the apps are installed, and logs what each one said.
	prefix, logs string
	// usual is part of each line that is no complaint.
	usual  []string
	bus    *dbustest.Bus
	wm     *wmclient.Client
	reader *atspitest.Core
	seat   *vinputtest.Input
	// listening are the programs that systemd would have started.
	listening []*exec.Cmd
}

// start builds the apps and runs a session with nothing in it: homes of its
// own, a compositor, a bus that starts the services, and what a screen reader
// reads through.
func start(t *testing.T) *desktop {
	t.Helper()
	root, _, err := srcroot.Module(".")
	if err != nil {
		t.Fatal(err)
	}
	d := &desktop{t: t, prefix: t.TempDir(), logs: t.TempDir(), usual: []string{threadprio.ErrNormalPriority.Error()}}
	d.build(root)
	d.install(root)
	t.Setenv(xdg.DataDirsEnv, filepath.Join(d.prefix, "share"))
	for _, a := range apps {
		d.usual = append(d.usual, a.usual...)
		if a.setUp != nil {
			a.setUp(d)
		}
	}
	lyswmtest.OnPath(t)
	d.wm = lyswmtest.Headless(t)
	d.bus = dbustest.Start(t, d.services(root)...)
	d.bus.UseAsSessionBus(t)
	d.listen()
	t.Cleanup(d.stopListening)
	d.reader = atspitest.StartOn(t, d.bus)
	d.reader.Enable(t)
	d.seat, err = vinputtest.Dial("")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(d.seat.Close)
	return d
}

// listen starts the programs that listen from the start of a session.
func (d *desktop) listen() {
	d.t.Helper()
	for _, a := range apps {
		if a.listens == "" {
			continue
		}
		cmd := exec.Command(a.listens)
		if err := cmd.Start(); err != nil {
			d.t.Fatal(err)
		}
		d.listening = append(d.listening, cmd)
	}
}

// stopListening ends what listen started, as systemd does with the session.
func (d *desktop) stopListening() {
	d.t.Helper()
	for _, cmd := range d.listening {
		if err := cmd.Process.Signal(syscall.SIGTERM); err != nil {
			d.t.Errorf("end %s: %v", cmd.Path, err)
		}
		if err := cmd.Wait(); err != nil {
			d.t.Errorf("%s ended: %v", cmd.Path, err)
		}
	}
	d.listening = nil
}

// in is the session for the subtest t.
func (d *desktop) in(t *testing.T) *desktop {
	on := *d
	on.t = t
	return &on
}

// until waits for cond, and shows state when that does not come.
func (d *desktop) until(cond func() bool, what string, state func() string) {
	d.t.Helper()
	waittest.UntilShowingSlow(d.t, cond, what, func() string { return fmt.Sprintf("%s\nthe programs said %q", state(), d.said()) })
}

// build puts every program behind a script of its name that keeps what it says,
// first on PATH.
func (d *desktop) build(root string) {
	d.t.Helper()
	held, err := buildtest.Hold("lys-session-test")
	if err != nil {
		d.t.Fatal(err)
	}
	args := []string{"-ldflags=-s -w", "./desktop/cmd/lys-docthumb"}
	for _, a := range apps {
		args = append(args, "./"+a.component+"/cmd/...")
	}
	if err := held.Build(args...); err != nil {
		d.t.Fatal(err)
	}
	if err := os.Rename(held.Path(), d.programs()); err != nil {
		d.t.Fatal(err)
	}
	built, err := filepath.Glob(filepath.Join(d.programs(), "lys-*"))
	if err != nil {
		d.t.Fatal(err)
	}
	scripts := d.t.TempDir()
	for _, program := range built {
		name := filepath.Base(program)
		script := fmt.Sprintf("#!/bin/sh\nexec '%s' \"$@\" 2>>'%s'\n", program, filepath.Join(d.logs, name))
		if err := os.WriteFile(filepath.Join(scripts, name), []byte(script), 0o700); err != nil {
			d.t.Fatal(err)
		}
	}
	d.t.Setenv("PATH", scripts+string(os.PathListSeparator)+os.Getenv("PATH"))
}

func (d *desktop) programs() string { return filepath.Join(d.prefix, "bin") }

// install puts what the apps' packages ship beside their programs: their desktop
// entries and their icons.
func (d *desktop) install(root string) {
	d.t.Helper()
	shared := filepath.Join(d.prefix, "share")
	entries := filepath.Join(shared, "applications")
	if err := os.MkdirAll(entries, 0o700); err != nil {
		d.t.Fatal(err)
	}
	for _, a := range apps {
		if a.window == "" {
			continue
		}
		resources := filepath.Join(root, a.component, "resources")
		entry, err := os.ReadFile(filepath.Join(resources, desktopentry.FileID(a.id)))
		if err != nil {
			d.t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(entries, desktopentry.FileID(a.id)), entry, 0o600); err != nil {
			d.t.Fatal(err)
		}
		icons, err := os.ReadFile(filepath.Join(resources, "icons.txt"))
		if err != nil {
			d.t.Fatal(err)
		}
		to := filepath.Join(shared, a.window, "icons", "hicolor", "scalable", "actions")
		cmd := exec.CommandContext(d.t.Context(), "go", append([]string{"tool", "install-icons", to}, strings.Fields(string(icons))...)...)
		cmd.Dir = root
		if out, err := cmd.CombinedOutput(); err != nil {
			d.t.Fatalf("install the icons of %s: %v\n%s", a.window, err, out)
		}
	}
}

// called is what the desktop entry of a calls it.
func (d *desktop) called(a app) string {
	d.t.Helper()
	entry, ok := desktopentry.FindApp(desktopentry.ApplicationDirs(xdg.OS), desktopentry.FileID(a.id), nil)
	if !ok {
		d.t.Fatalf("%s has no desktop entry", a.component)
	}
	return entry.DisplayName()
}

// services are the ones the apps' packages have the bus start.
func (d *desktop) services(root string) []dbustest.Service {
	d.t.Helper()
	const heading = "[D-BUS Service]\n"
	var out []dbustest.Service
	for _, a := range apps {
		files, err := filepath.Glob(filepath.Join(root, a.component, "resources", "*.service"))
		if err != nil {
			d.t.Fatal(err)
		}
		for _, file := range files {
			raw, err := os.ReadFile(file)
			if err != nil {
				d.t.Fatal(err)
			}
			text, ok := strings.CutPrefix(string(raw), heading)
			if !ok {
				continue
			}
			var s dbustest.Service
			for line := range strings.Lines(text) {
				key, value, _ := strings.Cut(strings.TrimSpace(line), "=")
				switch key {
				case "Name":
					s.Name = value
				case "Exec":
					s.Exec = strings.Fields(value)
				}
			}
			program, err := exec.LookPath(filepath.Base(s.Exec[0]))
			if err != nil {
				d.t.Fatalf("%s starts what is not built: %v", file, err)
			}
			s.Exec[0] = program
			out = append(out, s)
		}
	}
	return out
}

// lysctl runs lysctl as a person would and returns what it prints.
func (d *desktop) lysctl(args ...string) string {
	d.t.Helper()
	out, err := exec.CommandContext(d.t.Context(), identity.Name, args...).CombinedOutput()
	if err != nil {
		d.t.Fatalf("lysctl %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return string(out)
}

// running are the programs of the apps that run, by process.
func (d *desktop) running() map[int]string {
	d.t.Helper()
	links, err := filepath.Glob("/proc/[0-9]*/exe")
	if err != nil {
		d.t.Fatal(err)
	}
	out := map[int]string{}
	for _, link := range links {
		program, err := os.Readlink(link)
		if err != nil || filepath.Dir(program) != d.programs() {
			continue
		}
		pid, err := strconv.Atoi(filepath.Base(filepath.Dir(link)))
		if err != nil {
			d.t.Fatal(err)
		}
		out[pid] = filepath.Base(program)
	}
	return out
}

// said is what the programs wrote to their standard error, by program, but for
// what is usual, as that a machine without the limits of the package keeps a
// priority from them.
func (d *desktop) said() map[string]string {
	d.t.Helper()
	files, err := os.ReadDir(d.logs)
	if err != nil {
		d.t.Fatal(err)
	}
	out := map[string]string{}
	for _, file := range files {
		raw, err := os.ReadFile(filepath.Join(d.logs, file.Name()))
		if err != nil {
			d.t.Fatal(err)
		}
		for line := range strings.Lines(string(raw)) {
			if !slices.ContainsFunc(d.usual, func(u string) bool { return strings.Contains(line, u) }) {
				out[file.Name()] += line
			}
		}
	}
	return out
}

// picture waits for what the output shows to be still, by when what slid in has
// arrived, and keeps it as name where pictures are asked for.
func (d *desktop) picture(name string) {
	d.t.Helper()
	c, err := capture.Connect()
	if err != nil {
		d.t.Fatal(err)
	}
	defer func() { _ = c.Close() }()
	if err := c.Refresh(); err != nil {
		d.t.Fatal(err)
	}
	var shown image.Image
	still := 0
	waittest.UntilSlow(d.t, func() bool {
		frame, err := c.CaptureOutput(c.Outputs()[0], capture.Options{})
		if err != nil {
			d.t.Fatal(err)
		}
		img, err := frame.Image()
		if err != nil {
			d.t.Fatal(err)
		}
		if still++; !reflect.DeepEqual(img, shown) {
			shown, still = img, 0
		}
		return still == stillFrames
	}, "nothing to move for the picture "+name)
	dir := os.Getenv(shotsEnv)
	if dir == "" {
		return
	}
	if err := os.MkdirAll(dir, 0o750); err != nil {
		d.t.Fatal(err)
	}
	f, err := os.Create(filepath.Join(dir, name+".png"))
	if err != nil {
		d.t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, shown); err != nil {
		d.t.Fatal(err)
	}
}

// windows are the open windows of the app a.
func (d *desktop) windows(a app) []wmipc.Window {
	d.t.Helper()
	all, err := d.wm.Windows(d.t.Context())
	if err != nil {
		d.t.Fatal(err)
	}
	var out []wmipc.Window
	for _, w := range all {
		if w.AppID == a.id {
			out = append(out, w)
		}
	}
	return out
}

// runs fails unless the program of the window w of a runs.
func (d *desktop) runs(a app, w wmipc.Window) {
	d.t.Helper()
	if _, there := d.running()[int(w.PID)]; !there {
		d.t.Fatalf("%s ended, and the programs said %q", a.component, d.said())
	}
}

// opened waits for the one window of a.
func (d *desktop) opened(a app) *window {
	d.t.Helper()
	var open []wmipc.Window
	waittest.UntilShowingSlow(d.t, func() bool {
		open = d.windows(a)
		return len(open) > 0
	}, "the window of "+a.component, func() string { return fmt.Sprintf("the programs said %q", d.said()) })
	if len(open) != 1 {
		d.t.Fatalf("%s has %d windows open, want one", a.component, len(open))
	}
	w := &window{d: d, app: a, Window: open[0]}
	waittest.UntilSlow(d.t, func() bool {
		root, there, err := d.reader.ApplicationOf(d.t.Context(), int(w.PID))
		if err != nil {
			d.runs(a, w.Window)
		}
		w.root = root
		return err == nil && there
	}, a.component+" to serve screen readers")
	return w
}
