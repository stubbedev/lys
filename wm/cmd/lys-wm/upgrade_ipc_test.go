package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/wmipc"
	"github.com/stubbedev/lys/lib/wmipc/wmclient"
	"github.com/stubbedev/lys/wm/internal/testclient"
)

func buildWithProtocol1(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	replaced := map[string]string{}
	for file, edit := range map[string][2]string{
		"../../../lib/wmipc/wmipc.go": {"const Version = 2\n", "const Version = 1\n"},
		"upgrade.go":                  {", IPCVersion: wmipc.Version}", "}"},
	} {
		source, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		text := strings.Replace(string(source), edit[0], edit[1], 1)
		if text == string(source) {
			t.Fatalf("%s has no %q to replace", file, edit[0])
		}
		path, err := filepath.Abs(file)
		if err != nil {
			t.Fatal(err)
		}
		replaced[path] = filepath.Join(dir, filepath.Base(file))
		if err := os.WriteFile(replaced[path], []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	overlay, err := json.Marshal(map[string]map[string]string{"Replace": replaced})
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "overlay.json")
	if err := os.WriteFile(path, overlay, 0o600); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "lys-wm-protocol1")
	goBuild(t, "-overlay", path, "-o", out, ".")
	return out
}

func TestAnUpgradeFromProtocol1AnswersInItAndEndsItsWatches(t *testing.T) {
	old, next := buildWithProtocol1(t), buildLysWM(t)
	s := startProcess(t, old, "")
	c := testclient.Connect(t, s.waylandSocket())
	w := c.Window("kept", testclient.Fill(0xff, 0, 0))
	c.DispatchUntil("the window on screen", w.Shown)
	c.Sync()

	_, err := s.client().Windows(t.Context())
	if other, ok := errors.AsType[*wmclient.VersionError](err); !ok || other.Server != 1 {
		t.Fatalf("a query to an lys-wm of protocol 1: %v", err)
	}
	watch, err := net.Dial("unix", s.socket)
	if err != nil {
		t.Fatal(err)
	}
	defer watch.Close()
	if _, err := io.WriteString(watch, `{"request":"watch"}`+"\n"); err != nil {
		t.Fatal(err)
	}
	events := bufio.NewReader(watch)
	if opened, err := events.ReadString('\n'); err != nil || opened != `{"version":1}`+"\n" {
		t.Fatalf("the watch opened with %q, %v", opened, err)
	}

	result, err := s.upgrade(next)
	if err != nil {
		t.Fatalf("upgrade: %v\n%s", err, s.log())
	}
	if result.Binary != next || result.Windows != 1 {
		t.Fatalf("upgrade result %+v", result)
	}
	windows := s.windows()
	if len(windows) != 1 || windows[0].Title != "kept" {
		t.Fatalf("windows after the upgrade: %+v", windows)
	}
	if _, err := io.Copy(io.Discard, events); err != nil {
		t.Fatalf("the watch of protocol 1 did not end: %v", err)
	}
	stream, err := s.client().Watch(t.Context(), wmipc.EventTitle)
	if err != nil {
		t.Fatal(err)
	}
	defer stream.Close()
	again, err := s.upgrade(buildCopy(t, next))
	if err != nil {
		t.Fatalf("upgrade within protocol %d: %v\n%s", wmipc.Version, err, s.log())
	}
	if again.Windows != 1 {
		t.Fatalf("upgrade result %+v", again)
	}
	if err := errors.Join(w.Toplevel.SetTitle("renamed"), c.Display.Roundtrip()); err != nil {
		t.Fatal(err)
	}
	if e, err := stream.Next(); err != nil || e != (wmipc.TitleEvent{Window: windows[0].ID, Title: "renamed"}) {
		t.Fatalf("the watch of protocol %d carried %+v, %v across the upgrade", wmipc.Version, e, err)
	}
}
