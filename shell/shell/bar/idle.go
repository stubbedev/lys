package bar

import (
	"context"
	"log"
	"sync"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/service/idle/idlepolicy"
	"github.com/stubbedev/lys/lib/logind"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/power/attention"
	timeclock "github.com/stubbedev/lys/shell/internal/clock"
	"github.com/stubbedev/lys/shell/service/idle"
	"github.com/stubbedev/lys/shell/service/kbdlight"
)

type idlePolicy struct {
	svc      *idle.Service
	comp     *idle.Compositor
	system   *dbus.Conn
	login    *idle.Login
	keyboard *kbdlight.Light
	clock    timeclock.Clock

	mu        sync.Mutex
	source    idlepolicy.PowerSource
	stopSleep func()
}

func startIdlePolicy(system, session *dbus.Conn, backlights idle.Backlights, clk timeclock.Clock, cfg *config.Config) (*idlePolicy, func()) {
	comp, err := idle.Connect()
	if err != nil {
		log.Printf("idle: the built-in idle policy will not run: %v", err)
		return nil, func() {}
	}
	p := &idlePolicy{comp: comp, system: system, login: idleLogin(system), clock: clk}
	if p.login != nil {
		p.keyboard = kbdlight.New(kbdlight.System{Dir: kbdlight.SysfsDir, Session: p.login.Session})
	}
	actions := idle.System{Keyboard: p.keyboard, Backlights: backlights, Login: p.login, Outputs: comp}
	if session != nil {
		actions.Attention = attention.NewClient(session)
	}
	p.svc = idle.New(comp, actions)
	life, stopPower := context.WithCancel(context.Background())
	powerDone := p.followPowerSource(life)
	p.configure(cfg.Idle, cfg.Login.Lock)
	return p, func() {
		stopPower()
		<-powerDone
		p.mu.Lock()
		p.stopSleepLocked()
		p.mu.Unlock()
		if err := p.svc.Close(); err != nil {
			log.Printf("idle: %v", err)
		}
		comp.Close()
	}
}

// keyboardLight is the keyboard backlights' owner, nil without the idle
// policy or logind.
func (p *idlePolicy) keyboardLight() *kbdlight.Light {
	if p == nil {
		return nil
	}
	return p.keyboard
}

func idleLogin(system *dbus.Conn) *idle.Login {
	if system == nil {
		return nil
	}
	m := logind.NewManager(system)
	session, err := m.GetSession(context.Background(), logind.AutoSession)
	if err != nil {
		log.Printf("idle: the lock and suspend stages will fail: %v", err)
		return nil
	}
	return &idle.Login{Manager: m, Session: session}
}

func (p *idlePolicy) configure(cfg config.IdleConfig, lock config.LoginLockConfig) {
	p.mu.Lock()
	defer p.mu.Unlock()
	policy := cfg.Policy(lock)
	if err := p.svc.Configure(policy, cfg.Enable, p.source); err != nil {
		log.Printf("idle: %v", err)
	}
	p.stopSleepLocked()
	if !cfg.Enable || policy.SleepLock == idlepolicy.SleepAsIs {
		return
	}
	if p.login == nil {
		log.Print("idle: lock-before-sleep needs logind, which is not connected")
		return
	}
	stop, err := idle.LockBeforeSleep(*p.login, policy.SleepLock, p.clock)
	if err != nil {
		log.Printf("idle: %v", err)
		return
	}
	p.stopSleep = stop
}

func (p *idlePolicy) stopSleepLocked() {
	if p.stopSleep != nil {
		p.stopSleep()
		p.stopSleep = nil
	}
}

func (p *idlePolicy) followPowerSource(ctx context.Context) <-chan struct{} {
	done := make(chan struct{})
	battery := newOnBattery(p.system)
	ticks, stop, err := battery.subscribe(ctx)
	if err != nil {
		log.Printf("idle: power source: %v; the AC timeouts apply", err)
		close(done)
		return done
	}
	p.source = readPowerSource(ctx, battery)
	go func() {
		defer close(done)
		defer stopFollowing("idle: power source", stop)
		for range ticks {
			source := readPowerSource(ctx, battery)
			p.mu.Lock()
			p.source = source
			err := p.svc.SetPowerSource(source)
			p.mu.Unlock()
			if err != nil {
				log.Printf("idle: %v", err)
			}
		}
	}()
	return done
}

// readPowerSource is whether the machine runs on its battery, as UPower
// publishes it; its timeouts are the AC ones when it cannot be read.
func readPowerSource(ctx context.Context, battery *onBattery) idlepolicy.PowerSource {
	on, err := battery.read(ctx)
	if err != nil {
		log.Printf("idle: power source: %v; the AC timeouts apply", err)
		return idlepolicy.AC
	}
	if on {
		return idlepolicy.Battery
	}
	return idlepolicy.AC
}
