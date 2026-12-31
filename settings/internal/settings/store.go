// Package settings is lys-settings: the GUI over lys-shell's and lys-wm's
// configs. Every change is a runtime override over the declared config:
// lys-shell's runtime.yaml through its config package, lys-wm's runtime.yaml
// through its config file (wm.go).
// Pages are data (page.go): rows name config paths, and the editor for
// each comes from the field's type (config.Field) unless the page asks
// for another.
package settings

import (
	"fmt"
	"log"
	"reflect"
	"slices"
	"sync"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/settings/internal/locale"
)

const (
	stylingScalePath    = "styling.scale"
	themingMonitorPath  = "styling.theming-monitor"
	wallpaperPath       = "wallpaper.wallpaper"
	nightlightPath      = "modules.nightlight"
	idleEnablePath      = "idle.enable"
	launcherScriptsPath = "launcher.scripts"
	focusProfilesPath   = "launcher.search.focus-profiles"
)

// store is the config the window edits. Every write is a runtime
// override in effect at once and saved off the UI loop. A path inside a
// value struct (animations.osd.enter) edits that field of its leaf.
type store struct {
	svc    notedConfig
	writer *config.Writer
	log    *readLog
}

func newStore(svc *config.Service) store {
	log := &readLog{}
	return store{svc: notedConfig{svc, log}, writer: config.NewWriter(svc), log: log}
}

// configFile is which of the two configs a setting is in.
type configFile uint8

const (
	shellConfig configFile = iota
	wmConfig
	configFiles
)

// changes are what changed in each config.
type changes [configFiles]config.Changes

type configKey struct {
	file configFile
	path string
}

// reads is what a part of a page read of the configs: a change that touches
// none of it leaves the part as it is.
type reads map[configKey]struct{}

func (r reads) touchedBy(c changes) bool {
	for key := range r {
		if c[key.file].Touch(key.path) {
			return true
		}
	}
	return false
}

// readLog notes what is read of the configs for the parts being built or
// refreshed. A read for no part is not noted.
type readLog struct {
	mu   sync.Mutex
	open []reads
}

func (l *readLog) note(file configFile, paths ...string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, r := range l.open {
		for _, path := range paths {
			r[configKey{file, path}] = struct{}{}
		}
	}
}

// during runs fn, noting what it reads in r too.
func (l *readLog) during(r reads, fn func()) { l.within(append(l.held(), r), fn) }

// held is what the parts being built or refreshed now read, for what they
// leave to run later to run within.
func (l *readLog) held() []reads {
	l.mu.Lock()
	defer l.mu.Unlock()
	return slices.Clone(l.open)
}

// within runs fn, noting what it reads in held alone.
func (l *readLog) within(held []reads, fn func()) {
	defer l.enter(held)()
	fn()
}

// enter has what is read noted in held alone until the returned restore.
func (l *readLog) enter(held []reads) (restore func()) {
	before := l.swap(held)
	return func() { l.swap(before) }
}

func (l *readLog) swap(open []reads) (before []reads) {
	l.mu.Lock()
	defer l.mu.Unlock()
	before, l.open = l.open, open
	return before
}

// notedConfig is lys-shell's config with every read of it noted.
type notedConfig struct {
	*config.Service
	log *readLog
}

// Config is the whole config, noted as read whole: store.config names what is
// read of it.
func (c notedConfig) Config() *config.Config {
	c.log.note(shellConfig, "")
	return c.Service.Config()
}

func (c notedConfig) GetByPath(path string) (any, error) {
	c.log.note(shellConfig, path)
	return c.Service.GetByPath(path)
}

func (c notedConfig) Source(path string) config.ValueSource {
	c.log.note(shellConfig, path)
	return c.Service.Source(path)
}

func (c notedConfig) ConfigValue(path string) (any, bool) {
	c.log.note(shellConfig, path)
	return c.Service.ConfigValue(path)
}

// config is the config for a reader of the settings at paths, and of nothing
// else in it.
func (s store) config(paths ...string) *config.Config {
	s.log.note(shellConfig, paths...)
	return s.svc.Service.Config()
}

// valuesAt are the effective values at paths, of which any may be a section.
func (s store) valuesAt(paths []string) ([]any, error) {
	values := make([]any, len(paths))
	for i, path := range paths {
		s.log.note(shellConfig, path)
		v, err := s.svc.GetByPath(path)
		if err != nil {
			return nil, fmt.Errorf("settings: read %s: %w", path, err)
		}
		values[i] = v
	}
	return values, nil
}

// read is the effective value at path, plain; nil for an unset
// optional.
func (s store) read(path string) (any, error) {
	leaf, sub, ok := config.LeafPath(path)
	if !ok {
		return nil, fmt.Errorf("settings: %s names no config field", path)
	}
	v, err := s.svc.GetByPath(leaf)
	if err != nil {
		if m, ok := config.Field(path); ok && m.Optional {
			return nil, nil // unset: the encoding leaves it out
		}
		return nil, fmt.Errorf("settings: read %s: %w", path, err)
	}
	return fieldOf(config.Plain(v), sub), nil
}

// value is read, a path that cannot be read logged and nil.
func (s store) value(path string) any {
	v, err := s.read(path)
	if err != nil {
		log.Print(err)
	}
	return v
}

// fieldOf is the field at sub of a plain value struct, nil for an unset
// one, and v itself for no sub.
func fieldOf(v any, sub string) any {
	if sub == "" {
		return v
	}
	if held, set := config.PathValue(v, sub); set {
		return held
	}
	return nil
}

// set writes a runtime override; a value the field rejects is logged
// and changes nothing.
func (s store) set(path string, v any) error {
	return s.update(path, func() any { return v })
}

// update is set to what next makes of the config that is current, which
// next may read but not change.
func (s store) update(path string, next func() any) error {
	if err := s.svc.Update(config.Change{Path: path, To: func(*config.Config) (any, bool) { return next(), true }}); err != nil {
		log.Printf("settings: set %s: %v", path, err)
		return err
	}
	s.save()
	return nil
}

// reset puts the setting at path back to its default: the runtime
// override drops, and where the config declares another value, an override
// holding the default takes its place.
func (s store) reset(path string) error {
	if err := s.dropOverride(path); err != nil {
		return err
	}
	if d := s.defaultValue(path); d != nil && !s.isDefault(path) {
		return s.set(path, d)
	}
	return nil
}

// defaultValue is the built-in value at path, plain; nil for an optional
// field the defaults leave unset.
func (s store) defaultValue(path string) any {
	leaf, sub, ok := config.LeafPath(path)
	if !ok {
		return nil
	}
	d, err := config.DefaultValue(leaf)
	if err != nil {
		return nil
	}
	return fieldOf(config.Plain(d), sub)
}

// isDefault reports whether the setting at path holds its default.
func (s store) isDefault(path string) bool {
	return reflect.DeepEqual(s.value(path), s.defaultValue(path))
}

// dropOverride drops the runtime override at path. A field of a value
// struct takes what the config file sets, or else the default; without an
// override of the struct there is nothing to drop.
func (s store) dropOverride(path string) error {
	if _, err := s.svc.ResetByPath(path); err != nil {
		log.Printf("settings: reset %s: %v", path, err)
		return err
	}
	s.save()
	return nil
}

// unset clears an optional field (a None). A leaf's runtime override
// drops, which is where a runtime None lands once runtime.yaml
// (which cannot hold one) is read back; a value struct's field leaves
// the struct.
func (s store) unset(path string) error {
	if _, sub, _ := config.LeafPath(path); sub != "" {
		return s.set(path, nil)
	}
	return s.dropOverride(path)
}

// resetAll drops every runtime override (perform_reset_all).
func (s store) resetAll() {
	if err := s.svc.ResetAll(); err != nil {
		log.Printf("settings: reset all: %v", err)
		return
	}
	s.save()
}

func (s store) save() {
	s.writer.Write(nil, func(err error) {
		if err != nil {
			log.Printf("settings: %v", err)
		}
	})
}

// sourceInfo is what a row shows about where its value comes from:
// the badge, its color class and tooltip, and
// whether the reset button is live (the value differs from its default).
type sourceInfo struct {
	label, tooltip, class string
	badge, reset          bool
}

// sourceOf reads the row state for path. A runtime override is
// "custom" without a config value under it and "override" with one;
// a config value equal to the default shows no badge, nor does a custom
// value equal to it. A value struct's field shows its struct's state
// while it is set, nothing while unset.
func sourceOf(s store, path string) sourceInfo {
	leaf, sub, ok := config.LeafPath(path)
	if !ok {
		return sourceInfo{}
	}
	if sub != "" {
		// with_field_source: an unset field is the default's; a set one
		// badges as its struct does.
		if _, set := config.PathValue(s.value(leaf), sub); !set {
			return sourceInfo{}
		}
		path = leaf
	}
	t := locale.T()
	_, inConfig := s.svc.ConfigValue(path)
	switch s.svc.Source(path) {
	case config.SourceDefault:
		return sourceInfo{}
	case config.SourceConfig:
		cv, _ := s.svc.ConfigValue(path)
		if dv, err := config.DefaultValue(path); err == nil && reflect.DeepEqual(cv, config.Plain(dv)) {
			return sourceInfo{}
		}
		return sourceInfo{label: t.Get("settings-source-config"), tooltip: t.Attr("settings-source-config", "description"), class: "info", badge: true}
	case config.SourceRuntime:
		if !inConfig && s.isDefault(path) {
			return sourceInfo{}
		}
		return runtimeSource(inConfig)
	}
	return sourceInfo{}
}

func runtimeSource(inConfig bool) sourceInfo {
	key, class := "settings-source-custom", "success"
	if inConfig {
		key, class = "settings-source-override", "warning"
	}
	t := locale.T()
	return sourceInfo{label: t.Get(key), tooltip: t.Attr(key, "description"), class: class, badge: true}
}

// backend is the config a page's rows edit: lys-shell's through its config
// package, lys-wm's through its config file.
type backend interface {
	field(path string) (config.FieldMeta, bool)
	place(path string) valuePlace
	reset(path string) error
	defaultOf(path string) (any, bool)
	source(path string) sourceInfo
}

// defaultOf is the value a reset leaves at path, false for an optional
// field the defaults leave unset.
func (s store) defaultOf(path string) (any, bool) {
	d := s.defaultValue(path)
	return d, d != nil
}

func (s store) field(path string) (config.FieldMeta, bool) { return config.Field(path) }

func (s store) place(path string) valuePlace {
	s.log.note(shellConfig, path)
	return storePlace{store: s, path: path}
}

// storePlace is the setting at path of lys-shell's config.
type storePlace struct {
	store store
	path  string
}

func (p storePlace) get() (any, error) { return p.store.read(p.path) }
func (p storePlace) set(v any) error   { return p.store.set(p.path, v) }
func (p storePlace) unset() error      { return p.store.unset(p.path) }
func (p storePlace) unread(err error)  { logUnread(p.path, err) }

// source is the row state at path, the reset live while the value is not
// the default and something can bring it back: an override to drop, or a
// default to write over the config's value.
func (s store) source(path string) sourceInfo {
	info := sourceOf(s, path)
	leaf, _, _ := config.LeafPath(path)
	info.reset = !s.isDefault(path) && (s.defaultValue(path) != nil || s.svc.Source(leaf) == config.SourceRuntime)
	return info
}
