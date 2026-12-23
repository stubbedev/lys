// Package wallpaper is the wallpaper service: per-output wallpaper
// state, fit modes, directory cycling (sequential or shuffled, shared
// or per output, rescanned on directory changes) and color extraction
// for theming. wallpaperipc serves it on the session bus.
//
// The service only tracks state; the shell renders it (shell/wallpaper)
// by subscribing to Changes and reading Shown. The shell also feeds
// it the outputs it sees (AddOutput/RemoveOutput).
package wallpaper

import (
	"context"
	"errors"
	"fmt"
	"log"
	"maps"
	"math/rand/v2"
	"slices"
	"sync"
	"time"

	"github.com/stubbedev/fsd"

	"github.com/stubbedev/lys/desktop/feed"
	"github.com/stubbedev/lys/desktop/service/wallpaper/extract"
	"github.com/stubbedev/lys/desktop/service/wallpaper/wallpapermode"
	"github.com/stubbedev/lys/desktop/styling/material"
	"github.com/stubbedev/lys/shell/service/wallpaperipc"
)

// Options configure a Service (WallpaperServiceBuilder).
type Options struct {
	// Extractor is the color extraction tool and its parameters.
	Extractor extract.Config
	// ThemingOutput drives color extraction; empty falls back to the
	// lowest-named output.
	ThemingOutput string
	// SharedCycle shows the same image on every output in shuffle mode.
	SharedCycle bool
	// Sample reads an output's decoded wallpaper for the material
	// extraction; the shell holds the rasters.
	Sample Sampler
	// Rand seeds shuffles and random starting indices; nil picks a
	// random seed. Tests pass a fixed one.
	Rand *rand.Rand
}

// Sampler reads the wallpaper an output shows, already decoded, as at
// most extract.SampleSide colors along its longer edge.
type Sampler func(ctx context.Context, output string) ([]material.ARGB, error)

// Service is the wallpaper state manager (WallpaperService). All
// methods are safe for concurrent use; Run drives the cycling timer,
// the directory watcher, and color extraction.
type Service struct {
	mu            sync.Mutex
	outputs       map[string]Output
	cycling       *Cycling
	sharedCycle   bool
	themingOutput string
	// previews are the images outputs show over their set ones.
	previews  map[string]string
	extractor extract.Config
	sample    Sampler
	rng       *rand.Rand

	// extractMu serializes extractions; it also guards lastExtracted,
	// extractedAny and native.
	extractMu     sync.Mutex
	lastExtracted string
	extractedAny  bool
	native        extract.Native

	changes   feed.Tick // outputs, cycling or the theming output
	extracted feed.Tick // an extraction finished (or had nothing to do)
	watched   feed.Tick // the cycling directory's watch started or handled a burst

	cycleKick   chan struct{} // cycling config changed: re-render, restart the timer
	extractKick chan extraction
	watchDir    func(dir string) *dirWatcher
}

// New builds a service with no outputs and cycling stopped.
func New(opts Options) *Service {
	rng := opts.Rand
	if rng == nil {
		rng = rand.New(rand.NewPCG(rand.Uint64(), rand.Uint64())) //nolint:gosec // wallpaper order, not security
	}
	return &Service{
		outputs:       map[string]Output{},
		sharedCycle:   opts.SharedCycle,
		themingOutput: opts.ThemingOutput,
		extractor:     opts.Extractor,
		sample:        opts.Sample,
		rng:           rng,
		cycleKick:     make(chan struct{}, 1),
		extractKick:   make(chan extraction, 1),
		watchDir:      watchDirectory,
	}
}

// Changes ticks whenever the state changes; read Shown or State for the
// new value. The returned function unsubscribes.
func (s *Service) Changes() (<-chan struct{}, func()) { return s.changes.Subscribe() }

// Extracted ticks after every color extraction pass, including passes
// that found nothing new to extract: theme providers
// re-read the palette cache on it.
func (s *Service) Extracted() (<-chan struct{}, func()) { return s.extracted.Subscribe() }

// Watched ticks once the cycling directory's watch is up and after
// each burst of its events is handled, whether the burst rescanned the
// pool or changed no files: a change made to the directory after the
// watch is up is in the pool by the tick that handles it.
func (s *Service) Watched() (<-chan struct{}, func()) { return s.watched.Subscribe() }

// Shown snapshots the outputs as they are shown: one previewing an image
// (Preview) shows that image.
func (s *Service) Shown() map[string]Output {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.shownLocked()
}

// State is the wallpapers that are set, whatever is previewed over them.
func (s *Service) State() wallpaperipc.State {
	s.mu.Lock()
	defer s.mu.Unlock()
	state := wallpaperipc.State{Outputs: make([]wallpaperipc.OutputState, 0, len(s.outputs)), ThemingOutput: s.themingOutput}
	for _, name := range slices.Sorted(maps.Keys(s.outputs)) {
		o := s.outputs[name]
		state.Outputs = append(state.Outputs, wallpaperipc.OutputState{Name: name, Path: o.Wallpaper, Fit: o.FitMode})
	}
	if c := s.cycling; c != nil {
		state.Cycling = &wallpaperipc.Cycling{Directory: c.Directory, Interval: c.Interval, Order: c.Mode}
	}
	return state
}

// shownLocked is the output state with the previews over it; s.mu is
// held.
func (s *Service) shownLocked() map[string]Output {
	shown := maps.Clone(s.outputs)
	for name, path := range s.previews {
		if st, ok := shown[name]; ok {
			st.Wallpaper = path
			shown[name] = st
		}
	}
	return shown
}

// Preview shows path on an output, on every one for "", without changing
// what is set: EndPreview puts the set images back. A missing file is an
// ImageNotFoundError and an unknown output a
// wallpaperipc.UnknownOutputError.
func (s *Service) Preview(output, path string) error {
	if !exists(path) {
		return &ImageNotFoundError{Path: path}
	}
	s.mu.Lock()
	if _, ok := s.outputs[output]; output != "" && !ok {
		s.mu.Unlock()
		return &wallpaperipc.UnknownOutputError{Name: output}
	}
	before := s.shownLocked()
	next := map[string]string{}
	for name := range s.outputs {
		if output == "" || name == output {
			next[name] = path
		}
	}
	s.previews = next
	changed := !maps.Equal(before, s.shownLocked())
	s.mu.Unlock()
	if changed {
		feed.Notify(&s.changes)
		s.kickExtract(extractNew)
	}
	return nil
}

// EndPreview drops the previews: every output shows its set image
// again.
func (s *Service) EndPreview() {
	s.mu.Lock()
	before := s.shownLocked()
	s.previews = nil
	changed := !maps.Equal(before, s.outputs)
	s.mu.Unlock()
	if changed {
		feed.Notify(&s.changes)
		s.kickExtract(extractNew)
	}
}

// Wallpaper is an output's wallpaper; false when the output is
// unknown or has none.
func (s *Service) Wallpaper(output string) (string, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	st, ok := s.shownLocked()[output]
	return st.Wallpaper, ok && st.Wallpaper != ""
}

// CyclingConfig snapshots the active cycling config; nil when stopped.
func (s *Service) CyclingConfig() *Cycling {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.cycling.clone()
}

// updateOutputs applies fn to a copy of the output map under s.mu
// (fn may read the other fields and use s.rng, but must not lock) and
// publishes it when it changed.
func (s *Service) updateOutputs(fn func(map[string]Output)) {
	s.mu.Lock()
	next := maps.Clone(s.outputs)
	fn(next)
	changed := !maps.Equal(next, s.outputs)
	if changed {
		s.outputs = next
	}
	s.mu.Unlock()
	if changed {
		feed.Notify(&s.changes)
		s.kickExtract(extractNew)
	}
}

type extraction uint8

const (
	extractNew extraction = iota
	extractAgain
)

func (s *Service) kickExtract(e extraction) {
	for {
		select {
		case s.extractKick <- e:
			return
		default:
		}
		select {
		case pending := <-s.extractKick:
			e = max(e, pending)
		default:
		}
	}
}

func kick(ch chan struct{}) {
	select {
	case ch <- struct{}{}:
	default:
	}
}

// on applies change to an output, to every one for "".
func (s *Service) on(output string, change func(*Output)) (err error) {
	s.updateOutputs(func(m map[string]Output) {
		if output == "" {
			for name, o := range m {
				change(&o)
				m[name] = o
			}
			return
		}
		o, ok := m[output]
		if !ok {
			err = &wallpaperipc.UnknownOutputError{Name: output}
			return
		}
		change(&o)
		m[output] = o
	})
	return err
}

// Set sets path on an output, on every one for "". A missing file is an
// ImageNotFoundError and an unknown output a
// wallpaperipc.UnknownOutputError.
func (s *Service) Set(output, path string) error {
	if !exists(path) {
		return &ImageNotFoundError{Path: path}
	}
	return s.on(output, func(o *Output) { o.Wallpaper = path })
}

// SetImages has an output show the first of images that there is, and none
// when there is not any. It fails with an ImageNotFoundError for each that
// is missing, having shown what comes after it, and with a
// wallpaperipc.UnknownOutputError for an unknown output.
func (s *Service) SetImages(output string, images Images) error {
	own, missingOwn := existing(images.Own)
	single, missingSingle := existing(images.Single)
	var cycling bool
	err := s.on(output, func(o *Output) {
		o.Own = own
		cycling = s.cycling != nil
		switch {
		case own != "":
			o.Wallpaper = own
		case cycling:
			o.render(s.cycling)
		default:
			o.Wallpaper = single
		}
	})
	if own != "" || cycling {
		missingSingle = nil
	}
	return errors.Join(err, missingOwn, missingSingle)
}

// existing is path, or "" and an ImageNotFoundError when nothing is there.
func existing(path string) (string, error) {
	if path == "" || exists(path) {
		return path, nil
	}
	return "", &ImageNotFoundError{Path: path}
}

// SetFit sets the fit mode of an output, of every one for "". An unknown
// output is a wallpaperipc.UnknownOutputError.
func (s *Service) SetFit(output string, fit wallpapermode.FitMode) error {
	return s.on(output, func(o *Output) { o.FitMode = fit })
}

// StartCycling scans directory and starts cycling every output
// through it. Sequential starts every output at the first image;
// shuffle gives each its own random start, or one shared start with
// SharedCycle. The images are applied at once.
func (s *Service) StartCycling(directory string, interval time.Duration, mode wallpapermode.CyclingMode) error {
	s.mu.Lock()
	cfg, err := newCycling(directory, mode, interval, s.rng)
	s.mu.Unlock()
	if err != nil {
		return err
	}
	s.updateOutputs(func(m map[string]Output) {
		shared := s.rng.IntN(cfg.ImageCount())
		for _, name := range slices.Sorted(maps.Keys(m)) {
			st := m[name]
			switch {
			case mode == wallpapermode.CyclingSequential:
				st.CycleIndex = 0
			case s.sharedCycle:
				st.CycleIndex = shared
			default:
				st.CycleIndex = s.rng.IntN(cfg.ImageCount())
			}
			m[name] = st
		}
	})
	s.storeCycling(cfg)
	s.restartCycle(cfg)
	return nil
}

// StopCycling stops cycling; the outputs keep their current images.
func (s *Service) StopCycling() { s.setCycling(nil) }

// SetCyclingInterval changes the interval of an active cycle, which
// restarts the timer.
func (s *Service) SetCyclingInterval(interval time.Duration) {
	s.mu.Lock()
	if s.cycling == nil {
		s.mu.Unlock()
		return
	}
	next := s.cycling.clone()
	s.mu.Unlock()
	next.Interval = interval
	s.setCycling(next)
}

// setCycling publishes a cycling config; a change restarts the cycle.
func (s *Service) setCycling(cfg *Cycling) {
	if s.storeCycling(cfg) {
		s.restartCycle(cfg)
	}
}

func (s *Service) storeCycling(cfg *Cycling) (changed bool) {
	s.mu.Lock()
	changed = !s.cycling.equal(cfg)
	s.cycling = cfg
	s.mu.Unlock()
	if changed {
		feed.Notify(&s.changes)
	}
	return changed
}

// restartCycle renders the current indices of cfg and restarts the
// timer in Run.
func (s *Service) restartCycle(cfg *Cycling) {
	if cfg != nil {
		s.renderCycle()
	}
	kick(s.cycleKick)
}

// renderCycle stores each output's current cycle image as its wallpaper. A
// pool that emptied leaves the images as they are.
func (s *Service) renderCycle() {
	_ = s.step(func(*Output, int) {})
}

// step moves every output through the cycle and renders its image, one with
// an image of its own keeping that. There is none without cycling, or in a
// pool that emptied.
func (s *Service) step(move func(*Output, int)) (err error) {
	s.updateOutputs(func(m map[string]Output) {
		cfg := s.cycling
		if cfg == nil {
			err = notCyclingError{}
			return
		}
		if cfg.ImageCount() == 0 {
			err = &NoImagesFoundError{Path: cfg.Directory}
			return
		}
		// Sorted, so a seeded rng hands out the same indices every run.
		for _, name := range slices.Sorted(maps.Keys(m)) {
			st := m[name]
			move(&st, cfg.ImageCount())
			st.render(cfg)
			m[name] = st
		}
	})
	return err
}

// Next moves every output to its next cycle image; with nothing to cycle
// through it is dbusx.ErrNotFound.
func (s *Service) Next() error { return s.step((*Output).advance) }

// Previous moves every output to its previous cycle image; with nothing to
// cycle through it is dbusx.ErrNotFound.
func (s *Service) Previous() error { return s.step((*Output).previous) }

// SetSharedCycle toggles shared shuffle cycling. In an active shuffle
// cycle, turning it on moves every output to one index and off gives
// each a random one.
func (s *Service) SetSharedCycle(shared bool) {
	s.mu.Lock()
	if s.sharedCycle == shared {
		s.mu.Unlock()
		return
	}
	s.sharedCycle = shared
	cfg := s.cycling.clone()
	s.mu.Unlock()
	if cfg == nil || cfg.Mode != wallpapermode.CyclingShuffle || cfg.ImageCount() == 0 {
		return
	}
	s.updateOutputs(func(m map[string]Output) {
		names := slices.Sorted(maps.Keys(m))
		if len(names) == 0 {
			return
		}
		target := m[names[0]].CycleIndex
		for _, name := range names {
			st := m[name]
			if shared {
				st.CycleIndex = target
			} else {
				st.CycleIndex = s.rng.IntN(cfg.ImageCount())
			}
			st.render(cfg)
			m[name] = st
		}
	})
}

// SetThemingOutput picks the output whose wallpaper drives color
// extraction; empty falls back to the lowest-named output. A change
// re-extracts.
func (s *Service) SetThemingOutput(output string) {
	s.mu.Lock()
	changed := s.themingOutput != output
	s.themingOutput = output
	s.mu.Unlock()
	if changed {
		feed.Notify(&s.changes)
		s.kickExtract(extractAgain)
	}
}

// SetExtractor replaces the extraction tool config; a change
// re-extracts.
func (s *Service) SetExtractor(cfg extract.Config) {
	s.mu.Lock()
	changed := s.extractor != cfg
	s.extractor = cfg
	s.mu.Unlock()
	if changed {
		s.kickExtract(extractAgain)
	}
}

// AddOutput adds an output. While cycling it starts at a
// distinct index (0 in sequential mode, the shared index or a random
// one in shuffle) showing that image; otherwise it starts with no
// wallpaper. Registering a known output is a no-op.
func (s *Service) AddOutput(output string) {
	s.updateOutputs(func(m map[string]Output) {
		if _, ok := m[output]; ok {
			return
		}
		st := Output{FitMode: wallpapermode.FitFill, CycleIndex: s.startingIndexLocked(m)}
		if s.cycling != nil {
			st.render(s.cycling)
		}
		m[output] = st
	})
}

// startingIndexLocked is a new output's starting index; s.mu is held.
// The shared index is the lowest-named output's.
func (s *Service) startingIndexLocked(m map[string]Output) int {
	cfg := s.cycling
	if cfg == nil || cfg.ImageCount() == 0 || cfg.Mode == wallpapermode.CyclingSequential {
		return 0
	}
	if s.sharedCycle {
		names := slices.Sorted(maps.Keys(m))
		if len(names) == 0 {
			return 0
		}
		return m[names[0]].CycleIndex
	}
	return s.rng.IntN(cfg.ImageCount())
}

// RemoveOutput drops an output; unknown names are ignored.
func (s *Service) RemoveOutput(output string) {
	s.updateOutputs(func(m map[string]Output) { delete(m, output) })
}

// themingPath resolves the output and wallpaper extraction reads: the
// configured theming output's, or the lowest-named output's.
// skip is true while a configured theming output is
// unplugged: theming must not hop to another output for the length of a
// dock cycle.
func themingPath(outputs map[string]Output, theming string) (output, path string, skip bool) {
	if theming != "" {
		st, ok := outputs[theming]
		if !ok {
			return "", "", true
		}
		return theming, st.Wallpaper, false
	}
	names := slices.Sorted(maps.Keys(outputs))
	if len(names) == 0 {
		return "", "", false
	}
	return names[0], outputs[names[0]].Wallpaper, false
}

// ExtractColors extracts the palette from the theming wallpaper unless
// it was already extracted. Every call ends with an
// Extracted tick, whether or not a tool ran.
func (s *Service) ExtractColors(ctx context.Context) error {
	return s.extract(ctx, extractNew)
}

func (s *Service) extract(ctx context.Context, e extraction) error {
	s.extractMu.Lock()
	defer s.extractMu.Unlock()
	defer feed.Notify(&s.extracted)
	if e == extractAgain {
		s.extractedAny = false
	}
	s.mu.Lock()
	output, path, skip := themingPath(s.shownLocked(), s.themingOutput)
	cfg := s.extractor
	s.mu.Unlock()
	if skip || s.extractedAny && path == s.lastExtracted {
		return nil
	}
	s.lastExtracted, s.extractedAny = path, true
	switch {
	case cfg.Tool == extract.Material && path == "":
		return s.native.Clear()
	case cfg.Tool == extract.Material:
		return s.extractNative(ctx, cfg, output)
	case path == "":
		return nil
	}
	return extract.Extract(ctx, cfg, path)
}

// extractNative themes from the output's decoded wallpaper; s.extractMu
// is held.
func (s *Service) extractNative(ctx context.Context, cfg extract.Config, output string) error {
	if s.sample == nil {
		return errors.New("wallpaper: material extraction reads the shell's decoded wallpapers, and this service has none")
	}
	sample, err := s.sample(ctx, output)
	if err != nil {
		return fmt.Errorf("wallpaper: reading the %s wallpaper for theming: %w", output, err)
	}
	return s.native.Extract(cfg, sample)
}

// Run drives the service until ctx ends: the cycling timer and
// directory watcher and the extraction loop,
// which extracts once at start.
func (s *Service) Run(ctx context.Context) {
	var wg sync.WaitGroup
	wg.Go(func() { s.runCycling(ctx) })
	wg.Go(func() { s.runExtraction(ctx) })
	wg.Wait()
}

func (s *Service) runExtraction(ctx context.Context) {
	e := extractAgain
	for {
		if err := s.extract(ctx, e); err != nil && ctx.Err() == nil {
			log.Printf("wallpaper: cannot extract colors: %v", err)
		}
		select {
		case <-ctx.Done():
			return
		case e = <-s.extractKick:
		}
	}
}

func (s *Service) runCycling(ctx context.Context) {
	var (
		timer   *time.Timer
		fire    <-chan time.Time
		watcher *dirWatcher
		watched string
	)
	stopTimer := func() {
		if timer != nil {
			timer.Stop()
		}
		timer, fire = nil, nil
	}
	schedule := func(d time.Duration) {
		stopTimer()
		timer = time.NewTimer(d)
		fire = timer.C
	}
	defer func() {
		stopTimer()
		watcher.close()
	}()
	// A cycle started before Run needs its timer too.
	kick(s.cycleKick)
	for {
		select {
		case <-ctx.Done():
			return
		case <-s.cycleKick:
			cfg := s.CyclingConfig()
			if cfg == nil {
				stopTimer()
				watcher.close()
				watcher, watched = nil, ""
				continue
			}
			schedule(cfg.Interval)
			if watched != cfg.Directory {
				watcher.close()
				watcher = s.watchDir(cfg.Directory)
				watched = cfg.Directory
				if watcher != nil {
					feed.Notify(&s.watched)
				}
			}
		case <-fire:
			timer, fire = nil, nil
			if next, ok := s.tick(); ok {
				schedule(next)
			}
		case ev, ok := <-watcher.events():
			if !ok {
				log.Printf("wallpaper: the watch on %s stopped; cycling goes on without rescans", watched)
				watcher.close()
				watcher = nil
				continue
			}
			if filesChanged(ev) {
				s.refreshCycling(watched)
			}
			feed.Notify(&s.watched)
		case err, ok := <-watcher.errs():
			if !ok {
				continue
			}
			if errors.Is(err, fsd.ErrOverflow) {
				s.refreshCycling(watched)
				feed.Notify(&s.watched)
			} else {
				log.Printf("wallpaper: %v", err)
			}
		}
	}
}

// tick is one cycling step: advance (or, in independent shuffle,
// jump to a random index), render, and report the next interval. An
// empty pool stops the timer until the pool changes.
func (s *Service) tick() (time.Duration, bool) {
	cfg := s.CyclingConfig()
	if cfg == nil {
		return 0, false
	}
	err := s.step(func(st *Output, count int) {
		if cfg.Mode == wallpapermode.CyclingShuffle && !s.sharedCycle {
			st.CycleIndex = s.rng.IntN(count)
		} else {
			st.advance(count)
		}
	})
	return cfg.Interval, err == nil
}

// refreshCycling rescans the watched directory into the active pool.
func (s *Service) refreshCycling(directory string) {
	cfg := s.CyclingConfig()
	if cfg == nil || cfg.Directory != directory {
		return
	}
	s.mu.Lock()
	next, err := cfg.refreshed(s.rng)
	s.mu.Unlock()
	if err != nil {
		log.Printf("wallpaper: cannot refresh cycling images: %v", err)
		return
	}
	s.setCycling(next)
}
