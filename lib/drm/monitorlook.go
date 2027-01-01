package drm

import "time"

// MonitorLookInterval is the least time between two looks for a monitor.
// amdgpu suspends a card with no monitor connected 5 s after its last ioctl,
// and a suspended card reports no hotplug. A probe resumes it, so probes this
// far apart keep it awake while the user is there.
const MonitorLookInterval = 3 * time.Second

// MonitorLook spaces out the probes that input causes while no output is lit.
type MonitorLook struct {
	next time.Duration
}

// Due says whether to probe at now, a monotonic time, and if so puts the next
// probe off by MonitorLookInterval.
func (m *MonitorLook) Due(now time.Duration) bool {
	if now < m.next {
		return false
	}
	m.next = now + MonitorLookInterval
	return true
}
