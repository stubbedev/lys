package app_test

import (
	"errors"
	"testing"

	"github.com/stubbedev/lys/desktop/service/lyswm/lyswmtest"
	"github.com/stubbedev/lys/lib/wltest"

	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/internal/headlesstest/inproc"
)

func TestTheRendererStartsWithTheApplicationNotAtItsFirstWindow(t *testing.T) {
	wltest.Require(t)
	lyswmtest.Headless(t)
	inproc.Show(t, func(a *app.Application, _ *app.Output) error {
		if !a.RendererStarted() {
			return errors.New("the application had not started its renderer before its first window")
		}
		return nil
	})
}
