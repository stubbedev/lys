package windowtest

import (
	"fmt"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/testhome"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/transfer"
	"github.com/stubbedev/lys/ui/widget"
)

func TestMain(m *testing.M) { testhome.Run(m) }

func TestSettlingWaitsForWhatTheLoopQueuesForItself(t *testing.T) {
	h := New(t, &widget.Stylesheet{}, func() {})
	settled := make(chan struct{})
	var ran atomic.Bool
	last := func() {
		select {
		case <-settled:
		case <-time.After(50 * time.Millisecond):
			ran.Store(true)
		}
	}
	h.Do(func() {
		h.Invoke(func() {
			waittest.Until(t, func() bool { return len(h.queue) > 0 }, "the window to look whether it settled")
			h.Invoke(last)
		})
	})
	if !ran.Load() {
		t.Error("settled before the last step ran")
	}
	close(settled)
}

type told struct {
	testing.TB
	failed []string
}

func (f *told) Errorf(format string, args ...any) {
	f.failed = append(f.failed, fmt.Sprintf(format, args...))
}

func TestAWindowIsAskedForNothingBeforeItIsOpen(t *testing.T) {
	for name, ask := range map[string]func(*Host) error{
		"Focus":     func(h *Host) error { return h.Focus(widget.NewSpacer(1, 1)) },
		"SetTitle":  func(h *Host) error { h.SetTitle("Soup"); return nil },
		"Offer":     func(h *Host) error { h.Toast("Gone", nil); return nil },
		"Shortcuts": func(h *Host) error { h.Shortcuts("", nil); return nil },
		"Popover": func(h *Host) error {
			_, err := h.Popover(app.PopoverConfig{Content: widget.NewBox(widget.Column, 0, 0)})
			return err
		},
		"SaveFile": func(h *Host) error { h.SaveFile("", "", nil); return nil },
		"OpenURI":  func(h *Host) error { h.OpenURI("https://example.org"); return nil },
		"Copy":     func(h *Host) error { return h.Copy(transfer.Content{}) },
	} {
		t.Run(name, func(t *testing.T) {
			h, f := New(t, widget.NewStylesheet("", 0), func() {}), &told{TB: t}
			h.Opening = NotOpen(f)
			asked := func() {
				h.Run(func() {
					if err := ask(h); err != nil {
						t.Error(err)
					}
				})
			}
			asked()
			if len(f.failed) != 1 || !strings.HasPrefix(f.failed[0], name) {
				t.Errorf("before the window is open the test failed with %q", f.failed)
			}
			f.failed = nil
			h.Open()
			asked()
			if len(f.failed) != 0 {
				t.Errorf("once it is open the test failed with %q", f.failed)
			}
		})
	}
}
