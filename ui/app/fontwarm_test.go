package app

import (
	"context"
	"runtime"
	"testing"
	"time"
)

func holdFontWarm() (hold Option, entered <-chan struct{}, returned <-chan struct{}) {
	enteredCh, returnedCh := make(chan struct{}), make(chan struct{})
	return func(a *Application) {
		a.warmFonts = func(ctx context.Context) {
			defer close(returnedCh)
			close(enteredCh)
			<-ctx.Done()
		}
	}, enteredCh, returnedCh
}

func TestRunStopsAFontWarmUpStillScanning(t *testing.T) {
	hold, entered, returned := holdFontWarm()
	sess, _ := deadPeerSession(t)
	baseline := runtime.NumGoroutine()
	a, _, _ := disconnectApp(t, sess, hold)
	<-entered
	if err := a.Run(); err == nil {
		t.Fatal("Run over a dead socket returned no error")
	}
	select {
	case <-returned:
	default:
		t.Fatal("Run returned with the font warm-up still scanning")
	}
	settleGoroutines(t, baseline, "Run")
}

func TestAFontWarmUpThatFinishesIsNotWaitedOnAgain(t *testing.T) {
	ran := make(chan struct{})
	stop := startFontWarm(func(context.Context) { close(ran) })
	<-ran
	start := time.Now()
	stop()
	stop()
	if waited := time.Since(start); waited >= fontWarmStopTimeout {
		t.Errorf("stopping a finished warm-up waited %v", waited)
	}
}
