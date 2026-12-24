package batteryalert

import (
	"context"
	"errors"
	"fmt"
	"log"
	"math"
	"slices"
	"strconv"
	"sync"
	"time"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/service/powerprofiles"
	"github.com/stubbedev/lys/desktop/service/powersupply"
	"github.com/stubbedev/lys/lib/desktopnotify"
	"github.com/stubbedev/lys/lib/fdnotify"
	"github.com/stubbedev/lys/ui/identity"
)

// Config is what the watcher reads from the user's configuration on
// every change, so a reload applies to the next reading.
type Config struct {
	Notify    bool
	ChargedAt uint8
	SaverAt   SaverAt
}

// Notifier posts a critical notification, and a notification with
// buttons whose answer it waits for; desktopnotify's Sender is one.
type Notifier interface {
	Send(ctx context.Context, n desktopnotify.Notice) (uint32, error)
	Ask(ctx context.Context, q desktopnotify.Question) (desktopnotify.Answer, error)
}

// lowPowerAction is the Low Power offer's button.
const lowPowerAction = "low-power"

// callTimeout bounds each D-Bus round trip one change causes.
const callTimeout = 5 * time.Second

type watcher struct {
	battery     powersupply.Source
	profiles    powerprofiles.Source
	notifier    Notifier
	config      func() Config
	display     Reading
	peripherals map[string]Reading
	saver       Saver
	offer       Offer
	asking      sync.WaitGroup
}

// Deps is what Watch alerts by: the battery and its peripherals, the
// power profiles (nil leaves the profile alone), the notifier, and the
// live config, read at every step.
type Deps struct {
	Battery  powersupply.Source
	Profiles powerprofiles.Source
	Notifier Notifier
	Config   func() Config
}

// Watch follows the battery and the peripherals until ctx ends: each
// PropertiesChanged, DeviceAdded and DeviceRemoved is read and stepped
// through Next, the saver and the Low Power offer. Nothing runs between
// signals but an offer waiting for its answer.
func Watch(ctx context.Context, d Deps) error {
	displayTicks, stopDisplay, err := d.Battery.Subscribe(ctx)
	if err != nil {
		return fmt.Errorf("d.Battery alerts: follow the d.Battery: %w", err)
	}
	peripheralTicks, stopPeripherals, err := d.Battery.SubscribePeripherals(ctx)
	if err != nil {
		return errors.Join(fmt.Errorf("d.Battery alerts: follow the peripherals: %w", err), stopDisplay())
	}
	w := &watcher{battery: d.Battery, profiles: d.Profiles, notifier: d.Notifier, config: d.Config, peripherals: map[string]Reading{}}
	go func() {
		defer w.asking.Wait()
		defer stopping("the d.Battery", stopDisplay)
		defer stopping("the peripherals", stopPeripherals)
		w.readDisplay(ctx)
		w.readPeripherals(ctx)
		for {
			select {
			case <-ctx.Done():
				return
			case _, ok := <-displayTicks:
				if !ok {
					return
				}
				w.readDisplay(ctx)
			case _, ok := <-peripheralTicks:
				if !ok {
					return
				}
				w.readPeripherals(ctx)
			}
		}
	}()
	return nil
}

func stopping(what string, stop func() error) {
	if err := stop(); err != nil {
		log.Printf("battery alerts: stop following %s: %v", what, err)
	}
}

func (w *watcher) readDisplay(ctx context.Context) {
	call, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	dev, err := w.battery.Read(call)
	if err != nil {
		log.Printf("battery alerts: %v", err)
		return
	}
	if !dev.IsPresent {
		w.display = Reading{}
		return
	}
	cur := FromDevice(dev)
	cfg := w.config()
	if level, ok := Next(w.display, cur, cfg.ChargedAt); ok && cfg.Notify {
		d := levelDisplays[level]
		w.send(call, shelllocale.T(d.summary), shelllocale.T(d.body, percentArg(cur)), d.icon)
	}
	w.display = cur
	w.stepSaver(call, cfg.SaverAt, cur)
	w.stepOffer(ctx, call, cfg.Notify, cur)
}

func (w *watcher) stepOffer(life, call context.Context, notify bool, cur Reading) {
	next, offer := w.offer.Step(cur, func() (string, bool) {
		if !notify || w.profiles == nil {
			return "", false
		}
		snap, err := w.profiles.Read(call)
		if err != nil {
			log.Printf("battery alerts: power profile: %v", err)
			return "", false
		}
		if !snap.Available || !slices.Contains(snap.Profiles, powerprofiles.ProfilePowerSaver) {
			return "", false
		}
		return snap.Active, true
	})
	w.offer = next
	if offer {
		w.asking.Go(func() { w.offerLowPower(life, cur) })
	}
}

func (w *watcher) offerLowPower(ctx context.Context, cur Reading) {
	actions := []desktopnotify.Action{{Key: lowPowerAction, Label: shelllocale.T("battery-offer-low-power-action")}}
	answer, err := w.notifier.Ask(ctx, desktopnotify.Question{
		AppName: identity.Name, Summary: shelllocale.T("battery-offer-low-power"), Body: shelllocale.T("battery-offer-low-power-body", percentArg(cur)), Icon: symbolic.BatteryLow,
		Actions: actions,
	})
	if err != nil {
		log.Printf("battery alerts: offer Low Power: %v", err)
		return
	}
	if !answer.Pressed || answer.Key != lowPowerAction {
		return
	}
	call, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	if err := w.profiles.SetActive(call, powerprofiles.ProfilePowerSaver); err != nil {
		log.Printf("battery alerts: switch to the %s profile: %v", powerprofiles.ProfilePowerSaver, err)
	}
}

func (w *watcher) stepSaver(ctx context.Context, at SaverAt, cur Reading) {
	if w.profiles == nil || at == SaverNever && !w.saver.Engaged {
		return
	}
	snap, err := w.profiles.Read(ctx)
	if err != nil {
		log.Printf("battery alerts: power profile: %v", err)
		return
	}
	if !snap.Available {
		return
	}
	next, profile, change := w.saver.Step(at, cur, snap.Active)
	w.saver = next
	if !change {
		return
	}
	if err := w.profiles.SetActive(ctx, profile); err != nil {
		log.Printf("battery alerts: switch to the %s profile: %v", profile, err)
	}
}

func (w *watcher) readPeripherals(ctx context.Context) {
	call, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	list, err := w.battery.Peripherals(call)
	if err != nil {
		log.Printf("battery alerts: %v", err)
		return
	}
	notify := w.config().Notify
	seen := make(map[string]Reading, len(list))
	for _, p := range list {
		cur := FromPeripheral(p)
		if level, ok := Next(w.peripherals[p.Name], cur, 0); ok && notify {
			name := i18n.Str("device", PeripheralName(p))
			d := levelDisplays[level]
			w.send(call, shelllocale.T(d.peripheralSummary, name), shelllocale.T(d.body, percentArg(cur)), PeripheralIcon(p))
		}
		seen[p.Name] = cur
	}
	w.peripherals = seen
}

func (w *watcher) send(ctx context.Context, summary, body, icon string) {
	if _, err := w.notifier.Send(ctx, desktopnotify.Notice{AppName: identity.Name, Summary: summary, Body: body, Icon: icon, Urgency: fdnotify.UrgencyCritical}); err != nil {
		log.Printf("battery alerts: %v", err)
	}
}

// levelDisplay is how an alert level reads: the battery's summary and
// body, a peripheral's summary, and the icon.
type levelDisplay struct {
	summary, body, peripheralSummary, icon string
}

var levelDisplays = map[Level]levelDisplay{
	LevelLow:      {"battery-alert-low", "battery-alert-remaining", "battery-alert-device-low", symbolic.BatteryLow},
	LevelCritical: {"battery-alert-critical", "battery-alert-remaining", "battery-alert-device-critical", symbolic.BatteryWarning},
	LevelCharged:  {"battery-alert-charged", "battery-alert-charged-body", "", symbolic.BatteryFull},
}

func percentArg(cur Reading) i18n.Arg {
	return i18n.Str("percent", strconv.FormatInt(int64(math.Round(cur.Percentage)), 10))
}
