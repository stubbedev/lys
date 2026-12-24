package weather

import (
	"context"
	"errors"
	"log"
	"sync"
	"sync/atomic"
	"time"

	"github.com/stubbedev/lys/desktop/feed"
	"github.com/stubbedev/lys/desktop/geo"
	"github.com/stubbedev/lys/desktop/service/powerprofiles"
)

// Key is the API key of a provider: its value, or the environment variable
// that the config takes it from while that is not set. The zero Key is none.
type Key struct {
	Value         string
	UnsetVariable string
}

// Settings is everything a poll depends on (the builder's fields and
// the service setters).
type Settings struct {
	Interval          time.Duration
	Provider          ProviderKind
	Location          geo.Place
	VisualCrossingKey Key
	WeatherAPIKey     Key
}

// StatusKind is the fetch lifecycle.
type StatusKind int

// Statuses.
const (
	Loading StatusKind = iota
	Loaded
	Failed
)

// Status is the lifecycle with the failure of Failed: its category, the
// provider missing a key, and the environment variable that should hold it.
type Status struct {
	Kind     StatusKind
	Error    ErrorKind
	Provider string
	Variable string
}

// retry policy.
const (
	maxRetries        = 3
	initialRetryDelay = 5 * time.Second
	rateLimitDelay    = 60 * time.Second
)

// FetchFunc fetches one forecast: the providers, or a stand-in.
type FetchFunc func(ctx context.Context, s Settings, now time.Time) (*Weather, error)

// Service polls the configured provider and caches the last successful
// fetch. It fetches only while something is subscribed: a first
// subscriber fetches at once when no fetch is current, and under Low
// Power a poll waits LowPowerStretch intervals.
type Service struct {
	lowPower atomic.Bool

	mu       sync.Mutex
	settings Settings
	weather  *Weather
	status   Status
	cancel   context.CancelFunc
	life     context.Context
	stop     context.CancelFunc
	polls    sync.WaitGroup
	changes  *feed.Tick
	wanted   chan struct{}
	fetch    FetchFunc
	// closeIdle lets go of the idle connections fetches left open.
	closeIdle func()
	// retryDelay is the backoff; tests shorten it.
	retryDelay func(err error, attempt int) time.Duration
}

// New starts a service polling providers with s; Close stops it.
func New(s Settings, providers *Providers) *Service {
	return newService(s, providers.Fetch, providers.client.CloseIdleConnections, retryDelay)
}

// NewWith polls through fetch instead of the providers (a fixture, a
// demo); retries and subscriber gating behave as in New.
func NewWith(s Settings, fetch FetchFunc) *Service {
	return newService(s, fetch, func() {}, retryDelay)
}

func newService(s Settings, fetch FetchFunc, closeIdle func(), delay func(error, int) time.Duration) *Service {
	life, stop := context.WithCancel(context.Background())
	svc := &Service{life: life, stop: stop, changes: feed.NewTick(), wanted: make(chan struct{}, 1), fetch: fetch, closeIdle: closeIdle, retryDelay: delay}
	svc.mu.Lock()
	svc.restartLocked(s)
	svc.mu.Unlock()
	return svc
}

// Configure applies new settings; unchanged settings keep the running
// poll (a reload that touched other keys does not refetch).
func (s *Service) Configure(next Settings) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if next == s.settings {
		return
	}
	if !next.samePlace(s.settings) {
		s.weather = nil
	}
	s.restartLocked(next)
}

func (s Settings) samePlace(o Settings) bool {
	s.Interval, o.Interval = 0, 0
	return s == o
}

// restartLocked restarts polling: status back to loading, the old
// poll canceled, a new one started.
func (s *Service) restartLocked(next Settings) {
	s.settings = next
	s.status = Status{Kind: Loading}
	if s.cancel != nil {
		s.cancel()
	}
	ctx, cancel := context.WithCancel(s.life)
	s.cancel = cancel
	s.polls.Go(func() { s.poll(ctx, next) })
	feed.Notify(s.changes)
}

// Refresh restarts polling with the current settings: the dropdown's
// refresh and retry buttons.
func (s *Service) Refresh() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.restartLocked(s.settings)
}

// Weather is the last successful fetch; nil before the first.
func (s *Service) Weather() *Weather {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.weather
}

// Status is the fetch lifecycle.
func (s *Service) Status() Status {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.status
}

// Subscribe ticks whenever Weather or Status changed, and has a fetch
// that is due run now.
func (s *Service) Subscribe() (<-chan struct{}, func()) {
	ch, stop := s.changes.Subscribe()
	select {
	case s.wanted <- struct{}{}:
	default:
	}
	return ch, stop
}

// Close stops polling and returns once the polls have, their idle
// connections closed.
func (s *Service) Close() {
	s.stop()
	s.polls.Wait()
	s.closeIdle()
}

// SetLowPower stretches the wait after the next poll while on.
func (s *Service) SetLowPower(on bool) { s.lowPower.Store(on) }

// defaultInterval is the poll interval of settings without one.
const defaultInterval = 30 * time.Minute

// wait is how long a poll with settings waits for the next.
func (s *Service) wait(settings Settings) time.Duration {
	interval := settings.Interval
	if interval <= 0 {
		interval = defaultInterval
	}
	return powerprofiles.Paced(interval, s.lowPower.Load())
}

func (s *Service) poll(ctx context.Context, settings Settings) {
	timer := time.NewTimer(0)
	timer.Stop()
	defer timer.Stop()
	due := true
	for {
		if due && s.changes.Len() > 0 {
			due = false
			weather, err := s.fetchWithRetry(ctx, settings)
			if ctx.Err() != nil {
				return
			}
			s.publish(ctx, weather, err)
			timer.Reset(s.wait(settings))
		}
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
			due = true
		case <-s.wanted:
		}
	}
}

// publish stores one poll's outcome unless the poll was superseded.
func (s *Service) publish(ctx context.Context, weather *Weather, err error) {
	s.mu.Lock()
	if ctx.Err() != nil {
		s.mu.Unlock()
		return
	}
	if err != nil {
		s.status = failedStatus(err)
	} else {
		s.weather = weather
		s.status = Status{Kind: Loaded}
	}
	s.mu.Unlock()
	feed.Notify(s.changes)
}

// failedStatus is the error status with the kind's details.
func failedStatus(err error) Status {
	st := Status{Kind: Failed, Error: ErrOther}
	if e, ok := errors.AsType[*Error](err); ok {
		st.Error, st.Provider, st.Variable = e.Kind, e.Provider, e.Variable
	}
	return st
}

// fetchWithRetry fetches; retryable failures back off and
// retry up to three attempts.
func (s *Service) fetchWithRetry(ctx context.Context, settings Settings) (*Weather, error) {
	for attempt := 1; ; attempt++ {
		weather, err := s.fetch(ctx, settings, time.Now())
		if err == nil {
			return weather, nil
		}
		var e *Error
		if attempt >= maxRetries || !errors.As(err, &e) || !e.Retryable() {
			log.Printf("weather: cannot fetch weather data: %v", err)
			return nil, err
		}
		select {
		case <-ctx.Done():
			return nil, err
		case <-time.After(s.retryDelay(err, attempt)):
		}
	}
}

// retryDelay doubles from 5s; a rate limit waits a minute.
func retryDelay(err error, attempt int) time.Duration {
	if kindOf(err) == ErrRateLimited {
		return rateLimitDelay
	}
	return initialRetryDelay << (attempt - 1)
}

// check is an error without asking provider, where k holds no key for it.
func (k Key) check(provider string) error {
	switch {
	case k.UnsetVariable != "":
		return keyVariableUnset(provider, k.UnsetVariable)
	case k.Value == "":
		return apiKeyMissing(provider)
	}
	return nil
}

// Fetch fetches s's place from its provider; a keyed provider without
// its key is ErrAPIKeyMissing, and one whose key is in an environment
// variable that is not set ErrKeyVariableUnset.
func (p *Providers) Fetch(ctx context.Context, s Settings, now time.Time) (*Weather, error) {
	switch s.Provider {
	case VisualCrossing:
		if err := s.VisualCrossingKey.check(visualCrossingProvider); err != nil {
			return nil, err
		}
		return p.fetchVisualCrossing(ctx, s.VisualCrossingKey.Value, s.Location, now)
	case WeatherAPI:
		if err := s.WeatherAPIKey.check(weatherAPIProvider); err != nil {
			return nil, err
		}
		return p.fetchWeatherAPI(ctx, s.WeatherAPIKey.Value, s.Location, now)
	}
	return p.fetchOpenMeteo(ctx, s.Location, now)
}
