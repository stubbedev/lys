package energy

import (
	"fmt"
	"maps"
	"slices"
	"time"
)

const PanelPoll = 250 * time.Millisecond

type SelfRefresh uint8

const (
	SelfRefreshUnsupported SelfRefresh = iota + 1
	SelfRefreshOff
	SelfRefreshPSR1
	SelfRefreshPSR2
	SelfRefreshPanelReplay
	SelfRefreshPanelReplaySU
)

func (s SelfRefresh) String() string {
	switch s {
	case SelfRefreshUnsupported:
		return "unsupported"
	case SelfRefreshOff:
		return "off"
	case SelfRefreshPSR1:
		return "psr1"
	case SelfRefreshPSR2:
		return "psr2"
	case SelfRefreshPanelReplay:
		return "panel-replay"
	case SelfRefreshPanelReplaySU:
		return "panel-replay-su"
	}
	return fmt.Sprintf("SelfRefresh(%d)", uint8(s))
}

func (s SelfRefresh) MarshalText() ([]byte, error) {
	if _, err := ParseSelfRefresh(s.String()); err != nil {
		return nil, err
	}
	return []byte(s.String()), nil
}

func ParseSelfRefresh(wire string) (SelfRefresh, error) {
	for s := SelfRefreshUnsupported; s <= SelfRefreshPanelReplaySU; s++ {
		if s.String() == wire {
			return s, nil
		}
	}
	return 0, fmt.Errorf("panel self refresh %q: want unsupported, off, psr1, psr2, panel-replay or panel-replay-su", wire)
}

type PanelState struct {
	Device     string
	Mode       SelfRefresh
	Refreshing bool
}

type Panel struct {
	Device    string
	Mode      SelfRefresh
	Readings  uint32
	Residency float64
}

type panelTotal struct {
	mode                SelfRefresh
	readings, refreshed uint32
}

type panelTotals map[string]*panelTotal

func (t panelTotals) add(readings []PanelState) {
	for _, p := range readings {
		total, ok := t[p.Device]
		if !ok {
			total = &panelTotal{}
			t[p.Device] = total
		}
		total.mode = p.Mode
		total.readings++
		if p.Refreshing {
			total.refreshed++
		}
	}
}

func (t panelTotals) remove(readings []PanelState) {
	for _, p := range readings {
		total := t[p.Device]
		total.readings--
		if p.Refreshing {
			total.refreshed--
		}
		if total.readings == 0 {
			delete(t, p.Device)
		}
	}
}

func (t panelTotals) report() []Panel {
	var out []Panel
	for _, device := range slices.Sorted(maps.Keys(t)) {
		total := t[device]
		out = append(out, Panel{Device: device, Mode: total.mode, Readings: total.readings, Residency: float64(total.refreshed) / float64(total.readings)})
	}
	return out
}
