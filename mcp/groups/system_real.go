package groups

import (
	"context"
	"os"
	"time"

	"github.com/stubbedev/lys/shell/service/sysinfo"
)

type RealSystem struct {
	kernel   sysinfo.Kernel
	hostname func() (string, error)
}

func NewRealSystem() *RealSystem {
	return &RealSystem{kernel: sysinfo.Linux(), hostname: os.Hostname}
}

func (r *RealSystem) Hostname(ctx context.Context) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	return r.hostname()
}

func (r *RealSystem) Uptime(ctx context.Context) (time.Duration, error) {
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	return r.kernel.Uptime()
}

func (r *RealSystem) Memory(ctx context.Context) (sysinfo.Memory, error) {
	if err := ctx.Err(); err != nil {
		return sysinfo.Memory{}, err
	}
	reader := r.kernel.MemoryReader()
	defer reader.Close()
	return reader.Read()
}

func (r *RealSystem) CPU(ctx context.Context) (sysinfo.CPU, error) {
	if err := ctx.Err(); err != nil {
		return sysinfo.CPU{}, err
	}
	reader := r.kernel.CPUReader(sysinfo.CPUConfig{Sensor: "auto"})
	defer reader.Close()
	return reader.Read()
}

func (r *RealSystem) Disks(ctx context.Context) ([]sysinfo.Disk, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return r.kernel.Disks(), nil
}
