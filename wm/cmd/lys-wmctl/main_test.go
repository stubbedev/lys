package main

import (
	"bufio"
	"bytes"
	"errors"
	"image"
	"io"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/stubbedev/lys/lib/wmipc"
	"github.com/stubbedev/lys/wm/internal/ipc"
	"github.com/stubbedev/lys/wm/internal/loop"
	"github.com/stubbedev/lys/wm/internal/testenv"
	"github.com/stubbedev/lys/wm/internal/wm"
)

const answer = `{"version":2}`

type recorder struct {
	path  string
	mu    sync.Mutex
	lines []string
}

func (r *recorder) sent() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Clone(r.lines)
}

func answering(t *testing.T, line string) *recorder {
	t.Helper()
	r := &recorder{path: filepath.Join(testenv.SocketDir(t), "answering.sock")}
	ln, err := net.Listen("unix", r.path)
	if err != nil {
		t.Fatal(err)
	}
	served := make(chan struct{})
	go func() {
		defer close(served)
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			request, err := bufio.NewReader(conn).ReadString('\n')
			if err == nil {
				r.mu.Lock()
				r.lines = append(r.lines, strings.TrimSpace(request))
				r.mu.Unlock()
				_, _ = io.WriteString(conn, line+"\n")
			}
			_ = conn.Close()
		}
	}()
	t.Cleanup(func() {
		if err := ln.Close(); err != nil {
			t.Error(err)
		}
		<-served
	})
	return r
}

func noenv(string) string { return "" }

func ctl(t *testing.T, path string, args ...string) (string, error) {
	t.Helper()
	var out bytes.Buffer
	err := run(t.Context(), append([]string{"--socket", path}, args...), noenv, output{results: &out, warnings: io.Discard})
	return out.String(), err
}

func TestACommandSendsItsRequest(t *testing.T) {
	binary := filepath.Join(t.TempDir(), "lys-wm")
	if err := os.WriteFile(binary, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	for args, want := range map[string]string{
		"dispatch movetoworkspace 3": `{"request":"dispatch","params":{"actions":["movetoworkspace 3"]}}`,
		"dispatch exec foot -e htop": `{"request":"dispatch","params":{"actions":["exec foot -e htop"]}}`,
		"dispatch switchlayout 1":    `{"request":"dispatch","params":{"actions":["switchlayout 1"]}}`,
		`batch submap\x20a kill`:     `{"request":"dispatch","params":{"actions":["submap a","kill"]}}`,
		"reload":                     `{"request":"dispatch","params":{"actions":["reload"]}}`,
		"watch":                      `{"request":"watch"}`,
		"watch --snapshot":           `{"request":"watch","params":{"snapshot":true}}`,
		"icon 7 64":                  `{"request":"icon","params":{"window":7,"size":64}}`,
		`set_workspace_layout {"workspace":2,"output":"DP-1","floating":[{"window":3,"rect":{"x":1,"y":2,"width":30,"height":40}}]}`: `{"request":"set_workspace_layout","params":{"workspace":2,"output":"DP-1","floating":[{"window":3,"rect":{"x":1,"y":2,"width":30,"height":40}}]}}`,
		"upgrade " + binary:                                   `{"request":"upgrade","params":{"binary":"` + binary + `"}}`,
		"upgrade --notice " + binary:                          `{"request":"upgrade","params":{"binary":"` + binary + `","notice":true}}`,
		"output create 1920x1080":                             `{"request":"create_output","params":{"mode":{"width":1920,"height":1080,"refresh_mhz":60000}}}`,
		"output create --name tablet --scale 2 2560x1600@120": `{"request":"create_output","params":{"name":"tablet","mode":{"width":2560,"height":1600,"refresh_mhz":120000},"scale":2}}`,
		"output remove VIRT-1":                                `{"request":"remove_output","params":{"name":"VIRT-1"}}`,
	} {
		wm := answering(t, answer)
		_, _ = ctl(t, wm.path, splitArgs(args)...)
		if got := wm.sent(); len(got) == 0 || got[0] != want {
			t.Errorf("%q sent %q, want %s first", args, got, want)
		}
	}
	for kind := range plainCommands {
		if kind == "reload" {
			continue
		}
		wm := answering(t, answer)
		_, _ = ctl(t, wm.path, string(kind))
		if got, want := wm.sent(), []string{`{"request":"` + string(kind) + `"}`}; !slices.Equal(got, want) {
			t.Errorf("%s sent %q, want %q", kind, got, want)
		}
	}
}

func TestBadArgumentsAreAUsageError(t *testing.T) {
	for _, args := range []string{
		"", "dispatch", "windows 2", "submap resize", "layout 1", "keyboard_layouts 1", "reload now", "teleport", "activewindow", "capture",
		"icon", "icon 7", "icon 0 64", "icon 7 0", "icon x 64", "icon 7 64 1", "batch", "watch --all", "pick_window 3", "binary /run/lys-wm",
		"set_workspace_layout", `set_workspace_layout {"window":1}`, "set_workspace_layout {} {}", "workspace_layouts 1",
		"upgrade", "upgrade --notice", "upgrade --quietly /bin/sh", "upgrade /bin/sh /bin/sh",
		"output", "output list", "output create", "output create 1920", "output create 1920x1080@0", "output create --scale 0 800x600", "output create --scale -1 800x600",
		"output create 800x600 600x800", "output create --frobnicate 800x600", "output remove", "output remove VIRT-1 VIRT-2",
	} {
		if _, err := parseArgs(strings.Fields(args)); !errors.Is(err, errUsage) {
			t.Errorf("%q: %v", args, err)
		}
	}
}

func TestEveryCommandIsInTheUsage(t *testing.T) {
	for kind := range plainCommands {
		if !strings.Contains(usage, "\n  "+string(kind)+" ") {
			t.Errorf("the usage does not name %s", kind)
		}
	}
}

func TestAnotherProtocolVersionIsNamedBesideThisOne(t *testing.T) {
	wm := answering(t, `{"version":1,"error":"ipc: bad request: unknown request \"active_window\""}`)
	_, err := ctl(t, wm.path, "active_window")
	if err == nil || !strings.Contains(err.Error(), "speaks IPC version 1, this program version 2") || exitCode(err) != exitOtherVersion {
		t.Fatalf("an lys-wm of version 1: %v", err)
	}
}

type handler struct {
	dispatched []wm.Action
	created    []ipc.OutputSpec
	removed    []string
}

func (h *handler) Snapshot() ipc.Snapshot {
	return ipc.Snapshot{Windows: []wmipc.WindowDetails{{ID: 3, AppID: "foot", Focused: true}}, Submap: "resize", Binds: []wmipc.BindDetails{{Chord: "SUPER", Action: "exec launcher", Description: "Open the launcher", Flags: []string{"release"}}}, ConfigProblems: wmipc.ConfigProblems{Messages: []string{"c.yaml:3: colour: unknown key"}}}
}

func (h *handler) PrepareDispatch(wm.Action) func() error { return nil }

func (h *handler) WorkspaceLayouts() []wm.WorkspaceLayout {
	return []wm.WorkspaceLayout{{Workspace: 1, Output: "DP-1", Tiled: &wm.Group{Layout: wm.SplitH, Children: []wm.Child{{Node: wm.Window{ID: 3}, Ratio: 1}}}}}
}

func (h *handler) DispatchPrepared(a wm.Action, _ func() error) error { return h.Dispatch(a) }

func (h *handler) Dispatch(a wm.Action) error {
	h.dispatched = append(h.dispatched, a)
	return nil
}

func (h *handler) Icon(wm.WindowID, int) (*image.RGBA, int, error) {
	return nil, 0, errors.New("no icons")
}

func (h *handler) CreateOutput(spec ipc.OutputSpec) (wmipc.CreatedOutput, error) {
	h.created = append(h.created, spec)
	return wmipc.CreatedOutput{Name: "VIRT-1"}, nil
}

func (h *handler) RemoveOutput(name string) error {
	h.removed = append(h.removed, name)
	return nil
}

func serving(t *testing.T, h *handler, prepare func(*ipc.Server)) (string, *loop.Loop) {
	t.Helper()
	l, err := loop.New()
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(testenv.SocketDir(t), "lys-wm", "wayland-1.sock")
	s, err := ipc.Listen(l, path, h, func(err error) { t.Error(err) })
	if err != nil {
		t.Fatal(err)
	}
	prepare(s)
	done := make(chan error, 1)
	go func() { done <- l.Run() }()
	t.Cleanup(func() {
		if err := l.Post(func() error {
			l.Stop()
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		if err := errors.Join(<-done, s.Close(), l.Close()); err != nil {
			t.Error(err)
		}
	})
	return path, l
}

func TestRunAgainstASocket(t *testing.T) {
	h := &handler{}
	path, l := serving(t, h, func(*ipc.Server) {})
	getenv := func(k string) string {
		if k == wmipc.SocketEnv {
			return path
		}
		return ""
	}
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		args []string
		want []string
	}{
		{[]string{"active_window"}, []string{"{\n  \"id\": 3,\n  \"app_id\": \"foot\",", `"unresponsive": false`}},
		{[]string{"submap"}, []string{"\"resize\"\n"}},
		{[]string{"binds"}, []string{`"description": "Open the launcher"`, `"release"`}},
		{[]string{"workspace_layouts"}, []string{`"layout": "h"`, `"window": 3`}},
		{[]string{"binary"}, []string{strconv.Quote(self) + "\n"}},
	} {
		var out bytes.Buffer
		if err := run(t.Context(), c.args, getenv, output{results: &out, warnings: io.Discard}); err != nil {
			t.Fatal(err)
		}
		for _, want := range c.want {
			if !strings.Contains(out.String(), want) {
				t.Errorf("%v printed %q, want %q in it", c.args, out.String(), want)
			}
		}
	}
	if out, err := ctl(t, path, "set_workspace_layout", `{"workspace":1,"output":"DP-1","tiled":{"layout":"v","children":[{"ratio":1,"window":3}]}}`); err != nil || out != "" {
		t.Fatalf("set_workspace_layout: %q, %v", out, err)
	}
	var out, warnings bytes.Buffer
	if err := run(t.Context(), []string{"--socket", path, "reload"}, noenv, output{results: &out, warnings: &warnings}); err != nil || out.Len() != 0 {
		t.Fatalf("reload: %q, %v", out.String(), err)
	}
	if want := "lys-wmctl: warning: c.yaml:3: colour: unknown key\n"; warnings.String() != want {
		t.Fatalf("reload warned %q, want %q", warnings.String(), want)
	}
	if err := l.Post(func() error {
		if len(h.dispatched) != 2 || h.dispatched[1] != (wm.ReloadAction{}) {
			t.Errorf("dispatched %v", h.dispatched)
		}
		if set, ok := h.dispatched[0].(wm.SetWorkspaceLayoutAction); !ok || set.Layout.Workspace != 1 || set.Layout.Tiled.Layout != wm.SplitV {
			t.Errorf("dispatched %v", h.dispatched)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := ctl(t, filepath.Join(testenv.SocketDir(t), "none.sock"), "windows"); err == nil {
		t.Fatal("a missing socket succeeded")
	}
}

func TestNoRunningCompositorHasItsOwnExitStatus(t *testing.T) {
	missing := filepath.Join(testenv.SocketDir(t), "no-such.sock")
	_, err := ctl(t, missing, "reload")
	if code := exitCode(err); code != exitNotRunning {
		t.Fatalf("a socket that is not there: %v, status %d", err, code)
	}
	err = run(t.Context(), []string{"reload"}, noenv, output{results: io.Discard, warnings: io.Discard})
	if code := exitCode(err); code != exitNotRunning {
		t.Fatalf("no socket to find: %v, status %d", err, code)
	}
	stale := filepath.Join(testenv.SocketDir(t), "stale.sock")
	l, err := net.Listen("unix", stale)
	if err != nil {
		t.Fatal(err)
	}
	ul, ok := l.(*net.UnixListener)
	if !ok {
		t.Fatalf("listener is a %T", l)
	}
	ul.SetUnlinkOnClose(false)
	if err := l.Close(); err != nil {
		t.Fatal(err)
	}
	_, err = ctl(t, stale, "reload")
	if code := exitCode(err); code != exitNotRunning {
		t.Fatalf("a stale socket: %v, status %d", err, code)
	}
}

func TestAnyOtherFailureIsNotReportedAsNotRunning(t *testing.T) {
	if code := exitCode(errors.New("the compositor refused the action")); code != exitFailed {
		t.Fatalf("status %d", code)
	}
	_, err := parseArgs([]string{"teleport"})
	if code := exitCode(err); code != exitFailed {
		t.Fatalf("a usage error: status %d", code)
	}
}

func TestOutputCreateAndRemove(t *testing.T) {
	h := &handler{}
	path, l := serving(t, h, func(*ipc.Server) {})
	if out, err := ctl(t, path, "output", "create", "800x600@30"); err != nil || out != "{\n  \"name\": \"VIRT-1\"\n}\n" {
		t.Fatalf("output create printed %q, %v", out, err)
	}
	if out, err := ctl(t, path, "output", "remove", "VIRT-1"); err != nil || out != "" {
		t.Fatalf("output remove printed %q, %v", out, err)
	}
	if err := l.Post(func() error {
		want := ipc.OutputSpec{Size: image.Pt(800, 600), RefreshMHz: 30000}
		if len(h.created) != 1 || h.created[0] != want || len(h.removed) != 1 || h.removed[0] != "VIRT-1" {
			t.Errorf("created %+v, removed %v", h.created, h.removed)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

func (h *handler) Capture(func(wmipc.CaptureEvent)) (ipc.CaptureSession, error) {
	return nil, errors.New("lys-wmctl starts no input capture")
}

func (h *handler) PickWindow(func(*wm.WindowID, error)) (func(), error) {
	return nil, errors.New("lys-wmctl picks no window")
}

func splitArgs(args string) []string {
	fields := strings.Fields(args)
	for i, f := range fields {
		fields[i] = strings.ReplaceAll(f, `\x20`, " ")
	}
	return fields
}

func TestARefusedUpgradeHasItsOwnExitStatus(t *testing.T) {
	outcomes := map[string]struct {
		result wmipc.UpgradeResult
		err    error
	}{
		"refused": {result: wmipc.UpgradeResult{Refused: "refused, nothing changed: the session is locked"}},
		"done":    {result: wmipc.UpgradeResult{PID: 7, Binary: "done"}},
		"failed":  {err: errors.New("the new lys-wm did not take over")},
	}
	dir := t.TempDir()
	for name := range outcomes {
		if err := os.WriteFile(filepath.Join(dir, name), nil, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	path, _ := serving(t, &handler{}, func(s *ipc.Server) {
		s.OnUpgrade(func(params wmipc.UpgradeParams, _ *os.File, done func(wmipc.UpgradeResult, error)) {
			o := outcomes[filepath.Base(params.Binary)]
			done(o.result, o.err)
		})
	})
	upgrade := func(binary string) (int, error) {
		_, err := ctl(t, path, "upgrade", filepath.Join(dir, binary))
		if err == nil {
			return 0, nil
		}
		return exitCode(err), err
	}
	if code, err := upgrade("refused"); code != exitUpgradeRefused || !strings.Contains(err.Error(), "the session is locked") {
		t.Errorf("a refused upgrade: status %d, %v", code, err)
	}
	if code, err := upgrade("done"); code != 0 {
		t.Errorf("an upgrade that took over: status %d, %v", code, err)
	}
	if code, err := upgrade("failed"); code != exitFailed || !strings.Contains(err.Error(), "did not take over") {
		t.Errorf("a failed upgrade: status %d, %v", code, err)
	}
}
