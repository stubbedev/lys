package sharepickeripc

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/portaldialogs"
	"github.com/stubbedev/lys/lib/shellbus"
	"github.com/stubbedev/lys/lib/shellbus/shellbustest"
)

var errOverlay = errors.New("another capture is in progress")

type fakeHost struct {
	reply   string
	pickErr error
	picked  chan<- pick
}

type pick struct {
	caller  portaldialogs.Caller
	request Request
}

func (f fakeHost) Pick(c portaldialogs.Caller, r Request) string {
	if f.picked != nil {
		f.picked <- pick{c, r}
	}
	return f.reply + "|" + c.Handle + "|" + r.WindowList + "|" + boolStr(r.AllowToken) + boolStr(r.Multiple) + "|" + strconv.Itoa(int(r.Sources))
}

func (fakeHost) Dismiss(string) {}

func (f fakeHost) PickWindow(c portaldialogs.Caller, r WindowRequest) (string, error) {
	if f.pickErr != nil {
		return "", f.pickErr
	}
	ids := make([]string, len(r.Windows))
	for i, w := range r.Windows {
		ids[i] = fmt.Sprintf("%s@%s:%d,%d,%d,%d", w.ID, w.Output, w.X, w.Y, w.Width, w.Height)
	}
	return f.reply + "|" + c.Handle + "|" + strings.Join(ids, ";") + "|" + r.Screen, nil
}

func boolStr(b bool) string {
	if b {
		return "t"
	}
	return "f"
}

func TestDaemonOverTheBus(t *testing.T) {
	bus := dbustest.Start(t)
	server := bus.Conn(t)
	client := bus.Conn(t)
	shellbustest.Serve(t, server, NewDaemon(fakeHost{reply: "/screen:DP-1"}).Export)
	got, err := NewClient(client).Pick(context.Background(), portaldialogs.Caller{Handle: "/r/1"}, Request{WindowList: "1[HC>]a[HT>]b[HE>]", Sources: SourceWindows, AllowToken: true})
	if err != nil || got != "/screen:DP-1|/r/1|1[HC>]a[HT>]b[HE>]|tf|2" {
		t.Fatalf("Pick = %q %v", got, err)
	}
	// A request offering nothing to pick is refused, not shown empty.
	if got, err := NewClient(client).Pick(context.Background(), portaldialogs.Caller{Handle: "/r/2"}, Request{}); err == nil {
		t.Fatalf("Pick with no sources = %q", got)
	}
	windows := WindowRequest{Windows: []Window{{ID: "lys-wm-7", Output: "DP-1", X: 1, Y: 2, Width: 3, Height: 4}, {ID: "lys-wm-3", Output: "DP-2", X: -5, Width: 6, Height: 7}}, Screen: "DP-2"}
	got, err = NewClient(client).PickWindow(context.Background(), portaldialogs.Caller{Handle: "/r/3"}, windows)
	if want := "/screen:DP-1|/r/3|lys-wm-7@DP-1:1,2,3,4;lys-wm-3@DP-2:-5,0,6,7|DP-2"; err != nil || got != want {
		t.Fatalf("PickWindow = %q %v, want %q", got, err, want)
	}
	if got, err := NewClient(client).PickWindow(context.Background(), portaldialogs.Caller{Handle: "/r/4"}, WindowRequest{Screen: "DP-1"}); err == nil {
		t.Fatalf("PickWindow with no windows = %q", got)
	}
	busy := bus.Conn(t)
	if err := busy.Export(NewDaemon(fakeHost{pickErr: errOverlay}), Address.Path, Interface); err != nil {
		t.Fatal(err)
	}
	if got, err := (&Client{remote: dbusx.NewRemote(client, dbusx.Address{Name: busy.Names()[0], Path: Address.Path, Interface: Interface})}).PickWindow(context.Background(), portaldialogs.Caller{Handle: "/r/5"}, windows); err == nil || !strings.Contains(err.Error(), errOverlay.Error()) {
		t.Fatalf("PickWindow on a busy overlay = %q %v, want a D-Bus error naming why", got, err)
	}
}

func TestPreviewShowsEverySourceAndRepliesNoSelection(t *testing.T) {
	bus := dbustest.Start(t)
	server := bus.Conn(t)
	client := bus.Conn(t)
	picked := make(chan pick, 1)
	shellbustest.Serve(t, server, NewDaemon(fakeHost{reply: "/screen:DP-1", picked: picked}).Export)
	reply := client.Object(Address.Name, Address.Path).Call(Interface+".Preview", 0)
	if reply.Err != nil || len(reply.Body) != 0 {
		t.Fatalf("Preview replied %v %v, want nothing", reply.Body, reply.Err)
	}
	got := <-picked
	if want := (pick{portaldialogs.Caller{Handle: previewHandle}, Request{Sources: AllSources}}); got != want {
		t.Errorf("Preview showed %+v, want %+v: every source, no restore token, one pick", got, want)
	}
	if err := NewClient(client).Preview(context.Background()); err != nil {
		t.Errorf("Client.Preview = %v", err)
	}
	<-picked
	if _, err := server.ReleaseName(shellbus.Name); err != nil {
		t.Fatal(err)
	}
	if err := NewClient(client).Preview(context.Background()); err == nil {
		t.Error("Preview with no shell on the bus succeeded")
	}
}
