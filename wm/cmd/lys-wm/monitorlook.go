package main

import (
	"time"

	kdrm "github.com/stubbedev/lys/lib/drm"
)

type monitorLook struct {
	kdrm.MonitorLook
	now   func() time.Duration
	lit   func() bool
	probe func() error
}

func (m *monitorLook) onInput() error {
	if m.lit() || !m.Due(m.now()) {
		return nil
	}
	return m.probe()
}
