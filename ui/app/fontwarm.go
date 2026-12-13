package app

import (
	"context"
	"time"

	"github.com/stubbedev/lys/lib/debug"
)

const fontWarmStopTimeout = 3 * time.Second

func startFontWarm(warm func(context.Context)) (stop func()) {
	ctx, cancel := context.WithCancel(context.Background())
	warmed := make(chan struct{})
	go func() {
		defer close(warmed)
		warm(ctx)
	}()
	return func() {
		cancel()
		select {
		case <-warmed:
		case <-time.After(fontWarmStopTimeout):
			debug.Log("config", "the font warm-up outlived the stop")
		}
	}
}
