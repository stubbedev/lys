package supply

import (
	"context"
	"errors"
	"math"
	"time"

	"github.com/stubbedev/lys/lib/upower"
)

// readTimeout bounds one read of UPower.
const readTimeout = 5 * time.Second

// UPower is the machine's batteries as UPower last read them, rather
// than as the embedded controller has them this instant.
type UPower struct {
	Client *upower.Client
}

// DischargeMicrowatts is what the batteries draw in microwatts, while
// UPower reports both the machine on its battery and a battery
// discharging; false when it does not, and when UPower is not on the bus.
func (u UPower) DischargeMicrowatts() (uint64, bool, error) {
	ctx, cancel := context.WithTimeout(context.Background(), readTimeout)
	defer cancel()
	manager, err := u.Client.Manager(ctx)
	if errors.Is(err, upower.ErrUnavailable) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, err
	}
	if !manager.OnBattery {
		return 0, false, nil
	}
	devices, err := u.Client.Devices(ctx)
	if errors.Is(err, upower.ErrUnavailable) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, err
	}
	var watts float64
	discharging := false
	for _, d := range devices {
		if d.Type != upower.KindBattery || !d.PowerSupply || d.State != upower.StateDischarging {
			continue
		}
		discharging = true
		watts += math.Abs(d.EnergyRate)
	}
	if !discharging {
		return 0, false, nil
	}
	return uint64(math.Round(watts * 1e6)), true, nil
}
