package bar

import (
	"errors"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/lib/xdg"
	"github.com/stubbedev/lys/shell/internal/notifytest"
	"github.com/stubbedev/lys/shell/service/notifications"
)

func TestNotificationServiceRunsOnlyWhenEnabled(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv(xdg.StateHomeEnv, t.TempDir())
	t.Setenv(xdg.DataHomeEnv, t.TempDir())
	cfg := config.Defaults().Notification
	cfg.Enabled = false
	if svc := startNotifications(cfg, testWall(t)); svc != nil {
		t.Fatal("a disabled [modules.notification] started the service (it would own the bus name)")
	}
	applyNotificationConfig(nil, cfg) // a reload with the service off is a no-op

	cfg.Enabled = true
	cfg.Blocklist = []string{"noisy*"}
	svc := startNotifications(cfg, testWall(t))
	if svc == nil {
		t.Fatal("an enabled [modules.notification] has no service")
	}
	shutDownAtEnd(t, svc)
	svc.Receive(notifications.Request{AppName: "noisy-app", Summary: "spam"})
	if got := svc.Count(); got != 0 {
		t.Fatalf("count = %d; the startup blocklist did not apply", got)
	}

	// A reload replaces the blocklist.
	cfg.Blocklist = nil
	applyNotificationConfig(svc, cfg)
	svc.Receive(notifications.Request{AppName: "noisy-app", Summary: "now allowed"})
	if got := svc.Count(); got != 1 {
		t.Fatalf("count = %d after the blocklist was cleared, want 1", got)
	}
}

// TestNotificationHistorySurvivesARestart pins the store: a second
// service started over the same home reads the first one's history; a
// store that cannot open leaves the service running in memory.
func TestNotificationHistorySurvivesARestart(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv(xdg.StateHomeEnv, t.TempDir())
	t.Setenv(xdg.DataHomeEnv, t.TempDir())
	cfg := config.Defaults().Notification
	cfg.Enabled = true
	first := startNotifications(cfg, testWall(t))
	first.Receive(notifications.Request{AppName: "mail", Summary: "Kept", Body: "body"})
	if err := first.Shutdown(10 * time.Second); err != nil {
		t.Fatal(err)
	}
	again := startNotifications(cfg, testWall(t))
	shutDownAtEnd(t, again)
	if again.Count() != 1 || notifytest.History(t, again)[0].Summary != "Kept" {
		t.Fatalf("restarted history = %v, want the stored notification", notifytest.History(t, again))
	}

	svc := notifytest.NewService(t)
	attachNotificationStore(svc, func() (string, error) { return "", errors.New("no home") })
	svc.Receive(notifications.Request{AppName: "mail", Summary: "Memory only"})
	if svc.Count() != 1 {
		t.Error("a missing store stopped the history")
	}
}

func shutDownAtEnd(t *testing.T, svc *notifications.Service) {
	t.Cleanup(func() {
		if err := svc.Shutdown(10 * time.Second); err != nil {
			t.Error(err)
		}
	})
}
