package app

import (
	"bytes"
	"fmt"
	"log/slog"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/logutil"
	"github.com/stubbedev/lys/lib/wltest"
	"github.com/stubbedev/lys/lib/xdg"
)

// feedForward hands the primary a forwarded invocation as a secondary
// process does.
func feedForward(t *testing.T, ins *Instance, inv Invocation) {
	t.Helper()
	if err := forwardInvocation(ins.ln.Addr().String(), inv); err != nil {
		t.Fatal(err)
	}
}

// TestClaimTwoProcessesOneWins is the single-instance acceptance with
// real processes: the parent claims first, a child process claims the
// same AppID, forwards its invocation, and exits as the secondary; the
// parent's hooks receive exactly what the child sent.
func TestClaimTwoProcessesOneWins(t *testing.T) {
	wltest.RuntimeDir(t)
	appID := "dev.stubbe.test.claim"
	var lines []string
	var opens []string
	var cwd string
	ins, primary, err := ClaimInstance(InstanceConfig{
		AppID: appID,
		OnCommandLine: func(args []string, dir string) {
			lines = append(lines, fmt.Sprint(args))
		},
		OnOpen: func(paths []string, dir string) {
			opens = append(opens, paths...)
			cwd = dir
		},
	}, Invocation{})
	if err != nil || !primary {
		t.Fatalf("first claim: primary=%v err=%v", primary, err)
	}
	t.Cleanup(ins.Close)

	cmd := exec.Command(os.Args[0], "-test.run=TestInstanceChildProcess")
	cmd.Env = append(os.Environ(), "LYS_UI_INSTANCE_CHILD=1", "LYS_UI_INSTANCE_APPID="+appID)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("child claim run: %v\n%s", err, out)
	}
	if want := "child-secondary\n"; string(out) != want {
		t.Fatalf("child reported %q, want %q", out, want)
	}

	a := testApp(nil)
	ins.Bind(a)
	a.pump(time.Now())
	if len(opens) != 1 || opens[0] != "/tmp/one" {
		t.Errorf("OnOpen saw %v, want the child's --open path", opens)
	}
	if len(lines) != 0 {
		t.Errorf("OnCommandLine saw %v, want nothing: open replaces command-line", lines)
	}
	if cwd != "/wd" {
		t.Errorf("cwd = %q, want the child's working directory", cwd)
	}
}

// TestInstanceChildProcess is the secondary side of
// TestClaimTwoProcessesOneWins, run as its own process.
func TestInstanceChildProcess(t *testing.T) {
	if os.Getenv("LYS_UI_INSTANCE_CHILD") != "1" {
		return
	}
	inv := Invocation{
		Args:  []string{"from", "child"},
		Open:  []string{"/tmp/one"},
		Cwd:   "/wd",
		Token: "tok",
	}
	ins, primary, err := ClaimInstance(InstanceConfig{AppID: os.Getenv("LYS_UI_INSTANCE_APPID")}, inv)
	switch {
	case err != nil:
		fmt.Printf("child-error %v\n", err)
		os.Exit(2)
	case primary:
		ins.Close()
		fmt.Printf("child-primary\n")
		os.Exit(3)
	default:
		fmt.Printf("child-secondary\n")
		os.Exit(0)
	}
}

// TestClaimReclaimsStaleSocket covers the crashed-primary case: a
// socket left behind by a process that never unlinked it must not lock
// the AppID forever - the next claim dials, gets no answer, and takes
// over.
func TestClaimReclaimsStaleSocket(t *testing.T) {
	wltest.RuntimeDir(t)
	appID := "dev.stubbe.test.stale"
	path, err := instanceSocketPath(xdg.OS, appID)
	if err != nil {
		t.Fatal(err)
	}
	ln, err := net.Listen("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	_ = ln.Close() // the file stays; nobody answers on it

	ins, primary, err := ClaimInstance(InstanceConfig{AppID: appID}, Invocation{})
	if err != nil || !primary {
		t.Fatalf("claim over stale socket: primary=%v err=%v", primary, err)
	}
	ins.Close()
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Error("Close left the instance socket behind")
	}
}

// A holder that answers the socket and takes no invocation loses it to
// the next claim, which says so; a socket nobody holds is taken over in
// silence.
func TestClaimSaysWhenItTakesASocketFromItsHolder(t *testing.T) {
	const appID = "dev.stubbe.test.takeover"
	for _, tc := range []struct {
		name string
		held bool
	}{{"held", true}, {"stale", false}} {
		t.Run(tc.name, func(t *testing.T) {
			wltest.RuntimeDir(t)
			var log bytes.Buffer
			logutil.Set(slog.New(slog.NewTextHandler(&log, nil)))
			t.Cleanup(func() { logutil.Set(nil) })
			path, err := instanceSocketPath(xdg.OS, appID)
			if err != nil {
				t.Fatal(err)
			}
			holder, err := net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
			if err != nil {
				t.Fatal(err)
			}
			holder.SetUnlinkOnClose(false)
			if tc.held {
				t.Cleanup(func() { _ = holder.Close() })
				go func() {
					if conn, err := holder.Accept(); err == nil {
						_ = conn.Close()
					}
				}()
			} else if err := holder.Close(); err != nil {
				t.Fatal(err)
			}
			ins, primary, err := ClaimInstance(InstanceConfig{AppID: appID}, Invocation{})
			if err != nil || !primary {
				t.Fatalf("claim: primary=%v err=%v", primary, err)
			}
			ins.Close()
			if said := strings.Contains(log.String(), "took no invocation"); said != tc.held {
				t.Errorf("the claim logged %q", log.String())
			}
		})
	}
}

// An instance whose socket another took over leaves it alone as it closes:
// a later start still reaches the successor, until that closes too.
func TestAReplacedInstanceLeavesItsSuccessorsSocket(t *testing.T) {
	wltest.RuntimeDir(t)
	cfg := InstanceConfig{AppID: "dev.stubbe.test.successor"}
	claim := func(inv Invocation) (*Instance, bool) {
		t.Helper()
		ins, primary, err := ClaimInstance(cfg, inv)
		if err != nil {
			t.Fatal(err)
		}
		return ins, primary
	}
	old, _ := claim(Invocation{})
	old.mu.Lock()
	successor, primary := claim(Invocation{})
	old.mu.Unlock()
	if !primary {
		t.Fatal("an instance that takes no invocation kept its socket")
	}
	t.Cleanup(successor.Close)

	old.Close()
	if later, primary := claim(Invocation{Args: []string{"later"}}); primary {
		later.Close()
		t.Fatal("a start after the replaced instance closed became a second instance")
	}
	if got := successor.box.Take(); len(got) != 1 || !slices.Equal(got[0].Args, []string{"later"}) {
		t.Errorf("the successor got %v, want the later start", got)
	}

	successor.Close()
	if last, primary := claim(Invocation{}); !primary {
		t.Error("no start can claim the closed successor's socket")
	} else {
		last.Close()
	}
}

// A start that reaches an instance on its way out is the next instance: it
// is not told that the closing one took it.
func TestAStartAsTheInstanceClosesIsTheNextInstance(t *testing.T) {
	wltest.RuntimeDir(t)
	cfg := InstanceConfig{AppID: "dev.stubbe.test.closing"}
	closing, _, err := ClaimInstance(cfg, Invocation{})
	if err != nil {
		t.Fatal(err)
	}
	closing.box.Stop()
	next, primary, err := ClaimInstance(cfg, Invocation{Args: []string{"next"}})
	if err != nil || !primary {
		t.Fatalf("the start handed itself to the closing instance (%v)", err)
	}
	t.Cleanup(next.Close)
	closing.Close()
	if err := forwardInvocation(next.ln.Addr().String(), Invocation{}); err != nil {
		t.Errorf("the closed instance took the next one's socket along: %v", err)
	}
}

// However starts and exits interleave, a process claims the instance or
// reaches the one that did, and two never hold it at once.
func TestOneInstanceHoldsTheSocketAtATime(t *testing.T) {
	wltest.RuntimeDir(t)
	const starters, starts = 6, 40
	cfg := InstanceConfig{AppID: "dev.stubbe.test.interleaved"}
	var held, claimed atomic.Int32
	var wg sync.WaitGroup
	for range starters {
		wg.Go(func() {
			for range starts {
				ins, primary, err := ClaimInstance(cfg, Invocation{})
				if err != nil {
					t.Error(err)
					return
				}
				if !primary {
					continue
				}
				claimed.Add(1)
				if held.Add(1) != 1 {
					t.Error("two instances hold the socket at once")
				}
				if second, primary, err := ClaimInstance(cfg, Invocation{}); err != nil || primary {
					t.Errorf("a start beside the instance claimed it too (%v)", err)
					second.Close()
				}
				held.Add(-1)
				ins.Close()
			}
		})
	}
	wg.Wait()
	if claimed.Load() == 0 {
		t.Error("no start claimed the instance")
	}
}

// A secondary that connects and stalls keeps no other from forwarding.
func TestAStalledSecondaryHoldsNoOtherUp(t *testing.T) {
	wltest.RuntimeDir(t)
	ins, primary, err := ClaimInstance(InstanceConfig{AppID: "dev.stubbe.test.stall"}, Invocation{})
	if err != nil || !primary {
		t.Fatalf("claim: primary=%v err=%v", primary, err)
	}
	t.Cleanup(ins.Close)
	stalled, err := net.Dial("unix", ins.ln.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = stalled.Close() })
	feedForward(t, ins, Invocation{Args: []string{"next"}})
	if got := ins.box.Take(); len(got) != 1 || got[0].Args[0] != "next" {
		t.Errorf("the primary took %+v, want the one that forwarded", got)
	}
}

// TestInstanceBuffersUntilBind pins the pre-Run contract: invocations
// forwarded between the claim and Bind wait in the mailbox and flush
// through the first pump afterwards, so no secondary is ever dropped
// for wiring slowly.
func TestInstanceBuffersUntilBind(t *testing.T) {
	wltest.RuntimeDir(t)
	var got []string
	ins, primary, err := ClaimInstance(InstanceConfig{
		AppID:         "dev.stubbe.test.buffer",
		OnCommandLine: func(args []string, _ string) { got = append(got, args...) },
	}, Invocation{})
	if err != nil || !primary {
		t.Fatalf("claim: primary=%v err=%v", primary, err)
	}
	defer ins.Close()

	feedForward(t, ins, Invocation{Args: []string{"early"}})
	feedForward(t, ins, Invocation{Args: []string{"again"}})

	a := testApp(nil)
	ins.Bind(a)
	if len(got) != 0 {
		t.Fatalf("hook ran before the loop pumped: %v", got)
	}
	a.pump(time.Now())
	if len(got) != 2 || got[0] != "early" || got[1] != "again" {
		t.Errorf("buffered invocations delivered %v, want [early again] in order", got)
	}
}

// TestOpenReplacesCommandLine pins the GApplication routing: an
// invocation carrying open paths fires OnOpen alone; the plain argv
// path and the empty-activate path fire OnCommandLine.
func TestOpenReplacesCommandLine(t *testing.T) {
	wltest.RuntimeDir(t)
	var lines, opens int
	ins, primary, err := ClaimInstance(InstanceConfig{
		AppID:         "dev.stubbe.test.open",
		OnCommandLine: func([]string, string) { lines++ },
		OnOpen:        func([]string, string) { opens++ },
	}, Invocation{})
	if err != nil || !primary {
		t.Fatalf("claim: primary=%v err=%v", primary, err)
	}
	defer ins.Close()

	a := testApp(nil)
	ins.Bind(a)
	feedForward(t, ins, Invocation{Args: []string{"x"}, Open: []string{"/f"}})
	feedForward(t, ins, Invocation{Args: []string{"y"}})
	feedForward(t, ins, Invocation{})
	a.pump(time.Now())
	if opens != 1 || lines != 2 {
		t.Errorf("routing fired OnOpen %d and OnCommandLine %d times, want 1 and 2", opens, lines)
	}
}

// TestMultipleInstancesAllowed checks the opt-out: with
// AllowMultipleInstances every process is its own primary and no socket
// guards the AppID.
func TestMultipleInstancesAllowed(t *testing.T) {
	wltest.RuntimeDir(t)
	cfg := InstanceConfig{AppID: "dev.stubbe.test.multi", AllowMultipleInstances: true}
	first, primary, err := ClaimInstance(cfg, Invocation{})
	if err != nil || !primary {
		t.Fatalf("first claim: primary=%v err=%v", primary, err)
	}
	first.Close()
	second, primary, err := ClaimInstance(cfg, Invocation{})
	if err != nil || !primary {
		t.Fatalf("second claim with the guard off: primary=%v err=%v", primary, err)
	}
	second.Close()
}

// TestInstanceDiesWithLoop pins the loop-owned lifecycle: what Run's
// exit does unlinks the socket, so a killed application leaves the
// AppID claimable again.
func TestInstanceDiesWithLoop(t *testing.T) {
	wltest.RuntimeDir(t)
	ins, primary, err := ClaimInstance(InstanceConfig{AppID: "dev.stubbe.test.dies"}, Invocation{})
	if err != nil || !primary {
		t.Fatalf("claim: primary=%v err=%v", primary, err)
	}
	path, err := instanceSocketPath(xdg.OS, "dev.stubbe.test.dies")
	if err != nil {
		t.Fatal(err)
	}
	a := testApp(nil)
	ins.Bind(a)
	a.watchers.shutdown()
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Error("the loop's end left the instance socket behind")
	}
}

// TestOSInvocation pins the launch convention: plain argv passes
// through, --open pairs move into Open, and the activation token rides
// along from the environment.
func TestOSInvocation(t *testing.T) {
	t.Setenv(xdg.ActivationTokenEnv, "tok-1")
	inv := OSInvocation([]string{"--verbose", "--open", "/a", "positional", "--open", "/b"})
	if len(inv.Args) != 2 || inv.Args[0] != "--verbose" || inv.Args[1] != "positional" {
		t.Errorf("args = %v, want --open pairs stripped", inv.Args)
	}
	if len(inv.Open) != 2 || inv.Open[0] != "/a" || inv.Open[1] != "/b" {
		t.Errorf("open = %v, want [/a /b]", inv.Open)
	}
	if inv.Token != "tok-1" {
		t.Errorf("token = %q, want the environment's", inv.Token)
	}
}

// TestInstanceSocketPathIsAbsolute pins where the socket goes: under
// the runtime directory, and under the temp dir, never relative to the
// working directory, when the environment names no absolute one.
func TestInstanceSocketPathIsAbsolute(t *testing.T) {
	env := func(runtime string) xdg.Env {
		return func(name string) string {
			if name == xdg.RuntimeDirEnv {
				return runtime
			}
			return ""
		}
	}
	const sock = "lys-ui-dev.stubbe.test.sock"
	for runtime, want := range map[string]string{
		"/run/user/7": filepath.Join("/run/user/7", sock),
		"":            filepath.Join(os.TempDir(), sock),
		"run":         filepath.Join(os.TempDir(), sock),
	} {
		if got, err := instanceSocketPath(env(runtime), "dev.stubbe.test"); err != nil || got != want {
			t.Errorf(xdg.RuntimeDirEnv+"=%q: %q, %v, want %q", runtime, got, err, want)
		}
	}
}
