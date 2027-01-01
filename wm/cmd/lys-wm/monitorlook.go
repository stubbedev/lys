package main

import "time"

// amdgpu suspends a card with no monitor connected 5 s after its last ioctl,
// and a suspended card reports no hotplug. A probe resumes it, so probes this
// far apart keep it awake while the user is there.
const monitorLookInterval = 3 * time.Second

type monitorLook struct {
	now   func() time.Duration
	lit   func() bool
	probe func() error
	next  time.Duration
}

func (m *monitorLook) onInput() error {
	if m.lit() {
		return nil
	}
	now := m.now()
	if now < m.next {
		return nil
	}
	m.next = now + monitorLookInterval
	return m.probe()
}
