package wallpaperipc

import (
	"context"
	"log"
	"path/filepath"
	"strconv"
	"sync"
	"time"

	"github.com/stubbedev/lys/desktop/service/wallpaper/wallpapermode"
	"github.com/stubbedev/lys/lib/dbusx"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
)

// Service is the wallpapers that are served. An output goes by its name,
// and "" is every one.
type Service interface {
	State() State
	Set(output, path string) error
	SetFit(output string, fit wallpapermode.FitMode) error
	StartCycling(directory string, interval time.Duration, order wallpapermode.CyclingMode) error
	StopCycling()
	Next() error
	Previous() error
	// SetThemingOutput takes an output that is not connected too.
	SetThemingOutput(output string)
	ExtractColors(ctx context.Context) error
	// Changes ticks after State changed, and Extracted after an extraction
	// finished; stop ends the feed.
	Changes() (ticks <-chan struct{}, stop func())
	Extracted() (ticks <-chan struct{}, stop func())
}

// Daemon serves the wallpapers on the session bus.
type Daemon struct {
	svc Service

	// publishing keeps an older reading of svc from replacing a newer one.
	publishing    sync.Mutex
	outputs       *dbusx.Published[[]OutputState, []sentOutput]
	cycling       *dbusx.Published[*Cycling, sentCycling]
	themingOutput *dbusx.Published[string, string]
}

// NewDaemon serves svc.
func NewDaemon(svc Service) *Daemon {
	return &Daemon{
		svc:           svc,
		outputs:       dbusx.NewPublished(outputs, nil),
		cycling:       dbusx.NewPublished(cycling, nil),
		themingOutput: dbusx.NewPublished(themingOutput, ""),
	}
}

// Export serves the object and announces its properties and every finished
// extraction on conn until the returned func runs.
func (d *Daemon) Export(conn *dbus.Conn) (func(), error) {
	changes, stopChanges := d.svc.Changes()
	extracted, stopExtracted := d.svc.Extracted()
	stop := func() {
		stopChanges()
		stopExtracted()
	}
	d.publish()
	unexport, err := dbusx.Export(conn, Address.Path, dbusx.Interface{
		Name:      Address.Interface,
		Methods:   methods{d: d},
		Published: []dbusx.PublishedProperty{d.outputs, d.cycling, d.themingOutput},
		Signals:   []dbusx.SignalDecl{ColorsExtracted},
	})
	if err != nil {
		stop()
		return nil, err
	}
	var following sync.WaitGroup
	following.Go(func() {
		for range changes {
			d.publish()
		}
	})
	following.Go(func() {
		for range extracted {
			if err := ColorsExtracted.Emit(conn, Address.Path, struct{}{}); err != nil {
				log.Printf("wallpaper: %v", err)
			}
		}
	})
	return func() {
		stop()
		following.Wait()
		unexport()
	}, nil
}

func (d *Daemon) publish() {
	d.publishing.Lock()
	defer d.publishing.Unlock()
	now := d.svc.State()
	dbusx.Publish(d.outputs.To(now.Outputs), d.cycling.To(now.Cycling), d.themingOutput.To(now.ThemingOutput))
}

// methods are the methods of Wallpaper1. One that changes something answers
// once the properties tell it.
type methods struct{ d *Daemon }

func (m methods) changed(err error) *dbus.Error {
	if err != nil {
		return dbusx.Refuse(err)
	}
	m.d.publish()
	return nil
}

func requireAbsolute(path string) *dbus.Error {
	if filepath.IsAbs(path) {
		return nil
	}
	return dbusx.InvalidArgs(strconv.Quote(path) + " is not an absolute path")
}

// Set shows the image at path on an output, on every one for "".
func (m methods) Set(output, path string) *dbus.Error {
	if err := requireAbsolute(path); err != nil {
		return err
	}
	return m.changed(m.d.svc.Set(output, path))
}

// SetFit scales the wallpaper of an output, of every one for "": fill, fit,
// center or stretch.
func (m methods) SetFit(output, fit string) *dbus.Error {
	var mode wallpapermode.FitMode
	if err := mode.UnmarshalText([]byte(fit)); err != nil {
		return dbusx.InvalidArgs(err.Error())
	}
	return m.changed(m.d.svc.SetFit(output, mode))
}

// StartCycling shows the images of a directory, the next one after that
// many seconds: sequential or shuffle.
func (m methods) StartCycling(directory string, seconds uint32, order string) *dbus.Error {
	var mode wallpapermode.CyclingMode
	if err := mode.UnmarshalText([]byte(order)); err != nil {
		return dbusx.InvalidArgs(err.Error())
	}
	if seconds == 0 {
		return dbusx.InvalidArgs("the wallpapers cannot change every 0 seconds")
	}
	if err := requireAbsolute(directory); err != nil {
		return err
	}
	return m.changed(m.d.svc.StartCycling(directory, time.Duration(seconds)*time.Second, mode))
}

// StopCycling keeps the wallpapers as they are.
func (m methods) StopCycling() *dbus.Error {
	m.d.svc.StopCycling()
	return m.changed(nil)
}

// Next shows the next image of the cycle on every output.
func (m methods) Next() *dbus.Error { return m.changed(m.d.svc.Next()) }

// Previous shows the previous image of the cycle on every output.
func (m methods) Previous() *dbus.Error { return m.changed(m.d.svc.Previous()) }

// SetThemingOutput takes the colors from the wallpaper of an output, of the
// first by name for "".
func (m methods) SetThemingOutput(output string) *dbus.Error {
	if output != "" {
		if _, err := m.d.svc.State().Output(output); err != nil {
			return dbusx.Refuse(err)
		}
	}
	m.d.svc.SetThemingOutput(output)
	return m.changed(nil)
}

// ExtractColors takes the colors from the wallpaper again.
func (m methods) ExtractColors() *dbus.Error {
	return dbusx.Refuse(m.d.svc.ExtractColors(context.Background()))
}
