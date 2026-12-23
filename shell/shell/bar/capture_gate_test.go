package bar

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/swaytest"
	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/portaldialogs"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/shell/internal/apptest"
	"github.com/stubbedev/lys/shell/service/screenshotipc"
	"github.com/stubbedev/lys/ui/app"
)

// The shell's real wiring over the bus, with real captures on a private
// compositor: the overlays startCapture builds share one gate, so during a
// region selection a color pick and an instant capture are refused, and
// Dismiss closes the overlay of the handle it names. Once the sessions ended
// every kind of request works again.
func TestHeadlessCaptureServicesAdmitOneOverlaySession(t *testing.T) {
	swaytest.Start(t)
	bus := dbustest.Session(t)
	sess, err := app.Connect()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(sess.Close)
	application := app.NewApplication(sess)
	cfg := config.Defaults()
	cfg.Screenshot.OutputDirectory = t.TempDir()
	cfg.Screenshot.CopyToClipboard = false
	cfg.Screenshot.Notify = false
	ctx := styledContext(t, cfg)
	svc := startCapture(testShellUI(application, sess.Outputs, cfg, ctx), nil, nil)
	defer svc.close()
	runLoop(t, application)
	open := func() bool {
		return svc.host.Gate.Open()
	}
	awaitOpen := func(want bool) {
		t.Helper()
		waittest.Until(t, func() bool { return open() == want }, fmt.Sprintf("an overlay session open to become %v", want))
	}
	call, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	client := screenshotipc.NewClient(bus.Conn(t))
	mine := portaldialogs.Caller{Handle: "/r/mine"}
	other := portaldialogs.Caller{Handle: "/r/other"}
	region := screenshotipc.Shot{Mode: config.ScreenshotRegion}
	output := screenshotipc.Shot{Mode: config.ScreenshotOutput, Target: sess.Outputs()[0].Name}

	selection := make(chan error, 1)
	go func() {
		_, err := client.Capture(call, mine, region)
		selection <- err
	}()
	awaitOpen(true)
	if color, err := client.PickColor(call, other); !errors.Is(err, dbusx.ErrBusy) {
		t.Fatalf("a pick during a selection = %v %v, want ErrBusy", color, err)
	}
	if path, err := client.Capture(call, other, region); !errors.Is(err, dbusx.ErrBusy) || path != "" {
		t.Fatalf("a second region = %q %v, want ErrBusy", path, err)
	}
	if path, err := client.Capture(call, other, output); !errors.Is(err, dbusx.ErrBusy) || path != "" {
		t.Fatalf("an output capture during a selection = %q %v, want ErrBusy", path, err)
	}
	if err := client.Dismiss(call, other.Handle); err != nil {
		t.Fatal(err)
	}
	apptest.Never(t, "a refused request's Dismiss ended the selection", selection)
	if err := client.Dismiss(call, mine.Handle); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-selection:
		if !errors.Is(err, dbusx.ErrCancelled) {
			t.Fatalf("the dismissed selection ended with %v, want ErrCancelled", err)
		}
	case <-call.Done():
		t.Fatal("Dismiss left the selection open")
	}

	awaitOpen(false)
	pick := make(chan error, 1)
	go func() {
		_, err := client.PickColor(call, mine)
		pick <- err
	}()
	awaitOpen(true)
	if path, err := client.Capture(call, other, region); !errors.Is(err, dbusx.ErrBusy) || path != "" {
		t.Fatalf("a region during a pick = %q %v, want ErrBusy", path, err)
	}
	if err := client.Dismiss(call, mine.Handle); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-pick:
		if !errors.Is(err, dbusx.ErrCancelled) {
			t.Fatalf("the dismissed pick ended with %v, want ErrCancelled", err)
		}
	case <-call.Done():
		t.Fatal("Dismiss left the pick open")
	}
	path, err := client.Capture(call, portaldialogs.Caller{}, output)
	if err != nil || path == "" {
		t.Fatalf("an output capture after the sessions = %q %v", path, err)
	}
}
