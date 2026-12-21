package treeman

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/fsd"

	"github.com/stubbedev/lys/desktop/feed"
	"github.com/stubbedev/lys/lib/fdtest"
	"github.com/stubbedev/lys/lib/logtest"
	"github.com/stubbedev/lys/lib/sockdir"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/lib/xdg"
)

// envOf is an environment holding vars and nothing else.
func envOf(vars map[string]string) xdg.Env {
	return func(name string) string { return vars[name] }
}

// socketAt is an environment naming socket as the daemon's.
func socketAt(socket string) xdg.Env { return envOf(map[string]string{"TREEMAN_SOCKET": socket}) }

func TestSocketPathLookup(t *testing.T) {
	vars := map[string]string{"TREEMAN_SOCKET": "/custom/treeman.sock", "XDG_RUNTIME_DIR": "/run/user/1000"}
	env := envOf(vars)
	if p, ok := socketPath(env); !ok || p != "/custom/treeman.sock" {
		t.Errorf("env override = %q ok=%v", p, ok)
	}
	delete(vars, "TREEMAN_SOCKET")
	if p, ok := socketPath(env); !ok || p != "/run/user/1000/treeman.sock" {
		t.Errorf("runtime dir = %q ok=%v", p, ok)
	}
	delete(vars, "XDG_RUNTIME_DIR")
	vars["XDG_DATA_HOME"] = "/data"
	if p, _ := socketPath(env); p != "/data/treeman/treeman.sock" {
		t.Errorf("data home = %q", p)
	}
	delete(vars, "XDG_DATA_HOME")
	vars["HOME"] = "/home/u"
	if p, _ := socketPath(env); p != "/home/u/.local/share/treeman/treeman.sock" {
		t.Errorf("home fallback = %q", p)
	}
}

// An XDG directory that is not an absolute path is unset, as the
// specification reads it: the lookup moves on instead of naming a socket
// relative to the working directory, and ends without a path.
func TestSocketPathIgnoresRelativeXDGDirectories(t *testing.T) {
	vars := map[string]string{"XDG_RUNTIME_DIR": "run", "XDG_DATA_HOME": "data", "HOME": "/home/u"}
	env := envOf(vars)
	if p, ok := socketPath(env); !ok || p != "/home/u/.local/share/treeman/treeman.sock" {
		t.Errorf("relative XDG directories = %q ok=%v, want the home fallback", p, ok)
	}
	vars["XDG_RUNTIME_DIR"] = "/run/user/1000"
	if p, ok := socketPath(env); !ok || p != "/run/user/1000/treeman.sock" {
		t.Errorf("an absolute runtime dir = %q ok=%v", p, ok)
	}
	vars["XDG_RUNTIME_DIR"] = ""
	vars["HOME"] = "home"
	if p, ok := socketPath(env); ok {
		t.Errorf("nothing absolute = %q, want no path", p)
	}
}

// fakeTreemanBin writes a treeman that answers only `status --json`,
// printing the JSON lines of the file at lines in turn (one per run, the
// last repeating); a line "FAIL" exits non-zero. Any other arguments,
// such as the `status --format json` treeman 3 rejects, exit 2.
func fakeTreemanBin(t *testing.T, outputs ...string) string {
	t.Helper()
	dir := sockdir.Dir(t)
	lines := filepath.Join(dir, "outputs")
	if err := os.WriteFile(lines, []byte(strings.Join(outputs, "\n")+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	count := filepath.Join(dir, "count")
	bin := filepath.Join(dir, "treeman")
	script := `#!/bin/sh
[ "$*" = "` + strings.Join(statusArgs, " ") + `" ] || exit 2
n=$(cat "` + count + `" 2>/dev/null || echo 0); n=$((n+1)); echo $n > "` + count + `"
total=$(wc -l < "` + lines + `")
[ $n -gt $total ] && n=$total
line=$(sed -n "${n}p" "` + lines + `")
[ "$line" = FAIL ] && exit 1
echo "$line"
`
	fdtest.WriteExecutable(t, bin, []byte(script))
	return bin
}

// waitStatus waits for a tick that leaves Status at total.
func waitStatus(t *testing.T, s *System, ticks <-chan struct{}, total uint32) {
	t.Helper()
	for st := s.Status(); st == nil || st.Total != total; st = s.Status() {
		waittest.For(t, ticks, fmt.Sprintf("a tick to leave the status at total %d, not %+v", total, st))
	}
}

const quietWindow = 100 * time.Millisecond

func TestStatusComesFromTheJSONStatusCommand(t *testing.T) {
	s := New(fakeTreemanBin(t, `{"total":3,"stable":1,"up":1,"down":0,"failed":1,"class":"failed"}`), socketAt(filepath.Join(sockdir.Dir(t), "absent.sock")))
	defer s.Stop()
	if s.Status() != nil {
		t.Fatal("a status before the first fetch")
	}
	ticks, _, err := s.Subscribe(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	waitStatus(t, s, ticks, 3)
	if got := s.Status(); got.Up != 1 || got.Failed != 1 {
		t.Errorf("status = %+v, want one up and one failed", got)
	}
}

// Without the binary the service idles: no status, no ticks, and no
// re-spawning.
func TestAMissingTreemanIdles(t *testing.T) {
	s := New(filepath.Join(t.TempDir(), "missing-treeman"), envOf(nil))
	if _, outcome := s.fetch(context.Background()); outcome != fetchUnavailable {
		t.Errorf("missing binary outcome = %v, want unavailable", outcome)
	}
	if !New("true", envOf(nil)).refresh(context.Background()) {
		t.Error("an installed treeman reported unavailable")
	}
	if s.refresh(context.Background()) {
		t.Error("refresh with a missing binary: want the loop to stop")
	}
	if s.Status() != nil {
		t.Errorf("status = %+v, want none", s.Status())
	}
}

// A failed or unparsable run keeps the last status and publishes
// nothing.
func TestAFailedRunKeepsTheLastStatus(t *testing.T) {
	s := New(fakeTreemanBin(t, `{"total":2}`, "FAIL", "not json", `{"total":2}`), envOf(nil))
	ticks, stop := s.changes.Subscribe()
	defer stop()
	for range 4 {
		if !s.refresh(context.Background()) {
			t.Fatal("refresh stopped the loop")
		}
		if st := s.Status(); st == nil || st.Total != 2 {
			t.Fatalf("status = %+v, want the first status kept", st)
		}
	}
	<-ticks
	select {
	case <-ticks:
		t.Error("an unchanged status ticked again")
	default:
	}
}

// With the daemon down the service polls the CLI every retry.
func TestPollsWithoutTheDaemon(t *testing.T) {
	s := New(fakeTreemanBin(t, `{"total":1}`, `{"total":2}`), socketAt(filepath.Join(sockdir.Dir(t), "absent.sock")))
	s.retry = 20 * time.Millisecond
	defer s.Stop()
	ticks, _, err := s.Subscribe(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	waitStatus(t, s, ticks, 1)
	waitStatus(t, s, ticks, 2)
}

func TestDaemonEventsRefetch(t *testing.T) {
	dir := sockdir.Dir(t)
	sock := filepath.Join(dir, "treeman.sock")
	ln, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	event := make(chan struct{})
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer c.Close()
				buf := make([]byte, 256)
				if _, err := c.Read(buf); err != nil {
					return
				}
				<-event
				c.Write([]byte("{\"event\":{}}\n"))
				time.Sleep(2 * time.Second)
			}(conn)
		}
	}()

	s := New(fakeTreemanBin(t, `{"total":1}`, `{"total":5}`), socketAt(sock))
	s.retry = time.Hour
	defer s.Stop()
	ticks, _, err := s.Subscribe(context.Background())
	if err != nil {
		t.Fatalf("Subscribe: %v", err)
	}
	waitStatus(t, s, ticks, 1)
	close(event)
	waitStatus(t, s, ticks, 5)
}

// Every subscriber sees every change (one bar per output), and Stop
// returns and closes them all.
func TestEverySubscriberTicksAndStopClosesThem(t *testing.T) {
	s := New("true", socketAt(filepath.Join(sockdir.Dir(t), "absent.sock")))
	a, _, err := s.Subscribe(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	b, _, err := s.Subscribe(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	feed.Notify(&s.changes)
	waittest.For(t, a, "the first subscriber's tick")
	waittest.For(t, b, "the second subscriber's tick")
	done := make(chan struct{})
	go func() { s.Stop(); s.Stop(); close(done) }()
	waittest.For(t, done, "Stop to return")
	for _, ch := range []<-chan struct{}{a, b} {
		for range ch { // drains the pending tick, ends on close
		}
	}
}

// Stop returns once the loop has ended, its watch on the socket's
// directory closed and its running fetch killed, so nothing it does
// outlives the caller.
func TestStopReturnsOnceTheLoopHasEnded(t *testing.T) {
	dir := sockdir.Dir(t)
	started := filepath.Join(dir, "started")
	bin := filepath.Join(dir, "treeman")
	fdtest.WriteExecutable(t, bin, []byte("#!/bin/sh\n: > "+started+"\nexec sleep 60\n"))
	baseline := fdtest.Own(t)
	s := New(bin, socketAt(filepath.Join(dir, "absent.sock")))
	if _, _, err := s.Subscribe(context.Background()); err != nil {
		t.Fatal(err)
	}
	waittest.Until(t, func() bool { _, err := os.Stat(started); return err == nil }, "the loop's first fetch to start")
	s.Stop()
	fdtest.RequireNoneBeyond(t, baseline, "Stop")
}

func TestStopDoesNotWaitForAChildHoldingTheOutput(t *testing.T) {
	dir := sockdir.Dir(t)
	started := filepath.Join(dir, "started")
	bin := filepath.Join(dir, "treeman")
	fdtest.WriteExecutable(t, bin, []byte("#!/bin/sh\nsleep 30 &\n: > "+started+"\nexec sleep 60\n"))
	s := New(bin, socketAt(filepath.Join(dir, "absent.sock")))
	if _, _, err := s.Subscribe(context.Background()); err != nil {
		t.Fatal(err)
	}
	waittest.Until(t, func() bool { _, err := os.Stat(started); return err == nil }, "the loop's first fetch to start")
	begun := time.Now()
	s.Stop()
	if took := time.Since(begun); took > 10*outputDelay {
		t.Errorf("Stop took %v, waiting on the fetch's child", took)
	}
}

func TestActionArgs(t *testing.T) {
	for a, want := range map[Action]string{
		ActionPrepare:  "db prepare /w/x",
		ActionReset:    "db reset /w/x",
		ActionTeardown: "worktree delete /w/x --yes",
		ActionFinalize: "worktree setup /w/x",
	} {
		if got := strings.Join(a.Args("/w/x"), " "); got != want {
			t.Errorf("%v args = %q, want %q", a, got, want)
		}
	}
}

func TestRunActionReportsStderr(t *testing.T) {
	dir := sockdir.Dir(t)
	log := filepath.Join(dir, "args")
	bin := filepath.Join(dir, "treeman")
	script := "#!/bin/sh\necho \"$@\" > " + log + "\nif [ \"$2\" = reset ]; then echo 'no such worktree' >&2; exit 3; fi\n"
	fdtest.WriteExecutable(t, bin, []byte(script))
	s := New(bin, envOf(nil))
	if err := s.RunAction(context.Background(), ActionPrepare, "/w/x"); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(log); strings.TrimSpace(string(got)) != "db prepare /w/x" {
		t.Errorf("args = %q", got)
	}
	err := s.RunAction(context.Background(), ActionReset, "/w/x")
	if err == nil || err.Error() != "no such worktree" {
		t.Errorf("err = %v, want the stderr", err)
	}
	if err := New(filepath.Join(dir, "missing"), envOf(nil)).RunAction(context.Background(), ActionPrepare, "/w"); err == nil {
		t.Error("a missing binary: want an error")
	}
}

func TestFindWorktree(t *testing.T) {
	st := Status{Repos: []Repo{{Repo: "a", Worktrees: []Worktree{{Path: "/a/1"}}}, {Repo: "b", Worktrees: []Worktree{{Path: "/b/1", Branch: "x"}}}}}
	if r, wt, ok := st.FindWorktree("/b/1"); !ok || r.Repo != "b" || wt.Branch != "x" {
		t.Errorf("find = %v %v %v", r, wt, ok)
	}
	if _, _, ok := st.FindWorktree("/gone"); ok {
		t.Error("found a missing worktree")
	}
}

// decodeStatus reads the treeman 3 `status --json` payload in
// testdata/name.
func decodeStatus(t *testing.T, name string) Status {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	var st Status
	if err := json.Unmarshal(data, &st); err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	return st
}

// Payloads treeman 3 printed while worktrees were set up and torn
// down, and one built from its StatusWorktree type for the states that
// could not be caught live, decode into every state and bucket as
// treeman names them; names this client does not know are kept as sent
// and logged, never read as a known one.
func TestTreeman3StatusDecodes(t *testing.T) {
	type decoded struct {
		state  State
		bucket Bucket
	}
	logged := logtest.Capture(t)
	got := map[string]decoded{}
	var setUpAt time.Time
	for _, name := range []string{"status-setting-up.json", "status-tearing-down.json", "status-crafted.json"} {
		logged.Reset()
		st := decodeStatus(t, name)
		for _, wt := range st.Worktrees() {
			got[name+" "+filepath.Base(wt.Path)] = decoded{wt.State, wt.Bucket}
			if wt.Path == "/tmp/tmlys/.worktrees/tm-lys-c" {
				setUpAt = wt.StateChangedAt
			}
			if filepath.Base(wt.Path) == "detached" && (wt.Branch != "" || !wt.StateChangedAt.IsZero()) {
				t.Errorf("detached: branch %q changed at %v, want both null", wt.Branch, wt.StateChangedAt)
			}
		}
		wantLog := ""
		if name == "status-crafted.json" {
			wantLog = "treeman: unknown worktree state \"frobnicating\"\ntreeman: unknown worktree bucket \"sideways\"\n"
		}
		if logged.String() != wantLog {
			t.Errorf("%s logged %q, want %q", name, logged.String(), wantLog)
		}
	}
	want := map[string]decoded{
		"status-setting-up.json tm-lys-c":       {StateReady, BucketStable},
		"status-setting-up.json tm-lys-d":       {StateDormant, BucketStable},
		"status-setting-up.json tm-lys-e":       {StateReady, BucketStable},
		"status-setting-up.json tm-lys-f":       {StateQueued, BucketUp},
		"status-setting-up.json tm-lys-g":       {StatePreparing, BucketUp},
		"status-setting-up.json tm-lys-h":       {StatePreparing, BucketUp},
		"status-setting-up.json tm-lys-i":       {StateQueued, BucketUp},
		"status-setting-up.json tm-lys-j":       {StateQueued, BucketUp},
		"status-setting-up.json tm-lys-k":       {StateQueued, BucketUp},
		"status-tearing-down.json tm-lys-c":     {StateReady, BucketStable},
		"status-tearing-down.json tm-lys-d":     {StateDormant, BucketStable},
		"status-tearing-down.json tm-lys-e":     {StateReady, BucketStable},
		"status-tearing-down.json tm-lys-f":     {StateTeardown, BucketDown},
		"status-tearing-down.json tm-lys-g":     {StateReady, BucketStable},
		"status-tearing-down.json tm-lys-h":     {StateReady, BucketStable},
		"status-tearing-down.json tm-lys-i":     {StateTeardown, BucketDown},
		"status-tearing-down.json tm-lys-j":     {StateTeardown, BucketDown},
		"status-tearing-down.json tm-lys-k":     {StateTeardown, BucketDown},
		"status-crafted.json tm-lys-error":      {StateError, BucketFailed},
		"status-crafted.json tm-lys-deferred":   {StateDeferred, BucketStable},
		"status-crafted.json tm-lys-leaving":    {StateQueued, BucketDown},
		"status-crafted.json detached":          {StateReady, BucketStable},
		"status-crafted.json tm-lys-new-state":  {"frobnicating", BucketUp},
		"status-crafted.json tm-lys-new-bucket": {StateReady, "sideways"},
	}
	if !maps.Equal(got, want) {
		t.Errorf("decoded %v\nwant    %v", got, want)
	}
	for _, s := range States {
		if !s.Known() {
			t.Errorf("state %q is not known", s)
		}
	}
	for _, b := range Buckets {
		if !b.Known() {
			t.Errorf("bucket %q is not known", b)
		}
	}
	for _, unknown := range []decoded{{"frobnicating", "sideways"}, {"", ""}} {
		if unknown.state.Known() || unknown.bucket.Known() {
			t.Errorf("%+v reads as known", unknown)
		}
	}
	if want := time.Date(2026, 12, 17, 18, 4, 42, 43e6, time.UTC); !setUpAt.Equal(want) {
		t.Errorf("state_changed_at = %v, want %v", setUpAt, want)
	}
}

// A name that is not a JSON string fails the decode with what it was.
func TestANonStringStateFailsTheDecode(t *testing.T) {
	var wt Worktree
	err := json.Unmarshal([]byte(`{"state":7}`), &wt)
	if err == nil || !strings.Contains(err.Error(), "treeman worktree state 7") {
		t.Errorf("err = %v, want the state named", err)
	}
}

// A daemon coming up is noticed at once, with no waiting for the next
// periodic look, and other files appearing beside its socket spawn
// nothing.
func TestTheDaemonSocketAppearingIsSeenAtOnce(t *testing.T) {
	dir := sockdir.Dir(t)
	socket := filepath.Join(dir, "treeman.sock")
	s := New(fakeTreemanBin(t, `{"total":1}`, `{"total":2}`), socketAt(socket))
	s.retry = time.Hour
	defer s.Stop()
	ticks, _, err := s.Subscribe(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	waitStatus(t, s, ticks, 1)
	if err := os.WriteFile(filepath.Join(dir, "unrelated"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	select {
	case <-ticks:
		t.Fatalf("a file beside the socket made a fetch: %+v", s.Status())
	case <-time.After(quietWindow):
	}
	listener, err := net.Listen("unix", socket)
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	waitStatus(t, s, ticks, 2)
}

// Preparing a failed worktree runs its setup again first: the daemon
// refuses to prepare one whose setup has not succeeded since it failed.
// Every other bucket prepares.
func TestLostEventsLookForTheDaemonSocket(t *testing.T) {
	s := &System{socket: filepath.Join(t.TempDir(), "treeman.sock"), retry: time.Hour}
	await := func(errs <-chan error) (chan bool, context.CancelFunc) {
		ctx, cancel := context.WithCancel(t.Context())
		found := make(chan bool, 1)
		go func() { found <- s.awaitDaemon(ctx, nil, errs) }()
		return found, cancel
	}
	errs := make(chan error)
	found, cancel := await(errs)
	errs <- fmt.Errorf("queue: %w", fsd.ErrOverflow)
	errs <- errors.New("watch broke")
	if err := os.WriteFile(s.socket, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	errs <- errors.New("watch broke")
	cancel()
	if waittest.For(t, found, "the wait to end with its context") {
		t.Fatal("lost events without the socket, or a watch error, ended the wait as found")
	}
	found, cancel = await(errs)
	defer cancel()
	errs <- fmt.Errorf("queue: %w", fsd.ErrOverflow)
	if !waittest.For(t, found, "the socket found after lost events") {
		t.Error("lost events with the socket there did not find the daemon")
	}
}

func TestPreparingAFailedWorktreeFinalizesIt(t *testing.T) {
	for bucket, want := range map[Bucket]Action{
		BucketFailed: ActionFinalize,
		BucketStable: ActionPrepare,
		BucketUp:     ActionPrepare,
		BucketDown:   ActionPrepare,
		"sideways":   ActionPrepare,
		"":           ActionPrepare,
	} {
		if got := (Worktree{Bucket: bucket}).PrepareAction(); got != want {
			t.Errorf("bucket %q prepares with %v, want %v", bucket, got, want)
		}
	}
}
