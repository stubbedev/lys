package daemon

import (
	"os"
	"strconv"
	"testing"
	"time"

	"github.com/stubbedev/lys/power/charge"
	"github.com/stubbedev/lys/power/internal/config"
)

func TestAFullChargeIsAskedAtTheDaemonsTime(t *testing.T) {
	then := time.Date(2026, time.March, 1, 12, 0, 0, 0, time.UTC)
	cfg := config.Config{RuntimeDir: t.TempDir()}
	c := newCharges(cfg, nil, nil, Host{Now: func() time.Time { return then }})
	if err := c.ChargeFull(t.Context(), charge.Caller{UID: 0}); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(cfg.FullNowPath())
	if err != nil || string(raw) != strconv.FormatInt(then.Unix(), 10) {
		t.Errorf("the request reads %q, %v; want the daemon's time %d", raw, err, then.Unix())
	}
}
