// Package meter samples the counters energy attribution works from: each
// app cgroup's CPU time, each of its processes' CPU time, each thread's
// context switches, each DRM client's engine time, the RAPL energy
// counters, the battery's discharge power and each eDP panel's
// self-refresh state in the DRM debugfs.
package meter

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"strings"
	"time"

	"github.com/stubbedev/lys/lib/dirent"
	"github.com/stubbedev/lys/power/energy"
	"github.com/stubbedev/lys/power/internal/sysfs"
)

type Meter struct {
	Cgroup   string
	Proc     string
	Powercap string
	DRIDebug string
	// Battery is where the sample's battery source comes from; nil reads
	// none.
	Battery Battery
}

// Battery is the machine's discharge power, as the sample's battery
// source wants it: microwatts while the batteries discharge, and false
// when they do not.
type Battery interface {
	DischargeMicrowatts() (uint64, bool, error)
}

type Gaps struct {
	EnergyUnreadable    bool
	ProcessesUnreadable int
	PanelsUnreadable    bool
}

// sampler takes one sample. It keeps the buffers its files are read into
// and the strings that repeat from one process and thread to the next.
type sampler struct {
	files
	m      Meter
	path   []byte
	pids   []uint32
	tids   []uint32
	texts  texts
	seen   map[energy.DRMClient]bool
	groups []energy.Group
	gaps   Gaps
}

// texts holds one string of each text read, for a name a thousand threads
// share.
type texts map[string]string

func (t texts) of(raw []byte) string {
	if s, ok := t[string(raw)]; ok {
		return s
	}
	s := string(raw)
	t[s] = s
	return s
}

func (m Meter) Sample(now func() time.Time) (energy.Sample, Gaps, error) {
	s := sampler{files: newFiles(), m: m, texts: texts{}, seen: map[energy.DRMClient]bool{}}
	taken, err := s.sample()
	if err != nil {
		return energy.Sample{}, s.gaps, err
	}
	taken.At = now()
	return taken, s.gaps, nil
}

func (s *sampler) sample() (energy.Sample, error) {
	total, err := s.cgroups()
	if err != nil {
		return energy.Sample{}, err
	}
	taken := energy.Sample{TotalCPU: total, Groups: s.groups}
	counters, err := s.energy()
	switch {
	case errors.Is(err, fs.ErrPermission):
		s.gaps.EnergyUnreadable = true
	case err != nil:
		return energy.Sample{}, err
	default:
		taken.Energy = counters
	}
	if taken.Battery, err = s.m.battery(); err != nil {
		return energy.Sample{}, err
	}
	if taken.Panels, s.gaps.PanelsUnreadable, err = s.panels(s.m.DRIDebug); err != nil {
		return energy.Sample{}, err
	}
	return taken, nil
}

func (s *sampler) energy() ([]energy.Counter, error) {
	names, err := s.list(s.m.Powercap, isPowercapZone)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("listing %s: %w", s.m.Powercap, err)
	}
	var packages, platform []string
	for _, name := range names {
		zone, err := sysfs.ReadTrim(filepath.Join(s.m.Powercap, name, "name"))
		if err != nil {
			return nil, err
		}
		switch {
		case zone == "psys":
			platform = append(platform, name)
		case strings.HasPrefix(zone, "package"):
			packages = append(packages, name)
		}
	}
	zones := packages
	if len(platform) > 0 {
		zones = platform
	}
	counters := make([]energy.Counter, 0, len(zones))
	for _, zone := range zones {
		dir := filepath.Join(s.m.Powercap, zone)
		uj, err := sysfs.ReadUint(filepath.Join(dir, "energy_uj"))
		if err != nil {
			return nil, err
		}
		limit, err := sysfs.ReadUint(filepath.Join(dir, "max_energy_range_uj"))
		if err != nil {
			return nil, err
		}
		counters = append(counters, energy.Counter{Reading: energy.Microjoules(uj), Range: energy.Microjoules(limit)})
	}
	return counters, nil
}

// isPowercapZone tells the zones of whole packages and of the platform
// from those within one, intel-rapl:0:1.
func isPowercapZone(e dirent.Entry) bool {
	return bytes.HasPrefix(e.Name, []byte("intel-rapl:")) && bytes.Count(e.Name, []byte(":")) == 1
}

func (m Meter) battery() (*uint64, error) {
	if m.Battery == nil {
		return nil, nil
	}
	microwatts, discharging, err := m.Battery.DischargeMicrowatts()
	if err != nil || !discharging {
		return nil, err
	}
	return &microwatts, nil
}
